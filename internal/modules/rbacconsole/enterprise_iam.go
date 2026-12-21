package rbacconsole

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// ActionGroup organizes permission keys for the visual checkbox role matrix.
type ActionGroup struct {
	ID      string   `json:"id"`
	TitleZh string   `json:"titleZh"`
	TitleEn string   `json:"titleEn"`
	Actions []string `json:"actions"`
}

func ActionCatalog() []ActionGroup {
	return []ActionGroup{
		{
			ID: "catalog", TitleZh: "目录、目标与物料", TitleEn: "Catalog, Targets & Materials",
			Actions: []string{"catalog.read", "catalog.write", "target.read", "target.write", "material.read", "material.create", "material.version.create", "bundle.create", "template.read", "template.write"},
		},
		{
			ID: "releases", TitleZh: "发布与多级审批", TitleEn: "Releases & Approvals",
			Actions: []string{"release.read", "release.preview", "release.submit", "release.execute", "release.rollback", "approval.read", "approval.decide"},
		},
		{
			ID: "ops", TitleZh: "主机、数据库与网关", TitleEn: "Hosts, Database & Gateway",
			Actions: []string{"ops.host.read", "ops.job.execute", "db.query", "db.ticket.submit", "gateway.write", "console.exec"},
		},
		{
			ID: "governance", TitleZh: "治理、可观测与生态", TitleEn: "Governance, Insights & Ecosystem",
			Actions: []string{"governance.topology", "insights.read", "cloudops.read", "edgeauto.read", "ecosystem.read", "audit.read"},
		},
		{
			ID: "iam", TitleZh: "企业 IAM、版本与系统管理", TitleEn: "Enterprise IAM, Editions & Admin",
			Actions: []string{"rbac.read", "rbac.write", "iam.manage", "admin.edition.read", "admin.edition.write"},
		},
	}
}

func (s *Service) SetIAMStore(iam ports.EnterpriseIAMStore) {
	s.iam = iam
}

func (s *Service) invalidateCache(ws string) {
	if inv, ok := s.authz.(kernel.AuthzCacheInvalidator); ok {
		inv.InvalidateWorkspace(ws)
	}
}

func (s *Service) requireIAMStore() error {
	if s.iam == nil {
		return kernel.NewError(kernel.ErrCodeUnavailable, "enterprise IAM store not configured")
	}
	return nil
}

// --- Users ---

func (s *Service) ListUsers(ctx context.Context, p kernel.Principal) ([]ports.IAMUser, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.requireIAMStore(); err != nil {
		return nil, err
	}
	return s.iam.ListIAMUsers(ctx, p.WorkspaceID)
}

func (s *Service) UpsertUser(ctx context.Context, p kernel.Principal, username, email, displayName, source string) (ports.IAMUser, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return ports.IAMUser{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return ports.IAMUser{}, err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return ports.IAMUser{}, kernel.NewError(kernel.ErrCodeBadRequest, "username is required")
	}
	if displayName == "" {
		displayName = username
	}
	if source == "" {
		source = "local"
	}
	u := ports.IAMUser{
		ID:             p.WorkspaceID + ":user:" + username,
		WorkspaceID:    p.WorkspaceID,
		Username:       username,
		Email:          strings.TrimSpace(email),
		DisplayName:    strings.TrimSpace(displayName),
		Status:         "active",
		ExternalSource: source,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.iam.UpsertIAMUser(ctx, u); err != nil {
		return ports.IAMUser{}, err
	}
	s.recordAudit(ctx, p, "iam.user.upsert", u.ID, "allow", fmt.Sprintf("user=%s source=%s", username, source))
	return u, nil
}

func (s *Service) SetUserStatus(ctx context.Context, p kernel.Principal, userID, status string) error {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return err
	}
	if err := s.requireIAMStore(); err != nil {
		return err
	}
	if status != "active" && status != "disabled" {
		return kernel.NewError(kernel.ErrCodeBadRequest, "status must be active or disabled")
	}
	if err := s.iam.SetIAMUserStatus(ctx, p.WorkspaceID, userID, status); err != nil {
		return err
	}
	s.recordAudit(ctx, p, "iam.user.status", userID, "allow", "status="+status)
	return nil
}

// --- Hierarchical Groups ---

func (s *Service) ListGroups(ctx context.Context, p kernel.Principal) ([]ports.IAMGroup, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.requireIAMStore(); err != nil {
		return nil, err
	}
	return s.iam.ListIAMGroups(ctx, p.WorkspaceID)
}

func (s *Service) UpsertGroup(ctx context.Context, p kernel.Principal, name, parentGroupID, description, externalID string) (ports.IAMGroup, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return ports.IAMGroup{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return ports.IAMGroup{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return ports.IAMGroup{}, kernel.NewError(kernel.ErrCodeBadRequest, "group name is required")
	}
	g := ports.IAMGroup{
		ID:            p.WorkspaceID + ":group:" + name,
		WorkspaceID:   p.WorkspaceID,
		Name:          name,
		ParentGroupID: strings.TrimSpace(parentGroupID),
		Description:   strings.TrimSpace(description),
		ExternalID:    strings.TrimSpace(externalID),
		CreatedAt:     time.Now().UTC(),
	}
	if err := s.iam.UpsertIAMGroup(ctx, g); err != nil {
		return ports.IAMGroup{}, err
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "iam.group.upsert", g.ID, "allow", fmt.Sprintf("name=%s parent=%s", name, g.ParentGroupID))
	return g, nil
}

func (s *Service) AddGroupMember(ctx context.Context, p kernel.Principal, groupID, userID string) (ports.IAMGroupMember, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return ports.IAMGroupMember{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return ports.IAMGroupMember{}, err
	}
	groupID = strings.TrimSpace(groupID)
	userID = strings.TrimSpace(userID)
	if groupID == "" || userID == "" {
		return ports.IAMGroupMember{}, kernel.NewError(kernel.ErrCodeBadRequest, "groupId and userId are required")
	}
	m := ports.IAMGroupMember{
		GroupID:     groupID,
		WorkspaceID: p.WorkspaceID,
		UserID:      userID,
		AddedAt:     time.Now().UTC(),
	}
	if err := s.iam.AddIAMGroupMember(ctx, m); err != nil {
		return ports.IAMGroupMember{}, err
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "iam.group.member.add", groupID, "allow", "user="+userID)
	return m, nil
}

func (s *Service) RemoveGroupMember(ctx context.Context, p kernel.Principal, groupID, userID string) error {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return err
	}
	if err := s.requireIAMStore(); err != nil {
		return err
	}
	if err := s.iam.RemoveIAMGroupMember(ctx, p.WorkspaceID, groupID, userID); err != nil {
		return err
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "iam.group.member.remove", groupID, "allow", "user="+userID)
	return nil
}

func (s *Service) ListGroupMembers(ctx context.Context, p kernel.Principal, groupID string) ([]ports.IAMGroupMember, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.requireIAMStore(); err != nil {
		return nil, err
	}
	return s.iam.ListIAMGroupMembers(ctx, p.WorkspaceID, groupID)
}

// --- Scoped PAT & Service Accounts ---

type MintedToken struct {
	Token     ports.IAMToken `json:"token"`
	Plaintext string         `json:"plaintext"` // Returned ONCE on creation; only SHA-256 hash is persisted.
}

func (s *Service) ListTokens(ctx context.Context, p kernel.Principal) ([]ports.IAMToken, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.requireIAMStore(); err != nil {
		return nil, err
	}
	return s.iam.ListIAMTokens(ctx, p.WorkspaceID)
}

func (s *Service) MintToken(ctx context.Context, p kernel.Principal, name, principalID, tokenType string, allowedActions []string, targetScope string, ttlHours int) (MintedToken, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return MintedToken{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return MintedToken{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return MintedToken{}, kernel.NewError(kernel.ErrCodeBadRequest, "token name is required")
	}
	if principalID == "" {
		principalID = p.ID
	}
	if tokenType != "service_account" {
		tokenType = "pat"
	}
	if len(allowedActions) == 0 {
		return MintedToken{}, kernel.NewError(kernel.ErrCodeBadRequest, "at least one allowedAction is required for scoped token")
	}
	if targetScope == "" {
		targetScope = "*"
	}
	if ttlHours <= 0 {
		ttlHours = 24 * 30 // 30 days default
	}
	if ttlHours > 24*365 {
		ttlHours = 24 * 365
	}

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return MintedToken{}, err
	}
	plain := "opd_pat_" + hex.EncodeToString(raw)
	sum := sha256.Sum256([]byte(plain))
	now := time.Now().UTC()

	tok := ports.IAMToken{
		ID:             newID("pat"),
		WorkspaceID:    p.WorkspaceID,
		Name:           name,
		PrincipalID:    strings.TrimSpace(principalID),
		TokenType:      tokenType,
		TokenPrefix:    plain[:14] + "...",
		TokenHash:      hex.EncodeToString(sum[:]),
		AllowedActions: allowedActions,
		TargetScope:    strings.TrimSpace(targetScope),
		ExpiresAt:      now.Add(time.Duration(ttlHours) * time.Hour),
		CreatedBy:      p.ID,
		CreatedAt:      now,
	}
	if err := s.iam.CreateIAMToken(ctx, tok); err != nil {
		return MintedToken{}, err
	}
	s.recordAudit(ctx, p, "iam.token.mint", tok.ID, "allow", fmt.Sprintf("name=%s principal=%s actions=%d scope=%s", tok.Name, tok.PrincipalID, len(allowedActions), tok.TargetScope))
	return MintedToken{Token: tok, Plaintext: plain}, nil
}

func (s *Service) RevokeToken(ctx context.Context, p kernel.Principal, tokenID string) error {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return err
	}
	if err := s.requireIAMStore(); err != nil {
		return err
	}
	if err := s.iam.RevokeIAMToken(ctx, p.WorkspaceID, tokenID, time.Now().UTC()); err != nil {
		return err
	}
	s.recordAudit(ctx, p, "iam.token.revoke", tokenID, "allow", "revoked immediately")
	return nil
}

// --- ABAC Attribute Rules ---

func (s *Service) ListABACRules(ctx context.Context, p kernel.Principal) ([]ports.ABACRule, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.requireIAMStore(); err != nil {
		return nil, err
	}
	return s.iam.ListABACRules(ctx, p.WorkspaceID)
}

func (s *Service) UpsertABACRule(ctx context.Context, p kernel.Principal, rule ports.ABACRule) (ports.ABACRule, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return ports.ABACRule{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return ports.ABACRule{}, err
	}
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Subject = strings.TrimSpace(rule.Subject)
	rule.Action = strings.TrimSpace(rule.Action)
	if rule.Name == "" || rule.Subject == "" || rule.Action == "" {
		return ports.ABACRule{}, kernel.NewError(kernel.ErrCodeBadRequest, "name, subject, and action are required")
	}
	if rule.ID == "" {
		rule.ID = newID("abac")
	}
	if rule.Effect != "deny" {
		rule.Effect = "allow"
	}
	if rule.Environment == "" {
		rule.Environment = "*"
	}
	if rule.IsProduction == "" {
		rule.IsProduction = "any"
	}
	if rule.Tier == "" {
		rule.Tier = "*"
	}
	if rule.Owner == "" {
		rule.Owner = "*"
	}
	rule.WorkspaceID = p.WorkspaceID
	rule.CreatedBy = p.ID
	rule.CreatedAt = time.Now().UTC()

	if err := s.iam.UpsertABACRule(ctx, rule); err != nil {
		return ports.ABACRule{}, err
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "iam.abac.upsert", rule.ID, "allow", fmt.Sprintf("name=%s sub=%s eff=%s env=%s prod=%s", rule.Name, rule.Subject, rule.Effect, rule.Environment, rule.IsProduction))
	return rule, nil
}

func (s *Service) DeleteABACRule(ctx context.Context, p kernel.Principal, ruleID string) error {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return err
	}
	if err := s.requireIAMStore(); err != nil {
		return err
	}
	if err := s.iam.DeleteABACRule(ctx, p.WorkspaceID, ruleID); err != nil {
		return err
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "iam.abac.delete", ruleID, "allow", "deleted abac rule")
	return nil
}

// --- Enterprise Directory Sync (LDAP / SAML 2.0 / Feishu / DingTalk) ---

type DirectoryGroupMapping struct {
	ExternalGroup string   `json:"externalGroup"`
	OpsDockGroup  string   `json:"opsdockGroup"`
	ParentGroup   string   `json:"parentGroup,omitempty"`
	RoleName      string   `json:"roleName"`
	TargetScope   string   `json:"targetScope,omitempty"`
	Members       []string `json:"members,omitempty"`
}

type DirectorySyncRequest struct {
	Provider string                  `json:"provider"` // ldap | saml | feishu | dingtalk
	Mappings []DirectoryGroupMapping `json:"mappings"`
}

type DirectorySyncDiff struct {
	Provider      string   `json:"provider"`
	DryRun        bool     `json:"dryRun"`
	GroupsCreated int      `json:"groupsCreated"`
	UsersSynced   int      `json:"usersSynced"`
	BindingsAdded int      `json:"bindingsAdded"`
	Changes       []string `json:"changes"`
}

func (s *Service) SyncDirectory(ctx context.Context, p kernel.Principal, req DirectorySyncRequest, dryRun bool) (DirectorySyncDiff, error) {
	perm := "rbac.read"
	if !dryRun {
		perm = "rbac.write"
	}
	if err := s.authorize(ctx, p, perm, ""); err != nil {
		return DirectorySyncDiff{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return DirectorySyncDiff{}, err
	}
	prov := strings.ToLower(strings.TrimSpace(req.Provider))
	if prov == "" {
		prov = "ldap"
	}
	if len(req.Mappings) == 0 {
		return DirectorySyncDiff{}, kernel.NewError(kernel.ErrCodeBadRequest, "at least one directory group mapping is required")
	}
	diff := DirectorySyncDiff{
		Provider: prov,
		DryRun:   dryRun,
		Changes:  []string{},
	}
	for _, m := range req.Mappings {
		grpName := strings.TrimSpace(m.OpsDockGroup)
		if grpName == "" {
			continue
		}
		targetScope := strings.TrimSpace(m.TargetScope)
		if targetScope == "" {
			targetScope = "*"
		}
		diff.GroupsCreated++
		diff.Changes = append(diff.Changes, fmt.Sprintf("+ group:%s (external=%s, parent=%s)", grpName, m.ExternalGroup, m.ParentGroup))
		if !dryRun {
			_, _ = s.UpsertGroup(ctx, p, grpName, m.ParentGroup, fmt.Sprintf("Synced from %s (%s)", prov, m.ExternalGroup), m.ExternalGroup)
		}
		for _, member := range m.Members {
			member = strings.TrimSpace(member)
			if member == "" {
				continue
			}
			diff.UsersSynced++
			diff.Changes = append(diff.Changes, fmt.Sprintf("+ member:%s -> group:%s", member, grpName))
			if !dryRun {
				_, _ = s.UpsertUser(ctx, p, member, "", member, prov)
				_, _ = s.AddGroupMember(ctx, p, p.WorkspaceID+":group:"+grpName, member)
			}
		}
		if strings.TrimSpace(m.RoleName) != "" {
			diff.BindingsAdded++
			diff.Changes = append(diff.Changes, fmt.Sprintf("+ bind group:%s -> role:%s (target=%s)", grpName, m.RoleName, targetScope))
			if !dryRun {
				_, _ = s.CreateBinding(ctx, p, "group:"+grpName, m.RoleName, "*", targetScope, "allow")
			}
		}
	}
	if !dryRun {
		s.invalidateCache(p.WorkspaceID)
		s.recordAudit(ctx, p, "iam.directory.sync", prov, "allow", fmt.Sprintf("groups=%d users=%d bindings=%d", diff.GroupsCreated, diff.UsersSynced, diff.BindingsAdded))
	}
	return diff, nil
}

// --- Role-Based SQL Field Masking Policies ---

func (s *Service) ListFieldMaskPolicies(ctx context.Context, p kernel.Principal) ([]ports.FieldMaskPolicy, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.requireIAMStore(); err != nil {
		return nil, err
	}
	return s.iam.ListFieldMaskPolicies(ctx, p.WorkspaceID)
}

func (s *Service) UpsertFieldMaskPolicy(ctx context.Context, p kernel.Principal, pol ports.FieldMaskPolicy) (ports.FieldMaskPolicy, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return ports.FieldMaskPolicy{}, err
	}
	if err := s.requireIAMStore(); err != nil {
		return ports.FieldMaskPolicy{}, err
	}
	pol.RoleName = strings.TrimSpace(pol.RoleName)
	pol.ColumnPattern = strings.TrimSpace(pol.ColumnPattern)
	if pol.RoleName == "" || pol.ColumnPattern == "" {
		return ports.FieldMaskPolicy{}, kernel.NewError(kernel.ErrCodeBadRequest, "roleName and columnPattern are required")
	}
	if pol.ID == "" {
		pol.ID = newID("mask")
	}
	if pol.TablePattern == "" {
		pol.TablePattern = "*"
	}
	if pol.MaskMode != "unmask" {
		pol.MaskMode = "mask"
	}
	pol.WorkspaceID = p.WorkspaceID
	pol.UpdatedBy = p.ID
	pol.UpdatedAt = time.Now().UTC()
	if err := s.iam.UpsertFieldMaskPolicy(ctx, pol); err != nil {
		return ports.FieldMaskPolicy{}, err
	}
	s.recordAudit(ctx, p, "iam.mask.upsert", pol.ID, "allow", fmt.Sprintf("role=%s table=%s col=%s mode=%s", pol.RoleName, pol.TablePattern, pol.ColumnPattern, pol.MaskMode))
	return pol, nil
}

func (s *Service) DeleteFieldMaskPolicy(ctx context.Context, p kernel.Principal, id string) error {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return err
	}
	if err := s.requireIAMStore(); err != nil {
		return err
	}
	if err := s.iam.DeleteFieldMaskPolicy(ctx, p.WorkspaceID, id); err != nil {
		return err
	}
	s.recordAudit(ctx, p, "iam.mask.delete", id, "allow", "deleted field mask policy")
	return nil
}
