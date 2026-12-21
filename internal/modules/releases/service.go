package releases

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/approvals"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/modules/templates"
	"example.com/opsdock/internal/ports"
)

const ReleaseBundleSchemaV1 = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "OpsDock ReleaseBundle 演练子集 v1",
  "type": "object",
  "required": ["apiVersion", "kind", "service", "unit", "materials", "targets", "release"],
  "properties": {
    "apiVersion": {"const": "opsdock/v1"},
    "kind": {"const": "ReleaseBundle"},
    "service": {"type": "string", "minLength": 1},
    "unit": {"type": "string", "minLength": 1},
    "materials": {
      "type": "array",
      "minItems": 1,
      "items": {
        "type": "object",
        "required": ["name", "type", "materialId", "versionId"],
        "properties": {
          "name": {"type": "string", "minLength": 1},
          "type": {"type": "string", "minLength": 1},
          "materialId": {"type": "string", "minLength": 1},
          "versionId": {"type": "string", "minLength": 1},
          "dependsOn": {"type": "array", "items": {"type": "string", "minLength": 1}, "uniqueItems": true}
        },
        "additionalProperties": false
      }
    },
    "defaults": {"type": "object"},
    "targets": {
      "type": "array",
      "minItems": 1,
      "items": {
        "type": "object",
        "required": ["id", "bindingRevision"],
        "properties": {
          "id": {"type": "string", "minLength": 1},
          "bindingRevision": {"type": "integer", "minimum": 1},
          "environment": {"type": "string", "minLength": 1},
          "cluster": {"type": "string", "minLength": 1},
          "namespace": {"type": "string", "minLength": 1},
          "overrides": {"type": "object"},
          "materialOverrides": {
            "type": "object",
            "additionalProperties": {
              "type": "object",
              "required": ["versionId"],
              "properties": {"versionId": {"type": "string", "minLength": 1}},
              "additionalProperties": false
            }
          }
        },
        "additionalProperties": false
      }
    },
    "release": {
      "type": "object",
      "required": ["batches", "onHealthFailure", "onMissingMetrics", "rollbackScope"],
      "properties": {
        "batches": {
          "type": "array",
          "minItems": 1,
          "items": {
            "type": "object",
            "required": ["targets"],
            "properties": {
              "targets": {"type": "array", "minItems": 1, "items": {"type": "string", "minLength": 1}, "uniqueItems": true}
            },
            "additionalProperties": false
          }
        },
        "onHealthFailure": {"const": "pause"},
        "onMissingMetrics": {"const": "pause"},
        "rollbackScope": {"const": "affected-target"}
      },
      "additionalProperties": false
    }
  },
  "additionalProperties": false
}`

// CatalogLookup provides material version & target facts for planning (supports both Store and offline fixture catalog).
type CatalogLookup interface {
	LookupVersion(ctx context.Context, workspaceID, versionID string) (ports.MaterialVersion, error)
	LookupTarget(ctx context.Context, workspaceID, targetID string) (ports.Target, error)
}

type storeCatalogLookup struct{ store ports.Store }

func (l storeCatalogLookup) LookupVersion(ctx context.Context, wsID, versionID string) (ports.MaterialVersion, error) {
	return l.store.FindMaterialVersionByID(ctx, wsID, versionID)
}
func (l storeCatalogLookup) LookupTarget(ctx context.Context, wsID, targetID string) (ports.Target, error) {
	return l.store.GetTarget(ctx, wsID, targetID)
}

// PlanRequest configures ReleasePlan generation.
type PlanRequest struct {
	BundleID         string                  `json:"bundleId,omitempty"`
	BundleRevision   int                     `json:"bundleRevision,omitempty"`
	Spec             *ports.ReleaseBundleSpec `json:"spec,omitempty"`
	PolicyVersion    string                  `json:"policyVersion,omitempty"`
	ApprovalRequired bool                    `json:"approvalRequired,omitempty"`
	ApprovalProvider string                  `json:"approvalProvider,omitempty"`
	ProtectedFields  []string                `json:"protectedFields,omitempty"`
	SelectedTargets  []string                `json:"selectedTargets,omitempty"`
}

// Service implements ReleasePlan generation, release state machine, job dispatch, reconciliation, and rollback (A4/A6).
type Service struct {
	mu        sync.RWMutex
	store     ports.Store
	authz     kernel.Authorizer
	audit     ports.AuditWriter
	plugins   *kernel.Manager
	mats      *materials.Service
	approvals *approvals.Service
	deployers map[string]ports.Deployer
	observers map[string]ports.ObservabilityProvider
	hooks     []ports.ReleaseGovernanceHook
	nodeID    string
	zone      string
}

func NewService(store ports.Store, authz kernel.Authorizer, audit ports.AuditWriter, plugins *kernel.Manager, mats *materials.Service, appr *approvals.Service, nodeID, zone string) *Service {
	return &Service{
		store:     store,
		authz:     authz,
		audit:     audit,
		plugins:   plugins,
		mats:      mats,
		approvals: appr,
		deployers: make(map[string]ports.Deployer),
		observers: make(map[string]ports.ObservabilityProvider),
		nodeID:    nodeID,
		zone:      zone,
	}
}

func (s *Service) RegisterDeployer(d ports.Deployer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.deployers[d.ID()]; exists {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("deployer %q already registered", d.ID()))
	}
	s.deployers[d.ID()] = d
	return nil
}

func (s *Service) RegisterObserver(o ports.ObservabilityProvider) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observers[o.ID()] = o
	return nil
}

// AddGovernanceHook attaches a pluggable ReleaseGovernanceHook (freeze windows, SLO budget, approval policies, HPA guard, quota).
func (s *Service) AddGovernanceHook(h ports.ReleaseGovernanceHook) {
	if h == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hooks = append(s.hooks, h)
}

func (s *Service) evaluateGovernanceHooks(ctx context.Context, stage string, p kernel.Principal, plan ports.ReleasePlan) (ports.ReleaseGateDecision, error) {
	s.mu.RLock()
	hooks := append([]ports.ReleaseGovernanceHook(nil), s.hooks...)
	s.mu.RUnlock()
	if len(hooks) == 0 {
		return ports.ReleaseGateDecision{Allowed: true}, nil
	}
	targets := make([]ports.Target, 0, len(plan.TargetPlans))
	for tid := range plan.TargetPlans {
		if tgt, err := s.store.GetTarget(ctx, plan.WorkspaceID, tid); err == nil {
			targets = append(targets, tgt)
		}
	}
	svcTier := ""
	if svc, err := s.store.GetService(ctx, plan.WorkspaceID, plan.ServiceID); err == nil {
		svcTier = svc.Tier
	}
	in := ports.ReleaseGateInput{
		Stage:         stage,
		WorkspaceID:   plan.WorkspaceID,
		ProjectID:     plan.ProjectID,
		ServiceID:     plan.ServiceID,
		ServiceTier:   svcTier,
		PrincipalID:   p.ID,
		PrincipalRole: p.Roles,
		IsAdmin:       p.IsAdmin,
		Plan:          plan,
		Targets:       targets,
		Now:           time.Now().UTC(),
	}
	combined := ports.ReleaseGateDecision{Allowed: true}
	for _, h := range hooks {
		dec, err := h.EvaluateReleaseGate(ctx, in)
		if err != nil {
			return dec, err
		}
		if !dec.Allowed {
			code := kernel.ErrCodeForbidden
			if dec.DenyCode != "" {
				code = kernel.ErrorCode(dec.DenyCode)
			}
			msg := dec.DenyReason
			if msg == "" {
				msg = fmt.Sprintf("release blocked by governance hook %s", h.Name())
			}
			return dec, kernel.NewError(code, msg)
		}
		if dec.RequireApproval {
			combined.RequireApproval = true
			if dec.RequiredApprovals > combined.RequiredApprovals {
				combined.RequiredApprovals = dec.RequiredApprovals
			}
			combined.ApproverRoles = append(combined.ApproverRoles, dec.ApproverRoles...)
			if dec.PolicyID != "" {
				combined.PolicyID = dec.PolicyID
			}
		}
		combined.Warnings = append(combined.Warnings, dec.Warnings...)
	}
	return combined, nil
}

func (s *Service) Deployer(id string) (ports.Deployer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.deployers[id]
	if !ok {
		return nil, false
	}
	if s.plugins != nil && !s.plugins.IsEnabled(id) {
		return nil, false
	}
	return d, true
}

func (s *Service) Observer(id string) (ports.ObservabilityProvider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.observers[id]
	if !ok {
		return nil, false
	}
	if s.plugins != nil && !s.plugins.IsEnabled(id) {
		return nil, false
	}
	return o, true
}

// EvaluateBundle validates and expands a ReleaseBundleSpec into a deterministic frozen ReleasePlan without external writes.
// Used both by production API and the D01–D12 offline contract vector tests.
func EvaluateBundle(ctx context.Context, workspaceID string, spec ports.ReleaseBundleSpec, lookup CatalogLookup, mats *materials.Service, policyVersion string, protectedFields []string) (ports.ReleasePlan, error) {
	if policyVersion == "" {
		policyVersion = "pol-v1"
	}
	plan := ports.ReleasePlan{
		ID:            "pln-" + uuid.NewString()[:10],
		WorkspaceID:   workspaceID,
		ProjectID:     "default",
		ServiceID:     spec.Service,
		UnitID:        spec.Unit,
		PolicyVersion: policyVersion,
		Batches:       spec.Release.Batches,
		TargetPlans:   map[string]ports.TargetPlan{},
		RollbackScope: spec.Release.RollbackScope,
		Status:        "valid",
		CreatedAt:     time.Now().UTC(),
	}

	// 1. JSON Schema 2020-12 structural validation
	if err := materials.ValidateAgainstSchema("release-bundle", ReleaseBundleSchemaV1, spec); err != nil {
		return blocked(plan, kernel.ErrCodeSchemaInvalid, fmt.Sprintf("bundle schema invalid: %v", err), "spec", "", "")
	}

	// 2. Duplicate role check & binding index
	byRole := make(map[string]ports.MaterialBinding, len(spec.Materials))
	for i, m := range spec.Materials {
		if _, dup := byRole[m.Name]; dup {
			return blocked(plan, kernel.ErrCodeSchemaInvalid, fmt.Sprintf("duplicate material role %q", m.Name), fmt.Sprintf("materials[%d].name", i), m.Name, "")
		}
		byRole[m.Name] = m
	}

	// 3. Missing dependency references & target materialOverrides referencing unknown roles
	for i, m := range spec.Materials {
		for _, dep := range m.DependsOn {
			if _, ok := byRole[dep]; !ok {
				return blocked(plan, kernel.ErrCodeSchemaInvalid, fmt.Sprintf("role %q depends on missing role %q", m.Name, dep), fmt.Sprintf("materials[%d].dependsOn", i), m.Name, "")
			}
		}
	}
	for ti, t := range spec.Targets {
		for roleName := range t.MaterialOverrides {
			if _, ok := byRole[roleName]; !ok {
				return blocked(plan, kernel.ErrCodeSchemaInvalid, fmt.Sprintf("target %q materialOverrides references unknown role %q", t.ID, roleName), fmt.Sprintf("targets[%d].materialOverrides.%s", ti, roleName), roleName, t.ID)
			}
		}
	}

	// 4. Dependency cycle detection (topological sort)
	topo, err := topoSortBindings(spec.Materials)
	if err != nil {
		return blocked(plan, kernel.ErrCodeDependencyCycle, err.Error(), "materials", "", "")
	}
	plan.TopoOrder = topo

	// 5. Verify base binding version existence, ownership, type match & status
	baseVersions := make(map[string]ports.MaterialVersion, len(spec.Materials))
	for _, m := range spec.Materials {
		mv, err := lookup.LookupVersion(ctx, workspaceID, m.VersionID)
		if err != nil {
			return blocked(plan, kernel.ErrCodeNotFound, fmt.Sprintf("version %q not found for role %q", m.VersionID, m.Name), "materials", m.Name, "")
		}
		if mv.MaterialID != m.MaterialID {
			return blocked(plan, kernel.ErrCodeVersionConflict, fmt.Sprintf("version %q belongs to material %q, not %q", m.VersionID, mv.MaterialID, m.MaterialID), "versionId", m.Name, "")
		}
		if mv.TypeID != m.Type {
			return blocked(plan, kernel.ErrCodeVersionConflict, fmt.Sprintf("version %q has type %q, expected %q", m.VersionID, mv.TypeID, m.Type), "type", m.Name, "")
		}
		if mv.Status == "revoked" || mv.Status == "quarantined" {
			return blocked(plan, kernel.ErrCodeVersionConflict, fmt.Sprintf("version %q is %s and cannot be planned", m.VersionID, mv.Status), "versionId", m.Name, "")
		}
		// If MaterialService is wired and enforces active providers, block disabled types
		if mats != nil {
			if _, ok := mats.Provider(m.Type); !ok {
				return blocked(plan, kernel.ErrCodeTypeUnavailable, fmt.Sprintf("material type %q is disabled or unavailable", m.Type), "type", m.Name, "")
			}
		}
		baseVersions[m.Name] = mv
	}

	// 6. Per-target expansion, bindingRevision check, config layering, compatibility & shared resource dedup
	seenShared := map[string]bool{}
	targetSet := map[string]bool{}
	for _, bt := range spec.Targets {
		targetSet[bt.ID] = true
		tgt, err := lookup.LookupTarget(ctx, workspaceID, bt.ID)
		if err != nil {
			return blocked(plan, kernel.ErrCodeNotFound, fmt.Sprintf("target %q not found", bt.ID), "targets", "", bt.ID)
		}
		if tgt.BindingRevision != bt.BindingRevision {
			return blocked(plan, kernel.ErrCodePlanStale, fmt.Sprintf("target %s bindingRevision expected %d but live is %d", bt.ID, bt.BindingRevision, tgt.BindingRevision), "bindingRevision", "", bt.ID)
		}
		if tgt.ProjectID != "" {
			plan.ProjectID = tgt.ProjectID
		}

		// Config layering & protected production field enforcement
		env := bt.Environment
		if env == "" {
			env = tgt.Environment
		}
		isProd := tgt.IsProduction || env == "prod"
		effCfg, cfgSrc, err := templates.MergeConfigLayers(nil, spec.Defaults, bt.Overrides, protectedFields, isProd)
		if err != nil {
			var ke *kernel.Error
			code := kernel.ErrCodeForbidden
			if ok := errAsKernel(err, &ke); ok {
				code = ke.Code
			}
			return blocked(plan, code, err.Error(), "overrides", "", bt.ID)
		}

		tp := ports.TargetPlan{
			TargetID:         bt.ID,
			Environment:      env,
			Cluster:          firstNonEmpty(bt.Cluster, tgt.Cluster),
			Namespace:        firstNonEmpty(bt.Namespace, tgt.Namespace),
			IsProduction:     isProd,
			BindingRevision:  tgt.BindingRevision,
			EffectiveConfig:  effCfg,
			ConfigSources:    cfgSrc,
			Bindings:         map[string]ports.EffectiveBinding{},
			BaselineBindings: map[string]string{},
			ChangedRoles:     []string{},
			RollbackScope:    spec.Release.RollbackScope,
			Reversible:       true,
		}
		for k, v := range tgt.CurrentBindings {
			if vs, ok := v.(string); ok {
				tp.BaselineBindings[k] = vs
			}
		}

		for _, m := range spec.Materials {
			mv := baseVersions[m.Name]
			src := "common"
			if ov, hasOv := bt.MaterialOverrides[m.Name]; hasOv {
				ovMV, err := lookup.LookupVersion(ctx, workspaceID, ov.VersionID)
				if err != nil {
					return blocked(plan, kernel.ErrCodeNotFound, fmt.Sprintf("override version %q not found", ov.VersionID), "materialOverrides", m.Name, bt.ID)
				}
				if ovMV.MaterialID != m.MaterialID {
					return blocked(plan, kernel.ErrCodeVersionConflict, fmt.Sprintf("override version %q belongs to %q, not %q", ov.VersionID, ovMV.MaterialID, m.MaterialID), "materialOverrides", m.Name, bt.ID)
				}
				if ovMV.TypeID != m.Type {
					return blocked(plan, kernel.ErrCodeVersionConflict, fmt.Sprintf("override version %q type %q != %q", ov.VersionID, ovMV.TypeID, m.Type), "materialOverrides", m.Name, bt.ID)
				}
				if ovMV.Status == "revoked" || ovMV.Status == "quarantined" {
					return blocked(plan, kernel.ErrCodeVersionConflict, fmt.Sprintf("override version %q is %s", ov.VersionID, ovMV.Status), "materialOverrides", m.Name, bt.ID)
				}
				mv = ovMV
				src = "override"
			}

			// Compatibility check via MaterialProvider (plus strict required-facts check)
			if err := checkVersionCompatibility(ctx, mv, tgt, mats); err != nil {
				return blocked(plan, kernel.ErrCodeIncompatibleTarget, err.Error(), "requires", m.Name, bt.ID)
			}

			reversible := true
			var riskNotes []string
			if mats != nil {
				if mp, ok := mats.Provider(mv.TypeID); ok {
					reversible = mp.IsReversible()
				}
			}
			if mv.TypeID == "db.migration" {
				if rev, ok := mv.Metadata["reversible"].(bool); ok {
					reversible = rev
				} else {
					reversible = false
				}
				if !reversible {
					plan.HasIrreversible = true
					tp.Reversible = false
					manual := fmt.Sprintf("role %s (%s@%s) is irreversible; manual recovery plan required", m.Name, mv.MaterialID, mv.ID)
					if mp, ok := mv.Metadata["manualRecovery"].(string); ok && mp != "" {
						manual = mp
					}
					riskNotes = append(riskNotes, manual)
					tp.ManualNotes = append(tp.ManualNotes, manual)
					plan.ManualNotices = append(plan.ManualNotices, manual)
				}
				// Shared resource deduplication (e.g., shared DB-01 runs once across clusters)
				resID, _ := mv.Metadata["sharedResourceId"].(string)
				if resID != "" {
					stepKey := resID + "::" + mv.ID
					if !seenShared[stepKey] {
						seenShared[stepKey] = true
						step := ports.PlannedStep{
							ID:             "step-shared-" + uuid.NewString()[:8],
							Kind:           "shared-migration",
							ResourceID:     resID,
							RoleName:       m.Name,
							MaterialID:     mv.MaterialID,
							VersionID:      mv.ID,
							Digest:         mv.Digest,
							Idempotent:     false,
							Reversible:     reversible,
							ManualRecovery: strings.Join(riskNotes, "; "),
						}
						plan.SharedSteps = append(plan.SharedSteps, step)
						tp.SharedSteps = append(tp.SharedSteps, step)
					}
				}
			}
			if mv.TypeID == "job.shell" || mv.TypeID == "job.command" {
				if idemp, ok := mv.Metadata["idempotent"].(bool); !ok || !idemp {
					riskNotes = append(riskNotes, "non-idempotent command: zero auto-replay on unknown result")
					plan.ManualNotices = append(plan.ManualNotices, fmt.Sprintf("role %s is non-idempotent; requires reconciliation on timeout", m.Name))
				}
			}

			tp.Bindings[m.Name] = ports.EffectiveBinding{
				RoleName:      m.Name,
				Type:          m.Type,
				MaterialID:    m.MaterialID,
				VersionID:     mv.ID,
				Digest:        mv.Digest,
				SchemaVersion: mv.SchemaVersion,
				Source:        src,
				Metadata:      mv.Metadata,
				Requires:      mv.Requires,
				Reversible:    reversible,
				RiskNotes:     riskNotes,
			}
			if prev, ok := tp.BaselineBindings[m.Name]; !ok || prev != mv.ID {
				tp.ChangedRoles = append(tp.ChangedRoles, m.Name)
			}
		}
		sort.Strings(tp.ChangedRoles)
		plan.TargetPlans[bt.ID] = tp
	}

	// Ensure all batch targets exist in targets list
	for bi, batch := range spec.Release.Batches {
		for _, tid := range batch.Targets {
			if !targetSet[tid] {
				return blocked(plan, kernel.ErrCodeSchemaInvalid, fmt.Sprintf("batch[%d] references undeclared target %q", bi, tid), "release.batches", "", tid)
			}
		}
	}

	// 7. Compute deterministic canonical planDigest (sensitive to versions, digests, templates, overrides, ordered batches, target revisions, policyVersion)
	plan.PlanDigest = ComputePlanDigest(plan)
	return plan, nil
}

// ComputePlanDigest calculates a canonical SHA-256 over every substantive field of a ReleasePlan.
// Ordered batches are preserved; request IDs and timestamps are excluded.
func ComputePlanDigest(plan ports.ReleasePlan) string {
	type canonBinding struct {
		RoleName      string         `json:"roleName"`
		Type          string         `json:"type"`
		MaterialID    string         `json:"materialId"`
		VersionID     string         `json:"versionId"`
		Digest        string         `json:"digest"`
		SchemaVersion int            `json:"schemaVersion"`
		Source        string         `json:"source"`
		Metadata      map[string]any `json:"metadata,omitempty"`
	}
	type canonTarget struct {
		TargetID        string                  `json:"targetId"`
		Environment     string                  `json:"environment"`
		Cluster         string                  `json:"cluster"`
		Namespace       string                  `json:"namespace"`
		BindingRevision int                     `json:"bindingRevision"`
		EffectiveConfig map[string]any          `json:"effectiveConfig,omitempty"`
		Bindings        map[string]canonBinding `json:"bindings"`
	}
	targets := make(map[string]canonTarget, len(plan.TargetPlans))
	for id, tp := range plan.TargetPlans {
		bs := make(map[string]canonBinding, len(tp.Bindings))
		for rk, eb := range tp.Bindings {
			bs[rk] = canonBinding{
				RoleName:      eb.RoleName,
				Type:          eb.Type,
				MaterialID:    eb.MaterialID,
				VersionID:     eb.VersionID,
				Digest:        eb.Digest,
				SchemaVersion: eb.SchemaVersion,
				Source:        eb.Source,
				Metadata:      eb.Metadata,
			}
		}
		targets[id] = canonTarget{
			TargetID:        tp.TargetID,
			Environment:     tp.Environment,
			Cluster:         tp.Cluster,
			Namespace:       tp.Namespace,
			BindingRevision: tp.BindingRevision,
			EffectiveConfig: tp.EffectiveConfig,
			Bindings:        bs,
		}
	}
	payload := map[string]any{
		"service":       plan.ServiceID,
		"unit":          plan.UnitID,
		"policyVersion": plan.PolicyVersion,
		"rollbackScope": plan.RollbackScope,
		"batches":       plan.Batches, // order preserved!
		"targets":       targets,
		"topoOrder":     plan.TopoOrder,
		"sharedSteps":   plan.SharedSteps,
	}
	return materials.CanonicalDigest(payload)
}

func checkVersionCompatibility(ctx context.Context, mv ports.MaterialVersion, tgt ports.Target, mats *materials.Service) error {
	if mats != nil {
		if mp, ok := mats.Provider(mv.TypeID); ok {
			return mp.CheckCompatibility(ctx, mv, tgt)
		}
	}
	// Fallback generic equality check for required compatibility facts (used by offline fixture evaluation)
	for k, reqVal := range mv.Requires {
		if reqVal == nil {
			continue
		}
		actual, ok := tgt.Facts[k]
		if !ok || actual == nil {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s missing required fact %q (required=%v)", tgt.ID, k, reqVal)).WithLocation("facts."+k, "", tgt.ID)
		}
		if fmt.Sprint(actual) != fmt.Sprint(reqVal) {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s fact %s=%v incompatible with required %v", tgt.ID, k, actual, reqVal)).WithLocation("facts."+k, "", tgt.ID)
		}
	}
	return nil
}

func topoSortBindings(items []ports.MaterialBinding) ([]string, error) {
	deps := make(map[string][]string, len(items))
	for _, m := range items {
		deps[m.Name] = m.DependsOn
	}
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := map[string]int{}
	stack := []string{}
	order := []string{}

	names := make([]string, 0, len(items))
	for _, m := range items {
		names = append(names, m.Name)
	}
	sort.Strings(names)

	var visit func(n string) error
	visit = func(n string) error {
		color[n] = visiting
		stack = append(stack, n)
		ds := append([]string(nil), deps[n]...)
		sort.Strings(ds)
		for _, d := range ds {
			switch color[d] {
			case visiting:
				cycle := append(append([]string(nil), stack...), d)
				return fmt.Errorf("dependency cycle: %s", strings.Join(cycle, " -> "))
			case unvisited:
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = visited
		order = append(order, n)
		return nil
	}
	for _, n := range names {
		if color[n] == unvisited {
			if err := visit(n); err != nil {
				return nil, err
			}
		}
	}
	return order, nil
}

func blocked(plan ports.ReleasePlan, code kernel.ErrorCode, msg, field, binding, targetID string) (ports.ReleasePlan, error) {
	plan.Status = "blocked"
	plan.Diagnostics = append(plan.Diagnostics, ports.PlanDiagnostic{
		Code: code, Message: msg, Field: field, Binding: binding, TargetID: targetID,
	})
	return plan, kernel.NewError(code, msg).WithLocation(field, binding, targetID)
}

func errAsKernel(err error, target **kernel.Error) bool {
	if ke, ok := err.(*kernel.Error); ok {
		*target = ke
		return true
	}
	return false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// --- Service Methods ---

func (s *Service) CreatePlan(ctx context.Context, p kernel.Principal, req PlanRequest) (ports.ReleasePlan, error) {
	var spec ports.ReleaseBundleSpec
	bundleID := req.BundleID
	bundleRev := req.BundleRevision
	if req.Spec != nil {
		spec = *req.Spec
	} else if req.BundleID != "" {
		b, err := s.store.GetBundle(ctx, p.WorkspaceID, req.BundleID, req.BundleRevision)
		if err != nil {
			return ports.ReleasePlan{}, err
		}
		spec = b.Spec
		bundleRev = b.Revision
	} else {
		return ports.ReleasePlan{}, kernel.NewError(kernel.ErrCodeBadRequest, "bundleId or spec is required")
	}

	// Enforce target read/preview permissions before planning
	for _, bt := range spec.Targets {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, TargetID: bt.ID, Action: "release.preview", Resource: "target", ResourceID: bt.ID,
		}); err != nil {
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: p.WorkspaceID, TargetID: bt.ID, ActorID: p.ID,
				Action: "release.preview", Resource: "target", ResourceID: bt.ID, Outcome: "deny", Reason: err.Error(),
			})
			return ports.ReleasePlan{}, err
		}
	}

	plan, err := EvaluateBundle(ctx, p.WorkspaceID, spec, storeCatalogLookup{store: s.store}, s.mats, req.PolicyVersion, req.ProtectedFields)
	if err != nil {
		return plan, err
	}
	plan.BundleID = bundleID
	plan.BundleRevision = bundleRev
	plan.ApprovalRequired = req.ApprovalRequired
	plan.ApprovalProvider = req.ApprovalProvider
	plan.CreatedBy = p.ID

	// Check if any target is production and default approval requirement
	for _, tp := range plan.TargetPlans {
		if tp.IsProduction && req.ApprovalProvider != "" {
			plan.ApprovalRequired = true
		}
	}

	// Evaluate pluggable v1.2 governance hooks (approval policies, HPA guard, quota blast-radius)
	if dec, herr := s.evaluateGovernanceHooks(ctx, "plan", p, plan); herr != nil {
		return plan, herr
	} else if dec.RequireApproval {
		plan.ApprovalRequired = true
	}

	// Generate rendered diffs from deployer where available
	for tid, tp := range plan.TargetPlans {
		tgt, gerr := s.store.GetTarget(ctx, p.WorkspaceID, tid)
		if gerr != nil {
			continue
		}
		if d, ok := s.Deployer(tgt.Deployer); ok {
			if diff, derr := d.Diff(ctx, tgt, tp); derr == nil {
				tp.RenderedDiff = diff
				plan.TargetPlans[tid] = tp
			}
		}
	}

	if err := s.store.CreateReleasePlan(ctx, plan); err != nil {
		return ports.ReleasePlan{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: plan.ProjectID, ActorID: p.ID,
		Action: "release_plan.create", Resource: "release_plan", ResourceID: plan.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"planDigest":%q,"service":%q,"targets":%d}`, plan.PlanDigest, plan.ServiceID, len(plan.TargetPlans)),
	})
	return plan, nil
}

// SubmitInput submits a frozen plan by ID and exact planDigest. Clients CANNOT supply approval outcome.
type SubmitInput struct {
	PlanID           string `json:"planId"`
	PlanDigest       string `json:"planDigest"`
	ApprovalID       string `json:"approvalId,omitempty"`
	InjectFailure    string `json:"injectFailure,omitempty"` // sandbox testing only
	TargetFaults     map[string]string `json:"targetFaults,omitempty"`
}

func (s *Service) Submit(ctx context.Context, p kernel.Principal, in SubmitInput) (ports.Release, error) {
	plan, err := s.store.GetReleasePlan(ctx, p.WorkspaceID, in.PlanID)
	if err != nil {
		return ports.Release{}, err
	}
	if plan.Status != "valid" {
		return ports.Release{}, kernel.NewError(kernel.ErrCodeBadRequest, "blocked plan cannot be submitted")
	}
	if in.PlanDigest != plan.PlanDigest {
		return ports.Release{}, kernel.NewError(kernel.ErrCodePlanStale, "planDigest mismatch; plan has changed").WithDetails(map[string]string{
			"submittedDigest": in.PlanDigest,
			"expectedDigest":  plan.PlanDigest,
		})
	}

	// Re-verify target permissions, live bindingRevision, and active deployers
	execLabel := ""
	primaryDeployer := ""
	for tid, tp := range plan.TargetPlans {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: plan.ProjectID, TargetID: tid, Action: "release.submit", Resource: "target", ResourceID: tid,
		}); err != nil {
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: p.WorkspaceID, ProjectID: plan.ProjectID, TargetID: tid, ActorID: p.ID,
				Action: "release.submit", Resource: "target", ResourceID: tid, Outcome: "deny", Reason: err.Error(),
			})
			return ports.Release{}, err
		}
		tgt, err := s.store.GetTarget(ctx, p.WorkspaceID, tid)
		if err != nil {
			return ports.Release{}, err
		}
		if tgt.BindingRevision != tp.BindingRevision {
			return ports.Release{}, kernel.NewError(kernel.ErrCodePlanStale, fmt.Sprintf("target %s bindingRevision drifted (%d -> %d)", tid, tp.BindingRevision, tgt.BindingRevision)).WithLocation("bindingRevision", "", tid)
		}
		d, ok := s.Deployer(tgt.Deployer)
		if !ok {
			return ports.Release{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, fmt.Sprintf("deployer %q for target %s is disabled or unavailable", tgt.Deployer, tid)).WithLocation("deployer", "", tid)
		}
		if primaryDeployer == "" {
			primaryDeployer = d.ID()
		}
		if d.IsSandbox() {
			execLabel = "演练 (sandbox)"
		}
		// Check material versions are still active (not revoked/quarantined)
		for rk, eb := range tp.Bindings {
			mv, merr := s.store.FindMaterialVersionByID(ctx, p.WorkspaceID, eb.VersionID)
			if merr != nil || mv.Status == "revoked" || mv.Status == "quarantined" {
				return ports.Release{}, kernel.NewError(kernel.ErrCodeVersionConflict, fmt.Sprintf("material version %s for role %s is revoked or unavailable", eb.VersionID, rk))
			}
		}
		// Deployer preflight
		if err := d.Preflight(ctx, tgt, tp); err != nil {
			return ports.Release{}, err
		}
	}

	// Evaluate pluggable v1.2 governance hooks before submission (freeze windows, SLO budgets, approval policies, HPA, quota)
	if dec, herr := s.evaluateGovernanceHooks(ctx, "submit", p, plan); herr != nil {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: plan.ProjectID, ActorID: p.ID,
			Action: "release.submit.blocked", Resource: "release_plan", ResourceID: plan.ID, Outcome: "deny", Reason: herr.Error(),
		})
		return ports.Release{}, herr
	} else if dec.RequireApproval {
		plan.ApprovalRequired = true
	}

	// Determine approval status
	relStatus := ports.ReleaseQueued
	approvalID := in.ApprovalID
	if plan.ApprovalRequired {
		if approvalID != "" {
			if err := s.approvals.VerifyForPlan(ctx, p.WorkspaceID, approvalID, plan); err != nil {
				return ports.Release{}, err
			}
		} else {
			relStatus = ports.ReleasePendingApproval
		}
	}

	now := time.Now().UTC()
	rel := ports.Release{
		ID:             "rel-" + uuid.NewString()[:10],
		WorkspaceID:    p.WorkspaceID,
		ProjectID:      plan.ProjectID,
		PlanID:         plan.ID,
		PlanDigest:     plan.PlanDigest,
		ServiceID:      plan.ServiceID,
		UnitID:         plan.UnitID,
		Status:         relStatus,
		Version:        1,
		CurrentBatch:   0,
		ApprovalID:     approvalID,
		RollbackScope:  plan.RollbackScope,
		ExecutionLabel: execLabel,
		CreatedBy:      p.ID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	targets := make([]ports.ReleaseTargetState, 0, len(plan.TargetPlans))
	for bi, batch := range plan.Batches {
		for _, tid := range batch.Targets {
			tp := plan.TargetPlans[tid]
			desired := make(map[string]string, len(tp.Bindings))
			for rk, eb := range tp.Bindings {
				desired[rk] = eb.VersionID
			}
			targets = append(targets, ports.ReleaseTargetState{
				ReleaseID:        rel.ID,
				TargetID:         tid,
				BatchIndex:       bi,
				Status:           "pending",
				BaselineVersions: tp.BaselineBindings,
				DesiredVersions:  desired,
				ActualVersions:   maps.Clone(tp.BaselineBindings),
				UpdatedAt:        now,
			})
		}
	}

	if err := s.store.CreateRelease(ctx, rel, targets); err != nil {
		return ports.Release{}, err
	}

	if relStatus == ports.ReleasePendingApproval {
		appr, err := s.approvals.CreateForPlan(ctx, p, plan, rel.ID, plan.ApprovalProvider)
		if err != nil {
			_ = s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, ports.ReleasePaused, 0)
			return ports.Release{}, err
		}
		rel.ApprovalID = appr.ID
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.pending_approval", "", fmt.Sprintf(`{"approvalId":%q,"planDigest":%q}`, appr.ID, plan.PlanDigest))
	} else {
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.queued", "", fmt.Sprintf(`{"planDigest":%q}`, plan.PlanDigest))
		if err := s.enqueueExecuteJob(ctx, rel, primaryDeployer, in.InjectFailure, in.TargetFaults); err != nil {
			return ports.Release{}, err
		}
	}

	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: plan.ProjectID, ChangeID: rel.ID, ActorID: p.ID,
		Action: "release.submit", Resource: "release", ResourceID: rel.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"planId":%q,"planDigest":%q,"status":%q}`, plan.ID, plan.PlanDigest, relStatus),
	})
	out, gerr := s.Get(ctx, p, rel.ID)
	if gerr == nil && out.ApprovalID == "" && rel.ApprovalID != "" {
		out.ApprovalID = rel.ApprovalID
	}
	return out, gerr
}

func (s *Service) enqueueExecuteJob(ctx context.Context, rel ports.Release, deployerID, injectFailure string, targetFaults map[string]string) error {
	payload, _ := json.Marshal(map[string]any{
		"workspaceId":   rel.WorkspaceID,
		"releaseId":     rel.ID,
		"planId":        rel.PlanID,
		"isRollback":    rel.IsRollback,
		"injectFailure": injectFailure,
		"targetFaults":  targetFaults,
	})
	return s.store.EnqueueJob(ctx, ports.Job{
		ID:          "job-" + uuid.NewString()[:10],
		WorkspaceID: rel.WorkspaceID,
		Kind:        "release.execute",
		PluginID:    deployerID,
		NetworkZone: s.zone,
		ResourceKey: "service:" + rel.ServiceID + ":" + rel.UnitID,
		OperationID: "op-" + rel.ID,
		PayloadJSON: string(payload),
		Status:      "pending",
		MaxAttempts: 3,
	})
}

// Get returns a release with live target states and allowed actions.
func (s *Service) Get(ctx context.Context, p kernel.Principal, id string) (ports.Release, error) {
	rel, err := s.store.GetRelease(ctx, p.WorkspaceID, id)
	if err != nil {
		return ports.Release{}, err
	}
	rel.AllowedActions = allowedActionsForStatus(rel.Status)
	return rel, nil
}

func (s *Service) List(ctx context.Context, p kernel.Principal) ([]ports.Release, error) {
	list, err := s.store.ListReleases(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].AllowedActions = allowedActionsForStatus(list[i].Status)
	}
	return list, nil
}

func allowedActionsForStatus(st ports.ReleaseStatus) []string {
	switch st {
	case ports.ReleasePendingApproval:
		return []string{"cancel"}
	case ports.ReleaseQueued, ports.ReleaseRunning, ports.ReleaseVerifying:
		return []string{"pause", "cancel"}
	case ports.ReleasePaused, ports.ReleaseResultUnknown:
		return []string{"resume", "reconcile", "rollback", "cancel"}
	case ports.ReleasePartialFailure, ports.ReleaseFailed, ports.ReleaseSucceeded:
		return []string{"rollback"}
	default:
		return []string{}
	}
}

// ActionInput submits pause/resume/cancel/rollback/reconcile actions on a release.
type ActionInput struct {
	Action          string `json:"action"` // pause | resume | cancel | rollback | reconcile | promote_approved
	ExpectedVersion int    `json:"expectedVersion,omitempty"`
	TargetID        string `json:"targetId,omitempty"`
	ApprovalID      string `json:"approvalId,omitempty"`
}

func (s *Service) Action(ctx context.Context, p kernel.Principal, releaseID string, in ActionInput) (ports.Release, error) {
	rel, err := s.store.GetRelease(ctx, p.WorkspaceID, releaseID)
	if err != nil {
		return ports.Release{}, err
	}
	if in.ExpectedVersion > 0 && rel.Version != in.ExpectedVersion {
		return ports.Release{}, kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("stale release version %d (current %d)", in.ExpectedVersion, rel.Version))
	}
	plan, err := s.store.GetReleasePlan(ctx, p.WorkspaceID, rel.PlanID)
	if err != nil {
		return ports.Release{}, err
	}

	switch in.Action {
	case "pause":
		if err := s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, ports.ReleasePaused, rel.CurrentBatch); err != nil {
			return ports.Release{}, err
		}
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.paused", in.TargetID, fmt.Sprintf(`{"actor":%q}`, p.ID))
	case "cancel":
		if rel.Status == ports.ReleaseSucceeded || rel.Status == ports.ReleaseRolledBack {
			return ports.Release{}, kernel.NewError(kernel.ErrCodeConflict, "terminal release cannot be cancelled")
		}
		if err := s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, ports.ReleaseCancelled, rel.CurrentBatch); err != nil {
			return ports.Release{}, err
		}
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.cancelled", in.TargetID, fmt.Sprintf(`{"actor":%q}`, p.ID))
	case "resume":
		if rel.Status != ports.ReleasePaused && rel.Status != ports.ReleaseResultUnknown {
			return ports.Release{}, kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("cannot resume release in status %s", rel.Status))
		}
		if _, herr := s.evaluateGovernanceHooks(ctx, "resume", p, plan); herr != nil {
			return ports.Release{}, herr
		}
		if plan.ApprovalRequired {
			if err := s.approvals.VerifyForPlan(ctx, p.WorkspaceID, firstNonEmpty(in.ApprovalID, rel.ApprovalID), plan); err != nil {
				return ports.Release{}, err
			}
		}
		if err := s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, ports.ReleaseQueued, rel.CurrentBatch); err != nil {
			return ports.Release{}, err
		}
		primaryDeployer := s.primaryDeployerForPlan(ctx, p.WorkspaceID, plan)
		_ = s.enqueueExecuteJob(ctx, rel, primaryDeployer, "", nil)
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.resumed", in.TargetID, fmt.Sprintf(`{"actor":%q}`, p.ID))
	case "promote_approved":
		if _, herr := s.evaluateGovernanceHooks(ctx, "resume", p, plan); herr != nil {
			return ports.Release{}, herr
		}
		apprID := firstNonEmpty(in.ApprovalID, rel.ApprovalID)
		if err := s.approvals.VerifyForPlan(ctx, p.WorkspaceID, apprID, plan); err != nil {
			return ports.Release{}, err
		}
		if err := s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, ports.ReleaseQueued, rel.CurrentBatch); err != nil {
			return ports.Release{}, err
		}
		primaryDeployer := s.primaryDeployerForPlan(ctx, p.WorkspaceID, plan)
		_ = s.enqueueExecuteJob(ctx, rel, primaryDeployer, "", nil)
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.approval_verified", "", fmt.Sprintf(`{"approvalId":%q}`, apprID))
	case "rollback":
		return s.RollbackTarget(ctx, p, rel, plan, in.TargetID)
	case "reconcile":
		return s.Reconcile(ctx, p, rel, plan)
	default:
		return ports.Release{}, kernel.NewError(kernel.ErrCodeBadRequest, fmt.Sprintf("unknown action %q", in.Action))
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: rel.ProjectID, ChangeID: rel.ID, TargetID: in.TargetID, ActorID: p.ID,
		Action: "release.action." + in.Action, Resource: "release", ResourceID: rel.ID, Outcome: "ok",
	})
	out, gerr := s.Get(ctx, p, rel.ID)
	if gerr == nil && out.ApprovalID == "" && rel.ApprovalID != "" {
		out.ApprovalID = rel.ApprovalID
	}
	return out, gerr
}

func (s *Service) primaryDeployerForPlan(ctx context.Context, wsID string, plan ports.ReleasePlan) string {
	for tid := range plan.TargetPlans {
		if tgt, err := s.store.GetTarget(ctx, wsID, tid); err == nil {
			return tgt.Deployer
		}
	}
	return "deploy.sandbox"
}

// RollbackTarget rolls back ONLY the affected target (never touching untouched targets like B when A fails).
// Irreversible steps refuse fake rollback and keep the release in paused/manual-recovery state (ARC-30).
func (s *Service) RollbackTarget(ctx context.Context, p kernel.Principal, rel ports.Release, plan ports.ReleasePlan, targetID string) (ports.Release, error) {
	if plan.HasIrreversible {
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.rollback_blocked", targetID, `{"reason":"irreversible step requires manual recovery"}`)
		return ports.Release{}, kernel.NewError(kernel.ErrCodeConflict, "plan contains irreversible steps; automatic rollback forbidden, manual recovery required").WithDetails(plan.ManualNotices)
	}
	targetsToRollback := []string{}
	if targetID != "" {
		targetsToRollback = append(targetsToRollback, targetID)
	} else {
		for tid, rt := range rel.Targets {
			if rt.Status == "failed" || rt.Status == "paused" || rt.Status == "succeeded" || rt.Status == "verifying" {
				targetsToRollback = append(targetsToRollback, tid)
			}
		}
	}
	sort.Strings(targetsToRollback)

	for _, tid := range targetsToRollback {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: rel.ProjectID, TargetID: tid, Action: "release.rollback", Resource: "target", ResourceID: tid,
		}); err != nil {
			return ports.Release{}, err
		}
		rt, ok := rel.Targets[tid]
		if !ok {
			continue
		}
		// Never touch targets that were never executed
		if rt.Status == "pending" || rt.Status == "skipped" {
			continue
		}
		tgt, err := s.store.GetTarget(ctx, p.WorkspaceID, tid)
		if err != nil {
			return ports.Release{}, err
		}
		d, ok := s.Deployer(tgt.Deployer)
		if !ok {
			return ports.Release{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, fmt.Sprintf("deployer %q disabled", tgt.Deployer))
		}
		res, err := d.Rollback(ctx, ports.DeployRequest{
			ReleaseID:   rel.ID,
			Target:      tgt,
			TargetPlan:  plan.TargetPlans[tid],
			OperationID: "rb-" + rel.ID + "-" + tid,
			IsRollback:  true,
		}, rt.BaselineVersions)
		if err != nil || res.Status != "succeeded" {
			rt.Status = "failed"
			rt.LastError = res.ErrMessage
			if err != nil {
				rt.LastError = err.Error()
			}
			_ = s.store.UpsertReleaseTarget(ctx, rt)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.rollback_failed", tid, fmt.Sprintf(`{"error":%q}`, rt.LastError))
			return ports.Release{}, kernel.NewError(kernel.ErrCodeInternal, fmt.Sprintf("rollback failed for target %s: %s", tid, rt.LastError))
		}
		rt.Status = "rolled_back"
		rt.HealthStatus = res.HealthStatus
		rt.ActualVersions = res.ActualVersions
		rt.Evidence = res.Evidence
		rt.LastError = ""
		_ = s.store.UpsertReleaseTarget(ctx, rt)
		// Sync target live bindings
		tgt.CurrentBindings = map[string]any{}
		for rk, v := range res.ActualVersions {
			tgt.CurrentBindings[rk] = v
		}
		_ = s.store.UpdateTarget(ctx, tgt, tgt.BindingRevision)
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.rolled_back", tid, fmt.Sprintf(`{"actualVersions":%s}`, mustJSONStr(res.ActualVersions)))
	}

	_ = s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, ports.ReleaseRolledBack, rel.CurrentBatch)
	_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.rolled_back", targetID, fmt.Sprintf(`{"targets":%s}`, mustJSONStr(targetsToRollback)))
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: rel.ProjectID, ChangeID: rel.ID, TargetID: targetID, ActorID: p.ID,
		Action: "release.rollback", Resource: "release", ResourceID: rel.ID, Outcome: "ok",
	})
	out, gerr := s.Get(ctx, p, rel.ID)
	if gerr == nil && out.ApprovalID == "" && rel.ApprovalID != "" {
		out.ApprovalID = rel.ApprovalID
	}
	return out, gerr
}

// Reconcile inspects external target state for unknown/in-flight operations without blindly re-executing (ARC-10, ARC-30).
func (s *Service) Reconcile(ctx context.Context, p kernel.Principal, rel ports.Release, plan ports.ReleasePlan) (ports.Release, error) {
	allOK := true
	anyUnknown := false
	for tid, rt := range rel.Targets {
		if rt.Status != "result_unknown" && rt.Status != "running" {
			continue
		}
		tgt, err := s.store.GetTarget(ctx, p.WorkspaceID, tid)
		if err != nil {
			anyUnknown = true
			allOK = false
			continue
		}
		d, ok := s.Deployer(tgt.Deployer)
		if !ok {
			anyUnknown = true
			allOK = false
			continue
		}
		obs, err := d.Observe(ctx, tgt, rt.OperationID)
		if err != nil || obs.Status == "unknown" {
			anyUnknown = true
			allOK = false
			rt.Status = "result_unknown"
			_ = s.store.UpsertReleaseTarget(ctx, rt)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.reconcile_unknown", tid, fmt.Sprintf(`{"operationId":%q}`, rt.OperationID))
			continue
		}
		if obs.Status == "succeeded" {
			rt.Status = "succeeded"
			rt.HealthStatus = obs.HealthStatus
			rt.ActualVersions = obs.ActualVersions
			rt.Evidence = obs.Evidence
			_ = s.store.UpsertReleaseTarget(ctx, rt)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.reconciled_succeeded", tid, fmt.Sprintf(`{"operationId":%q}`, rt.OperationID))
		} else {
			allOK = false
			rt.Status = "failed"
			rt.LastError = obs.ErrMessage
			_ = s.store.UpsertReleaseTarget(ctx, rt)
		}
	}
	nextStatus := rel.Status
	if anyUnknown {
		nextStatus = ports.ReleaseResultUnknown
	} else if allOK {
		nextStatus = ports.ReleaseSucceeded
	} else {
		nextStatus = ports.ReleasePartialFailure
	}
	_ = s.store.UpdateReleaseStatus(ctx, rel.WorkspaceID, rel.ID, rel.Version, nextStatus, rel.CurrentBatch)
	out, gerr := s.Get(ctx, p, rel.ID)
	if gerr == nil && out.ApprovalID == "" && rel.ApprovalID != "" {
		out.ApprovalID = rel.ApprovalID
	}
	return out, gerr
}

// RunWorkerOnce claims and processes one pending/expired release job with fencing-token safety (ARC-09, ARC-10, ARC-33).
func (s *Service) RunWorkerOnce(ctx context.Context) (bool, error) {
	s.mu.RLock()
	activePlugins := make([]string, 0, len(s.deployers))
	for id := range s.deployers {
		if s.plugins == nil || s.plugins.IsEnabled(id) {
			activePlugins = append(activePlugins, id)
		}
	}
	s.mu.RUnlock()
	// Never claim jobs when this worker has NO active deployer plugins (ARC-12/33)!
	if len(activePlugins) == 0 {
		return false, nil
	}

	job, ok, err := s.store.ClaimNextJob(ctx, s.nodeID, activePlugins, s.zone, 15*time.Second)
	if err != nil || !ok {
		return false, err
	}

	// Acquire per-resource mutex lock to prevent concurrent execution on the same unit/target
	locked, lerr := s.store.AcquireResourceLock(ctx, job.ResourceKey, s.nodeID+":"+job.ID, 30*time.Second)
	if lerr != nil || !locked {
		_, _ = s.store.CompleteJob(ctx, job.ID, s.nodeID, job.ClaimGeneration, "pending", "resource locked")
		return false, nil
	}
	defer func() { _ = s.store.ReleaseResourceLock(ctx, job.ResourceKey, s.nodeID+":"+job.ID) }()

	// Verify cluster-wide disabled plugin state before executing
	if st, err := s.store.GetClusterConfigState(ctx); err == nil {
		for _, dp := range st.DisabledPlugins {
			if dp == job.PluginID {
				_, _ = s.store.CompleteJob(ctx, job.ID, s.nodeID, job.ClaimGeneration, "cancelled", "plugin disabled globally")
				return true, nil
			}
		}
	}

	var payload struct {
		WorkspaceID   string            `json:"workspaceId"`
		ReleaseID     string            `json:"releaseId"`
		PlanID        string            `json:"planId"`
		InjectFailure string            `json:"injectFailure"`
		TargetFaults  map[string]string `json:"targetFaults"`
	}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		_, _ = s.store.CompleteJob(ctx, job.ID, s.nodeID, job.ClaimGeneration, "failed", err.Error())
		return true, err
	}

	err = s.executeReleaseJob(ctx, job, payload.WorkspaceID, payload.ReleaseID, payload.PlanID, payload.InjectFailure, payload.TargetFaults)
	if err != nil {
		_, _ = s.store.CompleteJob(ctx, job.ID, s.nodeID, job.ClaimGeneration, "failed", err.Error())
		return true, err
	}
	_, _ = s.store.CompleteJob(ctx, job.ID, s.nodeID, job.ClaimGeneration, "completed", "")
	return true, nil
}

func (s *Service) executeReleaseJob(ctx context.Context, job ports.Job, wsID, releaseID, planID, injectFailure string, targetFaults map[string]string) error {
	rel, err := s.store.GetRelease(ctx, wsID, releaseID)
	if err != nil {
		return err
	}
	if rel.Status == ports.ReleaseCancelled || rel.Status == ports.ReleasePaused {
		return nil
	}
	plan, err := s.store.GetReleasePlan(ctx, wsID, planID)
	if err != nil {
		return err
	}

	// Re-verify approval before execution
	if plan.ApprovalRequired {
		if err := s.approvals.VerifyForPlan(ctx, wsID, rel.ApprovalID, plan); err != nil {
			_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, ports.ReleasePaused, rel.CurrentBatch)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.approval_invalid", "", fmt.Sprintf(`{"error":%q}`, err.Error()))
			return nil
		}
	}

	// Re-evaluate runtime governance hooks (freeze window / SLO budget / HPA guard) right before execution
	if _, herr := s.evaluateGovernanceHooks(ctx, "execute", kernel.Principal{ID: rel.CreatedBy, WorkspaceID: wsID}, plan); herr != nil {
		_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, ports.ReleasePaused, rel.CurrentBatch)
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.governance_blocked", "", fmt.Sprintf(`{"error":%q}`, herr.Error()))
		return nil
	}

	_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, ports.ReleaseRunning, rel.CurrentBatch)
	rel.Version++
	_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.running", "", fmt.Sprintf(`{"nodeId":%q,"generation":%d}`, s.nodeID, job.ClaimGeneration))

	// Execute batches sequentially; stop immediately on failure/missing_metrics/unknown
	anySucceeded := false
	for bi, batch := range plan.Batches {
		if bi < rel.CurrentBatch {
			continue
		}
		batchFailed := false
		batchUnknown := false
		batchPaused := false

		for _, tid := range batch.Targets {
			rt := rel.Targets[tid]
			if rt.Status == "succeeded" {
				anySucceeded = true
				continue
			}
			tgt, err := s.store.GetTarget(ctx, wsID, tid)
			if err != nil {
				batchFailed = true
				break
			}
			d, ok := s.Deployer(tgt.Deployer)
			if !ok {
				batchPaused = true
				rt.Status = "paused"
				rt.LastError = fmt.Sprintf("deployer %q disabled", tgt.Deployer)
				_ = s.store.UpsertReleaseTarget(ctx, rt)
				_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.paused", tid, fmt.Sprintf(`{"error":%q}`, rt.LastError))
				break
			}
			opID := fmt.Sprintf("op-%s-%s", rel.ID, tid)
			rt.OperationID = opID
			rt.Status = "running"
			_ = s.store.UpsertReleaseTarget(ctx, rt)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.started", tid, fmt.Sprintf(`{"batch":%d,"operationId":%q,"nodeId":%q}`, bi, opID, s.nodeID))

			// If this job was re-claimed after a crash (attempts > 1), inspect external state FIRST (ARC-10)!
			var res ports.DeployResult
			if job.Attempts > 1 {
				obs, oerr := d.Observe(ctx, tgt, opID)
				if oerr == nil && obs.Status == "succeeded" {
					res = obs
				} else if oerr == nil && obs.Status == "unknown" {
					res = obs
				} else {
					res, err = d.Apply(ctx, ports.DeployRequest{
						ReleaseID:     rel.ID,
						Target:        tgt,
						TargetPlan:    plan.TargetPlans[tid],
						OperationID:   opID,
						InjectFailure: faultFor(tid, injectFailure, targetFaults),
					})
				}
			} else {
				res, err = d.Apply(ctx, ports.DeployRequest{
					ReleaseID:     rel.ID,
					Target:        tgt,
					TargetPlan:    plan.TargetPlans[tid],
					OperationID:   opID,
					InjectFailure: faultFor(tid, injectFailure, targetFaults),
				})
			}

			if err != nil {
				rt.Status = "failed"
				rt.LastError = err.Error()
				_ = s.store.UpsertReleaseTarget(ctx, rt)
				_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.failed", tid, fmt.Sprintf(`{"error":%q}`, err.Error()))
				batchFailed = true
				break
			}
			rt.ExternalRunID = res.ExternalRunID
			rt.HealthStatus = res.HealthStatus
			rt.Evidence = res.Evidence

			switch res.Status {
			case "succeeded":
				anySucceeded = true
				rt.Status = "succeeded"
				rt.ActualVersions = res.ActualVersions
				rt.LastError = ""
				_ = s.store.UpsertReleaseTarget(ctx, rt)
				tgt.CurrentBindings = map[string]any{}
				for rk, v := range res.ActualVersions {
					tgt.CurrentBindings[rk] = v
				}
				_ = s.store.UpdateTarget(ctx, tgt, tgt.BindingRevision)
				_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.succeeded", tid, fmt.Sprintf(`{"operationId":%q,"actualVersions":%s,"label":%q}`, opID, mustJSONStr(res.ActualVersions), res.ExecutionLabel))
			case "unknown":
				rt.Status = "result_unknown"
				rt.LastError = res.ErrMessage
				_ = s.store.UpsertReleaseTarget(ctx, rt)
				_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.result_unknown", tid, fmt.Sprintf(`{"operationId":%q,"error":%q}`, opID, res.ErrMessage))
				batchUnknown = true
			case "paused":
				rt.Status = "paused"
				rt.LastError = res.ErrMessage
				_ = s.store.UpsertReleaseTarget(ctx, rt)
				_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.paused", tid, fmt.Sprintf(`{"healthStatus":%q,"error":%q}`, res.HealthStatus, res.ErrMessage))
				batchPaused = true
			default:
				rt.Status = "failed"
				rt.LastError = res.ErrMessage
				_ = s.store.UpsertReleaseTarget(ctx, rt)
				_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "target.failed", tid, fmt.Sprintf(`{"healthStatus":%q,"error":%q}`, res.HealthStatus, res.ErrMessage))
				batchFailed = true
			}
		}

		if batchUnknown {
			_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, ports.ReleaseResultUnknown, bi)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.result_unknown", "", fmt.Sprintf(`{"batch":%d}`, bi))
			return nil
		}
		if batchPaused {
			_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, ports.ReleasePaused, bi)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.paused", "", fmt.Sprintf(`{"batch":%d}`, bi))
			return nil
		}
		if batchFailed {
			finalSt := ports.ReleaseFailed
			if anySucceeded {
				finalSt = ports.ReleasePartialFailure
			}
			_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, finalSt, bi)
			_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release."+string(finalSt), "", fmt.Sprintf(`{"batch":%d}`, bi))
			return nil
		}
		rel.CurrentBatch = bi + 1
	}

	_ = s.store.UpdateReleaseStatus(ctx, wsID, rel.ID, rel.Version, ports.ReleaseSucceeded, len(plan.Batches))
	_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.succeeded", "", fmt.Sprintf(`{"planDigest":%q}`, plan.PlanDigest))
	return nil
}

// RunSchedulerOnce checks due schedules and enqueues at most one release per schedule generation (ARC-09).
func (s *Service) RunSchedulerOnce(ctx context.Context) (int, error) {
	due, err := s.store.ListDueSchedules(ctx, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	triggered := 0
	for _, sc := range due {
		relID := "rel-sch-" + sc.ID
		ok, err := s.store.MarkScheduleTriggered(ctx, sc.ID, relID)
		if err != nil || !ok {
			continue
		}
		plan, err := s.store.GetReleasePlan(ctx, sc.WorkspaceID, sc.PlanID)
		if err != nil || plan.PlanDigest != sc.PlanDigest {
			continue
		}
		if _, herr := s.evaluateGovernanceHooks(ctx, "schedule", kernel.Principal{ID: "scheduler", WorkspaceID: sc.WorkspaceID}, plan); herr != nil {
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: sc.WorkspaceID, ProjectID: plan.ProjectID, ActorID: "scheduler",
				Action: "release.schedule.blocked", Resource: "schedule", ResourceID: sc.ID, Outcome: "deny", Reason: herr.Error(),
			})
			continue
		}
		now := time.Now().UTC()
		rel := ports.Release{
			ID:          relID,
			WorkspaceID: sc.WorkspaceID,
			ProjectID:   plan.ProjectID,
			PlanID:      plan.ID,
			PlanDigest:  plan.PlanDigest,
			ServiceID:   plan.ServiceID,
			UnitID:      plan.UnitID,
			Status:      ports.ReleaseQueued,
			Version:     1,
			CreatedBy:   "scheduler",
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		var targets []ports.ReleaseTargetState
		for bi, b := range plan.Batches {
			for _, tid := range b.Targets {
				tp := plan.TargetPlans[tid]
				desired := map[string]string{}
				for rk, eb := range tp.Bindings {
					desired[rk] = eb.VersionID
				}
				targets = append(targets, ports.ReleaseTargetState{
					ReleaseID: rel.ID, TargetID: tid, BatchIndex: bi, Status: "pending",
					BaselineVersions: tp.BaselineBindings, DesiredVersions: desired, ActualVersions: maps.Clone(tp.BaselineBindings), UpdatedAt: now,
				})
			}
		}
		if err := s.store.CreateRelease(ctx, rel, targets); err != nil {
			continue
		}
		primaryDeployer := s.primaryDeployerForPlan(ctx, sc.WorkspaceID, plan)
		_ = s.enqueueExecuteJob(ctx, rel, primaryDeployer, "", nil)
		_, _ = s.store.AppendReleaseEvent(ctx, rel.ID, "release.scheduled", "", fmt.Sprintf(`{"scheduleId":%q,"nodeId":%q}`, sc.ID, s.nodeID))
		triggered++
	}
	return triggered, nil
}

func faultFor(tid, global string, per map[string]string) string {
	if per != nil {
		if f, ok := per[tid]; ok {
			return f
		}
	}
	return global
}

func mustJSONStr(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
