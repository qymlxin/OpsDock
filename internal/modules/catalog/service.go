package catalog

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements service catalog, deployment unit, and target binding use cases (CAT-01..03).
type Service struct {
	store  ports.Store
	authz  kernel.Authorizer
	audit  ports.AuditWriter
	quotas ports.QuotaEnforcer
}

func NewService(store ports.Store, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{store: store, authz: authz, audit: audit}
}

func (s *Service) SetQuotaEnforcer(q ports.QuotaEnforcer) {
	s.quotas = q
}

func (s *Service) CreateProject(ctx context.Context, p kernel.Principal, proj ports.Project) (ports.Project, error) {
	if proj.WorkspaceID == "" {
		proj.WorkspaceID = p.WorkspaceID
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: proj.WorkspaceID, Action: "catalog.write", Resource: "project",
	}); err != nil {
		s.recordDeny(ctx, p, proj.WorkspaceID, "", "", "catalog.write", "project", proj.ID, err.Error())
		return ports.Project{}, err
	}
	if proj.ID == "" {
		proj.ID = "proj-" + uuid.NewString()[:8]
	}
	if proj.Owner == "" {
		proj.Owner = p.ID
	}
	proj.CreatedAt = time.Now().UTC()
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: proj.WorkspaceID, Name: proj.WorkspaceID, CreatedAt: proj.CreatedAt})
	if err := s.store.CreateProject(ctx, proj); err != nil {
		return ports.Project{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: proj.WorkspaceID, ProjectID: proj.ID, ActorID: p.ID, ActorName: p.Name,
		Action: "project.create", Resource: "project", ResourceID: proj.ID, Outcome: "ok",
	})
	return proj, nil
}

func (s *Service) ListProjects(ctx context.Context, p kernel.Principal, workspaceID string) ([]ports.Project, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: workspaceID, Action: "catalog.read", Resource: "project",
	}); err != nil {
		s.recordDeny(ctx, p, workspaceID, "", "", "catalog.read", "project", "", err.Error())
		return nil, err
	}
	return s.store.ListProjects(ctx, workspaceID)
}

func (s *Service) CreateService(ctx context.Context, p kernel.Principal, svc ports.Service) (ports.Service, error) {
	if svc.WorkspaceID == "" {
		svc.WorkspaceID = p.WorkspaceID
	}
	if svc.Name == "" {
		return ports.Service{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "service name is required").WithLocation("name", "", "")
	}
	if svc.ProjectID == "" {
		svc.ProjectID = "default"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: svc.WorkspaceID, ProjectID: svc.ProjectID, Action: "catalog.write", Resource: "service", ResourceID: svc.ID,
	}); err != nil {
		s.recordDeny(ctx, p, svc.WorkspaceID, svc.ProjectID, "", "catalog.write", "service", svc.ID, err.Error())
		return ports.Service{}, err
	}
	if svc.ID == "" {
		svc.ID = svc.Name
	}
	if svc.Owner == "" {
		svc.Owner = p.ID
	}
	now := time.Now().UTC()
	svc.CreatedAt = now
	svc.UpdatedAt = now
	svc.Revision = 1
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: svc.WorkspaceID, Name: svc.WorkspaceID, CreatedAt: now})
	if err := s.store.CreateService(ctx, svc); err != nil {
		return ports.Service{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: svc.WorkspaceID, ProjectID: svc.ProjectID, ActorID: p.ID, ActorName: p.Name,
		Action: "service.create", Resource: "service", ResourceID: svc.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"name":%q,"owner":%q}`, svc.Name, svc.Owner),
	})
	return svc, nil
}

func (s *Service) GetService(ctx context.Context, p kernel.Principal, workspaceID, id string) (ports.Service, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		s.recordDeny(ctx, p, workspaceID, "", "", "catalog.read", "service", id, "cross-workspace access denied")
		return ports.Service{}, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	svc, err := s.store.GetService(ctx, workspaceID, id)
	if err != nil {
		return ports.Service{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: workspaceID, ProjectID: svc.ProjectID, Action: "catalog.read", Resource: "service", ResourceID: id,
	}); err != nil {
		s.recordDeny(ctx, p, workspaceID, svc.ProjectID, "", "catalog.read", "service", id, err.Error())
		return ports.Service{}, err
	}
	return svc, nil
}

func (s *Service) ListServices(ctx context.Context, p kernel.Principal, workspaceID string) ([]ports.Service, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		s.recordDeny(ctx, p, workspaceID, "", "", "catalog.read", "service", "", "cross-workspace access denied")
		return nil, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	all, err := s.store.ListServices(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Service, 0, len(all))
	for _, svc := range all {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: workspaceID, ProjectID: svc.ProjectID, Action: "catalog.read", Resource: "service", ResourceID: svc.ID,
		}); err == nil {
			out = append(out, svc)
		}
	}
	return out, nil
}

func (s *Service) CreateUnit(ctx context.Context, p kernel.Principal, u ports.DeploymentUnit) (ports.DeploymentUnit, error) {
	if u.WorkspaceID == "" {
		u.WorkspaceID = p.WorkspaceID
	}
	svc, err := s.store.GetService(ctx, u.WorkspaceID, u.ServiceID)
	if err != nil {
		return ports.DeploymentUnit{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: u.WorkspaceID, ProjectID: svc.ProjectID, Action: "catalog.write", Resource: "unit", ResourceID: u.ID,
	}); err != nil {
		s.recordDeny(ctx, p, u.WorkspaceID, svc.ProjectID, "", "catalog.write", "unit", u.ID, err.Error())
		return ports.DeploymentUnit{}, err
	}
	if u.ID == "" {
		u.ID = u.Name
	}
	if u.Kind == "" {
		u.Kind = "api"
	}
	if u.Deployer == "" {
		u.Deployer = "deploy.sandbox"
	}
	u.CreatedAt = time.Now().UTC()
	if err := s.store.CreateUnit(ctx, u); err != nil {
		return ports.DeploymentUnit{}, err
	}
	return u, nil
}

func (s *Service) CreateTarget(ctx context.Context, p kernel.Principal, tgt ports.Target) (ports.Target, error) {
	if tgt.WorkspaceID == "" {
		tgt.WorkspaceID = p.WorkspaceID
	}
	if tgt.ID == "" {
		return ports.Target{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "target id is required").WithLocation("id", "", "")
	}
	if tgt.Name == "" {
		tgt.Name = tgt.ID
	}
	if tgt.ProjectID == "" {
		tgt.ProjectID = "default"
	}
	if tgt.Environment == "" {
		tgt.Environment = "demo"
	}
	if tgt.Deployer == "" {
		tgt.Deployer = "deploy.sandbox"
	}
	if tgt.Facts == nil {
		tgt.Facts = map[string]any{}
	}
	if tgt.CurrentBindings == nil {
		tgt.CurrentBindings = map[string]any{}
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: tgt.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, Action: "target.write", Resource: "target", ResourceID: tgt.ID,
	}); err != nil {
		s.recordDeny(ctx, p, tgt.WorkspaceID, tgt.ProjectID, tgt.ID, "target.write", "target", tgt.ID, err.Error())
		return ports.Target{}, err
	}
	if s.quotas != nil {
		if err := s.quotas.CheckQuota(ctx, ports.QuotaCheckRequest{
			WorkspaceID: tgt.WorkspaceID, ProjectID: tgt.ProjectID, PrincipalID: p.ID, Resource: "targets", Requested: 1,
		}); err != nil {
			return ports.Target{}, err
		}
	}
	now := time.Now().UTC()
	tgt.CreatedAt = now
	tgt.UpdatedAt = now
	if tgt.BindingRevision <= 0 {
		tgt.BindingRevision = 1
	}
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: tgt.WorkspaceID, Name: tgt.WorkspaceID, CreatedAt: now})
	if err := s.store.CreateTarget(ctx, tgt); err != nil {
		return ports.Target{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: tgt.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, ActorID: p.ID, ActorName: p.Name,
		Action: "target.create", Resource: "target", ResourceID: tgt.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"environment":%q,"deployer":%q,"bindingRevision":%d}`, tgt.Environment, tgt.Deployer, tgt.BindingRevision),
	})
	return tgt, nil
}

func (s *Service) GetTarget(ctx context.Context, p kernel.Principal, workspaceID, id string) (ports.Target, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		s.recordDeny(ctx, p, workspaceID, "", id, "target.read", "target", id, "cross-workspace access denied")
		return ports.Target{}, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	tgt, err := s.store.GetTarget(ctx, workspaceID, id)
	if err != nil {
		// Check authz even when missing to avoid leaking target existence to unauthorized callers
		if aerr := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: workspaceID, TargetID: id, Action: "target.read", Resource: "target", ResourceID: id,
		}); aerr != nil {
			s.recordDeny(ctx, p, workspaceID, "", id, "target.read", "target", id, aerr.Error())
			return ports.Target{}, aerr
		}
		return ports.Target{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: workspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, Action: "target.read", Resource: "target", ResourceID: id,
	}); err != nil {
		s.recordDeny(ctx, p, workspaceID, tgt.ProjectID, tgt.ID, "target.read", "target", id, err.Error())
		return ports.Target{}, err
	}
	return tgt, nil
}

func (s *Service) ListTargets(ctx context.Context, p kernel.Principal, workspaceID string) ([]ports.Target, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		s.recordDeny(ctx, p, workspaceID, "", "", "target.read", "target", "", "cross-workspace access denied")
		return nil, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	all, err := s.store.ListTargets(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Target, 0, len(all))
	for _, tgt := range all {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: workspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, Action: "target.read", Resource: "target", ResourceID: tgt.ID,
		}); err == nil {
			out = append(out, tgt)
		}
	}
	return out, nil
}

func (s *Service) UpdateTarget(ctx context.Context, p kernel.Principal, tgt ports.Target, expectedRevision int) (ports.Target, error) {
	if tgt.WorkspaceID == "" {
		tgt.WorkspaceID = p.WorkspaceID
	}
	existing, err := s.store.GetTarget(ctx, tgt.WorkspaceID, tgt.ID)
	if err != nil {
		return ports.Target{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: tgt.WorkspaceID, ProjectID: existing.ProjectID, TargetID: tgt.ID, Action: "target.write", Resource: "target", ResourceID: tgt.ID,
	}); err != nil {
		s.recordDeny(ctx, p, tgt.WorkspaceID, existing.ProjectID, tgt.ID, "target.write", "target", tgt.ID, err.Error())
		return ports.Target{}, err
	}
	tgt.ProjectID = existing.ProjectID
	tgt.BindingRevision = expectedRevision + 1
	if err := s.store.UpdateTarget(ctx, tgt, expectedRevision); err != nil {
		return ports.Target{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: tgt.WorkspaceID, ProjectID: tgt.ProjectID, TargetID: tgt.ID, ActorID: p.ID, ActorName: p.Name,
		Action: "target.update", Resource: "target", ResourceID: tgt.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"bindingRevision":%d}`, tgt.BindingRevision),
	})
	return tgt, nil
}

func (s *Service) recordDeny(ctx context.Context, p kernel.Principal, wsID, projID, targetID, action, resource, resID, reason string) {
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: wsID,
		ProjectID:   projID,
		TargetID:    targetID,
		ActorID:     p.ID,
		ActorName:   p.Name,
		Action:      action,
		Resource:    resource,
		ResourceID:  resID,
		Outcome:     "deny",
		Reason:      reason,
	})
}
