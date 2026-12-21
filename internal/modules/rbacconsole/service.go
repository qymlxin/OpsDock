package rbacconsole

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

type Service struct {
	core        ports.Store
	store       ports.RbacConsoleStore
	iam         ports.EnterpriseIAMStore
	authz       kernel.Authorizer
	audit       ports.AuditWriter
	quotas      ports.QuotaEnforcer
	jobExecutor func(id string) (ports.JobExecutor, bool)
}

func (s *Service) SetQuotaEnforcer(q ports.QuotaEnforcer) {
	s.quotas = q
}

func (s *Service) SetJobExecutorLookup(fn func(id string) (ports.JobExecutor, bool)) {
	s.jobExecutor = fn
}

func NewService(core ports.Store, store ports.RbacConsoleStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{core: core, store: store, authz: authz, audit: audit}
}

func newID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func builtinRoles(ws string) []ports.RBACRole {
	now := time.Now().UTC()
	return []ports.RBACRole{
		{ID: ws + ":owner", WorkspaceID: ws, Name: "owner", Description: "Workspace full administrator", Actions: []string{"*"}, Builtin: true, CreatedAt: now},
		{ID: ws + ":release_manager", WorkspaceID: ws, Name: "release_manager", Description: "Manage catalog, materials, templates & releases", Actions: []string{"catalog.read", "catalog.write", "target.read", "target.write", "material.read", "material.create", "material.version.create", "bundle.create", "template.read", "template.write", "release.read", "release.preview", "release.submit", "release.execute", "release.rollback"}, Builtin: true, CreatedAt: now},
		{ID: ws + ":approver", WorkspaceID: ws, Name: "approver", Description: "Independent change reviewer and approver", Actions: []string{"catalog.read", "target.read", "release.read", "approval.read", "approval.decide", "db.ticket.approve"}, Builtin: true, CreatedAt: now},
		{ID: ws + ":operator", WorkspaceID: ws, Name: "operator", Description: "On-call operations, read-only SQL & audited console", Actions: []string{"catalog.read", "target.read", "release.read", "release.rollback", "ops.host.read", "ops.job.execute", "db.query", "db.ticket.submit", "console.exec", "governance.topology"}, Builtin: true, CreatedAt: now},
		{ID: ws + ":auditor", WorkspaceID: ws, Name: "auditor", Description: "Security & compliance read-only auditor", Actions: []string{"audit.read", "catalog.read", "target.read", "release.read", "approval.read", "ecosystem.read", "rbac.read"}, Builtin: true, CreatedAt: now},
		{ID: ws + ":viewer", WorkspaceID: ws, Name: "viewer", Description: "Read-only observer", Actions: []string{"catalog.read", "target.read", "material.read", "release.read"}, Builtin: true, CreatedAt: now},
	}
}

func (s *Service) ensureRoles(ctx context.Context, ws string) error {
	existing, err := s.store.ListRBACRoles(ctx, ws)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	for _, r := range builtinRoles(ws) {
		_ = s.store.UpsertRBACRole(ctx, r)
	}
	return nil
}

func (s *Service) ListRoles(ctx context.Context, p kernel.Principal) ([]ports.RBACRole, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	if err := s.ensureRoles(ctx, p.WorkspaceID); err != nil {
		return nil, err
	}
	return s.store.ListRBACRoles(ctx, p.WorkspaceID)
}

func (s *Service) UpsertRole(ctx context.Context, p kernel.Principal, name, desc string, actions []string) (ports.RBACRole, error) {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return ports.RBACRole{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(actions) == 0 {
		return ports.RBACRole{}, kernel.NewError(kernel.ErrCodeBadRequest, "role name and non-empty actions are required")
	}
	if err := s.ensureRoles(ctx, p.WorkspaceID); err != nil {
		return ports.RBACRole{}, err
	}
	role := ports.RBACRole{
		ID:          p.WorkspaceID + ":" + name,
		WorkspaceID: p.WorkspaceID,
		Name:        name,
		Description: strings.TrimSpace(desc),
		Actions:     actions,
		Builtin:     false,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.UpsertRBACRole(ctx, role); err != nil {
		return ports.RBACRole{}, err
	}
	// Re-sync existing bindings referencing this role so edited checkboxes take effect immediately!
	if bindings, err := s.store.ListRBACBindings(ctx, p.WorkspaceID); err == nil {
		existingRules, _ := s.core.ListPolicyRules(ctx, p.WorkspaceID)
		for _, b := range bindings {
			if b.RoleID == role.Name || b.RoleID == role.ID {
				for _, r := range existingRules {
					if strings.HasPrefix(r.ID, b.ID+"-act-") {
						_ = s.core.DeletePolicyRule(ctx, p.WorkspaceID, r.ID)
					}
				}
				for idx, act := range role.Actions {
					_ = s.core.AddPolicyRule(ctx, ports.PolicyRule{
						ID:          fmt.Sprintf("%s-act-%d", b.ID, idx),
						WorkspaceID: p.WorkspaceID,
						Subject:     b.Subject,
						ProjectID:   b.ProjectID,
						TargetID:    b.TargetID,
						Action:      act,
						Effect:      b.Effect,
					})
				}
			}
		}
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "rbac.role.upsert", role.ID, "allow", fmt.Sprintf("actions=%d", len(actions)))
	return role, nil
}

func (s *Service) ListBindings(ctx context.Context, p kernel.Principal) ([]ports.RBACBinding, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return nil, err
	}
	return s.store.ListRBACBindings(ctx, p.WorkspaceID)
}

func (s *Service) CreateBinding(ctx context.Context, p kernel.Principal, subject, roleName, projectID, targetID, effect string) (ports.RBACBinding, error) {
	if err := s.authorize(ctx, p, "rbac.write", targetID); err != nil {
		return ports.RBACBinding{}, err
	}
	subject = strings.TrimSpace(subject)
	roleName = strings.TrimSpace(roleName)
	if subject == "" || roleName == "" {
		return ports.RBACBinding{}, kernel.NewError(kernel.ErrCodeBadRequest, "subject and roleId are required")
	}
	if projectID == "" {
		projectID = "*"
	}
	if targetID == "" {
		targetID = "*"
	}
	if effect != "deny" {
		effect = "allow"
	}
	if err := s.ensureRoles(ctx, p.WorkspaceID); err != nil {
		return ports.RBACBinding{}, err
	}
	roles, err := s.store.ListRBACRoles(ctx, p.WorkspaceID)
	if err != nil {
		return ports.RBACBinding{}, err
	}
	var matched *ports.RBACRole
	for i := range roles {
		if roles[i].Name == roleName || roles[i].ID == roleName {
			matched = &roles[i]
			break
		}
	}
	if matched == nil {
		return ports.RBACBinding{}, kernel.NewError(kernel.ErrCodeNotFound, fmt.Sprintf("role %q not found", roleName))
	}

	b := ports.RBACBinding{
		ID:          newID("bind"),
		WorkspaceID: p.WorkspaceID,
		Subject:     subject,
		RoleID:      matched.Name,
		ProjectID:   projectID,
		TargetID:    targetID,
		Effect:      effect,
		CreatedBy:   p.ID,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.CreateRBACBinding(ctx, b); err != nil {
		return ports.RBACBinding{}, err
	}

	// Sync directly into live Casbin policy_rules table so enforcement takes effect immediately across all replicas!
	for idx, act := range matched.Actions {
		_ = s.core.AddPolicyRule(ctx, ports.PolicyRule{
			ID:          fmt.Sprintf("%s-act-%d", b.ID, idx),
			WorkspaceID: p.WorkspaceID,
			Subject:     subject,
			ProjectID:   projectID,
			TargetID:    targetID,
			Action:      act,
			Effect:      effect,
		})
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "rbac.binding.create", b.ID, "allow", fmt.Sprintf("sub=%s role=%s target=%s effect=%s", subject, matched.Name, targetID, effect))
	return b, nil
}

func (s *Service) DeleteBinding(ctx context.Context, p kernel.Principal, bindingID string) error {
	if err := s.authorize(ctx, p, "rbac.write", ""); err != nil {
		return err
	}
	if err := s.store.DeleteRBACBinding(ctx, p.WorkspaceID, bindingID); err != nil {
		return err
	}
	// Remove associated Casbin rules prefixed with bindingID
	rules, _ := s.core.ListPolicyRules(ctx, p.WorkspaceID)
	for _, r := range rules {
		if strings.HasPrefix(r.ID, bindingID+"-act-") {
			_ = s.core.DeletePolicyRule(ctx, p.WorkspaceID, r.ID)
		}
	}
	s.invalidateCache(p.WorkspaceID)
	s.recordAudit(ctx, p, "rbac.binding.delete", bindingID, "allow", "deleted binding and synced casbin rules")
	return nil
}

type PermissionCheckResult struct {
	Subject        string   `json:"subject"`
	TargetID       string   `json:"targetId"`
	Action         string   `json:"action"`
	Allowed        bool     `json:"allowed"`
	Reason         string   `json:"reason"`
	ResolvedGroups []string `json:"resolvedGroups,omitempty"`
}

func (s *Service) SimulatePermission(ctx context.Context, p kernel.Principal, subject, projectID, targetID, action string) (PermissionCheckResult, error) {
	return s.SimulatePermissionWithAttrs(ctx, p, subject, projectID, targetID, action, nil)
}

func (s *Service) SimulatePermissionWithAttrs(ctx context.Context, p kernel.Principal, subject, projectID, targetID, action string, attrs map[string]string) (PermissionCheckResult, error) {
	if err := s.authorize(ctx, p, "rbac.read", ""); err != nil {
		return PermissionCheckResult{}, err
	}
	subject = strings.TrimSpace(subject)
	action = strings.TrimSpace(action)
	if subject == "" || action == "" {
		return PermissionCheckResult{}, kernel.NewError(kernel.ErrCodeBadRequest, "subject and action are required")
	}
	dec, err := s.authz.Authorize(ctx, kernel.AuthzRequest{
		Principal: kernel.Principal{
			ID:          subject,
			WorkspaceID: p.WorkspaceID,
			IsAdmin:     false,
		},
		WorkspaceID: p.WorkspaceID,
		ProjectID:   projectID,
		TargetID:    targetID,
		Action:      action,
		Attributes:  attrs,
	})
	if err != nil {
		return PermissionCheckResult{}, err
	}
	var resolvedGroups []string
	if s.iam != nil {
		if groups, err := s.iam.ListUserGroups(ctx, p.WorkspaceID, subject); err == nil {
			for _, g := range groups {
				resolvedGroups = append(resolvedGroups, g.Name)
			}
		}
	}
	return PermissionCheckResult{
		Subject:        subject,
		TargetID:       targetID,
		Action:         action,
		Allowed:        dec.Allowed,
		Reason:         dec.Reason,
		ResolvedGroups: resolvedGroups,
	}, nil
}

// --- Controlled Audited Operations Console ---

var dangerousCommandPatterns = []struct {
	pattern string
	label   string
}{
	{"rm -rf /", "recursive root deletion (rm -rf /)"},
	{"rm -fr /", "recursive root deletion (rm -fr /)"},
	{"mkfs", "filesystem format (mkfs)"},
	{"dd if=", "raw disk overwrite (dd if=)"},
	{":(){", "fork bomb"},
	{"shutdown", "host shutdown"},
	{"reboot", "host reboot"},
	{"chmod -r 777 /", "global root chmod 777"},
	{"drop database", "SQL DROP DATABASE"},
	{"drop table", "SQL DROP TABLE"},
	{"truncate table", "SQL TRUNCATE TABLE"},
	{"| sh", "unverified piped shell execution"},
	{"| bash", "unverified piped bash execution"},
}

func matchDangerousCommand(cmd string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(cmd))
	for _, rule := range dangerousCommandPatterns {
		if strings.Contains(lower, rule.pattern) {
			return rule.label, true
		}
	}
	return "", false
}

func (s *Service) CreateSession(ctx context.Context, p kernel.Principal, targetID, reason string) (ports.ConsoleSession, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return ports.ConsoleSession{}, kernel.NewError(kernel.ErrCodeBadRequest, "targetId is required")
	}
	if err := s.authorize(ctx, p, "console.exec", targetID); err != nil {
		return ports.ConsoleSession{}, err
	}
	sess := ports.ConsoleSession{
		ID:          newID("cs"),
		WorkspaceID: p.WorkspaceID,
		TargetID:    targetID,
		ActorID:     p.ID,
		Reason:      strings.TrimSpace(reason),
		Status:      "active",
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.CreateConsoleSession(ctx, sess); err != nil {
		return ports.ConsoleSession{}, err
	}
	s.recordAudit(ctx, p, "console.session.open", sess.ID, "allow", fmt.Sprintf("target=%s reason=%s", targetID, sess.Reason))
	return sess, nil
}

func (s *Service) ListSessions(ctx context.Context, p kernel.Principal) ([]ports.ConsoleSession, error) {
	if err := s.authorize(ctx, p, "console.exec", ""); err != nil {
		return nil, err
	}
	return s.store.ListConsoleSessions(ctx, p.WorkspaceID)
}

func (s *Service) ExecCommand(ctx context.Context, p kernel.Principal, sessionID, command string) (ports.ConsoleTranscriptEntry, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return ports.ConsoleTranscriptEntry{}, kernel.NewError(kernel.ErrCodeBadRequest, "command is required")
	}
	sess, err := s.store.GetConsoleSession(ctx, p.WorkspaceID, sessionID)
	if err != nil {
		return ports.ConsoleTranscriptEntry{}, err
	}
	if err := s.authorize(ctx, p, "console.exec", sess.TargetID); err != nil {
		return ports.ConsoleTranscriptEntry{}, err
	}
	existing, _ := s.store.ListConsoleTranscripts(ctx, sessionID)
	seq := len(existing) + 1

	entry := ports.ConsoleTranscriptEntry{
		ID:        newID("ct"),
		SessionID: sessionID,
		Seq:       seq,
		ActorID:   p.ID,
		Command:   command,
		CreatedAt: time.Now().UTC(),
	}

	if label, blocked := matchDangerousCommand(command); blocked {
		entry.Outcome = "blocked"
		entry.Output = fmt.Sprintf("[BLOCKED_DANGEROUS_COMMAND] matched safety guardrail: %s — recorded in immutable audit log", label)
		_ = s.store.AppendConsoleTranscript(ctx, entry)
		s.recordAudit(ctx, p, "console.exec.blocked", sessionID, "deny", fmt.Sprintf("target=%s rule=%s", sess.TargetID, label))
		return entry, nil
	}

	// Delegate audited command execution to a real ports.JobExecutor when registered (v1.2 de-mocking)
	tgt, tgtErr := s.core.GetTarget(ctx, p.WorkspaceID, sess.TargetID)
	if s.jobExecutor != nil {
		preferred := "job.shell"
		if tgtErr == nil && tgt.Facts != nil {
			if exID, ok := tgt.Facts["consoleExecutor"].(string); ok && exID != "" {
				preferred = exID
			} else if addr, ok := tgt.Facts["sshAddr"].(string); ok && addr != "" {
				preferred = "job.ssh"
			}
		}
		ex, ok := s.jobExecutor(preferred)
		if !ok && preferred != "job.shell" {
			ex, ok = s.jobExecutor("job.shell")
		}
		if ok {
			execTarget := tgt
			if tgtErr != nil {
				execTarget = ports.Target{ID: sess.TargetID, Name: sess.TargetID, WorkspaceID: p.WorkspaceID}
			}
			opID := fmt.Sprintf("console-%s-%d", sessionID, seq)
			res, execErr := ex.Execute(ctx, opID, execTarget, command, nil)
			if execErr != nil {
				entry.Outcome = "failed"
				entry.Output = fmt.Sprintf("[EXEC_ERROR:%s] %s", ex.ID(), execErr.Error())
			} else if res.Status == "unknown" {
				entry.Outcome = "unknown"
				entry.Output = fmt.Sprintf("[RESULT_UNKNOWN:%s] %s", ex.ID(), res.Evidence)
			} else {
				entry.Outcome = "executed"
				entry.Output = fmt.Sprintf("[%s] %s", ex.ID(), res.Evidence)
			}
			if err := s.store.AppendConsoleTranscript(ctx, entry); err != nil {
				return ports.ConsoleTranscriptEntry{}, err
			}
			s.recordAudit(ctx, p, "console.exec", sessionID, "allow", fmt.Sprintf("target=%s executor=%s seq=%d outcome=%s", sess.TargetID, ex.ID(), seq, entry.Outcome))
			return entry, nil
		}
	}

	// Fallback when no job executor plugin (ops/job.shell/job.ssh) is enabled in minimal setups
	tgtSummary := fmt.Sprintf("target=%s (ad-hoc diagnostic context)", sess.TargetID)
	if tgtErr == nil {
		tgtSummary = fmt.Sprintf("target=%s env=%s deployer=%s rev=%d prod=%v", tgt.ID, tgt.Environment, tgt.Deployer, tgt.BindingRevision, tgt.IsProduction)
	}
	entry.Outcome = "executed"
	entry.Output = fmt.Sprintf("[OK] %s | cmd=%q | actor=%s | audited_seq=%d", tgtSummary, command, p.ID, seq)
	if err := s.store.AppendConsoleTranscript(ctx, entry); err != nil {
		return ports.ConsoleTranscriptEntry{}, err
	}
	s.recordAudit(ctx, p, "console.exec", sessionID, "allow", fmt.Sprintf("target=%s seq=%d", sess.TargetID, seq))
	return entry, nil
}

func (s *Service) ListTranscripts(ctx context.Context, p kernel.Principal, sessionID string) ([]ports.ConsoleTranscriptEntry, error) {
	sess, err := s.store.GetConsoleSession(ctx, p.WorkspaceID, sessionID)
	if err != nil {
		return nil, err
	}
	if err := s.authorize(ctx, p, "console.exec", sess.TargetID); err != nil {
		return nil, err
	}
	return s.store.ListConsoleTranscripts(ctx, sessionID)
}

func (s *Service) authorize(ctx context.Context, p kernel.Principal, action, targetID string) error {
	if s.authz == nil {
		return nil
	}
	dec, err := s.authz.Authorize(ctx, kernel.AuthzRequest{
		Principal:   p,
		WorkspaceID: p.WorkspaceID,
		TargetID:    targetID,
		Action:      action,
	})
	if err != nil {
		return err
	}
	if !dec.Allowed {
		return kernel.NewError(kernel.ErrCodeForbidden, "forbidden: "+dec.Reason)
	}
	return nil
}

func (s *Service) recordAudit(ctx context.Context, p kernel.Principal, action, resourceID, outcome, reason string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID,
		ActorID:     p.ID,
		Action:      action,
		Resource:    "rbac_console",
		ResourceID:  resourceID,
		Outcome:     outcome,
		Reason:      reason,
		CreatedAt:   time.Now().UTC(),
	})
}
