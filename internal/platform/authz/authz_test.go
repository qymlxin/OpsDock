package authz

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

type fakeAuthzStore struct {
	ports.Store
	rules     []ports.PolicyRule
	abacRules []ports.ABACRule
	groups    map[string][]ports.IAMGroup
	targets   map[string]ports.Target
	listCalls atomic.Int64
	rev       atomic.Uint64
}

func (f *fakeAuthzStore) PolicyRevision() uint64 { return f.rev.Load() }

func (f *fakeAuthzStore) ListPolicyRules(_ context.Context, ws string) ([]ports.PolicyRule, error) {
	f.listCalls.Add(1)
	var out []ports.PolicyRule
	for _, r := range f.rules {
		if r.WorkspaceID == ws {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeAuthzStore) GetTarget(_ context.Context, _ string, id string) (ports.Target, error) {
	if t, ok := f.targets[id]; ok {
		return t, nil
	}
	return ports.Target{}, kernel.NewError(kernel.ErrCodeNotFound, "not found")
}

// Implement EnterpriseIAMStore subset needed by authz.Engine
func (f *fakeAuthzStore) UpsertIAMUser(context.Context, ports.IAMUser) error                       { return nil }
func (f *fakeAuthzStore) ListIAMUsers(context.Context, string) ([]ports.IAMUser, error)            { return nil, nil }
func (f *fakeAuthzStore) SetIAMUserStatus(context.Context, string, string, string) error           { return nil }
func (f *fakeAuthzStore) UpsertIAMGroup(context.Context, ports.IAMGroup) error                     { return nil }
func (f *fakeAuthzStore) ListIAMGroups(context.Context, string) ([]ports.IAMGroup, error)          { return nil, nil }
func (f *fakeAuthzStore) AddIAMGroupMember(context.Context, ports.IAMGroupMember) error            { return nil }
func (f *fakeAuthzStore) RemoveIAMGroupMember(context.Context, string, string, string) error       { return nil }
func (f *fakeAuthzStore) ListIAMGroupMembers(context.Context, string, string) ([]ports.IAMGroupMember, error) {
	return nil, nil
}
func (f *fakeAuthzStore) ListUserGroups(_ context.Context, _ string, userID string) ([]ports.IAMGroup, error) {
	return f.groups[userID], nil
}
func (f *fakeAuthzStore) CreateIAMToken(context.Context, ports.IAMToken) error                  { return nil }
func (f *fakeAuthzStore) ListIAMTokens(context.Context, string) ([]ports.IAMToken, error)       { return nil, nil }
func (f *fakeAuthzStore) GetIAMTokenByHash(context.Context, string) (ports.IAMToken, error)     { return ports.IAMToken{}, nil }
func (f *fakeAuthzStore) RevokeIAMToken(context.Context, string, string, time.Time) error       { return nil }
func (f *fakeAuthzStore) UpsertABACRule(context.Context, ports.ABACRule) error                  { return nil }
func (f *fakeAuthzStore) ListABACRules(_ context.Context, _ string) ([]ports.ABACRule, error)   { return f.abacRules, nil }
func (f *fakeAuthzStore) DeleteABACRule(context.Context, string, string) error                  { return nil }
func (f *fakeAuthzStore) UpsertFieldMaskPolicy(context.Context, ports.FieldMaskPolicy) error    { return nil }
func (f *fakeAuthzStore) ListFieldMaskPolicies(context.Context, string) ([]ports.FieldMaskPolicy, error) {
	return nil, nil
}
func (f *fakeAuthzStore) DeleteFieldMaskPolicy(context.Context, string, string) error { return nil }
func (f *fakeAuthzStore) UpsertWorkspaceEditionOverride(context.Context, ports.WorkspaceEditionOverride) error {
	return nil
}
func (f *fakeAuthzStore) GetWorkspaceEditionOverride(context.Context, string) (ports.WorkspaceEditionOverride, error) {
	return ports.WorkspaceEditionOverride{}, nil
}
func (f *fakeAuthzStore) ListWorkspaceEditionOverrides(context.Context) ([]ports.WorkspaceEditionOverride, error) {
	return nil, nil
}
func (f *fakeAuthzStore) DeleteWorkspaceEditionOverride(context.Context, string) error { return nil }

func TestCachedCasbinABACGroupsAndPATScopes(t *testing.T) {
	ctx := context.Background()
	st := &fakeAuthzStore{
		rules: []ports.PolicyRule{
			{ID: "r1", WorkspaceID: "ws1", Subject: "group:eng-dept", ProjectID: "*", TargetID: "*", Action: "release.submit", Effect: "allow"},
		},
		abacRules: []ports.ABACRule{
			{ID: "abac-deny-prod", WorkspaceID: "ws1", Name: "deny-prod-submit", Subject: "group:pay-team", Effect: "deny", Action: "release.submit", Environment: "prod", IsProduction: "true"},
		},
		groups: map[string][]ports.IAMGroup{
			"alice": {
				{ID: "g-pay", Name: "pay-team"},
				{ID: "g-eng", Name: "eng-dept"},
			},
		},
		targets: map[string]ports.Target{
			"T-STG-1":  {ID: "T-STG-1", WorkspaceID: "ws1", Environment: "staging", IsProduction: false},
			"T-PROD-1": {ID: "T-PROD-1", WorkspaceID: "ws1", Environment: "prod", IsProduction: true},
		},
	}

	eng, err := NewEngine(st)
	if err != nil {
		t.Fatal(err)
	}
	alice := kernel.Principal{ID: "alice", WorkspaceID: "ws1"}

	// 1. Nested group inheritance allows staging release.submit
	dec, err := eng.Authorize(ctx, kernel.AuthzRequest{Principal: alice, WorkspaceID: "ws1", TargetID: "T-STG-1", Action: "release.submit"})
	if err != nil || !dec.Allowed {
		t.Fatalf("expected staging allow via nested group, got allowed=%v reason=%s err=%v", dec.Allowed, dec.Reason, err)
	}

	// 2. Second check hits workspace cache (zero extra DB policy reloads!)
	for i := 0; i < 10; i++ {
		dec, err = eng.Authorize(ctx, kernel.AuthzRequest{Principal: alice, WorkspaceID: "ws1", TargetID: "T-STG-1", Action: "release.submit"})
		if err != nil || !dec.Allowed {
			t.Fatalf("cached check failed: %v %s", err, dec.Reason)
		}
	}
	if calls := st.listCalls.Load(); calls != 1 {
		t.Fatalf("expected 1 DB ListPolicyRules call due to epoch caching, got %d", calls)
	}
	if stats := eng.Stats(); stats.Hits < 10 {
		t.Fatalf("expected >=10 cache hits, got %+v", stats)
	}

	// 3. ABAC explicit DENY on prod overrides inherited group ALLOW
	dec, err = eng.Authorize(ctx, kernel.AuthzRequest{Principal: alice, WorkspaceID: "ws1", TargetID: "T-PROD-1", Action: "release.submit"})
	if err != nil || dec.Allowed {
		t.Fatalf("expected ABAC explicit deny on prod target, got allowed=%v reason=%s", dec.Allowed, dec.Reason)
	}

	// 4. Scoped PAT restricts actions & target prefixes strictly
	pat := kernel.Principal{
		ID:               "alice",
		WorkspaceID:      "ws1",
		Source:           "pat",
		AllowedActions:   []string{"release.read"},
		AllowedTargetPfx: "T-STG-*",
	}
	dec, _ = eng.Authorize(ctx, kernel.AuthzRequest{Principal: pat, WorkspaceID: "ws1", TargetID: "T-STG-1", Action: "release.submit"})
	if dec.Allowed {
		t.Fatalf("expected PAT action scope to deny release.submit")
	}

	// 5. Store policy revision bump triggers instant 0ms cache invalidation
	st.rules = nil
	st.rev.Add(1)
	dec, _ = eng.Authorize(ctx, kernel.AuthzRequest{Principal: alice, WorkspaceID: "ws1", TargetID: "T-STG-1", Action: "release.submit"})
	if dec.Allowed {
		t.Fatalf("expected instant revocation after store revision bump, got allowed=true")
	}
	if calls := st.listCalls.Load(); calls != 2 {
		t.Fatalf("expected exactly 2 DB reloads after revocation, got %d", calls)
	}
}
