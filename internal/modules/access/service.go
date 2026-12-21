package access

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements P1 Temporary Access Grants, Expiry Sweeping, and Emergency Break-Glass Access (IAM-07, IAM-10).
type Service struct {
	coreStore ports.Store
	p1Store   ports.P1Store
	authz     kernel.Authorizer
	audit     ports.AuditWriter
}

func NewService(core ports.Store, p1 ports.P1Store, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{coreStore: core, p1Store: p1, authz: authz, audit: audit}
}

func (s *Service) invalidateCache(workspaceID string) {
	if inv, ok := s.authz.(kernel.AuthzCacheInvalidator); ok && workspaceID != "" {
		inv.InvalidateWorkspace(workspaceID)
	}
}

type GrantInput struct {
	ProjectID   string        `json:"projectId"`
	PrincipalID string        `json:"principalId"`
	TargetID    string        `json:"targetId"`
	Action      string        `json:"action"`
	Reason      string        `json:"reason"`
	TTLSeconds  int           `json:"ttlSeconds"`
	IsEmergency bool          `json:"isEmergency"`
}

func (s *Service) Grant(ctx context.Context, granter kernel.Principal, in GrantInput) (ports.TempGrant, error) {
	if !granter.IsAdmin {
		return ports.TempGrant{}, kernel.NewError(kernel.ErrCodeForbidden, "admin required to issue temporary grant")
	}
	if in.PrincipalID == "" || in.TargetID == "" || in.Action == "" || in.Reason == "" {
		return ports.TempGrant{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "principalId, targetId, action, and reason are required")
	}
	if in.ProjectID == "" {
		in.ProjectID = "*"
	}
	ttl := time.Duration(in.TTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	now := time.Now().UTC()
	ruleID := "pol-tmp-" + uuid.NewString()[:8]
	grant := ports.TempGrant{
		ID:           "grt-" + uuid.NewString()[:8],
		WorkspaceID:  granter.WorkspaceID,
		ProjectID:    in.ProjectID,
		PrincipalID:  in.PrincipalID,
		TargetID:     in.TargetID,
		Action:       in.Action,
		Reason:       in.Reason,
		IsEmergency:  in.IsEmergency,
		ReviewNeeded: in.IsEmergency, // Break-glass ALWAYS requires post-facto review (IAM-10)
		PolicyRuleID: ruleID,
		Status:       "active",
		ExpiresAt:    now.Add(ttl),
		GrantedBy:    granter.ID,
		CreatedAt:    now,
	}
	if err := s.coreStore.AddPolicyRule(ctx, ports.PolicyRule{
		ID:          ruleID,
		WorkspaceID: granter.WorkspaceID,
		Subject:     in.PrincipalID,
		ProjectID:   in.ProjectID,
		TargetID:    in.TargetID,
		Action:      in.Action,
		Effect:      "allow",
	}); err != nil {
		return ports.TempGrant{}, err
	}
	if err := s.p1Store.CreateTempGrant(ctx, grant); err != nil {
		_ = s.coreStore.DeletePolicyRule(ctx, granter.WorkspaceID, ruleID)
		return ports.TempGrant{}, err
	}
	s.invalidateCache(granter.WorkspaceID)
	actionName := "access.temp_grant"
	if in.IsEmergency {
		actionName = "access.break_glass"
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: granter.WorkspaceID, ProjectID: in.ProjectID, TargetID: in.TargetID, ChangeID: grant.ID, ActorID: granter.ID,
		Action: actionName, Resource: "temp_grant", ResourceID: grant.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"principalId":%q,"action":%q,"emergency":%v,"expiresAt":%q}`, in.PrincipalID, in.Action, in.IsEmergency, grant.ExpiresAt.Format(time.RFC3339)),
	})
	return grant, nil
}

// ReclaimExpired revokes all expired active temporary grants and deletes their Casbin policy rules (IAM-07).
func (s *Service) ReclaimExpired(ctx context.Context, workspaceID string, now time.Time) (int, error) {
	grants, err := s.p1Store.ListTempGrants(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	reclaimed := 0
	for _, g := range grants {
		if g.Status == "active" && !now.Before(g.ExpiresAt) {
			if err := s.coreStore.DeletePolicyRule(ctx, workspaceID, g.PolicyRuleID); err == nil {
				_ = s.p1Store.UpdateTempGrantStatus(ctx, workspaceID, g.ID, "expired")
				_ = s.audit.Record(ctx, ports.AuditEvent{
					WorkspaceID: workspaceID, ProjectID: g.ProjectID, TargetID: g.TargetID, ChangeID: g.ID, ActorID: "system-reclaimer",
					Action: "access.temp_grant.expired", Resource: "temp_grant", ResourceID: g.ID, Outcome: "ok",
				})
				reclaimed++
			}
		}
	}
	if reclaimed > 0 {
		s.invalidateCache(workspaceID)
	}
	return reclaimed, nil
}

// ReclaimAllExpired sweeps expired active temporary grants across ALL workspaces and invalidates affected authz caches.
func (s *Service) ReclaimAllExpired(ctx context.Context, now time.Time) (int, error) {
	reaper, ok := s.p1Store.(ports.TempGrantReaperStore)
	if !ok {
		return s.ReclaimExpired(ctx, "default", now)
	}
	active, err := reaper.ListActiveTempGrants(ctx)
	if err != nil {
		return 0, err
	}
	reclaimed := 0
	dirtyWS := map[string]bool{}
	for _, g := range active {
		if g.Status == "active" && !now.Before(g.ExpiresAt) {
			if err := s.coreStore.DeletePolicyRule(ctx, g.WorkspaceID, g.PolicyRuleID); err == nil {
				_ = s.p1Store.UpdateTempGrantStatus(ctx, g.WorkspaceID, g.ID, "expired")
				_ = s.audit.Record(ctx, ports.AuditEvent{
					WorkspaceID: g.WorkspaceID, ProjectID: g.ProjectID, TargetID: g.TargetID, ChangeID: g.ID, ActorID: "system-reclaimer",
					Action: "access.temp_grant.expired", Resource: "temp_grant", ResourceID: g.ID, Outcome: "ok",
				})
				dirtyWS[g.WorkspaceID] = true
				reclaimed++
			}
		}
	}
	for ws := range dirtyWS {
		s.invalidateCache(ws)
	}
	return reclaimed, nil
}

func (s *Service) Revoke(ctx context.Context, actor kernel.Principal, grantID string) error {
	if !actor.IsAdmin {
		return kernel.NewError(kernel.ErrCodeForbidden, "admin required to revoke grant")
	}
	grants, err := s.p1Store.ListTempGrants(ctx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	for _, g := range grants {
		if g.ID == grantID {
			_ = s.coreStore.DeletePolicyRule(ctx, actor.WorkspaceID, g.PolicyRuleID)
			_ = s.p1Store.UpdateTempGrantStatus(ctx, actor.WorkspaceID, g.ID, "revoked")
			s.invalidateCache(actor.WorkspaceID)
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: actor.WorkspaceID, ProjectID: g.ProjectID, TargetID: g.TargetID, ChangeID: g.ID, ActorID: actor.ID,
				Action: "access.temp_grant.revoked", Resource: "temp_grant", ResourceID: g.ID, Outcome: "ok",
			})
			return nil
		}
	}
	return kernel.NewError(kernel.ErrCodeNotFound, "temp grant not found")
}

func (s *Service) List(ctx context.Context, p kernel.Principal) ([]ports.TempGrant, error) {
	return s.p1Store.ListTempGrants(ctx, p.WorkspaceID)
}
