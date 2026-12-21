package capabilities

import (
	"context"
	"fmt"
	"sort"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// FeatureFilter lets an optional Edition plugin dynamically gate capabilities by tier or switch override.
type FeatureFilter interface {
	ActiveEdition(ctx context.Context) (edition string, revision int64)
	IsFeatureAllowed(ctx context.Context, featureKey string) bool
	IsPluginAllowed(ctx context.Context, pluginID string) bool
}

// WorkspaceFeatureFilter refines edition and feature visibility per workspace edition override.
type WorkspaceFeatureFilter interface {
	ActiveEditionForWorkspace(ctx context.Context, workspaceID string) (edition string, revision int64)
	IsFeatureAllowedForWorkspace(ctx context.Context, workspaceID, featureKey string) bool
	IsPluginAllowedForWorkspace(ctx context.Context, workspaceID, pluginID string) bool
}

// Response matches GET /api/v1/capabilities (A2 / examples/capabilities.json).
type Response struct {
	APIVersion    string                  `json:"apiVersion"`
	InstanceID    string                  `json:"instanceId"`
	WorkspaceID   string                  `json:"workspaceId"`
	TargetID      string                  `json:"targetId,omitempty"`
	Edition       string                  `json:"edition,omitempty"`
	Revision      string                  `json:"revision"`
	Actions       []string                `json:"actions"`
	Features      []string                `json:"features"`
	MaterialTypes []string                `json:"materialTypes"`
	UI            []kernel.UIContribution `json:"ui,omitempty"`
	Quotas        []ports.QuotaStatus     `json:"quotas,omitempty"`
	Events        EventCaps               `json:"events"`
}

type EventCaps struct {
	SSE     bool `json:"sse"`
	Polling bool `json:"polling"`
}

type Service struct {
	cfg           kernel.Config
	plugins       *kernel.Manager
	authz         kernel.Authorizer
	store         ports.Store
	featureFilter FeatureFilter
	quotaEnforcer ports.QuotaEnforcer
}

func NewService(cfg kernel.Config, plugins *kernel.Manager, authz kernel.Authorizer, store ports.Store) *Service {
	return &Service{cfg: cfg, plugins: plugins, authz: authz, store: store}
}

func (s *Service) SetFeatureFilter(f FeatureFilter) {
	s.featureFilter = f
}

func (s *Service) SetQuotaEnforcer(q ports.QuotaEnforcer) {
	s.quotaEnforcer = q
}

func (s *Service) Resolve(ctx context.Context, p kernel.Principal, targetID string) Response {
	canonical := ports.CanonicalActions()

	var projectID string
	if targetID != "" && s.store != nil {
		if tgt, err := s.store.GetTarget(ctx, p.WorkspaceID, targetID); err == nil {
			projectID = tgt.ProjectID
		}
	}

	pluginAllowed := func(pluginID string) bool {
		if pluginID == "" || s.featureFilter == nil {
			return true
		}
		if wf, ok := s.featureFilter.(WorkspaceFeatureFilter); ok && p.WorkspaceID != "" {
			return wf.IsPluginAllowedForWorkspace(ctx, p.WorkspaceID, pluginID)
		}
		return s.featureFilter.IsPluginAllowed(ctx, pluginID)
	}
	featureAllowed := func(featureKey string) bool {
		if s.featureFilter == nil {
			return true
		}
		if wf, ok := s.featureFilter.(WorkspaceFeatureFilter); ok && p.WorkspaceID != "" {
			return wf.IsFeatureAllowedForWorkspace(ctx, p.WorkspaceID, featureKey)
		}
		return s.featureFilter.IsFeatureAllowed(ctx, featureKey)
	}

	var allowedActions []string
	for _, ca := range canonical {
		if ca.PluginID != "" && !s.plugins.IsEnabled(ca.PluginID) {
			continue
		}
		if ca.PluginID != "" && !pluginAllowed(ca.PluginID) {
			continue
		}
		if ca.AdminOnly && !p.IsAdmin {
			continue
		}
		dec, err := s.authz.Authorize(ctx, kernel.AuthzRequest{
			Principal:   p,
			WorkspaceID: p.WorkspaceID,
			ProjectID:   projectID,
			TargetID:    targetID,
			Action:      ca.Action,
		})
		if err == nil && dec.Allowed {
			allowedActions = append(allowedActions, ca.Action)
		}
	}
	sort.Strings(allowedActions)

	features := []string{}
	if s.plugins.IsEnabled("catalog") {
		features = append(features, "service.list")
	}
	if s.plugins.IsEnabled("materials") {
		features = append(features, "material.edit")
	}
	if s.plugins.IsEnabled("releases") {
		features = append(features, "release.timeline")
	}
	if s.plugins.IsEnabled("templates") {
		features = append(features, "template.edit")
	}
	if s.plugins.IsEnabled("approvals") || s.plugins.IsEnabled("approval.sandbox") || s.plugins.IsEnabled("approval.dingtalk") || s.plugins.IsEnabled("approval.feishu") {
		features = append(features, "approval.inbox")
	}
	if s.plugins.IsEnabled("deploy.sandbox") {
		features = append(features, "deploy.sandbox")
	}
	if s.plugins.IsEnabled("deploy.kubernetes") {
		features = append(features, "deploy.kubernetes")
	}
	if s.plugins.IsEnabled("deploy.docker") {
		features = append(features, "deploy.docker")
	}
	if s.plugins.IsEnabled("deploy.systemd") {
		features = append(features, "deploy.systemd")
	}
	if s.plugins.IsEnabled("deploy.pm2") {
		features = append(features, "deploy.pm2")
	}
	if s.plugins.IsEnabled("observe.links") {
		features = append(features, "observe.links")
	}
	if s.plugins.IsEnabled("ops") {
		features = append(features, "ops.hosts")
	}
	if s.plugins.IsEnabled("database") {
		features = append(features, "db.workbench")
	}
	if s.plugins.IsEnabled("access") {
		features = append(features, "access.grants")
	}
	if s.plugins.IsEnabled("gateway") {
		features = append(features, "gateway.routes")
	}
	if s.plugins.IsEnabled("ci.builtin") {
		features = append(features, "ci.builtin")
	}
	if s.plugins.IsEnabled("governance") {
		features = append(features, "governance.center")
	}
	if s.plugins.IsEnabled("insights") {
		features = append(features, "insights.center")
	}
	if s.plugins.IsEnabled("cloudops") {
		features = append(features, "cloudops.center")
	}
	if s.plugins.IsEnabled("opsgov") {
		features = append(features, "opsgov.center")
	}
	if s.plugins.IsEnabled("edgeauto") {
		features = append(features, "edgeauto.center")
	}
	if s.plugins.IsEnabled("ecosystem") {
		features = append(features, "ecosystem.center")
	}
	if s.plugins.IsEnabled("edition") {
		features = append(features, "edition.control")
	}
	if s.plugins.IsEnabled("rbacconsole") {
		features = append(features, "rbac.console")
	}
	if s.plugins.IsEnabled("quota") {
		features = append(features, "quota.control")
	}
	if s.plugins.IsEnabled("gpu.inventory") {
		features = append(features, "gpu.inventory")
	}
	if s.plugins.IsEnabled("gpu.quota") {
		features = append(features, "gpu.quota")
	}
	if s.plugins.IsEnabled("gpu.telemetry") {
		features = append(features, "gpu.telemetry")
	}

	editionName := s.cfg.Edition
	var editionRev int64
	if s.featureFilter != nil {
		if wf, ok := s.featureFilter.(WorkspaceFeatureFilter); ok && p.WorkspaceID != "" {
			editionName, editionRev = wf.ActiveEditionForWorkspace(ctx, p.WorkspaceID)
		} else {
			editionName, editionRev = s.featureFilter.ActiveEdition(ctx)
		}
		filtered := make([]string, 0, len(features))
		for _, f := range features {
			if featureAllowed(f) {
				filtered = append(filtered, f)
			}
		}
		features = filtered
	}
	if editionName == "" {
		editionName = "enterprise"
	}

	cfgEpoch := s.cfg.Cluster.ConfigEpoch
	if cfgEpoch <= 0 {
		cfgEpoch = 1
	}
	if s.store != nil {
		if st, err := s.store.GetClusterConfigState(ctx); err == nil && st.EffectiveEpoch > 0 {
			cfgEpoch = st.EffectiveEpoch
		}
	}

	var uiContribs []kernel.UIContribution
	capsSet := make(map[string]bool)
	for _, c := range s.plugins.EnabledCapabilities() {
		capsSet[c] = true
	}
	for _, u := range s.plugins.EnabledUIContributions() {
		if u.Requires == "" || capsSet[u.Requires] {
			uiContribs = append(uiContribs, u)
		}
	}

	rev := fmt.Sprintf("cfg-%d.profile-%s", cfgEpoch, s.cfg.Profile)
	if editionRev > 0 {
		rev = fmt.Sprintf("%s.ed-%s-%d", rev, editionName, editionRev)
	}

	var quotas []ports.QuotaStatus
	if s.quotaEnforcer != nil && s.plugins.IsEnabled("quota") && featureAllowed("quota.control") {
		if qlist, err := s.quotaEnforcer.WorkspaceQuotaSummary(ctx, p.WorkspaceID); err == nil {
			quotas = qlist
		}
	}

	return Response{
		APIVersion:    "v1",
		InstanceID:    s.cfg.InstanceID,
		WorkspaceID:   p.WorkspaceID,
		TargetID:      targetID,
		Edition:       editionName,
		Revision:      rev,
		Actions:       allowedActions,
		Features:      features,
		MaterialTypes: s.plugins.EnabledMaterialTypes(),
		UI:            uiContribs,
		Quotas:        quotas,
		Events: EventCaps{
			SSE:     true,
			Polling: true,
		},
	}
}
