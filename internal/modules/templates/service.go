package templates

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/ports"
)

// Service manages versioned service templates, config layering with protected production fields, and provenance (TPL-01..02).
type Service struct {
	store ports.Store
	authz kernel.Authorizer
	audit ports.AuditWriter
}

func NewService(store ports.Store, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{store: store, authz: authz, audit: audit}
}

func (s *Service) CreateTemplate(ctx context.Context, p kernel.Principal, tpl ports.ServiceTemplate) (ports.ServiceTemplate, error) {
	if tpl.WorkspaceID == "" {
		tpl.WorkspaceID = p.WorkspaceID
	}
	if tpl.ProjectID == "" {
		tpl.ProjectID = "default"
	}
	if tpl.ID == "" {
		return ports.ServiceTemplate{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "template id is required")
	}
	if tpl.Version <= 0 {
		tpl.Version = 1
	}
	if tpl.ParametersJSON == "" {
		tpl.ParametersJSON = `{"type":"object"}`
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: tpl.WorkspaceID, ProjectID: tpl.ProjectID, Action: "template.write", Resource: "template", ResourceID: tpl.ID,
	}); err != nil {
		return ports.ServiceTemplate{}, err
	}
	tpl.Digest = materials.CanonicalDigest(map[string]any{
		"id": tpl.ID, "version": tpl.Version, "deployer": tpl.DeployerType,
		"defaults": tpl.Defaults, "protected": tpl.ProtectedFields, "body": tpl.TemplateBody,
	})
	tpl.CreatedBy = p.ID
	tpl.CreatedAt = time.Now().UTC()
	if err := s.store.CreateTemplate(ctx, tpl); err != nil {
		return ports.ServiceTemplate{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: tpl.WorkspaceID, ProjectID: tpl.ProjectID, ActorID: p.ID,
		Action: "template.create", Resource: "template", ResourceID: fmt.Sprintf("%s@%d", tpl.ID, tpl.Version), Outcome: "ok",
	})
	return tpl, nil
}

func (s *Service) GetTemplate(ctx context.Context, p kernel.Principal, workspaceID, id string, version int) (ports.ServiceTemplate, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		return ports.ServiceTemplate{}, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	return s.store.GetTemplate(ctx, workspaceID, id, version)
}

func (s *Service) ListTemplates(ctx context.Context, p kernel.Principal, workspaceID string) ([]ports.ServiceTemplate, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		return nil, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	return s.store.ListTemplates(ctx, workspaceID)
}

// MergeConfigLayers merges template -> defaults -> target overrides with provenance tracking and protected field enforcement (TPL-02).
func MergeConfigLayers(templateDefaults, serviceDefaults, targetOverrides map[string]any, protectedFields []string, isProd bool) (map[string]any, map[string]string, error) {
	eff := map[string]any{}
	src := map[string]string{}
	protected := map[string]bool{}
	for _, f := range protectedFields {
		protected[f] = true
	}

	for k, v := range templateDefaults {
		eff[k] = v
		src[k] = "template"
	}
	for k, v := range serviceDefaults {
		eff[k] = v
		src[k] = "defaults"
	}
	for k, v := range targetOverrides {
		if isProd && protected[k] {
			return nil, nil, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("protected production field %q cannot be overridden at target layer", k)).WithLocation("overrides."+k, "", "")
		}
		eff[k] = v
		src[k] = "target.override"
	}
	return eff, src, nil
}

// RenderSimple replaces {{key}} placeholders using effective config map.
func RenderSimple(body string, cfg map[string]any) string {
	out := body
	sorted := maps.Clone(cfg)
	for k, v := range sorted {
		out = strings.ReplaceAll(out, "{{"+k+"}}", fmt.Sprint(v))
	}
	return out
}
