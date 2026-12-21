package database

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements P1 Database Governance & SQL Workbench (DB-01..08).
type Service struct {
	mu      sync.RWMutex
	store   ports.P1Store
	iam     ports.EnterpriseIAMStore
	rbac    ports.RbacConsoleStore
	secrets ports.SecretStore
	authz   kernel.Authorizer
	audit   ports.AuditWriter
	drivers map[string]ports.SQLDriverExecutor
}

func (s *Service) SetIAMStores(iam ports.EnterpriseIAMStore, rbac ports.RbacConsoleStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.iam = iam
	s.rbac = rbac
}

func NewService(store ports.P1Store, sec ports.SecretStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{
		store:   store,
		secrets: sec,
		authz:   authz,
		audit:   audit,
		drivers: make(map[string]ports.SQLDriverExecutor),
	}
}

func (s *Service) RegisterDriver(d ports.SQLDriverExecutor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drivers[d.Engine()] = d
}

func (s *Service) Driver(engine string) (ports.SQLDriverExecutor, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.drivers[engine]
	return d, ok
}

// ClassifySQL identifies dialect risks, read-only status, and reversibility (DB-04, DB-08).
func ClassifySQL(sqlText string) (isReadOnly bool, riskLevel string, reversible bool, reason string) {
	upper := strings.ToUpper(strings.TrimSpace(sqlText))
	// Reject multi-statement smuggling in read-only or simple review
	trimmedNoTrail := strings.TrimRight(upper, "; \t\n\r")
	if strings.Contains(trimmedNoTrail, ";") {
		return false, "critical", false, "multiple SQL statements detected"
	}
	if strings.HasPrefix(upper, "SELECT ") || strings.HasPrefix(upper, "SHOW ") || strings.HasPrefix(upper, "EXPLAIN ") || strings.HasPrefix(upper, "WITH ") {
		if strings.Contains(upper, " INTO ") || strings.Contains(upper, " FOR UPDATE") {
			return false, "high", false, "write or locking SELECT forbidden in read-only mode"
		}
		return true, "low", true, "read-only query"
	}
	if strings.HasPrefix(upper, "DROP ") || strings.HasPrefix(upper, "TRUNCATE ") {
		return false, "critical", false, "destructive DDL/TRUNCATE (irreversible)"
	}
	if strings.HasPrefix(upper, "DELETE ") || strings.HasPrefix(upper, "UPDATE ") {
		if !strings.Contains(upper, " WHERE ") {
			return false, "critical", false, "DELETE/UPDATE without WHERE clause"
		}
		return false, "high", false, "scoped DML change"
	}
	if strings.HasPrefix(upper, "ALTER ") {
		return false, "high", false, "schema ALTER migration (check expand/contract compatibility)"
	}
	if strings.HasPrefix(upper, "INSERT ") || strings.HasPrefix(upper, "CREATE ") {
		return false, "medium", true, "additive SQL change"
	}
	return false, "high", false, "non-read-only SQL statement"
}

var tableRefRe = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+([a-zA-Z0-9_".]+)`)

func (s *Service) CreateDataSource(ctx context.Context, p kernel.Principal, ds ports.DataSource) (ports.DataSource, error) {
	if ds.WorkspaceID == "" {
		ds.WorkspaceID = p.WorkspaceID
	}
	if ds.ProjectID == "" {
		ds.ProjectID = "default"
	}
	if ds.ID == "" {
		ds.ID = "ds-" + uuid.NewString()[:8]
	}
	if !strings.HasPrefix(ds.DSNRef, "env:") && !strings.HasPrefix(ds.DSNRef, "file:") {
		return ports.DataSource{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "datasource dsnRef must use env: or file: secret reference")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: ds.WorkspaceID, ProjectID: ds.ProjectID, Action: "db.datasource.write", Resource: "datasource", ResourceID: ds.ID,
	}); err != nil {
		return ports.DataSource{}, err
	}
	ds.CreatedAt = time.Now().UTC()
	if err := s.store.CreateDataSource(ctx, ds); err != nil {
		return ports.DataSource{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: ds.WorkspaceID, ProjectID: ds.ProjectID, ActorID: p.ID,
		Action: "db.datasource.create", Resource: "datasource", ResourceID: ds.ID, Outcome: "ok",
	})
	return ds, nil
}

func (s *Service) ListDataSources(ctx context.Context, p kernel.Principal) ([]ports.DataSource, error) {
	all, err := s.store.ListDataSources(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.DataSource, 0, len(all))
	for _, ds := range all {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, Action: "db.query", Resource: "datasource", ResourceID: ds.ID,
		}); err == nil {
			out = append(out, ds)
		}
	}
	return out, nil
}

// QueryReadOnly enforces read-only SQL, table allowlist (DB-02), row limit (DB-03), sensitive column masking (DB-06), and audit (DB-07).
func (s *Service) QueryReadOnly(ctx context.Context, p kernel.Principal, dsID, sqlText string, maxRows int) (ports.SQLQueryResult, error) {
	ds, err := s.store.GetDataSource(ctx, p.WorkspaceID, dsID)
	if err != nil {
		return ports.SQLQueryResult{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, Action: "db.query", Resource: "datasource", ResourceID: ds.ID,
	}); err != nil {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ActorID: p.ID,
			Action: "db.query", Resource: "datasource", ResourceID: ds.ID, Outcome: "deny", Reason: err.Error(),
		})
		return ports.SQLQueryResult{}, err
	}
	if !ds.ReadOnlyAllowed {
		return ports.SQLQueryResult{}, kernel.NewError(kernel.ErrCodeForbidden, "read-only query disabled on this datasource")
	}
	isRO, risk, _, reason := ClassifySQL(sqlText)
	if !isRO {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ActorID: p.ID,
			Action: "db.query", Resource: "datasource", ResourceID: ds.ID, Outcome: "deny", Reason: "blocked non-read-only SQL: " + reason,
		})
		return ports.SQLQueryResult{}, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("read-only workbench blocked %s SQL: %s", risk, reason))
	}

	// Enforce table allowlist if configured (DB-02)
	if len(ds.AllowedTables) > 0 {
		allowed := map[string]bool{}
		for _, t := range ds.AllowedTables {
			allowed[strings.ToLower(t)] = true
		}
		for _, m := range tableRefRe.FindAllStringSubmatch(sqlText, -1) {
			tbl := strings.ToLower(strings.Trim(m[1], `"`))
			if !allowed[tbl] {
				return ports.SQLQueryResult{}, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("table %q not in allowedTables for datasource %s", tbl, ds.ID))
			}
		}
	}

	s.mu.RLock()
	drv, ok := s.drivers[ds.Engine]
	s.mu.RUnlock()
	if !ok {
		return ports.SQLQueryResult{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, fmt.Sprintf("datasource engine %q plugin not enabled", ds.Engine))
	}
	dsn, err := s.secrets.Resolve(ctx, ds.DSNRef)
	if err != nil {
		return ports.SQLQueryResult{}, err
	}
	if maxRows <= 0 || maxRows > 200 {
		maxRows = 100
	}
	cols, rows, trunc, err := drv.QueryReadOnly(ctx, dsn, sqlText, maxRows)
	if err != nil {
		return ports.SQLQueryResult{}, err
	}

	// Dynamic role-based SQL column masking (DB-06 + EnterpriseIAMStore FieldMaskPolicy)
	referencedTables := extractReferencedTables(sqlText)
	sensitive := map[string]bool{}
	for _, sc := range ds.SensitiveCols {
		sensitive[strings.ToLower(sc)] = true
	}
	maskPolicies := s.resolveFieldMaskPolicies(ctx, p)
	var maskedCols []string
	maskedSeen := map[string]bool{}
	for _, row := range rows {
		for k := range row {
			if shouldMaskColumn(k, referencedTables, sensitive, maskPolicies) {
				row[k] = "***MASKED***"
				if !maskedSeen[k] {
					maskedSeen[k] = true
					maskedCols = append(maskedCols, k)
				}
			}
		}
	}

	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ActorID: p.ID,
		Action: "db.query", Resource: "datasource", ResourceID: ds.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"rowCount":%d,"maskedCols":%d}`, len(rows), len(maskedCols)),
	})
	return ports.SQLQueryResult{Columns: cols, Rows: rows, RowCount: len(rows), MaskedCols: maskedCols, Truncated: trunc}, nil
}

// SubmitSQLTicket creates a reviewed SQL change ticket requiring approval before execution (DB-05).
func (s *Service) SubmitSQLTicket(ctx context.Context, p kernel.Principal, dsID, sqlText string) (ports.SQLTicket, error) {
	ds, err := s.store.GetDataSource(ctx, p.WorkspaceID, dsID)
	if err != nil {
		return ports.SQLTicket{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, Action: "db.ticket.submit", Resource: "sql_ticket", ResourceID: ds.ID,
	}); err != nil {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ActorID: p.ID,
			Action: "db.ticket.submit", Resource: "sql_ticket", ResourceID: ds.ID, Outcome: "deny", Reason: err.Error(),
		})
		return ports.SQLTicket{}, err
	}
	_, risk, rev, reason := ClassifySQL(sqlText)
	if risk == "critical" && strings.Contains(reason, "without WHERE") {
		return ports.SQLTicket{}, kernel.NewError(kernel.ErrCodeForbidden, "dangerous SQL rejected: "+reason)
	}
	now := time.Now().UTC()
	t := ports.SQLTicket{
		ID:            "sqlt-" + uuid.NewString()[:10],
		WorkspaceID:   p.WorkspaceID,
		ProjectID:     ds.ProjectID,
		DataSourceID:  ds.ID,
		SQLText:       sqlText,
		RiskLevel:     risk,
		Reversible:    rev,
		Status:        "pending_approval",
		ExecutionNote: reason,
		ApplicantID:   p.ID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.store.CreateSQLTicket(ctx, t); err != nil {
		return ports.SQLTicket{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ChangeID: t.ID, ActorID: p.ID,
		Action: "db.ticket.create", Resource: "sql_ticket", ResourceID: t.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"riskLevel":%q,"reversible":%v}`, risk, rev),
	})
	return t, nil
}

// ApproveAndExecuteSQLTicket enforces distinct approver (no self-approval) and executes the SQL change with full audit (DB-05, DB-07).
func (s *Service) ApproveAndExecuteSQLTicket(ctx context.Context, approver kernel.Principal, ticketID string) (ports.SQLTicket, error) {
	t, err := s.store.GetSQLTicket(ctx, approver.WorkspaceID, ticketID)
	if err != nil {
		return ports.SQLTicket{}, err
	}
	if t.ApplicantID == approver.ID {
		return ports.SQLTicket{}, kernel.NewError(kernel.ErrCodeForbidden, "SQL ticket applicant cannot self-approve")
	}
	if t.Status != "pending_approval" {
		return ports.SQLTicket{}, kernel.NewError(kernel.ErrCodeConflict, "SQL ticket is not pending approval")
	}
	ds, err := s.store.GetDataSource(ctx, approver.WorkspaceID, t.DataSourceID)
	if err != nil {
		return ports.SQLTicket{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: approver, WorkspaceID: approver.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, Action: "db.ticket.approve", Resource: "sql_ticket", ResourceID: t.ID,
	}); err != nil {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: approver.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ChangeID: t.ID, ActorID: approver.ID,
			Action: "db.ticket.approve", Resource: "sql_ticket", ResourceID: t.ID, Outcome: "deny", Reason: err.Error(),
		})
		return ports.SQLTicket{}, err
	}
	s.mu.RLock()
	drv, ok := s.drivers[ds.Engine]
	s.mu.RUnlock()
	if !ok {
		return ports.SQLTicket{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "datasource driver disabled")
	}
	dsn, err := s.secrets.Resolve(ctx, ds.DSNRef)
	if err != nil {
		return ports.SQLTicket{}, err
	}
	affected, err := drv.ExecChange(ctx, dsn, t.SQLText)
	if err != nil {
		_ = s.store.UpdateSQLTicket(ctx, approver.WorkspaceID, t.ID, "failed", 0, err.Error())
		return ports.SQLTicket{}, err
	}
	t.Status = "executed"
	t.AffectedRows = affected
	t.ExecutionNote = fmt.Sprintf("approved & executed by %s", approver.ID)
	_ = s.store.UpdateSQLTicket(ctx, approver.WorkspaceID, t.ID, t.Status, affected, t.ExecutionNote)
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: approver.WorkspaceID, ProjectID: ds.ProjectID, TargetID: ds.ID, ChangeID: t.ID, ActorID: approver.ID,
		Action: "db.ticket.execute", Resource: "sql_ticket", ResourceID: t.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"affectedRows":%d}`, affected),
	})
	return t, nil
}

func (s *Service) ListSQLTickets(ctx context.Context, p kernel.Principal) ([]ports.SQLTicket, error) {
	all, err := s.store.ListSQLTickets(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.SQLTicket, 0, len(all))
	for _, t := range all {
		if kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: t.ProjectID, TargetID: t.DataSourceID, Action: "db.query", Resource: "sql_ticket", ResourceID: t.ID,
		}) == nil || kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: t.ProjectID, TargetID: t.DataSourceID, Action: "db.ticket.submit", Resource: "sql_ticket", ResourceID: t.ID,
		}) == nil || kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: t.ProjectID, TargetID: t.DataSourceID, Action: "db.ticket.approve", Resource: "sql_ticket", ResourceID: t.ID,
		}) == nil {
			out = append(out, t)
		}
	}
	return out, nil
}

func extractReferencedTables(sqlText string) []string {
	matches := tableRefRe.FindAllStringSubmatch(sqlText, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		tbl := strings.ToLower(strings.Trim(m[1], `"`))
		if idx := strings.LastIndex(tbl, "."); idx >= 0 {
			tbl = tbl[idx+1:]
		}
		if tbl != "" && !seen[tbl] {
			seen[tbl] = true
			out = append(out, tbl)
		}
	}
	return out
}

func (s *Service) resolveFieldMaskPolicies(ctx context.Context, p kernel.Principal) []ports.FieldMaskPolicy {
	s.mu.RLock()
	iam := s.iam
	rbac := s.rbac
	s.mu.RUnlock()
	if iam == nil {
		return nil
	}
	policies, err := iam.ListFieldMaskPolicies(ctx, p.WorkspaceID)
	if err != nil || len(policies) == 0 {
		return nil
	}
	roles := map[string]bool{}
	for _, r := range p.Roles {
		if t := strings.ToLower(strings.TrimSpace(r)); t != "" {
			roles[t] = true
		}
	}
	if p.IsAdmin {
		roles["owner"] = true
		roles["admin"] = true
	}
	// Resolve workspace RBAC role bindings for direct principal and inherited nested IAM groups.
	subjects := map[string]bool{p.ID: true}
	if groups, err := iam.ListUserGroups(ctx, p.WorkspaceID, p.ID); err == nil {
		allGroups, _ := iam.ListIAMGroups(ctx, p.WorkspaceID)
		byID := make(map[string]ports.IAMGroup, len(allGroups))
		for _, g := range allGroups {
			byID[g.ID] = g
		}
		queue := append([]ports.IAMGroup(nil), groups...)
		seenG := map[string]bool{}
		for len(queue) > 0 {
			g := queue[0]
			queue = queue[1:]
			if seenG[g.ID] {
				continue
			}
			seenG[g.ID] = true
			subjects["group:"+g.Name] = true
			subjects["group:"+g.ID] = true
			if g.ParentGroupID != "" {
				if parent, ok := byID[g.ParentGroupID]; ok {
					queue = append(queue, parent)
				}
			}
		}
	}
	if rbac != nil {
		if bindings, err := rbac.ListRBACBindings(ctx, p.WorkspaceID); err == nil {
			for _, b := range bindings {
				if subjects[b.Subject] {
					rname := strings.ToLower(strings.TrimSpace(b.RoleID))
					if idx := strings.LastIndex(rname, ":"); idx >= 0 {
						rname = rname[idx+1:]
					}
					if rname != "" {
						roles[rname] = true
					}
				}
			}
		}
	}
	var matched []ports.FieldMaskPolicy
	for _, pol := range policies {
		rn := strings.ToLower(strings.TrimSpace(pol.RoleName))
		if rn == "*" || roles[rn] {
			matched = append(matched, pol)
		}
	}
	return matched
}

func matchSimplePattern(pattern, value string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	v := strings.ToLower(strings.TrimSpace(value))
	if p == "" || p == "*" {
		return true
	}
	if strings.HasSuffix(p, "*") && strings.HasPrefix(p, "*") && len(p) > 2 {
		return strings.Contains(v, p[1:len(p)-1])
	}
	if strings.HasSuffix(p, "*") {
		return strings.HasPrefix(v, strings.TrimSuffix(p, "*"))
	}
	if strings.HasPrefix(p, "*") {
		return strings.HasSuffix(v, strings.TrimPrefix(p, "*"))
	}
	return p == v
}

func shouldMaskColumn(col string, tables []string, baseSensitive map[string]bool, policies []ports.FieldMaskPolicy) bool {
	masked := baseSensitive[strings.ToLower(col)]
	hasMask := false
	hasUnmask := false
	for _, pol := range policies {
		if !matchSimplePattern(pol.ColumnPattern, col) {
			continue
		}
		tableHit := len(tables) == 0 || strings.TrimSpace(pol.TablePattern) == "" || strings.TrimSpace(pol.TablePattern) == "*"
		if !tableHit {
			for _, t := range tables {
				if matchSimplePattern(pol.TablePattern, t) {
					tableHit = true
					break
				}
			}
		}
		if !tableHit {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(pol.MaskMode)) {
		case "mask":
			hasMask = true
		case "unmask":
			hasUnmask = true
		}
	}
	if hasMask {
		return true
	}
	if hasUnmask {
		return false
	}
	return masked
}
