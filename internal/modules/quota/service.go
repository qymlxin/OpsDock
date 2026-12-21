package quota

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

var validScopeTypes = map[string]bool{
	"workspace": true,
	"project":   true,
	"principal": true,
}

var validResources = map[string]bool{
	"targets":              true,
	"users":                true,
	"concurrent_jobs":      true,
	"concurrent_releases":  true,
	"release_blast_radius": true,
}

// Service implements dual-DB resource quota management and release blast-radius enforcement.
type Service struct {
	store ports.QuotaStore
	iam   ports.EnterpriseIAMStore
	authz kernel.Authorizer
	audit ports.AuditWriter
}

func NewService(store ports.QuotaStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{store: store, authz: authz, audit: audit}
}

func (s *Service) SetIAMStore(iam ports.EnterpriseIAMStore) {
	s.iam = iam
}

func (s *Service) ListQuotas(ctx context.Context, p kernel.Principal) ([]ports.ResourceQuota, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "quota.read", Resource: "quota",
	}); err != nil {
		return nil, err
	}
	return s.store.ListResourceQuotas(ctx, p.WorkspaceID)
}

func (s *Service) UpsertQuota(ctx context.Context, p kernel.Principal, q ports.ResourceQuota) (ports.ResourceQuota, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "quota.write", Resource: "quota",
	}); err != nil {
		return ports.ResourceQuota{}, err
	}
	q.WorkspaceID = p.WorkspaceID
	q.ScopeType = strings.ToLower(strings.TrimSpace(q.ScopeType))
	q.ScopeID = strings.TrimSpace(q.ScopeID)
	q.Resource = strings.ToLower(strings.TrimSpace(q.Resource))
	if !validScopeTypes[q.ScopeType] {
		return ports.ResourceQuota{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "scopeType must be workspace, project, or principal")
	}
	if q.ScopeType == "workspace" && q.ScopeID == "" {
		q.ScopeID = p.WorkspaceID
	}
	if q.ScopeID == "" {
		return ports.ResourceQuota{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "scopeId is required")
	}
	if !validResources[q.Resource] {
		return ports.ResourceQuota{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "invalid resource quota key")
	}
	if q.LimitValue < 0 {
		return ports.ResourceQuota{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "limitValue must be >= 0")
	}
	if q.ID == "" {
		q.ID = "qta-" + uuid.NewString()[:8]
	}
	q.UpdatedBy = p.ID
	q.UpdatedAt = time.Now().UTC()
	if err := s.store.UpsertResourceQuota(ctx, q); err != nil {
		return ports.ResourceQuota{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "quota.upsert", Resource: "quota", ResourceID: q.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"scopeType":%q,"scopeId":%q,"resource":%q,"limitValue":%d}`, q.ScopeType, q.ScopeID, q.Resource, q.LimitValue),
	})
	return q, nil
}

func (s *Service) DeleteQuota(ctx context.Context, p kernel.Principal, id string) error {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "quota.write", Resource: "quota", ResourceID: id,
	}); err != nil {
		return err
	}
	if err := s.store.DeleteResourceQuota(ctx, p.WorkspaceID, id); err != nil {
		return err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "quota.delete", Resource: "quota", ResourceID: id, Outcome: "ok",
	})
	return nil
}

func (s *Service) Usage(ctx context.Context, p kernel.Principal) ([]ports.QuotaStatus, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "quota.read", Resource: "quota",
	}); err != nil {
		return nil, err
	}
	return s.WorkspaceQuotaSummary(ctx, p.WorkspaceID)
}

func (s *Service) currentUsage(ctx context.Context, wsID, scopeType, scopeID, resource string) (int64, error) {
	projID, prinID := "", ""
	if scopeType == "project" {
		projID = scopeID
	} else if scopeType == "principal" {
		prinID = scopeID
	}
	switch resource {
	case "targets":
		return s.store.CountTargetsInWorkspace(ctx, wsID)
	case "users":
		return s.store.CountUsersInWorkspace(ctx, wsID)
	case "concurrent_jobs":
		return s.store.CountActiveJobRuns(ctx, wsID, projID, prinID)
	case "concurrent_releases":
		return s.store.CountActiveReleases(ctx, wsID, projID, prinID)
	case "release_blast_radius":
		return 0, nil
	default:
		return 0, nil
	}
}

func (s *Service) effectiveRules(ctx context.Context, wsID string) ([]ports.ResourceQuota, error) {
	rules, err := s.store.ListResourceQuotas(ctx, wsID)
	if err != nil {
		return nil, err
	}
	// Merge workspace edition override caps (MaxTargets / MaxUsers) if configured.
	if s.iam != nil && wsID != "" {
		if ov, err := s.iam.GetWorkspaceEditionOverride(ctx, wsID); err == nil {
			if ov.MaxTargets > 0 {
				rules = append(rules, ports.ResourceQuota{
					ID: "ed-max-targets", WorkspaceID: wsID, ScopeType: "workspace", ScopeID: wsID,
					Resource: "targets", LimitValue: int64(ov.MaxTargets), Reason: "workspace edition override",
				})
			}
			if ov.MaxUsers > 0 {
				rules = append(rules, ports.ResourceQuota{
					ID: "ed-max-users", WorkspaceID: wsID, ScopeType: "workspace", ScopeID: wsID,
					Resource: "users", LimitValue: int64(ov.MaxUsers), Reason: "workspace edition override",
				})
			}
		}
	}
	return rules, nil
}

// CheckQuota implements ports.QuotaEnforcer and returns kernel.ErrCodeQuotaExceeded (HTTP 422) when any applicable ceiling is breached.
func (s *Service) CheckQuota(ctx context.Context, req ports.QuotaCheckRequest) error {
	if req.WorkspaceID == "" || req.Resource == "" {
		return nil
	}
	if req.Requested <= 0 {
		req.Requested = 1
	}
	rules, err := s.effectiveRules(ctx, req.WorkspaceID)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.Resource != req.Resource || r.LimitValue <= 0 {
			continue
		}
		matched := false
		switch r.ScopeType {
		case "workspace":
			matched = r.ScopeID == req.WorkspaceID || r.ScopeID == "*"
		case "project":
			matched = req.ProjectID != "" && (r.ScopeID == req.ProjectID || r.ScopeID == "*")
		case "principal":
			matched = req.PrincipalID != "" && (r.ScopeID == req.PrincipalID || r.ScopeID == "*")
		}
		if !matched {
			continue
		}
		used, err := s.currentUsage(ctx, req.WorkspaceID, r.ScopeType, r.ScopeID, r.Resource)
		if err != nil {
			return err
		}
		projected := used + req.Requested
		if r.Resource == "release_blast_radius" {
			projected = req.Requested
		}
		if projected > r.LimitValue {
			msg := fmt.Sprintf("quota exceeded for %s %s (%s): %d > limit %d", r.ScopeType, r.ScopeID, r.Resource, projected, r.LimitValue)
			return kernel.NewError(kernel.ErrCodeQuotaExceeded, msg).WithRetryable(false).WithDetails(map[string]any{
				"scopeType": r.ScopeType,
				"scopeId":   r.ScopeID,
				"resource":  r.Resource,
				"used":      used,
				"requested": req.Requested,
				"limit":     r.LimitValue,
			})
		}
	}
	return nil
}

// WorkspaceQuotaSummary implements ports.QuotaEnforcer for capabilities and admin dashboards.
func (s *Service) WorkspaceQuotaSummary(ctx context.Context, workspaceID string) ([]ports.QuotaStatus, error) {
	rules, err := s.effectiveRules(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.QuotaStatus, 0, len(rules))
	for _, r := range rules {
		used, err := s.currentUsage(ctx, workspaceID, r.ScopeType, r.ScopeID, r.Resource)
		if err != nil {
			return nil, err
		}
		out = append(out, ports.QuotaStatus{
			ScopeType: r.ScopeType,
			ScopeID:   r.ScopeID,
			Resource:  r.Resource,
			Used:      used,
			Limit:     r.LimitValue,
			Exceeded:  r.LimitValue > 0 && used >= r.LimitValue,
		})
	}
	return out, nil
}

// Name implements ports.ReleaseGovernanceHook.
func (s *Service) Name() string { return "quota" }

// EvaluateReleaseGate implements ports.ReleaseGovernanceHook to enforce blast-radius & concurrent release ceilings.
func (s *Service) EvaluateReleaseGate(ctx context.Context, in ports.ReleaseGateInput) (ports.ReleaseGateDecision, error) {
	if len(in.Targets) > 0 {
		if err := s.CheckQuota(ctx, ports.QuotaCheckRequest{
			WorkspaceID: in.WorkspaceID,
			ProjectID:   in.ProjectID,
			PrincipalID: in.PrincipalID,
			Resource:    "release_blast_radius",
			Requested:   int64(len(in.Targets)),
		}); err != nil {
			return ports.ReleaseGateDecision{
				Allowed:    false,
				DenyCode:   string(kernel.ErrCodeQuotaExceeded),
				DenyReason: err.Error(),
			}, err
		}
	}
	if in.Stage == "submit" || in.Stage == "schedule" {
		if err := s.CheckQuota(ctx, ports.QuotaCheckRequest{
			WorkspaceID: in.WorkspaceID,
			ProjectID:   in.ProjectID,
			PrincipalID: in.PrincipalID,
			Resource:    "concurrent_releases",
			Requested:   1,
		}); err != nil {
			return ports.ReleaseGateDecision{
				Allowed:    false,
				DenyCode:   string(kernel.ErrCodeQuotaExceeded),
				DenyReason: err.Error(),
			}, err
		}
	}
	return ports.ReleaseGateDecision{Allowed: true}, nil
}
