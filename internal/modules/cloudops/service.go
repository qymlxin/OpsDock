package cloudops

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements Multi-Cloud FinOps (CLD-01..07), S3/MinIO Object Storage Governance (CLD-06),
// Feature Flags (TPL-09), API Consumers (GW-07), Runbooks (PLT-09) & Policy Dry-Run Simulation (IAM-13).
// Strictly network/SQL-driver/HTTP-agnostic; external object storage I/O goes through ports.ObjectStorageClient.
type Service struct {
	p2Store ports.P2Store
	secrets ports.SecretStore
	authz   kernel.Authorizer
	audit   ports.AuditWriter

	mu        sync.RWMutex
	s3Client  ports.ObjectStorageClient
	providers map[string]ports.CloudProvider
}

func NewService(p2Store ports.P2Store, secrets ports.SecretStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{
		p2Store:   p2Store,
		secrets:   secrets,
		authz:     authz,
		audit:     audit,
		providers: map[string]ports.CloudProvider{},
	}
}

func (s *Service) RegisterObjectStorage(c ports.ObjectStorageClient) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.s3Client = c
}

func (s *Service) RegisterCloudProvider(p ports.CloudProvider) {
	if p == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.providers == nil {
		s.providers = map[string]ports.CloudProvider{}
	}
	s.providers[strings.ToLower(strings.TrimSpace(p.Provider()))] = p
}

// --- CLD-01: Read-Only-by-Default Cloud Accounts ---

func (s *Service) CreateCloudAccount(ctx context.Context, p kernel.Principal, acc ports.CloudAccount, allowWrite bool) (ports.CloudAccount, error) {
	if acc.WorkspaceID == "" {
		acc.WorkspaceID = p.WorkspaceID
	}
	if acc.ID == "" {
		acc.ID = "cld-" + uuid.NewString()[:8]
	}
	if acc.Provider == "" || acc.Name == "" {
		return ports.CloudAccount{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "provider and name are required")
	}
	if !strings.HasPrefix(acc.CredRef, "env:") && !strings.HasPrefix(acc.CredRef, "file:") {
		return ports.CloudAccount{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "cloud credRef must use env: or file: reference (never plaintext)")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: acc.WorkspaceID, Action: "cloud.write", Resource: "cloud_account", ResourceID: acc.ID,
	}); err != nil {
		return ports.CloudAccount{}, err
	}
	// CLD-01: Default strictly read-only unless explicitly authorized with allowWrite=true
	acc.ReadOnly = !allowWrite
	if acc.Status == "" {
		acc.Status = "active"
	}
	acc.CreatedAt = time.Now().UTC()
	if err := s.p2Store.CreateCloudAccount(ctx, acc); err != nil {
		return ports.CloudAccount{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: acc.WorkspaceID, ActorID: p.ID, Action: "cloud.account.create",
		Resource: "cloud_account", ResourceID: acc.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"provider":%q,"readOnly":%v}`, acc.Provider, acc.ReadOnly),
	})
	return acc, nil
}

func (s *Service) ListCloudAccounts(ctx context.Context, p kernel.Principal) ([]ports.CloudAccount, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "cloud_account",
	}); err != nil {
		return nil, err
	}
	return s.p2Store.ListCloudAccounts(ctx, p.WorkspaceID)
}

// --- CLD-02..07: Cloud Assets, Cost Allocation & Idle/Public Exposure Scanner (Zero Auto-Delete) ---

func (s *Service) UpsertCloudAsset(ctx context.Context, p kernel.Principal, asset ports.CloudAsset) (ports.CloudAsset, error) {
	if asset.WorkspaceID == "" {
		asset.WorkspaceID = p.WorkspaceID
	}
	if asset.ID == "" {
		asset.ID = "asset-" + uuid.NewString()[:8]
	}
	if asset.AccountID == "" || asset.Kind == "" || asset.Name == "" {
		return ports.CloudAsset{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "accountId, kind, and name are required")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: asset.WorkspaceID, ProjectID: asset.ProjectID, Action: "cloud.write", Resource: "cloud_asset", ResourceID: asset.ID,
	}); err != nil {
		return ports.CloudAsset{}, err
	}
	asset.UpdatedAt = time.Now().UTC()
	if err := s.p2Store.UpsertCloudAsset(ctx, asset); err != nil {
		return ports.CloudAsset{}, err
	}
	return asset, nil
}

func (s *Service) ListCloudAssets(ctx context.Context, p kernel.Principal) ([]ports.CloudAsset, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "cloud_asset",
	}); err != nil {
		return nil, err
	}
	return s.p2Store.ListCloudAssets(ctx, p.WorkspaceID)
}

// SyncCloudAccountAssets discovers real assets through the registered ports.CloudProvider adapter
// for the target cloud account and persists them into the workspace asset inventory.
func (s *Service) SyncCloudAccountAssets(ctx context.Context, p kernel.Principal, accountID string) ([]ports.CloudAsset, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.write", Resource: "cloud_account", ResourceID: accountID,
	}); err != nil {
		return nil, err
	}
	accounts, err := s.p2Store.ListCloudAccounts(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	var acc *ports.CloudAccount
	for i := range accounts {
		if accounts[i].ID == accountID {
			acc = &accounts[i]
			break
		}
	}
	if acc == nil {
		return nil, kernel.NewError(kernel.ErrCodeNotFound, "cloud account not found")
	}
	s.mu.RLock()
	prov, ok := s.providers[strings.ToLower(strings.TrimSpace(acc.Provider))]
	if !ok {
		prov, ok = s.providers["*"]
	}
	s.mu.RUnlock()
	if !ok || prov == nil {
		return nil, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "no cloud provider adapter registered for "+acc.Provider)
	}
	discovered, err := prov.DiscoverAssets(ctx, *acc, s.secrets)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]ports.CloudAsset, 0, len(discovered))
	for _, asset := range discovered {
		asset.WorkspaceID = p.WorkspaceID
		asset.AccountID = acc.ID
		if asset.ID == "" {
			asset.ID = "asset-" + uuid.NewString()[:8]
		}
		if asset.Region == "" {
			asset.Region = acc.Region
		}
		asset.UpdatedAt = now
		if err := s.p2Store.UpsertCloudAsset(ctx, asset); err != nil {
			return nil, err
		}
		out = append(out, asset)
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "cloud.account.sync",
		Resource: "cloud_account", ResourceID: acc.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"provider":%q,"discovered":%d}`, acc.Provider, len(out)),
	})
	return out, nil
}

// BuildCostAllocationReport aggregates monthly spend by project, surfaces unallocated cost,
// flags idle (>=14d) and public-exposed assets as recommendations ONLY (never deletes cloud assets).
func (s *Service) BuildCostAllocationReport(ctx context.Context, p kernel.Principal) (ports.CostAllocationReport, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "cloud_cost_report",
	}); err != nil {
		return ports.CostAllocationReport{}, err
	}
	assets, err := s.p2Store.ListCloudAssets(ctx, p.WorkspaceID)
	if err != nil {
		return ports.CostAllocationReport{}, err
	}
	rep := ports.CostAllocationReport{
		WorkspaceID:       p.WorkspaceID,
		AllocatedByProj:   map[string]float64{},
		IdleAssets:        []ports.CloudAsset{},
		PublicExposedList: []ports.CloudAsset{},
	}
	for _, a := range assets {
		rep.TotalMonthlyUSD += a.MonthlyCostUSD
		proj := strings.TrimSpace(a.ProjectID)
		if proj == "" || strings.EqualFold(proj, "unallocated") {
			rep.UnallocatedUSD += a.MonthlyCostUSD
		} else {
			rep.AllocatedByProj[proj] += a.MonthlyCostUSD
		}
		if a.IdleDays >= 14 {
			rep.IdleAssets = append(rep.IdleAssets, a)
		}
		if a.PublicExposed {
			rep.PublicExposedList = append(rep.PublicExposedList, a)
		}
	}
	return rep, nil
}

// --- CLD-06: S3 / MinIO Object Storage Governance ---

type s3Credentials struct {
	Endpoint  string `json:"endpoint"`
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
}

func (s *Service) resolveS3Creds(ctx context.Context, workspaceID, accountID string) (ports.CloudAccount, s3Credentials, ports.ObjectStorageClient, error) {
	s.mu.RLock()
	cli := s.s3Client
	s.mu.RUnlock()
	if cli == nil {
		return ports.CloudAccount{}, s3Credentials{}, nil, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloud.s3 plugin is disabled")
	}
	accounts, err := s.p2Store.ListCloudAccounts(ctx, workspaceID)
	if err != nil {
		return ports.CloudAccount{}, s3Credentials{}, nil, err
	}
	var acc ports.CloudAccount
	found := false
	for _, a := range accounts {
		if a.ID == accountID {
			acc = a
			found = true
			break
		}
	}
	if !found {
		return ports.CloudAccount{}, s3Credentials{}, nil, kernel.NewError(kernel.ErrCodeNotFound, "cloud account not found")
	}
	raw, err := s.secrets.Resolve(ctx, acc.CredRef)
	if err != nil {
		return ports.CloudAccount{}, s3Credentials{}, nil, err
	}
	var creds s3Credentials
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "{") {
		if err := json.Unmarshal([]byte(raw), &creds); err != nil {
			return ports.CloudAccount{}, s3Credentials{}, nil, kernel.NewError(kernel.ErrCodeSchemaInvalid, "invalid S3 JSON credential")
		}
	} else {
		parts := strings.Split(raw, "|")
		if len(parts) != 3 {
			return ports.CloudAccount{}, s3Credentials{}, nil, kernel.NewError(kernel.ErrCodeSchemaInvalid, "S3 credential must be endpoint|accessKey|secretKey or JSON")
		}
		creds = s3Credentials{Endpoint: parts[0], AccessKey: parts[1], SecretKey: parts[2]}
	}
	return acc, creds, cli, nil
}

func (s *Service) S3ListBuckets(ctx context.Context, p kernel.Principal, accountID string) ([]string, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "s3_bucket", ResourceID: accountID,
	}); err != nil {
		return nil, err
	}
	_, creds, cli, err := s.resolveS3Creds(ctx, p.WorkspaceID, accountID)
	if err != nil {
		return nil, err
	}
	return cli.ListBuckets(ctx, creds.Endpoint, creds.AccessKey, creds.SecretKey)
}

func (s *Service) S3CreateBucket(ctx context.Context, p kernel.Principal, accountID, bucket string) error {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.write", Resource: "s3_bucket", ResourceID: bucket,
	}); err != nil {
		return err
	}
	acc, creds, cli, err := s.resolveS3Creds(ctx, p.WorkspaceID, accountID)
	if err != nil {
		return err
	}
	if acc.ReadOnly {
		return kernel.NewError(kernel.ErrCodeForbidden, "cloud account is read-only; bucket creation blocked")
	}
	if err := cli.CreateBucket(ctx, creds.Endpoint, creds.AccessKey, creds.SecretKey, bucket); err != nil {
		return err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "cloud.s3.create_bucket",
		Resource: "s3_bucket", ResourceID: bucket, Outcome: "ok",
	})
	return nil
}

func (s *Service) S3PutObject(ctx context.Context, p kernel.Principal, accountID, bucket, key string, body []byte) error {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.write", Resource: "s3_object", ResourceID: bucket + "/" + key,
	}); err != nil {
		return err
	}
	acc, creds, cli, err := s.resolveS3Creds(ctx, p.WorkspaceID, accountID)
	if err != nil {
		return err
	}
	if acc.ReadOnly {
		return kernel.NewError(kernel.ErrCodeForbidden, "cloud account is read-only; object upload blocked")
	}
	if err := cli.PutObject(ctx, creds.Endpoint, creds.AccessKey, creds.SecretKey, bucket, key, body); err != nil {
		return err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "cloud.s3.put_object",
		Resource: "s3_object", ResourceID: bucket + "/" + key, Outcome: "ok",
	})
	return nil
}

func (s *Service) S3GetObject(ctx context.Context, p kernel.Principal, accountID, bucket, key string) ([]byte, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "s3_object", ResourceID: bucket + "/" + key,
	}); err != nil {
		return nil, err
	}
	_, creds, cli, err := s.resolveS3Creds(ctx, p.WorkspaceID, accountID)
	if err != nil {
		return nil, err
	}
	return cli.GetObject(ctx, creds.Endpoint, creds.AccessKey, creds.SecretKey, bucket, key)
}
