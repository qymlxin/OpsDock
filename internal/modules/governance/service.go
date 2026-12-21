package governance

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements P1-Depth Governance & Observability:
// CAT-05 (Resource Relations & Blast-Radius Impact), IAM-09 (Multi-Stage Approval Policies & Countersign),
// OBS-05 (Alert Aggregation & Maintenance Silences), PLT-05 (Platform Self-Monitoring), RUN-03 (HPA Conflict Guard).
type Service struct {
	coreStore ports.Store
	govStore  ports.GovernanceStore
	authz     kernel.Authorizer
	audit     ports.AuditWriter
	plugins   *kernel.Manager
	cfg       kernel.Config
}

func NewService(core ports.Store, gov ports.GovernanceStore, authz kernel.Authorizer, audit ports.AuditWriter, plugins *kernel.Manager, cfg kernel.Config) *Service {
	return &Service{
		coreStore: core,
		govStore:  gov,
		authz:     authz,
		audit:     audit,
		plugins:   plugins,
		cfg:       cfg,
	}
}

// --- CAT-05: Resource Relations & Impact Analysis ---

func (s *Service) AddRelation(ctx context.Context, p kernel.Principal, r ports.ResourceRelation) (ports.ResourceRelation, error) {
	if r.WorkspaceID == "" {
		r.WorkspaceID = p.WorkspaceID
	}
	if r.ProjectID == "" {
		r.ProjectID = "default"
	}
	if r.ID == "" {
		r.ID = "rel-" + uuid.NewString()[:8]
	}
	if r.FromKind == "" || r.FromID == "" || r.ToKind == "" || r.ToID == "" {
		return ports.ResourceRelation{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "fromKind, fromId, toKind, and toId are required")
	}
	if r.RelationType == "" {
		r.RelationType = "depends_on"
	}
	if r.Source == "" {
		r.Source = "manual"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: r.WorkspaceID, ProjectID: r.ProjectID, Action: "catalog.write", Resource: "relation", ResourceID: r.ID,
	}); err != nil {
		return ports.ResourceRelation{}, err
	}
	r.CreatedAt = time.Now().UTC()
	if err := s.govStore.CreateResourceRelation(ctx, r); err != nil {
		return ports.ResourceRelation{}, err
	}
	return r, nil
}

func (s *Service) ListRelations(ctx context.Context, p kernel.Principal) ([]ports.ResourceRelation, error) {
	return s.govStore.ListResourceRelations(ctx, p.WorkspaceID)
}

// AnalyzeImpact walks reverse dependency edges via cycle-safe BFS to identify direct & indirect blast radius (CAT-05).
func (s *Service) AnalyzeImpact(ctx context.Context, p kernel.Principal, kind, id string) (ports.ImpactReport, error) {
	rels, err := s.govStore.ListResourceRelations(ctx, p.WorkspaceID)
	if err != nil {
		return ports.ImpactReport{}, err
	}
	type edge struct {
		fromKind, fromID, relType string
	}
	rev := make(map[string][]edge)
	for _, r := range rels {
		key := r.ToKind + ":" + r.ToID
		rev[key] = append(rev[key], edge{fromKind: r.FromKind, fromID: r.FromID, relType: r.RelationType})
	}

	type qItem struct {
		kind, id string
		depth    int
	}
	startKey := kind + ":" + id
	visited := map[string]bool{startKey: true}
	queue := []qItem{{kind: kind, id: id, depth: 0}}
	impacted := []ports.ImpactNode{}
	direct := 0

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range rev[cur.kind+":"+cur.id] {
			k := e.fromKind + ":" + e.fromID
			if visited[k] {
				continue
			}
			visited[k] = true
			d := cur.depth + 1
			if d == 1 {
				direct++
			}
			impacted = append(impacted, ports.ImpactNode{
				Kind:         e.fromKind,
				ID:           e.fromID,
				Depth:        d,
				RelationType: e.relType,
			})
			queue = append(queue, qItem{kind: e.fromKind, id: e.fromID, depth: d})
		}
	}

	return ports.ImpactReport{
		ResourceKind: kind,
		ResourceID:   id,
		DirectCount:  direct,
		TotalCount:   len(impacted),
		Impacted:     impacted,
	}, nil
}

// --- IAM-09: Policy-Driven Multi-Stage Approval Chains & Countersign ---

func (s *Service) CreateApprovalPolicy(ctx context.Context, p kernel.Principal, pol ports.ApprovalPolicy) (ports.ApprovalPolicy, error) {
	if !p.IsAdmin {
		return ports.ApprovalPolicy{}, kernel.NewError(kernel.ErrCodeForbidden, "admin required to manage approval policies")
	}
	if pol.WorkspaceID == "" {
		pol.WorkspaceID = p.WorkspaceID
	}
	if pol.ID == "" {
		pol.ID = "apol-" + uuid.NewString()[:8]
	}
	if pol.Version <= 0 {
		pol.Version = 1
	}
	if pol.Environment == "" {
		pol.Environment = "*"
	}
	if pol.ServiceTier == "" {
		pol.ServiceTier = "*"
	}
	if pol.Action == "" {
		pol.Action = "*"
	}
	switch pol.Mode {
	case "auto_allow", "single_approve", "multi_countersign", "deny":
	default:
		return ports.ApprovalPolicy{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "invalid approval policy mode")
	}
	if pol.Mode == "multi_countersign" && pol.RequiredApprovals < 2 {
		pol.RequiredApprovals = 2
	}
	if pol.Mode == "single_approve" && pol.RequiredApprovals < 1 {
		pol.RequiredApprovals = 1
	}
	if pol.Mode == "auto_allow" || pol.Mode == "deny" {
		pol.RequiredApprovals = 0
	}
	pol.CreatedAt = time.Now().UTC()
	if err := s.govStore.CreateApprovalPolicy(ctx, pol); err != nil {
		return ports.ApprovalPolicy{}, err
	}
	return pol, nil
}

func (s *Service) ListApprovalPolicies(ctx context.Context, p kernel.Principal) ([]ports.ApprovalPolicy, error) {
	return s.govStore.ListApprovalPolicies(ctx, p.WorkspaceID)
}

func specificityScore(pol ports.ApprovalPolicy) int {
	score := 0
	if pol.Environment != "*" {
		score += 4
	}
	if pol.ServiceTier != "*" {
		score += 2
	}
	if pol.Action != "*" {
		score += 1
	}
	return score
}

// EvaluatePolicy selects the most specific matching approval policy and explains the rule hit (IAM-09).
func (s *Service) EvaluatePolicy(ctx context.Context, p kernel.Principal, env, tier, action string) (ports.PolicyEvaluation, error) {
	return s.EvaluatePolicyForWorkspace(ctx, p.WorkspaceID, env, tier, action)
}

// EvaluatePolicyForWorkspace evaluates approval policies for a workspace (usable from server-side release hooks).
func (s *Service) EvaluatePolicyForWorkspace(ctx context.Context, workspaceID, env, tier, action string) (ports.PolicyEvaluation, error) {
	pols, err := s.govStore.ListApprovalPolicies(ctx, workspaceID)
	if err != nil {
		return ports.PolicyEvaluation{}, err
	}
	var best *ports.ApprovalPolicy
	bestScore := -1
	for i := range pols {
		pol := pols[i]
		if pol.Environment != "*" && pol.Environment != env {
			continue
		}
		if pol.ServiceTier != "*" && pol.ServiceTier != tier {
			continue
		}
		if pol.Action != "*" && pol.Action != action {
			continue
		}
		sc := specificityScore(pol)
		if sc > bestScore {
			bestScore = sc
			cp := pol
			best = &cp
		}
	}
	if best == nil {
		mode := "single_approve"
		req := 1
		if env != "prod" {
			mode = "auto_allow"
			req = 0
		}
		return ports.PolicyEvaluation{
			MatchedPolicyID:   "default-fallback",
			PolicyVersion:     1,
			Mode:              mode,
			RequiredApprovals: req,
			Reason:            fmt.Sprintf("default policy for env=%s", env),
		}, nil
	}
	return ports.PolicyEvaluation{
		MatchedPolicyID:   best.ID,
		PolicyVersion:     best.Version,
		Mode:              best.Mode,
		RequiredApprovals: best.RequiredApprovals,
		ApproverRoles:     best.ApproverRoles,
		Reason:            fmt.Sprintf("matched policy %s v%d (env=%s, tier=%s, action=%s)", best.Name, best.Version, best.Environment, best.ServiceTier, best.Action),
	}, nil
}

// CastApprovalVote records a distinct approver vote for multi-stage countersign, blocking self-approval and duplicate votes.
// When a backing ApprovalRecord exists in coreStore, applicantID is loaded authoritatively from storage and quorum updates its status.
func (s *Service) CastApprovalVote(ctx context.Context, voter kernel.Principal, approvalID, applicantID, decision, comment string, requiredApprovals int) (votes []ports.ApprovalVote, quorumReached bool, err error) {
	if !voter.IsAdmin {
		if aerr := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: voter, WorkspaceID: voter.WorkspaceID, Action: "approval.decide", Resource: "approval", ResourceID: approvalID,
		}); aerr != nil {
			return nil, false, aerr
		}
	}
	var storedAppr *ports.Approval
	if appr, gerr := s.coreStore.GetApproval(ctx, voter.WorkspaceID, approvalID); gerr == nil {
		cp := appr
		storedAppr = &cp
		if appr.ApplicantID != "" {
			applicantID = appr.ApplicantID
		}
	}
	if voter.ID == applicantID {
		return nil, false, kernel.NewError(kernel.ErrCodeForbidden, "applicant cannot vote on their own approval")
	}
	if decision != "approved" && decision != "rejected" {
		return nil, false, kernel.NewError(kernel.ErrCodeBadRequest, "decision must be approved or rejected")
	}
	if requiredApprovals <= 0 {
		requiredApprovals = 1
	}
	v := ports.ApprovalVote{
		ID:          "vote-" + uuid.NewString()[:8],
		WorkspaceID: voter.WorkspaceID,
		ApprovalID:  approvalID,
		VoterID:     voter.ID,
		Decision:    decision,
		Comment:     comment,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.govStore.CreateApprovalVote(ctx, v); err != nil {
		return nil, false, kernel.WrapError(kernel.ErrCodeConflict, "approver has already voted on this approval", err)
	}
	votes, err = s.govStore.ListApprovalVotes(ctx, voter.WorkspaceID, approvalID)
	if err != nil {
		return nil, false, err
	}
	approvedCount := 0
	for _, x := range votes {
		if x.Decision == "approved" {
			approvedCount++
		}
	}
	quorumReached = approvedCount >= requiredApprovals
	if storedAppr != nil {
		if decision == "rejected" {
			_ = s.coreStore.UpdateApprovalStatus(ctx, voter.WorkspaceID, approvalID, ports.ApprovalRejected, voter.ID, comment)
		} else if quorumReached {
			_ = s.coreStore.UpdateApprovalStatus(ctx, voter.WorkspaceID, approvalID, ports.ApprovalApproved, voter.ID, comment)
		}
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: voter.WorkspaceID, ChangeID: approvalID, ActorID: voter.ID,
		Action: "approval.vote", Resource: "approval", ResourceID: approvalID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"decision":%q,"approvedCount":%d,"required":%d}`, decision, approvedCount, requiredApprovals),
	})
	return votes, quorumReached, nil
}

// --- OBS-05: Alert Aggregation, Deduplication & Maintenance Silences ---

func (s *Service) CreateSilence(ctx context.Context, p kernel.Principal, sil ports.AlertSilence) (ports.AlertSilence, error) {
	if sil.WorkspaceID == "" {
		sil.WorkspaceID = p.WorkspaceID
	}
	if sil.ProjectID == "" {
		sil.ProjectID = "default"
	}
	if sil.TargetID == "" {
		sil.TargetID = "*"
	}
	if sil.ID == "" {
		sil.ID = "sil-" + uuid.NewString()[:8]
	}
	if sil.StartsAt.IsZero() {
		sil.StartsAt = time.Now().UTC()
	}
	if sil.EndsAt.IsZero() || !sil.EndsAt.After(sil.StartsAt) {
		return ports.AlertSilence{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "silence endsAt must be after startsAt")
	}
	sil.CreatedBy = p.ID
	if err := s.govStore.CreateAlertSilence(ctx, sil); err != nil {
		return ports.AlertSilence{}, err
	}
	return sil, nil
}

func (s *Service) ListSilences(ctx context.Context, p kernel.Principal) ([]ports.AlertSilence, error) {
	return s.govStore.ListAlertSilences(ctx, p.WorkspaceID)
}

func (s *Service) IngestAlert(ctx context.Context, p kernel.Principal, a ports.AlertIncident) (ports.AlertIncident, error) {
	if a.WorkspaceID == "" {
		a.WorkspaceID = p.WorkspaceID
	}
	if a.ProjectID == "" {
		a.ProjectID = "default"
	}
	if a.Fingerprint == "" {
		return ports.AlertIncident{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "alert fingerprint is required")
	}
	if a.ID == "" {
		a.ID = "alt-" + uuid.NewString()[:8]
	}
	if a.Severity == "" {
		a.Severity = "warning"
	}
	if a.Status == "" {
		a.Status = "firing"
	}
	now := time.Now().UTC()
	if a.Status == "firing" {
		silences, _ := s.govStore.ListAlertSilences(ctx, a.WorkspaceID)
		for _, sil := range silences {
			if (sil.TargetID == "*" || sil.TargetID == a.TargetID) && !now.Before(sil.StartsAt) && now.Before(sil.EndsAt) {
				a.Status = "silenced"
				a.SilenceID = sil.ID
				break
			}
		}
	}
	a.CreatedAt = now
	a.UpdatedAt = now
	return s.govStore.UpsertAlertIncident(ctx, a)
}

func (s *Service) ListAlerts(ctx context.Context, p kernel.Principal) ([]ports.AlertIncident, error) {
	return s.govStore.ListAlertIncidents(ctx, p.WorkspaceID)
}

func (s *Service) AckAlert(ctx context.Context, p kernel.Principal, alertID string) error {
	if err := s.govStore.AckAlertIncident(ctx, p.WorkspaceID, alertID, p.ID); err != nil {
		return err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "alert.ack", Resource: "alert", ResourceID: alertID, Outcome: "ok",
	})
	return nil
}

// --- PLT-05: Platform Self-Monitoring Metrics ---

func (s *Service) GetPlatformMetrics(ctx context.Context, p kernel.Principal) (ports.PlatformMetrics, error) {
	jobs, err := s.govStore.CountJobsByStatus(ctx, p.WorkspaceID)
	if err != nil {
		return ports.PlatformMetrics{}, err
	}
	nodes, _ := s.coreStore.ListNodeCapabilities(ctx)
	activeNodes := 0
	for _, n := range nodes {
		if n.Healthy {
			activeNodes++
		}
	}
	alerts, _ := s.govStore.ListAlertIncidents(ctx, p.WorkspaceID)
	firing := 0
	for _, a := range alerts {
		if a.Status == "firing" {
			firing++
		}
	}
	totalP, enabledP := 0, 0
	if s.plugins != nil {
		for _, st := range s.plugins.Statuses(ctx) {
			totalP++
			if st.Enabled {
				enabledP++
			}
		}
	}
	return ports.PlatformMetrics{
		InstanceID:     s.cfg.InstanceID,
		StorageDriver:  s.coreStore.Driver(),
		JobsByStatus:   jobs,
		ActiveNodes:    activeNodes,
		TotalPlugins:   totalP,
		EnabledPlugins: enabledP,
		FiringAlerts:   firing,
		CheckedAt:      time.Now().UTC(),
	}, nil
}

// --- RUN-03: Workload Scale / Restart with HPA Ownership Conflict Guard ---

func (s *Service) ScaleWorkload(ctx context.Context, p kernel.Principal, targetID string, replicas int) (map[string]any, error) {
	if replicas < 0 {
		return nil, kernel.NewError(kernel.ErrCodeBadRequest, "replicas must be >= 0")
	}
	tgt, err := s.coreStore.GetTarget(ctx, p.WorkspaceID, targetID)
	if err != nil {
		return nil, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, Action: "release.execute", Resource: "target", ResourceID: tgt.ID,
	}); err != nil {
		return nil, err
	}
	if hpa, ok := tgt.Facts["hpaManaged"].(bool); ok && hpa {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, ActorID: p.ID,
			Action: "workload.scale", Resource: "target", ResourceID: tgt.ID, Outcome: "deny", Reason: "HPA owns replicas field",
		})
		return nil, kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("target %s replicas are managed by HPA; manual scaling blocked (RUN-03)", tgt.ID))
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, ActorID: p.ID,
		Action: "workload.scale", Resource: "target", ResourceID: tgt.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"replicas":%d}`, replicas),
	})
	return map[string]any{"targetId": tgt.ID, "replicas": replicas, "status": "scaled"}, nil
}

func (s *Service) RestartWorkload(ctx context.Context, p kernel.Principal, targetID string) (map[string]any, error) {
	tgt, err := s.coreStore.GetTarget(ctx, p.WorkspaceID, targetID)
	if err != nil {
		return nil, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, Action: "release.execute", Resource: "target", ResourceID: tgt.ID,
	}); err != nil {
		return nil, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, ActorID: p.ID,
		Action: "workload.restart", Resource: "target", ResourceID: tgt.ID, Outcome: "ok",
	})
	return map[string]any{"targetId": tgt.ID, "status": "restarting", "triggeredBy": p.ID}, nil
}
