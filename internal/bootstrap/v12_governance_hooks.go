//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"fmt"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/ci"
	"example.com/opsdock/internal/modules/governance"
	"example.com/opsdock/internal/modules/ops"
	"example.com/opsdock/internal/modules/quota"
	"example.com/opsdock/internal/modules/rbacconsole"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraAppHooks = append(ExtraAppHooks, wireV12GovernanceHooks)
}

func wireV12GovernanceHooks(_ context.Context, app *App) error {
	// Wire QuotaEnforcer into capabilities, catalog, ops, and rbacconsole when quota plugin is enabled.
	if qRaw, ok := app.Ports.Lookup("quota.enforcer"); ok && app.Plugins.IsEnabled("quota") {
		qe := qRaw.(ports.QuotaEnforcer)
		if app.Caps != nil {
			app.Caps.SetQuotaEnforcer(qe)
		}
		if app.Catalog != nil {
			app.Catalog.SetQuotaEnforcer(qe)
		}
		if opsRaw, ok := app.Ports.Lookup("ops.service"); ok {
			opsRaw.(*ops.Service).SetQuotaEnforcer(qe)
		}
		if rbacRaw, ok := app.Ports.Lookup("rbacconsole.service"); ok {
			rbacRaw.(*rbacconsole.Service).SetQuotaEnforcer(qe)
		}
	}

	relRaw, ok := app.Ports.Lookup("releases.service")
	if !ok || !app.Plugins.IsEnabled("releases") {
		return nil
	}
	relSvc := relRaw.(*releases.Service)

	// 1. Change Freeze Window Hook (backed by ci.builtin)
	if ciRaw, ok := app.Ports.Lookup("ci.builtin.service"); ok && app.Plugins.IsEnabled("ci.builtin") {
		ciSvc := ciRaw.(*ci.Service)
		relSvc.AddGovernanceHook(&freezeWindowReleaseHook{ci: ciSvc})
	}

	// 2. SLO Error Budget Hook (backed by ecosystem)
	if app.Plugins.IsEnabled("ecosystem") {
		if ecoStore, ok := app.Store.(ports.EcosystemStore); ok {
			relSvc.AddGovernanceHook(&sloBudgetReleaseHook{store: ecoStore})
		}
	}

	// 3. Multi-Stage Approval Policy Hook (backed by governance)
	if govRaw, ok := app.Ports.Lookup("governance.service"); ok && app.Plugins.IsEnabled("governance") {
		govSvc := govRaw.(*governance.Service)
		relSvc.AddGovernanceHook(&approvalPolicyReleaseHook{gov: govSvc})
	}

	// 4. HPA Replica Conflict Guard Hook (always safe to enforce on HPA-managed targets)
	relSvc.AddGovernanceHook(&hpaGuardReleaseHook{})

	// 5. Resource Quota & Blast-Radius Hook (backed by quota)
	if qRaw, ok := app.Ports.Lookup("quota.service"); ok && app.Plugins.IsEnabled("quota") {
		qSvc := qRaw.(*quota.Service)
		relSvc.AddGovernanceHook(qSvc)
	}

	return nil
}

type freezeWindowReleaseHook struct {
	ci *ci.Service
}

func (h *freezeWindowReleaseHook) Name() string { return "freeze_window" }

func (h *freezeWindowReleaseHook) EvaluateReleaseGate(ctx context.Context, in ports.ReleaseGateInput) (ports.ReleaseGateDecision, error) {
	if in.Stage == "plan" {
		return ports.ReleaseGateDecision{Allowed: true}, nil
	}
	seenEnv := map[string]bool{}
	for _, tgt := range in.Targets {
		env := tgt.Environment
		if tp, ok := in.Plan.TargetPlans[tgt.ID]; ok && tp.Environment != "" {
			env = tp.Environment
		}
		if env == "" || seenEnv[env] {
			continue
		}
		seenEnv[env] = true
		frozen, reason, err := h.ci.CheckFreezeWindow(ctx, in.WorkspaceID, env, in.Now)
		if err != nil {
			return ports.ReleaseGateDecision{Allowed: false}, err
		}
		if frozen {
			return ports.ReleaseGateDecision{
				Allowed:    false,
				DenyCode:   string(kernel.ErrCodeConflict),
				DenyReason: fmt.Sprintf("change freeze window active for environment %q: %s", env, reason),
			}, nil
		}
	}
	return ports.ReleaseGateDecision{Allowed: true}, nil
}

type sloBudgetReleaseHook struct {
	store ports.EcosystemStore
}

func (h *sloBudgetReleaseHook) Name() string { return "slo_error_budget" }

func (h *sloBudgetReleaseHook) EvaluateReleaseGate(ctx context.Context, in ports.ReleaseGateInput) (ports.ReleaseGateDecision, error) {
	if in.Stage == "plan" {
		return ports.ReleaseGateDecision{Allowed: true}, nil
	}
	slos, err := h.store.ListSLOs(ctx, in.WorkspaceID)
	if err != nil {
		return ports.ReleaseGateDecision{Allowed: true}, nil
	}
	for _, slo := range slos {
		if slo.ServiceID == in.ServiceID && slo.ReleaseRestricted {
			return ports.ReleaseGateDecision{
				Allowed:    false,
				DenyCode:   string(kernel.ErrCodeConflict),
				DenyReason: fmt.Sprintf("SLO error budget exhausted for service %q (remaining=%.2f%%); normal releases restricted", in.ServiceID, slo.BudgetRemainingPct),
			}, nil
		}
	}
	return ports.ReleaseGateDecision{Allowed: true}, nil
}

type approvalPolicyReleaseHook struct {
	gov *governance.Service
}

func (h *approvalPolicyReleaseHook) Name() string { return "approval_policy" }

func (h *approvalPolicyReleaseHook) EvaluateReleaseGate(ctx context.Context, in ports.ReleaseGateInput) (ports.ReleaseGateDecision, error) {
	if in.Stage != "plan" && in.Stage != "submit" {
		return ports.ReleaseGateDecision{Allowed: true}, nil
	}
	tier := in.ServiceTier
	if tier == "" {
		tier = "*"
	}
	dec := ports.ReleaseGateDecision{Allowed: true}
	for _, tgt := range in.Targets {
		env := tgt.Environment
		if tp, ok := in.Plan.TargetPlans[tgt.ID]; ok && tp.Environment != "" {
			env = tp.Environment
		}
		ev, err := h.gov.EvaluatePolicyForWorkspace(ctx, in.WorkspaceID, env, tier, "release.submit")
		if err != nil {
			return ports.ReleaseGateDecision{Allowed: false}, err
		}
		if ev.MatchedPolicyID == "default-fallback" {
			continue
		}
		switch ev.Mode {
		case "deny":
			return ports.ReleaseGateDecision{
				Allowed:    false,
				DenyCode:   string(kernel.ErrCodeForbidden),
				DenyReason: fmt.Sprintf("release denied by approval policy %s: %s", ev.MatchedPolicyID, ev.Reason),
			}, nil
		case "single_approve", "multi_countersign":
			dec.RequireApproval = true
			if ev.RequiredApprovals > dec.RequiredApprovals {
				dec.RequiredApprovals = ev.RequiredApprovals
			}
			dec.ApproverRoles = append(dec.ApproverRoles, ev.ApproverRoles...)
			dec.PolicyID = ev.MatchedPolicyID
		}
	}
	return dec, nil
}

type hpaGuardReleaseHook struct{}

func (h *hpaGuardReleaseHook) Name() string { return "hpa_guard" }

func (h *hpaGuardReleaseHook) EvaluateReleaseGate(_ context.Context, in ports.ReleaseGateInput) (ports.ReleaseGateDecision, error) {
	for _, tgt := range in.Targets {
		hpa, _ := tgt.Facts["hpaManaged"].(bool)
		if !hpa {
			continue
		}
		tp, ok := in.Plan.TargetPlans[tgt.ID]
		if !ok {
			continue
		}
		if _, hasReplicas := tp.EffectiveConfig["replicas"]; hasReplicas {
			allowOverride, _ := tp.EffectiveConfig["allowHpaReplicaOverride"].(bool)
			if !allowOverride {
				return ports.ReleaseGateDecision{
					Allowed:    false,
					DenyCode:   string(kernel.ErrCodeConflict),
					DenyReason: fmt.Sprintf("target %s is managed by HPA (hpaManaged=true); remove manual replicas override from release config", tgt.ID),
				}, nil
			}
		}
	}
	return ports.ReleaseGateDecision{Allowed: true}, nil
}
