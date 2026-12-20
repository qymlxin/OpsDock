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
	secrets ports.SecretStore
	authz   kernel.Authorizer
	audit   ports.AuditWriter
	drivers map[string]ports.SQLDriverExecutor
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
	return s.store.ListDataSources(ctx, p.WorkspaceID)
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

	// Sensitive column masking (DB-06)
	sensitive := map[string]bool{}
	for _, sc := range ds.SensitiveCols {
		sensitive[strings.ToLower(sc)] = true
	}
	var maskedCols []string
	maskedSeen := map[string]bool{}
	for _, row := range rows {
		for k := range row {
			if sensitive[strings.ToLower(k)] {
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
	return s.store.ListSQLTickets(ctx, p.WorkspaceID)
}
