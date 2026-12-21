package authz

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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

const DefaultCacheTTL = 5 * time.Second

// CacheStats exposes live performance telemetry for the epoch-cached Casbin engine.
type CacheStats struct {
	Hits             uint64 `json:"hits"`
	Misses           uint64 `json:"misses"`
	Reloads          uint64 `json:"reloads"`
	Epoch            uint64 `json:"epoch"`
	CachedWorkspaces int    `json:"cachedWorkspaces"`
	TTLSeconds       int    `json:"ttlSeconds"`
}

type wsCacheEntry struct {
	enforcer  *casbin.Enforcer
	rules     []ports.PolicyRule
	abacRules []ports.ABACRule
	epoch     uint64
	storeRev  uint64
	loadedAt  time.Time
}

// Engine wraps Casbin with per-workspace epoch caching, strict workspace isolation,
// PAT scope intersection, recursive group inheritance, and ABAC attribute policies.
// Default-deny when no matching allow rule exists or any explicit deny matches.
type Engine struct {
	mu       sync.RWMutex
	store    ports.Store
	iamStore ports.EnterpriseIAMStore
	revProv  ports.PolicyRevisionProvider
	cache    map[string]*wsCacheEntry
	cacheTTL time.Duration

	epoch   atomic.Uint64
	hits    atomic.Uint64
	misses  atomic.Uint64
	reloads atomic.Uint64
}

func NewEngine(store ports.Store) (*Engine, error) {
	if _, err := model.NewModelFromString(casbinModelText); err != nil {
		return nil, fmt.Errorf("init casbin model: %w", err)
	}
	eng := &Engine{
		store:    store,
		cache:    make(map[string]*wsCacheEntry),
		cacheTTL: DefaultCacheTTL,
	}
	if iam, ok := store.(ports.EnterpriseIAMStore); ok {
		eng.iamStore = iam
	}
	if rp, ok := store.(ports.PolicyRevisionProvider); ok {
		eng.revProv = rp
	}
	eng.epoch.Store(1)
	return eng, nil
}

// SetIAMStore attaches an optional EnterpriseIAMStore for nested group & ABAC rule resolution.
func (e *Engine) SetIAMStore(s ports.EnterpriseIAMStore) {
	e.mu.Lock()
	e.iamStore = s
	if rp, ok := s.(ports.PolicyRevisionProvider); ok {
		e.revProv = rp
	}
	e.mu.Unlock()
	e.InvalidateAll()
}

// SetCacheTTL overrides the cross-replica safety TTL (defaults to 5s).
func (e *Engine) SetCacheTTL(d time.Duration) {
	e.mu.Lock()
	e.cacheTTL = d
	e.mu.Unlock()
}

// InvalidateWorkspace evicts a single workspace cache entry and advances the monotonic epoch.
func (e *Engine) InvalidateWorkspace(workspaceID string) {
	e.epoch.Add(1)
	e.mu.Lock()
	delete(e.cache, workspaceID)
	e.mu.Unlock()
}

// InvalidateAll evicts all cached workspace enforcers and advances the monotonic epoch.
func (e *Engine) InvalidateAll() {
	e.epoch.Add(1)
	e.mu.Lock()
	e.cache = make(map[string]*wsCacheEntry)
	e.mu.Unlock()
}

// Stats returns live cache hit/miss/epoch counters for diagnostics and System Self-Check.
func (e *Engine) Stats() CacheStats {
	e.mu.RLock()
	wsCount := len(e.cache)
	ttlSec := int(e.cacheTTL.Seconds())
	e.mu.RUnlock()
	return CacheStats{
		Hits:             e.hits.Load(),
		Misses:           e.misses.Load(),
		Reloads:          e.reloads.Load(),
		Epoch:            e.epoch.Load(),
		CachedWorkspaces: wsCount,
		TTLSeconds:       ttlSec,
	}
}

// Reload forces a fresh policy reload for the given workspace and caches the rebuilt enforcer.
func (e *Engine) Reload(ctx context.Context, workspaceID string) error {
	_, err := e.loadWorkspace(ctx, workspaceID)
	return err
}

func (e *Engine) getOrLoadWorkspace(ctx context.Context, ws string) (*wsCacheEntry, error) {
	curEpoch := e.epoch.Load()
	var curStoreRev uint64
	if e.revProv != nil {
		curStoreRev = e.revProv.PolicyRevision()
	}

	e.mu.RLock()
	entry, ok := e.cache[ws]
	ttl := e.cacheTTL
	e.mu.RUnlock()

	if ok && entry != nil && entry.epoch == curEpoch && entry.storeRev == curStoreRev && (ttl <= 0 || time.Since(entry.loadedAt) < ttl) {
		e.hits.Add(1)
		return entry, nil
	}
	e.misses.Add(1)
	return e.loadWorkspace(ctx, ws)
}

func (e *Engine) loadWorkspace(ctx context.Context, ws string) (*wsCacheEntry, error) {
	var curStoreRev uint64
	if e.revProv != nil {
		curStoreRev = e.revProv.PolicyRevision()
	}
	curEpoch := e.epoch.Load()

	rules, err := e.store.ListPolicyRules(ctx, ws)
	if err != nil {
		return nil, err
	}
	m, err := model.NewModelFromString(casbinModelText)
	if err != nil {
		return nil, err
	}
	enf, err := casbin.NewEnforcer(m)
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		eff := r.Effect
		if eff == "" {
			eff = "allow"
		}
		_, _ = enf.AddPolicy(r.Subject, r.WorkspaceID, r.ProjectID, r.TargetID, r.Action, eff)
	}

	var abacRules []ports.ABACRule
	e.mu.RLock()
	iam := e.iamStore
	e.mu.RUnlock()
	if iam != nil {
		if list, err := iam.ListABACRules(ctx, ws); err == nil {
			abacRules = list
		}
	}

	entry := &wsCacheEntry{
		enforcer:  enf,
		rules:     rules,
		abacRules: abacRules,
		epoch:     curEpoch,
		storeRev:  curStoreRev,
		loadedAt:  time.Now(),
	}
	e.mu.Lock()
	e.cache[ws] = entry
	e.mu.Unlock()
	e.reloads.Add(1)
	return entry, nil
}

// Authorize checks workspace boundary, PAT scope intersection, nested groups, ABAC attributes,
// and cached Casbin policies (explicit deny always wins; default-deny).
func (e *Engine) Authorize(ctx context.Context, req kernel.AuthzRequest) (kernel.AuthzDecision, error) {
	if req.Principal.ID == "" {
		return kernel.AuthzDecision{Allowed: false, Reason: "unauthenticated principal"}, nil
	}
	ws := req.WorkspaceID
	if ws == "" {
		ws = req.Principal.WorkspaceID
	}
	// 1. Strict cross-workspace isolation: even admins of workspace A cannot access workspace B.
	if req.Principal.WorkspaceID != "" && ws != "" && req.Principal.WorkspaceID != ws {
		return kernel.AuthzDecision{Allowed: false, Reason: "cross-workspace access denied"}, nil
	}

	// 2. Scoped PAT / Service Account boundary intersection (applies strictly before any allow!).
	if len(req.Principal.AllowedActions) > 0 {
		if !matchAnyPattern(req.Principal.AllowedActions, req.Action) {
			return kernel.AuthzDecision{
				Allowed: false,
				Reason:  fmt.Sprintf("token scope denies action %s", req.Action),
			}, nil
		}
	}
	if pfx := strings.TrimSpace(req.Principal.AllowedTargetPfx); pfx != "" && pfx != "*" {
		if req.TargetID != "" && req.TargetID != "*" && !matchTargetScope(pfx, req.TargetID) {
			return kernel.AuthzDecision{
				Allowed: false,
				Reason:  fmt.Sprintf("token target scope %q denies target %s", pfx, req.TargetID),
			}, nil
		}
	}

	// 3. Workspace admin fast path (scoped PATs are never IsAdmin).
	if req.Principal.IsAdmin {
		return kernel.AuthzDecision{Allowed: true, Reason: "workspace admin"}, nil
	}

	// 4. Load cached workspace Casbin enforcer & ABAC rules.
	entry, err := e.getOrLoadWorkspace(ctx, ws)
	if err != nil {
		return kernel.AuthzDecision{Allowed: false, Reason: "policy load error"}, err
	}

	// 5. Build expanded subject list: principal ID + direct roles + recursively inherited IAM groups.
	subjects := e.expandSubjects(ctx, ws, req.Principal)

	// 6. Resolve target attributes for ABAC evaluation (live target metadata + explicit request attributes).
	attrs := e.resolveAttributes(ctx, ws, req)

	proj := req.ProjectID
	if proj == "" {
		proj = "*"
	}
	tgt := req.TargetID
	if tgt == "" {
		tgt = "*"
	}

	// 7. ABAC explicit DENY always takes highest priority.
	for _, sub := range subjects {
		for _, rule := range entry.abacRules {
			if rule.Effect == "deny" && matchABACRule(rule, sub, req.Action, attrs) {
				return kernel.AuthzDecision{
					Allowed: false,
					Reason:  fmt.Sprintf("explicit abac deny %s (%s)", rule.Name, rule.ID),
				}, nil
			}
		}
	}

	// 8. Casbin explicit DENY takes priority over any allow.
	for _, sub := range subjects {
		for _, r := range entry.rules {
			if r.Effect == "deny" && matchRule(r, sub, ws, proj, tgt, req.Action) {
				return kernel.AuthzDecision{Allowed: false, Reason: fmt.Sprintf("explicit deny policy %s", r.ID)}, nil
			}
		}
	}

	// 9. ABAC ALLOW evaluation.
	for _, sub := range subjects {
		for _, rule := range entry.abacRules {
			if rule.Effect != "deny" && matchABACRule(rule, sub, req.Action, attrs) {
				return kernel.AuthzDecision{
					Allowed: true,
					Reason:  fmt.Sprintf("matched abac rule %s (subject=%s)", rule.Name, sub),
				}, nil
			}
		}
	}

	// 10. Cached Casbin ALLOW evaluation.
	for _, sub := range subjects {
		ok, err := entry.enforcer.Enforce(sub, ws, proj, tgt, req.Action)
		if err != nil {
			return kernel.AuthzDecision{Allowed: false, Reason: "enforce error"}, err
		}
		if ok {
			return kernel.AuthzDecision{Allowed: true, Reason: fmt.Sprintf("matched subject=%s", sub)}, nil
		}
	}

	return kernel.AuthzDecision{Allowed: false, Reason: "no matching allow policy (default deny)"}, nil
}

func (e *Engine) expandSubjects(ctx context.Context, ws string, p kernel.Principal) []string {
	seen := make(map[string]struct{}, 4+len(p.Roles))
	out := make([]string, 0, 4+len(p.Roles))
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	add(p.ID)
	for _, r := range p.Roles {
		add(r)
		add("role:" + r)
	}
	e.mu.RLock()
	iam := e.iamStore
	e.mu.RUnlock()
	if iam != nil {
		if groups, err := iam.ListUserGroups(ctx, ws, p.ID); err == nil {
			for _, g := range groups {
				add("group:" + g.Name)
				add(g.Name)
				add("group:" + g.ID)
			}
		}
	}
	return out
}

func (e *Engine) resolveAttributes(ctx context.Context, ws string, req kernel.AuthzRequest) map[string]string {
	attrs := map[string]string{}
	if req.TargetID != "" && req.TargetID != "*" {
		if tgt, err := e.store.GetTarget(ctx, ws, req.TargetID); err == nil {
			if tgt.Environment != "" {
				attrs["environment"] = strings.ToLower(tgt.Environment)
			}
			if tgt.IsProduction {
				attrs["isProduction"] = "true"
			} else {
				attrs["isProduction"] = "false"
			}
			if tgt.ProjectID != "" {
				attrs["project"] = tgt.ProjectID
			}
		}
	}
	for k, v := range req.Attributes {
		if strings.TrimSpace(v) != "" {
			attrs[k] = strings.TrimSpace(v)
		}
	}
	return attrs
}

func matchABACRule(rule ports.ABACRule, sub, act string, attrs map[string]string) bool {
	if rule.Subject != "*" && rule.Subject != sub {
		return false
	}
	if !matchPattern(rule.Action, act) {
		return false
	}
	if rule.Environment != "" && rule.Environment != "*" {
		if !strings.EqualFold(attrs["environment"], rule.Environment) {
			return false
		}
	}
	if rule.IsProduction != "" && rule.IsProduction != "any" && rule.IsProduction != "*" {
		if !strings.EqualFold(attrs["isProduction"], rule.IsProduction) {
			return false
		}
	}
	if rule.Tier != "" && rule.Tier != "*" {
		if !strings.EqualFold(attrs["tier"], rule.Tier) {
			return false
		}
	}
	if rule.Owner != "" && rule.Owner != "*" {
		if !strings.EqualFold(attrs["owner"], rule.Owner) {
			return false
		}
	}
	return true
}

func matchAnyPattern(patterns []string, value string) bool {
	for _, p := range patterns {
		if matchPattern(p, value) {
			return true
		}
	}
	return false
}

func matchPattern(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "*" || pattern == value {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(value, strings.TrimSuffix(pattern, "*"))
	}
	return false
}

func matchTargetScope(scope, targetID string) bool {
	for _, part := range strings.Split(scope, ",") {
		if matchPattern(strings.TrimSpace(part), targetID) {
			return true
		}
	}
	return false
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
