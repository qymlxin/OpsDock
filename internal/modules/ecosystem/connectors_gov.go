package ecosystem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// --- TPL-08: External Config Center Single-Writer & Drift Guard (Nacos / Apollo) ---

func (s *Service) SyncExternalConfig(ctx context.Context, p kernel.Principal, cfg ports.ExternalConfigSync, confirmOverwrite bool) (ports.ExternalConfigSync, error) {
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = p.WorkspaceID
	}
	if cfg.Provider == "" || cfg.ConfigKey == "" {
		return ports.ExternalConfigSync{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "provider and configKey are required")
	}
	if cfg.ID == "" {
		cfg.ID = "extcfg-" + uuid.NewString()[:8]
	}
	if cfg.SingleWriter == "" {
		cfg.SingleWriter = "opsdock"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: cfg.WorkspaceID, Action: "ecosystem.write", Resource: "external_config", ResourceID: cfg.ConfigKey,
	}); err != nil {
		return ports.ExternalConfigSync{}, err
	}
	cfg.DriftDetected = cfg.ExpectedDigest != "" && cfg.ActualDigest != "" && cfg.ExpectedDigest != cfg.ActualDigest
	if cfg.DriftDetected && !confirmOverwrite {
		cfg.Status = "drift_blocked"
		cfg.UpdatedAt = time.Now().UTC()
		_ = s.ecoStore.UpsertExternalConfigSync(ctx, cfg)
		return cfg, kernel.NewError(kernel.ErrCodeConflict, "external config drift detected; silent overwrite blocked without confirmOverwrite=true")
	}
	if cfg.DriftDetected && confirmOverwrite {
		cfg.Status = "confirmed_sync"
	} else {
		cfg.Status = "in_sync"
	}
	cfg.UpdatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertExternalConfigSync(ctx, cfg); err != nil {
		return ports.ExternalConfigSync{}, err
	}
	return cfg, nil
}

func (s *Service) ListExternalConfigSyncs(ctx context.Context, p kernel.Principal) ([]ports.ExternalConfigSync, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "external_config",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListExternalConfigSyncs(ctx, p.WorkspaceID)
}

// --- RUN-10: K8s CRD Controller Health & Cluster-Scope Ownership Guard ---

func (s *Service) CheckCRDRelease(ctx context.Context, p kernel.Principal, crdName string, controllerHealthy, mutatesClusterCRD bool) (ports.CRDCheckResult, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "k8s_crd", ResourceID: crdName,
	}); err != nil {
		return ports.CRDCheckResult{}, err
	}
	if mutatesClusterCRD {
		return ports.CRDCheckResult{
			CRDName: crdName, ControllerHealthy: controllerHealthy, MutatesClusterCRD: true, Allowed: false,
			Reason: "business release is forbidden from modifying cluster-level CRD definitions (RUN-10)",
		}, nil
	}
	if !controllerHealthy {
		return ports.CRDCheckResult{
			CRDName: crdName, ControllerHealthy: false, MutatesClusterCRD: false, Allowed: false,
			Reason: "CRD controller is missing or unhealthy; release blocked",
		}, nil
	}
	return ports.CRDCheckResult{
		CRDName: crdName, ControllerHealthy: true, MutatesClusterCRD: false, Allowed: true,
		Reason: "CRD schema & controller healthy",
	}, nil
}

// --- RUN-11: GitOps Sync State (Argo CD / Flux) ---

func (s *Service) RecordGitOpsSync(ctx context.Context, p kernel.Principal, g ports.GitOpsSyncState) (ports.GitOpsSyncState, error) {
	if g.WorkspaceID == "" {
		g.WorkspaceID = p.WorkspaceID
	}
	if g.Tool == "" || g.Application == "" {
		return ports.GitOpsSyncState{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "tool and application are required")
	}
	if g.ID == "" {
		g.ID = "gitops-" + g.Tool + "-" + g.Application
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: g.WorkspaceID, Action: "ecosystem.write", Resource: "gitops_sync", ResourceID: g.ID,
	}); err != nil {
		return ports.GitOpsSyncState{}, err
	}
	// RUN-11: Even if Git is merged, release MUST NOT be marked synced until workload is actually ready!
	switch {
	case g.GitMerged && g.WorkloadReady:
		g.ReleaseStatus = "synced"
	case g.GitMerged && !g.WorkloadReady:
		g.ReleaseStatus = "waiting_workload"
	default:
		g.ReleaseStatus = "degraded"
	}
	g.CheckedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertGitOpsSyncState(ctx, g); err != nil {
		return ports.GitOpsSyncState{}, err
	}
	return g, nil
}

func (s *Service) ListGitOpsSyncStates(ctx context.Context, p kernel.Principal) ([]ports.GitOpsSyncState, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "gitops_sync",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListGitOpsSyncStates(ctx, p.WorkspaceID)
}

// --- GW-04 & GW-05: Caddy/Kong Scope Diff & Traffic Protection Non-Idempotent Guard ---

func (s *Service) CheckGatewayAdapterDiff(ctx context.Context, p kernel.Principal, adapter, instance string, proposedDeletes, allowedScope []string) (ports.GatewayAdapterDiff, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "gateway_adapter", ResourceID: instance,
	}); err != nil {
		return ports.GatewayAdapterDiff{}, err
	}
	allowed := map[string]bool{}
	for _, s := range allowedScope {
		allowed[s] = true
	}
	unauth := []string{}
	for _, d := range proposedDeletes {
		if !allowed[d] {
			unauth = append(unauth, d)
		}
	}
	feats := []string{"routes", "upstreams", "tls"}
	if strings.EqualFold(adapter, "kong") {
		feats = append(feats, "rate-limiting", "jwt", "workspace-scoped-deck")
	} else {
		feats = append(feats, "auto-https", "admin-api-patch")
	}
	return ports.GatewayAdapterDiff{
		Adapter:             adapter,
		Instance:            instance,
		SupportedFeatures:   feats,
		UnauthorizedDeletes: unauth,
		Blocked:             len(unauth) > 0,
	}, nil
}

func (s *Service) EvaluateTrafficPolicy(ctx context.Context, p kernel.Principal, method, path string, retries, rateLimitRPS, timeoutMS int) (ports.TrafficPolicyCheck, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "traffic_policy",
	}); err != nil {
		return ports.TrafficPolicyCheck{}, err
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	nonIdemp := m == "POST" || m == "PATCH"
	warns := []string{}
	if nonIdemp && retries > 0 {
		warns = append(warns, fmt.Sprintf("retrying non-idempotent %s %s (%d retries) may cause duplicate side effects; require Idempotency-Key", m, path, retries))
	}
	if timeoutMS <= 0 {
		warns = append(warns, "explicit timeoutMs recommended to prevent upstream thread exhaustion")
	}
	return ports.TrafficPolicyCheck{
		Method:        m,
		Path:          path,
		Retries:       retries,
		RateLimitRPS:  rateLimitRPS,
		TimeoutMS:     timeoutMS,
		NonIdempotent: nonIdemp,
		Warnings:      warns,
	}, nil
}

// --- OPS-09: OS Baseline & Batched Patching (Pause Remaining Batches on Failure) ---

func (s *Service) RecordOSPatchBatch(ctx context.Context, p kernel.Principal, b ports.OSPatchBatch) (ports.OSPatchBatch, error) {
	if b.WorkspaceID == "" {
		b.WorkspaceID = p.WorkspaceID
	}
	if b.BatchName == "" || b.BaselineVersion == "" {
		return ports.OSPatchBatch{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "batchName and baselineVersion are required")
	}
	if b.ID == "" {
		b.ID = "patch-" + uuid.NewString()[:8]
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: b.WorkspaceID, Action: "ecosystem.write", Resource: "os_patch_batch", ResourceID: b.ID,
	}); err != nil {
		return ports.OSPatchBatch{}, err
	}
	if len(b.FailedNodes) > 0 {
		b.Status = "paused_on_failure"
	} else {
		b.Status = "completed"
	}
	b.UpdatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertOSPatchBatch(ctx, b); err != nil {
		return ports.OSPatchBatch{}, err
	}
	return b, nil
}

func (s *Service) ListOSPatchBatches(ctx context.Context, p kernel.Principal) ([]ports.OSPatchBatch, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "os_patch_batch",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListOSPatchBatches(ctx, p.WorkspaceID)
}

// --- CI-09: Build Runner Queue Priority & Project Quota Isolation ---

func (s *Service) UpsertRunnerQuotaPool(ctx context.Context, p kernel.Principal, q ports.RunnerQuotaPool) (ports.RunnerQuotaPool, error) {
	if q.WorkspaceID == "" {
		q.WorkspaceID = p.WorkspaceID
	}
	if q.ProjectID == "" {
		return ports.RunnerQuotaPool{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "projectId is required")
	}
	if q.ID == "" {
		q.ID = "pool-" + q.ProjectID
	}
	if q.MaxConcurrent <= 0 {
		q.MaxConcurrent = 4
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: q.WorkspaceID, Action: "ecosystem.write", Resource: "runner_quota", ResourceID: q.ID,
	}); err != nil {
		return ports.RunnerQuotaPool{}, err
	}
	q.UpdatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertRunnerQuotaPool(ctx, q); err != nil {
		return ports.RunnerQuotaPool{}, err
	}
	return q, nil
}

func (s *Service) ListRunnerQuotaPools(ctx context.Context, p kernel.Principal) ([]ports.RunnerQuotaPool, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "runner_quota",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListRunnerQuotaPools(ctx, p.WorkspaceID)
}

func (s *Service) AdmitRunnerJob(ctx context.Context, p kernel.Principal, projectID string) (bool, string, error) {
	pools, err := s.ListRunnerQuotaPools(ctx, p)
	if err != nil {
		return false, "", err
	}
	for _, pool := range pools {
		if pool.ProjectID == projectID {
			if pool.ActiveJobs >= pool.MaxConcurrent {
				return false, fmt.Sprintf("project %s quota saturated (%d/%d); other protected project pools unaffected", projectID, pool.ActiveJobs, pool.MaxConcurrent), nil
			}
			pool.ActiveJobs++
			pool.UpdatedAt = time.Now().UTC()
			_ = s.ecoStore.UpsertRunnerQuotaPool(ctx, pool)
			return true, fmt.Sprintf("admitted on pool %s (%d/%d active)", pool.ID, pool.ActiveJobs, pool.MaxConcurrent), nil
		}
	}
	return false, "no runner quota pool configured for project", nil
}

// --- IAM-08: Secret & Certificate Rotation (Verify New Before Retiring Old) ---

func (s *Service) UpsertCredentialRotation(ctx context.Context, p kernel.Principal, r ports.CredentialRotation) (ports.CredentialRotation, error) {
	if r.WorkspaceID == "" {
		r.WorkspaceID = p.WorkspaceID
	}
	if r.Kind == "" || r.TargetID == "" {
		return ports.CredentialRotation{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "kind and targetId are required")
	}
	if r.ID == "" {
		r.ID = "rot-" + uuid.NewString()[:8]
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: r.WorkspaceID, Action: "ecosystem.write", Resource: "credential_rotation", ResourceID: r.ID,
	}); err != nil {
		return ports.CredentialRotation{}, err
	}
	// IAM-08: Old credential MUST NOT be retired until new credential is verified!
	if r.OldCredRetired && !r.NewCredVerified {
		return ports.CredentialRotation{}, kernel.NewError(kernel.ErrCodeConflict, "cannot retire old credential before newCredVerified=true (IAM-08)")
	}
	if r.NewCredVerified && r.OldCredRetired && len(r.RemainingTargets) == 0 {
		r.Status = "completed"
	} else {
		r.Status = "in_progress"
	}
	r.UpdatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertCredentialRotation(ctx, r); err != nil {
		return ports.CredentialRotation{}, err
	}
	return r, nil
}

func (s *Service) ListCredentialRotations(ctx context.Context, p kernel.Principal) ([]ports.CredentialRotation, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "credential_rotation",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListCredentialRotations(ctx, p.WorkspaceID)
}

// --- IAM-12: Audit Retention & Self-Audited Integrity-Hashed Export ---

func (s *Service) ExportAuditArchive(ctx context.Context, p kernel.Principal, retentionDays int) (ports.AuditExportArchive, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "audit.read", Resource: "audit_export",
	}); err != nil {
		return ports.AuditExportArchive{}, err
	}
	if retentionDays <= 0 {
		retentionDays = 90
	}
	events, err := s.coreStore.ListAudit(ctx, ports.AuditFilter{WorkspaceID: p.WorkspaceID, Limit: 500})
	if err != nil {
		return ports.AuditExportArchive{}, err
	}
	payload, _ := json.Marshal(events)
	sum := sha256.Sum256(payload)
	exportID := "audexp-" + uuid.NewString()[:8]
	archive := ports.AuditExportArchive{
		ExportID:      exportID,
		WorkspaceID:   p.WorkspaceID,
		ExportedBy:    p.ID,
		RetentionDays: retentionDays,
		EventCount:    len(events),
		ArchiveSHA256: "sha256:" + hex.EncodeToString(sum[:]),
		ExportedAt:    time.Now().UTC(),
	}
	// IAM-12: Exporting audit logs MUST itself generate an immutable audit event!
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "audit.export",
		Resource: "audit_archive", ResourceID: exportID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"eventCount":%d,"retentionDays":%d,"sha256":%q}`, archive.EventCount, retentionDays, archive.ArchiveSHA256),
	})
	return archive, nil
}
