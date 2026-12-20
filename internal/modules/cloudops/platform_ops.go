package cloudops

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// --- TPL-09: Feature Flags ---

func (s *Service) UpsertFeatureFlag(ctx context.Context, p kernel.Principal, flag ports.FeatureFlag) (ports.FeatureFlag, error) {
	if flag.WorkspaceID == "" {
		flag.WorkspaceID = p.WorkspaceID
	}
	if flag.ProjectID == "" {
		flag.ProjectID = "default"
	}
	if flag.Key == "" {
		return ports.FeatureFlag{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "feature flag key is required")
	}
	if flag.RolloutPct < 0 || flag.RolloutPct > 100 {
		return ports.FeatureFlag{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "rolloutPct must be between 0 and 100")
	}
	if flag.ID == "" {
		flag.ID = "ff-" + uuid.NewString()[:8]
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: flag.WorkspaceID, ProjectID: flag.ProjectID, Action: "cloud.write", Resource: "feature_flag", ResourceID: flag.Key,
	}); err != nil {
		return ports.FeatureFlag{}, err
	}
	if flag.Owner == "" {
		flag.Owner = p.ID
	}
	if flag.ExpiresAt.IsZero() {
		flag.ExpiresAt = time.Now().UTC().Add(30 * 24 * time.Hour)
	}
	flag.UpdatedAt = time.Now().UTC()
	if err := s.p2Store.UpsertFeatureFlag(ctx, flag); err != nil {
		return ports.FeatureFlag{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: flag.WorkspaceID, ProjectID: flag.ProjectID, ActorID: p.ID,
		Action: "feature_flag.upsert", Resource: "feature_flag", ResourceID: flag.Key, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"enabled":%v,"rolloutPct":%d}`, flag.Enabled, flag.RolloutPct),
	})
	return flag, nil
}

func (s *Service) ListFeatureFlags(ctx context.Context, p kernel.Principal) ([]ports.FeatureFlag, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "feature_flag",
	}); err != nil {
		return nil, err
	}
	return s.p2Store.ListFeatureFlags(ctx, p.WorkspaceID)
}

// --- GW-07: API Consumers & Immediate Key Revocation ---

func (s *Service) CreateAPIConsumer(ctx context.Context, p kernel.Principal, c ports.APIConsumer) (ports.CreateAPIConsumerResult, error) {
	if c.WorkspaceID == "" {
		c.WorkspaceID = p.WorkspaceID
	}
	if c.ProjectID == "" {
		c.ProjectID = "default"
	}
	if c.Name == "" {
		return ports.CreateAPIConsumerResult{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "consumer name is required")
	}
	if c.ID == "" {
		c.ID = "con-" + uuid.NewString()[:8]
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: c.WorkspaceID, ProjectID: c.ProjectID, Action: "cloud.write", Resource: "api_consumer", ResourceID: c.ID,
	}); err != nil {
		return ports.CreateAPIConsumerResult{}, err
	}
	rawBytes := make([]byte, 16)
	_, _ = rand.Read(rawBytes)
	plainKey := "odk_live_" + hex.EncodeToString(rawBytes)
	sum := sha256.Sum256([]byte(plainKey))
	c.KeyHash = hex.EncodeToString(sum[:])
	if c.QuotaPerMin <= 0 {
		c.QuotaPerMin = 600
	}
	c.Status = "active"
	c.CreatedAt = time.Now().UTC()
	if err := s.p2Store.CreateAPIConsumer(ctx, c); err != nil {
		return ports.CreateAPIConsumerResult{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: c.WorkspaceID, ProjectID: c.ProjectID, ActorID: p.ID,
		Action: "api_consumer.create", Resource: "api_consumer", ResourceID: c.ID, Outcome: "ok",
	})
	return ports.CreateAPIConsumerResult{Consumer: c, PlainKey: plainKey}, nil
}

func (s *Service) ListAPIConsumers(ctx context.Context, p kernel.Principal) ([]ports.APIConsumer, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "api_consumer",
	}); err != nil {
		return nil, err
	}
	items, err := s.p2Store.ListAPIConsumers(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	// Mask full hash to a short 12-char prefix for UI display
	for i := range items {
		if len(items[i].KeyHash) > 12 {
			items[i].KeyHash = "sha256:" + items[i].KeyHash[:12] + "..."
		}
	}
	return items, nil
}

func (s *Service) RevokeAPIConsumer(ctx context.Context, p kernel.Principal, id string) error {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.write", Resource: "api_consumer", ResourceID: id,
	}); err != nil {
		return err
	}
	if err := s.p2Store.RevokeAPIConsumer(ctx, p.WorkspaceID, id); err != nil {
		return err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "api_consumer.revoke",
		Resource: "api_consumer", ResourceID: id, Outcome: "ok",
	})
	return nil
}

// --- PLT-09: Operational Runbooks ---

func (s *Service) UpsertRunbook(ctx context.Context, p kernel.Principal, rb ports.Runbook) (ports.Runbook, error) {
	if rb.WorkspaceID == "" {
		rb.WorkspaceID = p.WorkspaceID
	}
	if rb.ServiceID == "" || rb.Title == "" {
		return ports.Runbook{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "serviceId and title are required")
	}
	if rb.ID == "" {
		rb.ID = "rb-" + uuid.NewString()[:8]
	}
	if rb.Version <= 0 {
		rb.Version = 1
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: rb.WorkspaceID, Action: "cloud.write", Resource: "runbook", ResourceID: rb.ID,
	}); err != nil {
		return ports.Runbook{}, err
	}
	if rb.Owner == "" {
		rb.Owner = p.ID
	}
	if rb.ReviewDueAt.IsZero() {
		rb.ReviewDueAt = time.Now().UTC().Add(90 * 24 * time.Hour)
	}
	rb.UpdatedAt = time.Now().UTC()
	if err := s.p2Store.UpsertRunbook(ctx, rb); err != nil {
		return ports.Runbook{}, err
	}
	return rb, nil
}

func (s *Service) ListRunbooks(ctx context.Context, p kernel.Principal) ([]ports.Runbook, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "runbook",
	}); err != nil {
		return nil, err
	}
	return s.p2Store.ListRunbooks(ctx, p.WorkspaceID)
}

// --- IAM-13: Policy Change Dry-Run Impact Simulation (Non-Mutating) ---

func (s *Service) SimulatePolicyChange(ctx context.Context, p kernel.Principal, req ports.PolicySimulationRequest) (ports.PolicySimulationResult, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "cloud.read", Resource: "policy_simulation",
	}); err != nil {
		return ports.PolicySimulationResult{}, err
	}
	effect := strings.ToLower(strings.TrimSpace(req.Effect))
	if effect != "allow" && effect != "deny" {
		return ports.PolicySimulationResult{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "effect must be 'allow' or 'deny'")
	}
	if strings.TrimSpace(req.Action) == "" {
		return ports.PolicySimulationResult{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "action is required")
	}
	env := req.Environment
	if env == "" {
		env = "*"
	}
	targetRoleSet := make(map[string]bool, len(req.TargetRoles))
	for _, r := range req.TargetRoles {
		targetRoleSet[strings.ToLower(strings.TrimSpace(r))] = true
	}

	res := ports.PolicySimulationResult{
		Action:             req.Action,
		Environment:        env,
		Effect:             effect,
		ImpactedPrincipals: []string{},
		NewlyDenied:        []string{},
		NewlyAllowed:       []string{},
		Unchanged:          []string{},
		Mutated:            false,
	}

	for _, cand := range req.Candidates {
		cp := kernel.Principal{
			ID:          cand.PrincipalID,
			WorkspaceID: p.WorkspaceID,
			Roles:       cand.Roles,
		}
		for _, r := range cand.Roles {
			if strings.EqualFold(r, "admin") {
				cp.IsAdmin = true
			}
		}
		curDec, _ := s.authz.Authorize(ctx, kernel.AuthzRequest{
			Principal: cp, WorkspaceID: p.WorkspaceID, Action: req.Action, Resource: "simulation",
		})
		matchesTarget := len(targetRoleSet) == 0
		for _, r := range cand.Roles {
			if targetRoleSet[strings.ToLower(strings.TrimSpace(r))] {
				matchesTarget = true
				break
			}
		}
		proposedAllowed := curDec.Allowed
		if matchesTarget {
			proposedAllowed = (effect == "allow")
		}
		switch {
		case curDec.Allowed && !proposedAllowed:
			res.ImpactedPrincipals = append(res.ImpactedPrincipals, cand.PrincipalID)
			res.NewlyDenied = append(res.NewlyDenied, cand.PrincipalID)
		case !curDec.Allowed && proposedAllowed:
			res.ImpactedPrincipals = append(res.ImpactedPrincipals, cand.PrincipalID)
			res.NewlyAllowed = append(res.NewlyAllowed, cand.PrincipalID)
		default:
			res.Unchanged = append(res.Unchanged, cand.PrincipalID)
		}
	}
	return res, nil
}
