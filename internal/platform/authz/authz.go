package authz

import (
	"context"
	"fmt"
	"sync"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const casbinModelText = `
[request_definition]
r = sub, ws, proj, tgt, act

[policy_definition]
p = sub, ws, proj, tgt, act, eft

[policy_effect]
e = some(where (p.eft == allow)) && !some(where (p.eft == deny))

[matchers]
m = (r.sub == p.sub || p.sub == "*") && (r.ws == p.ws || p.ws == "*") && (r.proj == p.proj || p.proj == "*" || r.proj == "") && (r.tgt == p.tgt || p.tgt == "*" || r.tgt == "") && (r.act == p.act || p.act == "*")
`

// Engine wraps Casbin with strict workspace isolation and explicit scope checks.
// Default-deny when no matching allow rule exists or any explicit deny matches.
type Engine struct {
	mu       sync.RWMutex
	store    ports.Store
	enforcer *casbin.Enforcer
}

func NewEngine(store ports.Store) (*Engine, error) {
	m, err := model.NewModelFromString(casbinModelText)
	if err != nil {
		return nil, fmt.Errorf("init casbin model: %w", err)
	}
	e, err := casbin.NewEnforcer(m)
	if err != nil {
		return nil, fmt.Errorf("init casbin enforcer: %w", err)
	}
	return &Engine{store: store, enforcer: e}, nil
}

// Reload reloads all policy rules for a workspace from persistent storage.
func (e *Engine) Reload(ctx context.Context, workspaceID string) error {
	rules, err := e.store.ListPolicyRules(ctx, workspaceID)
	if err != nil {
		return err
	}
	m, err := model.NewModelFromString(casbinModelText)
	if err != nil {
		return err
	}
	enf, err := casbin.NewEnforcer(m)
	if err != nil {
		return err
	}
	for _, r := range rules {
		eff := r.Effect
		if eff == "" {
			eff = "allow"
		}
		_, _ = enf.AddPolicy(r.Subject, r.WorkspaceID, r.ProjectID, r.TargetID, r.Action, eff)
	}
	e.mu.Lock()
	e.enforcer = enf
	e.mu.Unlock()
	return nil
}

// Authorize checks workspace boundary, target-level scope, and Casbin policies (default-deny).
func (e *Engine) Authorize(ctx context.Context, req kernel.AuthzRequest) (kernel.AuthzDecision, error) {
	if req.Principal.ID == "" {
		return kernel.AuthzDecision{Allowed: false, Reason: "unauthenticated principal"}, nil
	}
	ws := req.WorkspaceID
	if ws == "" {
		ws = req.Principal.WorkspaceID
	}
	// Strict cross-workspace isolation: even admins of workspace A cannot access workspace B.
	if req.Principal.WorkspaceID != "" && ws != "" && req.Principal.WorkspaceID != ws {
		return kernel.AuthzDecision{Allowed: false, Reason: "cross-workspace access denied"}, nil
	}
	if req.Principal.IsAdmin {
		return kernel.AuthzDecision{Allowed: true, Reason: "workspace admin"}, nil
	}

	// Load fresh policies from store so permission revocations take effect immediately across replicas.
	rules, err := e.store.ListPolicyRules(ctx, ws)
	if err != nil {
		return kernel.AuthzDecision{Allowed: false, Reason: "policy load error"}, err
	}
	m, err := model.NewModelFromString(casbinModelText)
	if err != nil {
		return kernel.AuthzDecision{Allowed: false, Reason: "policy model error"}, err
	}
	enf, err := casbin.NewEnforcer(m)
	if err != nil {
		return kernel.AuthzDecision{Allowed: false, Reason: "policy enforcer error"}, err
	}
	for _, r := range rules {
		eff := r.Effect
		if eff == "" {
			eff = "allow"
		}
		_, _ = enf.AddPolicy(r.Subject, r.WorkspaceID, r.ProjectID, r.TargetID, r.Action, eff)
	}

	subjects := append([]string{req.Principal.ID}, req.Principal.Roles...)
	proj := req.ProjectID
	if proj == "" {
		proj = "*"
	}
	tgt := req.TargetID
	if tgt == "" {
		tgt = "*"
	}

	// First check explicit denies across all subjects
	for _, sub := range subjects {
		for _, r := range rules {
			if r.Effect == "deny" && matchRule(r, sub, ws, proj, tgt, req.Action) {
				return kernel.AuthzDecision{Allowed: false, Reason: fmt.Sprintf("explicit deny policy %s", r.ID)}, nil
			}
		}
	}
	// Then check allows via Casbin
	for _, sub := range subjects {
		ok, err := enf.Enforce(sub, ws, proj, tgt, req.Action)
		if err != nil {
			return kernel.AuthzDecision{Allowed: false, Reason: "enforce error"}, err
		}
		if ok {
			return kernel.AuthzDecision{Allowed: true, Reason: fmt.Sprintf("matched subject=%s", sub)}, nil
		}
	}
	return kernel.AuthzDecision{Allowed: false, Reason: "no matching allow policy (default deny)"}, nil
}

func matchRule(r ports.PolicyRule, sub, ws, proj, tgt, act string) bool {
	if r.Subject != "*" && r.Subject != sub {
		return false
	}
	if r.WorkspaceID != "*" && r.WorkspaceID != ws {
		return false
	}
	if r.ProjectID != "*" && proj != "" && r.ProjectID != proj {
		return false
	}
	if r.TargetID != "*" && tgt != "" && r.TargetID != tgt {
		return false
	}
	if r.Action != "*" && r.Action != act {
		return false
	}
	return true
}
