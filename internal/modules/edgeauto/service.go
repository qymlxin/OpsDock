package edgeauto

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements v0.5.0 P3 capabilities:
// RUN-13 & PLT-11 (Edge & offline node management), PLT-10 (Self-service runbooks & auto-remediation circuit breaker),
// CLD-08 (IaC Terraform/OpenTofu plan digest approval & destroy backup guard), CLD-09 (Cross-region DR drills),
// GW-09 (Multi-gateway migration compatibility checker preventing silent auth policy drops).
type Service struct {
	extStore ports.ExtendedStore
	authz    kernel.Authorizer
	audit    ports.AuditWriter

	mu              sync.RWMutex
	remediationExec ports.RemediationExecutor
}

func NewService(extStore ports.ExtendedStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{extStore: extStore, authz: authz, audit: audit}
}

func (s *Service) RegisterRemediationExecutor(exec ports.RemediationExecutor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remediationExec = exec
}

// --- RUN-13 & PLT-11: Edge & Offline Nodes ---

func (s *Service) UpsertEdgeNode(ctx context.Context, p kernel.Principal, n ports.EdgeNode) (ports.EdgeNode, error) {
	if n.WorkspaceID == "" {
		n.WorkspaceID = p.WorkspaceID
	}
	if n.ID == "" {
		n.ID = "edge-" + uuid.NewString()[:8]
	}
	if n.DeviceGroup == "" || n.Arch == "" {
		return ports.EdgeNode{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "deviceGroup and arch are required")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: n.WorkspaceID, Action: "edgeauto.write", Resource: "edge_node", ResourceID: n.ID,
	}); err != nil {
		return ports.EdgeNode{}, err
	}
	n.LastSeenAt = time.Now().UTC()
	if err := s.extStore.UpsertEdgeNode(ctx, n); err != nil {
		return ports.EdgeNode{}, err
	}
	return n, nil
}

func (s *Service) ListEdgeNodes(ctx context.Context, p kernel.Principal) ([]ports.EdgeNode, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.read", Resource: "edge_node",
	}); err != nil {
		return nil, err
	}
	return s.extStore.ListEdgeNodes(ctx, p.WorkspaceID)
}

func (s *Service) CreateEdgeRollout(ctx context.Context, p kernel.Principal, r ports.EdgeRollout) (ports.EdgeRollout, error) {
	if r.WorkspaceID == "" {
		r.WorkspaceID = p.WorkspaceID
	}
	if r.ID == "" {
		r.ID = "er-" + uuid.NewString()[:8]
	}
	if r.TargetGroup == "" || r.Version == "" {
		return ports.EdgeRollout{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "targetGroup and version are required")
	}
	if r.MaxConcurrency <= 0 {
		r.MaxConcurrency = 1
	}
	if r.ExpiresAt.IsZero() {
		r.ExpiresAt = time.Now().UTC().Add(24 * time.Hour)
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: r.WorkspaceID, Action: "edgeauto.write", Resource: "edge_rollout", ResourceID: r.ID,
	}); err != nil {
		return ports.EdgeRollout{}, err
	}
	r.Status = "active"
	r.CreatedAt = time.Now().UTC()
	if err := s.extStore.CreateEdgeRollout(ctx, r); err != nil {
		return ports.EdgeRollout{}, err
	}
	return r, nil
}

func (s *Service) ListEdgeRollouts(ctx context.Context, p kernel.Principal) ([]ports.EdgeRollout, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.read", Resource: "edge_rollout",
	}); err != nil {
		return nil, err
	}
	return s.extStore.ListEdgeRollouts(ctx, p.WorkspaceID)
}

// ReconcileEdgeNode runs when an edge device reconnects: skips expired commands (never replays),
// blocks arch mismatch, defers reboot during busy business windows, and applies only valid rollouts.
func (s *Service) ReconcileEdgeNode(ctx context.Context, p kernel.Principal, nodeID string) (ports.EdgeSyncDecision, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.write", Resource: "edge_node", ResourceID: nodeID,
	}); err != nil {
		return ports.EdgeSyncDecision{}, err
	}
	nodes, err := s.extStore.ListEdgeNodes(ctx, p.WorkspaceID)
	if err != nil {
		return ports.EdgeSyncDecision{}, err
	}
	var target *ports.EdgeNode
	for i := range nodes {
		if nodes[i].ID == nodeID {
			target = &nodes[i]
			break
		}
	}
	if target == nil {
		return ports.EdgeSyncDecision{}, kernel.NewError(kernel.ErrCodeNotFound, "edge node not found")
	}
	rollouts, err := s.extStore.ListEdgeRollouts(ctx, p.WorkspaceID)
	if err != nil {
		return ports.EdgeSyncDecision{}, err
	}
	now := time.Now().UTC()
	dec := ports.EdgeSyncDecision{
		NodeID:          nodeID,
		AppliedVersions: []string{},
		SkippedExpired:  []string{},
		DeferredBusy:    []string{},
		ArchMismatch:    []string{},
	}
	for _, r := range rollouts {
		if r.TargetGroup != target.DeviceGroup {
			continue
		}
		if r.ExpiresAt.Before(now) {
			dec.SkippedExpired = append(dec.SkippedExpired, r.Version)
			continue
		}
		if r.Arch != "" && !strings.EqualFold(r.Arch, target.Arch) {
			dec.ArchMismatch = append(dec.ArchMismatch, r.Version)
			continue
		}
		if target.BusyWindow && r.ForceReboot {
			dec.DeferredBusy = append(dec.DeferredBusy, r.Version)
			continue
		}
		dec.AppliedVersions = append(dec.AppliedVersions, r.Version)
		target.CurrentVersion = r.Version
	}
	target.Online = true
	target.LastSeenAt = now
	_ = s.extStore.UpsertEdgeNode(ctx, *target)
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "edge.reconcile",
		Resource: "edge_node", ResourceID: nodeID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"applied":%d,"skippedExpired":%d,"deferredBusy":%d}`, len(dec.AppliedVersions), len(dec.SkippedExpired), len(dec.DeferredBusy)),
	})
	return dec, nil
}

// --- PLT-10: Runbook Self-Service & Controlled Auto-Remediation Circuit Breaker ---

func (s *Service) UpsertRemediationRule(ctx context.Context, p kernel.Principal, r ports.RemediationRule) (ports.RemediationRule, error) {
	if r.WorkspaceID == "" {
		r.WorkspaceID = p.WorkspaceID
	}
	if r.ID == "" {
		r.ID = "rem-" + uuid.NewString()[:8]
	}
	if r.AlertFingerprint == "" || r.RunbookID == "" {
		return ports.RemediationRule{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "alertFingerprint and runbookId are required")
	}
	if r.CooldownSec < 0 {
		r.CooldownSec = 300
	}
	if r.MaxRetries <= 0 {
		r.MaxRetries = 2
	}
	if r.Status == "" {
		r.Status = "armed"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: r.WorkspaceID, Action: "edgeauto.write", Resource: "remediation_rule", ResourceID: r.ID,
	}); err != nil {
		return ports.RemediationRule{}, err
	}
	if err := s.extStore.UpsertRemediationRule(ctx, r); err != nil {
		return ports.RemediationRule{}, err
	}
	return r, nil
}

func (s *Service) ListRemediationRules(ctx context.Context, p kernel.Principal) ([]ports.RemediationRule, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.read", Resource: "remediation_rule",
	}); err != nil {
		return nil, err
	}
	return s.extStore.ListRemediationRules(ctx, p.WorkspaceID)
}

func (s *Service) TriggerRemediation(ctx context.Context, p kernel.Principal, ruleID string) (ports.RemediationTriggerResult, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.write", Resource: "remediation_rule", ResourceID: ruleID,
	}); err != nil {
		return ports.RemediationTriggerResult{}, err
	}
	rules, err := s.extStore.ListRemediationRules(ctx, p.WorkspaceID)
	if err != nil {
		return ports.RemediationTriggerResult{}, err
	}
	var rule *ports.RemediationRule
	for i := range rules {
		if rules[i].ID == ruleID {
			rule = &rules[i]
			break
		}
	}
	if rule == nil {
		return ports.RemediationTriggerResult{}, kernel.NewError(kernel.ErrCodeNotFound, "remediation rule not found")
	}
	now := time.Now().UTC()
	// Circuit breaker: max retries reached -> stop auto-remediation and escalate to human!
	if rule.CircuitOpen || rule.TriggerCount >= rule.MaxRetries {
		rule.CircuitOpen = true
		rule.Status = "escalated_human"
		_ = s.extStore.UpsertRemediationRule(ctx, *rule)
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "remediation.circuit_open",
			Resource: "remediation_rule", ResourceID: rule.ID, Outcome: "deny",
			Reason: "max retries exceeded; escalated to human operator",
		})
		return ports.RemediationTriggerResult{
			RuleID:         rule.ID,
			Executed:       false,
			EscalatedHuman: true,
			CircuitOpen:    true,
			TriggerCount:   rule.TriggerCount,
			Reason:         "max retries reached; circuit open and escalated to human operator",
		}, nil
	}
	// Cooldown guard
	if rule.CooldownSec > 0 && !rule.LastActionAt.IsZero() && now.Sub(rule.LastActionAt) < time.Duration(rule.CooldownSec)*time.Second {
		return ports.RemediationTriggerResult{
			RuleID:       rule.ID,
			Executed:     false,
			TriggerCount: rule.TriggerCount,
			Reason:       "within cooldown window; skipped duplicate auto-remediation",
		}, nil
	}
	rule.TriggerCount++
	rule.LastActionAt = now
	if err := s.extStore.UpsertRemediationRule(ctx, *rule); err != nil {
		return ports.RemediationTriggerResult{}, err
	}

	s.mu.RLock()
	exec := s.remediationExec
	s.mu.RUnlock()
	evidence := "runbook remediation executed"
	if exec != nil {
		ev, execErr := exec.ExecuteRemediation(ctx, *rule, rule.AlertFingerprint)
		if execErr != nil {
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "remediation.execute",
				Resource: "remediation_rule", ResourceID: rule.ID, Outcome: "error",
				Reason: execErr.Error(),
			})
			return ports.RemediationTriggerResult{
				RuleID:       rule.ID,
				Executed:     false,
				TriggerCount: rule.TriggerCount,
				Reason:       "remediation executor failed: " + execErr.Error(),
			}, nil
		}
		if strings.TrimSpace(ev) != "" {
			evidence = ev
		}
	}

	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "remediation.execute",
		Resource: "remediation_rule", ResourceID: rule.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"runbookId":%q,"triggerCount":%d,"evidence":%q}`, rule.RunbookID, rule.TriggerCount, evidence),
	})
	return ports.RemediationTriggerResult{
		RuleID:       rule.ID,
		Executed:     true,
		TriggerCount: rule.TriggerCount,
		Reason:       evidence,
	}, nil
}

// --- CLD-08: IaC Plan Digest Approval & Destroy Backup Guard ---

func (s *Service) CreateIaCPlan(ctx context.Context, p kernel.Principal, plan ports.IaCPlan) (ports.IaCPlan, error) {
	if plan.WorkspaceID == "" {
		plan.WorkspaceID = p.WorkspaceID
	}
	if plan.ID == "" {
		plan.ID = "iac-" + uuid.NewString()[:8]
	}
	if plan.Provider == "" || plan.PlanDigest == "" {
		return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "provider and planDigest are required")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: plan.WorkspaceID, Action: "edgeauto.write", Resource: "iac_plan", ResourceID: plan.ID,
	}); err != nil {
		return ports.IaCPlan{}, err
	}
	plan.Status = "pending_approval"
	plan.CreatedAt = time.Now().UTC()
	if err := s.extStore.UpsertIaCPlan(ctx, plan); err != nil {
		return ports.IaCPlan{}, err
	}
	return plan, nil
}

func (s *Service) ListIaCPlans(ctx context.Context, p kernel.Principal) ([]ports.IaCPlan, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.read", Resource: "iac_plan",
	}); err != nil {
		return nil, err
	}
	return s.extStore.ListIaCPlans(ctx, p.WorkspaceID)
}

func (s *Service) ApproveIaCPlan(ctx context.Context, p kernel.Principal, planID, expectedDigest string) (ports.IaCPlan, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.write", Resource: "iac_plan", ResourceID: planID,
	}); err != nil {
		return ports.IaCPlan{}, err
	}
	plans, err := s.extStore.ListIaCPlans(ctx, p.WorkspaceID)
	if err != nil {
		return ports.IaCPlan{}, err
	}
	for _, pl := range plans {
		if pl.ID == planID {
			if pl.PlanDigest != expectedDigest {
				return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeApprovalStale, "planDigest mismatch; re-plan and re-approve")
			}
			pl.Status = "approved"
			pl.ApprovalID = "apr-iac-" + uuid.NewString()[:8]
			if err := s.extStore.UpsertIaCPlan(ctx, pl); err != nil {
				return ports.IaCPlan{}, err
			}
			return pl, nil
		}
	}
	return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeNotFound, "iac plan not found")
}

func (s *Service) ApplyIaCPlan(ctx context.Context, p kernel.Principal, planID, currentDigest string) (ports.IaCPlan, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.write", Resource: "iac_plan", ResourceID: planID,
	}); err != nil {
		return ports.IaCPlan{}, err
	}
	plans, err := s.extStore.ListIaCPlans(ctx, p.WorkspaceID)
	if err != nil {
		return ports.IaCPlan{}, err
	}
	for _, pl := range plans {
		if pl.ID == planID {
			if pl.Status != "approved" {
				return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeApprovalRequired, "IaC plan must be approved before apply")
			}
			if currentDigest != pl.PlanDigest {
				pl.Status = "stale"
				_ = s.extStore.UpsertIaCPlan(ctx, pl)
				return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeApprovalStale, "IaC plan drifted after approval; re-plan required")
			}
			if pl.DestroyCount > 0 && !pl.BackupVerified {
				return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeConflict, "IaC destroy requires backupVerified=true before apply")
			}
			pl.Status = "applied"
			if err := s.extStore.UpsertIaCPlan(ctx, pl); err != nil {
				return ports.IaCPlan{}, err
			}
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "iac.apply",
				Resource: "iac_plan", ResourceID: pl.ID, Outcome: "ok",
			})
			return pl, nil
		}
	}
	return ports.IaCPlan{}, kernel.NewError(kernel.ErrCodeNotFound, "iac plan not found")
}

// --- CLD-09: Cross-Region DR Drills ---

func (s *Service) RecordDRDrill(ctx context.Context, p kernel.Principal, d ports.DRDrill) (ports.DRDrill, error) {
	if d.WorkspaceID == "" {
		d.WorkspaceID = p.WorkspaceID
	}
	if d.ID == "" {
		d.ID = "dr-" + uuid.NewString()[:8]
	}
	if d.SourceRegion == "" || d.TargetRegion == "" {
		return ports.DRDrill{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "sourceRegion and targetRegion are required")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: d.WorkspaceID, Action: "edgeauto.write", Resource: "dr_drill", ResourceID: d.ID,
	}); err != nil {
		return ports.DRDrill{}, err
	}
	d.Status = "passed"
	if !d.ConsistencyOK || (d.RPOSeconds > 0 && d.ReplicationLagSec > d.RPOSeconds) {
		d.Status = "warning"
	}
	d.ExecutedAt = time.Now().UTC()
	if err := s.extStore.CreateDRDrill(ctx, d); err != nil {
		return ports.DRDrill{}, err
	}
	return d, nil
}

func (s *Service) ListDRDrills(ctx context.Context, p kernel.Principal) ([]ports.DRDrill, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.read", Resource: "dr_drill",
	}); err != nil {
		return nil, err
	}
	return s.extStore.ListDRDrills(ctx, p.WorkspaceID)
}

// --- GW-09: Multi-Gateway Migration Compatibility Checker (Zero Silent Auth Drop) ---

func (s *Service) CheckGatewayMigration(ctx context.Context, p kernel.Principal, sourceGW, targetGW string, policies []string) (ports.GatewayMigrationCheck, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "edgeauto.read", Resource: "gateway_migration",
	}); err != nil {
		return ports.GatewayMigrationCheck{}, err
	}
	incomp := []string{}
	src := strings.ToLower(strings.TrimSpace(sourceGW))
	dst := strings.ToLower(strings.TrimSpace(targetGW))
	if src != dst {
		for _, pol := range policies {
			lp := strings.ToLower(pol)
			if strings.Contains(lp, "auth-url") || strings.Contains(lp, "lua") || strings.Contains(lp, "custom-auth") || strings.Contains(lp, "nginx.ingress") {
				incomp = append(incomp, fmt.Sprintf("%s cannot be silently migrated from %s to %s (explicit auth policy mapping required)", pol, sourceGW, targetGW))
			}
		}
	}
	return ports.GatewayMigrationCheck{
		SourceGateway:        sourceGW,
		TargetGateway:        targetGW,
		IncompatiblePolicies: incomp,
		Compatible:           len(incomp) == 0,
	}, nil
}
