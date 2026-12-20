package approvals

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const DefaultApprovalTTL = 24 * time.Hour

// Service is the unified approval engine decoupled from specific OA providers (IAM-03, IAM-04, ARC-17, ARC-28, ARC-37).
type Service struct {
	mu        sync.RWMutex
	store     ports.Store
	authz     kernel.Authorizer
	audit     ports.AuditWriter
	plugins   *kernel.Manager
	providers map[string]ports.ApprovalProvider
}

func NewService(store ports.Store, authz kernel.Authorizer, audit ports.AuditWriter, plugins *kernel.Manager) *Service {
	return &Service{
		store:     store,
		authz:     authz,
		audit:     audit,
		plugins:   plugins,
		providers: make(map[string]ports.ApprovalProvider),
	}
}

func (s *Service) RegisterProvider(ap ports.ApprovalProvider) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := ap.ID()
	if _, exists := s.providers[id]; exists {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("approval provider %q already registered", id))
	}
	s.providers[id] = ap
	return nil
}

func (s *Service) Provider(id string) (ports.ApprovalProvider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ap, ok := s.providers[id]
	if !ok {
		return nil, false
	}
	if s.plugins != nil && !s.plugins.IsEnabled(id) {
		return nil, false
	}
	return ap, true
}

// CreateForPlan initiates an approval bound strictly to (planId, planDigest, policyVersion, applicant, workspace).
// If the required provider is disabled/missing, it returns CAPABILITY_DISABLED and NEVER degrades to auto-approve.
func (s *Service) CreateForPlan(ctx context.Context, p kernel.Principal, plan ports.ReleasePlan, releaseID, providerID string) (ports.Approval, error) {
	if providerID == "" {
		providerID = plan.ApprovalProvider
	}
	if providerID == "" {
		return ports.Approval{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "no approval provider configured; change remains blocked")
	}
	ap, ok := s.Provider(providerID)
	if !ok {
		return ports.Approval{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, fmt.Sprintf("approval provider %q is disabled or unavailable; change cannot auto-approve", providerID))
	}

	targets := make([]string, 0, len(plan.TargetPlans))
	for id := range plan.TargetPlans {
		targets = append(targets, id)
	}
	extID, deepLink, err := ap.Create(ctx, ports.ApprovalRequest{
		WorkspaceID:   plan.WorkspaceID,
		ProjectID:     plan.ProjectID,
		PlanID:        plan.ID,
		PlanDigest:    plan.PlanDigest,
		PolicyVersion: plan.PolicyVersion,
		ApplicantID:   p.ID,
		Summary:       fmt.Sprintf("service=%s unit=%s digest=%s", plan.ServiceID, plan.UnitID, plan.PlanDigest[:19]),
		Targets:       targets,
	})
	if err != nil {
		return ports.Approval{}, kernel.WrapError(kernel.ErrCodeUnavailable, fmt.Sprintf("approval provider %q create failed", providerID), err)
	}

	now := time.Now().UTC()
	appr := ports.Approval{
		ID:            "apr-" + uuid.NewString()[:10],
		WorkspaceID:   plan.WorkspaceID,
		ProjectID:     plan.ProjectID,
		ReleaseID:     releaseID,
		PlanID:        plan.ID,
		PlanDigest:    plan.PlanDigest,
		PolicyVersion: plan.PolicyVersion,
		Provider:      providerID,
		ExternalID:    extID,
		DeepLink:      deepLink,
		ApplicantID:   p.ID,
		Status:        ports.ApprovalPending,
		ExpiresAt:     now.Add(DefaultApprovalTTL),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.store.CreateApproval(ctx, appr); err != nil {
		return ports.Approval{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: appr.WorkspaceID, ProjectID: appr.ProjectID, ChangeID: releaseID, ActorID: p.ID,
		Action: "approval.create", Resource: "approval", ResourceID: appr.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"provider":%q,"planDigest":%q,"externalId":%q}`, providerID, plan.PlanDigest, extID),
	})
	return appr, nil
}

// Decide records a terminal decision on an approval, enforcing no self-approval on production/approval-required plans.
func (s *Service) Decide(ctx context.Context, p kernel.Principal, approvalID string, status ports.ApprovalStatus, reason string, allowSelfApproval bool) (ports.Approval, error) {
	appr, err := s.store.GetApproval(ctx, p.WorkspaceID, approvalID)
	if err != nil {
		return ports.Approval{}, err
	}
	if status != ports.ApprovalApproved && status != ports.ApprovalRejected && status != ports.ApprovalWithdrawn {
		return ports.Approval{}, kernel.NewError(kernel.ErrCodeBadRequest, "invalid approval decision status")
	}
	if status == ports.ApprovalApproved && !allowSelfApproval && appr.ApplicantID == p.ID {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: appr.WorkspaceID, ProjectID: appr.ProjectID, ChangeID: appr.ReleaseID, ActorID: p.ID,
			Action: "approval.decide", Resource: "approval", ResourceID: appr.ID, Outcome: "deny", Reason: "self-approval forbidden",
		})
		return ports.Approval{}, kernel.NewError(kernel.ErrCodeForbidden, "applicant cannot self-approve this change")
	}
	if status != ports.ApprovalWithdrawn {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: appr.WorkspaceID, ProjectID: appr.ProjectID, Action: "approval.decide", Resource: "approval", ResourceID: appr.ID,
		}); err != nil {
			return ports.Approval{}, err
		}
	}
	if time.Now().UTC().After(appr.ExpiresAt) {
		_ = s.store.UpdateApprovalStatus(ctx, appr.WorkspaceID, appr.ID, ports.ApprovalExpired, p.ID, "expired")
		return ports.Approval{}, kernel.NewError(kernel.ErrCodeApprovalStale, "approval has expired")
	}
	if err := s.store.UpdateApprovalStatus(ctx, appr.WorkspaceID, appr.ID, status, p.ID, reason); err != nil {
		return ports.Approval{}, err
	}
	appr.Status = status
	appr.ApproverID = p.ID
	appr.Reason = reason
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: appr.WorkspaceID, ProjectID: appr.ProjectID, ChangeID: appr.ReleaseID, ActorID: p.ID,
		Action: "approval.decide", Resource: "approval", ResourceID: appr.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"status":%q,"planDigest":%q}`, status, appr.PlanDigest),
	})
	return appr, nil
}

// HandleExternalCallback verifies signature, deduplicates events, and applies terminal approval status only.
func (s *Service) HandleExternalCallback(ctx context.Context, providerID, org string, headers map[string]string, body []byte) (ports.Approval, bool, error) {
	ap, ok := s.Provider(providerID)
	if !ok {
		return ports.Approval{}, false, kernel.NewError(kernel.ErrCodeCapabilityDisabled, fmt.Sprintf("approval provider %q disabled", providerID))
	}
	eventID, externalID, status, approverID, err := ap.VerifyEvent(ctx, headers, body)
	if err != nil {
		return ports.Approval{}, false, kernel.WrapError(kernel.ErrCodeForbidden, "webhook verification failed", err)
	}
	inserted, err := s.store.RecordExternalEvent(ctx, ports.ExternalEventRecord{
		Provider: providerID, Org: org, EventID: eventID, PayloadHash: fmt.Sprintf("%x", len(body)), ProcessedAt: time.Now().UTC(),
	})
	if err != nil {
		return ports.Approval{}, false, err
	}
	appr, err := s.store.GetApprovalByExternalID(ctx, providerID, externalID)
	if err != nil {
		return ports.Approval{}, false, err
	}
	if !inserted {
		// Duplicate callback: return current state with duplicate=true, zero side effects.
		return appr, true, nil
	}
	if status == ports.ApprovalApproved || status == ports.ApprovalRejected || status == ports.ApprovalWithdrawn || status == ports.ApprovalExpired {
		_ = s.store.UpdateApprovalStatus(ctx, appr.WorkspaceID, appr.ID, status, approverID, "external callback "+eventID)
		appr.Status = status
		appr.ApproverID = approverID
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: appr.WorkspaceID, ProjectID: appr.ProjectID, ChangeID: appr.ReleaseID, ActorID: approverID,
			Action: "approval.callback", Resource: "approval", ResourceID: appr.ID, Outcome: "ok",
			DetailsJSON: fmt.Sprintf(`{"eventId":%q,"status":%q,"planDigest":%q}`, eventID, status, appr.PlanDigest),
		})
	}
	return appr, false, nil
}

// VerifyForPlan ensures an approval is approved, unexpired, and matches exact planId, planDigest, policyVersion, and workspace.
func (s *Service) VerifyForPlan(ctx context.Context, workspaceID, approvalID string, plan ports.ReleasePlan) error {
	if approvalID == "" {
		return kernel.NewError(kernel.ErrCodeApprovalRequired, "approval is required for this plan")
	}
	appr, err := s.store.GetApproval(ctx, workspaceID, approvalID)
	if err != nil {
		return kernel.NewError(kernel.ErrCodeApprovalStale, "approval not found in workspace")
	}
	if appr.Status != ports.ApprovalApproved {
		return kernel.NewError(kernel.ErrCodeApprovalRequired, fmt.Sprintf("approval status is %s, expected approved", appr.Status))
	}
	if time.Now().UTC().After(appr.ExpiresAt) {
		return kernel.NewError(kernel.ErrCodeApprovalStale, "approval has expired")
	}
	if appr.PlanID != plan.ID || appr.PlanDigest != plan.PlanDigest {
		return kernel.NewError(kernel.ErrCodeApprovalStale, "approval does not match plan digest; re-approval required").WithDetails(map[string]string{
			"approvedDigest": appr.PlanDigest,
			"currentDigest":  plan.PlanDigest,
		})
	}
	if appr.PolicyVersion != plan.PolicyVersion {
		return kernel.NewError(kernel.ErrCodeApprovalStale, "policy version changed since approval")
	}
	return nil
}

func (s *Service) Get(ctx context.Context, p kernel.Principal, id string) (ports.Approval, error) {
	return s.store.GetApproval(ctx, p.WorkspaceID, id)
}

func (s *Service) List(ctx context.Context, p kernel.Principal) ([]ports.Approval, error) {
	return s.store.ListApprovals(ctx, p.WorkspaceID)
}
