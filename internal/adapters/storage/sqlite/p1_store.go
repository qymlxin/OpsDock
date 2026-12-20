package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

var _ ports.P1Store = (*Store)(nil)

func (s *Store) CreateHost(ctx context.Context, h ports.Host) error {
	if h.CreatedAt.IsZero() {
		h.CreatedAt = time.Now().UTC()
	}
	if h.SSHPort <= 0 {
		h.SSHPort = 22
	}
	if h.Status == "" {
		h.Status = "online"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO hosts(id, workspace_id, project_id, name, address, ssh_port, network_zone, os, arch, labels_json, status, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		h.ID, h.WorkspaceID, h.ProjectID, h.Name, h.Address, h.SSHPort, h.NetworkZone, h.OS, h.Arch, mustJSON(h.Labels), h.Status, ts(h.CreatedAt))
	return mapConflict(err, "host already exists")
}

func (s *Store) ListHosts(ctx context.Context, workspaceID string) ([]ports.Host, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, name, address, ssh_port, network_zone, os, arch, labels_json, status, created_at FROM hosts WHERE workspace_id=? ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Host{}
	for rows.Next() {
		var h ports.Host
		var lj, ca string
		if err := rows.Scan(&h.ID, &h.WorkspaceID, &h.ProjectID, &h.Name, &h.Address, &h.SSHPort, &h.NetworkZone, &h.OS, &h.Arch, &lj, &h.Status, &ca); err != nil {
			return nil, err
		}
		h.Labels = map[string]string{}
		_ = json.Unmarshal([]byte(lj), &h.Labels)
		h.CreatedAt = parseTS(ca)
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) CreateJobTemplate(ctx context.Context, jt ports.JobTemplate) error {
	if jt.CreatedAt.IsZero() {
		jt.CreatedAt = time.Now().UTC()
	}
	if jt.Version <= 0 {
		jt.Version = 1
	}
	if jt.TimeoutSec <= 0 {
		jt.TimeoutSec = 60
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO job_templates(workspace_id, id, version, project_id, name, executor, script_body, timeout_sec, idempotent, digest, created_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		jt.WorkspaceID, jt.ID, jt.Version, jt.ProjectID, jt.Name, jt.Executor, jt.ScriptBody, jt.TimeoutSec, boolToInt(jt.Idempotent), jt.Digest, jt.CreatedBy, ts(jt.CreatedAt))
	return mapConflict(err, "job template version already exists")
}

func (s *Store) GetJobTemplate(ctx context.Context, workspaceID, id string, version int) (ports.JobTemplate, error) {
	var jt ports.JobTemplate
	var idemp int
	var ca string
	var err error
	if version > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, version, project_id, name, executor, script_body, timeout_sec, idempotent, digest, created_by, created_at
			FROM job_templates WHERE workspace_id=? AND id=? AND version=?`, workspaceID, id, version).Scan(
			&jt.WorkspaceID, &jt.ID, &jt.Version, &jt.ProjectID, &jt.Name, &jt.Executor, &jt.ScriptBody, &jt.TimeoutSec, &idemp, &jt.Digest, &jt.CreatedBy, &ca)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, version, project_id, name, executor, script_body, timeout_sec, idempotent, digest, created_by, created_at
			FROM job_templates WHERE workspace_id=? AND id=? ORDER BY version DESC LIMIT 1`, workspaceID, id).Scan(
			&jt.WorkspaceID, &jt.ID, &jt.Version, &jt.ProjectID, &jt.Name, &jt.Executor, &jt.ScriptBody, &jt.TimeoutSec, &idemp, &jt.Digest, &jt.CreatedBy, &ca)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return jt, kernel.NewError(kernel.ErrCodeNotFound, "job template not found")
	}
	jt.Idempotent = idemp != 0
	jt.CreatedAt = parseTS(ca)
	return jt, err
}

func (s *Store) ListJobTemplates(ctx context.Context, workspaceID string) ([]ports.JobTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, version, project_id, name, executor, script_body, timeout_sec, idempotent, digest, created_by, created_at
		FROM job_templates WHERE workspace_id=? ORDER BY id, version DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.JobTemplate{}
	for rows.Next() {
		var jt ports.JobTemplate
		var idemp int
		var ca string
		if err := rows.Scan(&jt.WorkspaceID, &jt.ID, &jt.Version, &jt.ProjectID, &jt.Name, &jt.Executor, &jt.ScriptBody, &jt.TimeoutSec, &idemp, &jt.Digest, &jt.CreatedBy, &ca); err != nil {
			return nil, err
		}
		jt.Idempotent = idemp != 0
		jt.CreatedAt = parseTS(ca)
		out = append(out, jt)
	}
	return out, rows.Err()
}

func (s *Store) CreateJobRun(ctx context.Context, jr ports.JobRun) error {
	now := time.Now().UTC()
	if jr.CreatedAt.IsZero() {
		jr.CreatedAt = now
	}
	if jr.UpdatedAt.IsZero() {
		jr.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO job_runs(id, workspace_id, project_id, template_id, template_version, operation_id, target_hosts_json, params_json, status, output_summary, actor_id, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		jr.ID, jr.WorkspaceID, jr.ProjectID, jr.TemplateID, jr.TemplateVersion, jr.OperationID, mustJSON(jr.TargetHosts), jr.ParamsJSON, jr.Status, jr.OutputSummary, jr.ActorID, ts(jr.CreatedAt), ts(jr.UpdatedAt))
	return mapConflict(err, "job run already exists")
}

func (s *Store) UpdateJobRun(ctx context.Context, workspaceID, id, status, output string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE job_runs SET status=?, output_summary=?, updated_at=? WHERE workspace_id=? AND id=?`,
		status, output, ts(time.Now().UTC()), workspaceID, id)
	return err
}

func (s *Store) ListJobRuns(ctx context.Context, workspaceID string) ([]ports.JobRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, template_id, template_version, operation_id, target_hosts_json, params_json, status, output_summary, actor_id, created_at, updated_at
		FROM job_runs WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.JobRun{}
	for rows.Next() {
		var jr ports.JobRun
		var hj, ca, ua string
		if err := rows.Scan(&jr.ID, &jr.WorkspaceID, &jr.ProjectID, &jr.TemplateID, &jr.TemplateVersion, &jr.OperationID, &hj, &jr.ParamsJSON, &jr.Status, &jr.OutputSummary, &jr.ActorID, &ca, &ua); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(hj), &jr.TargetHosts)
		jr.CreatedAt = parseTS(ca)
		jr.UpdatedAt = parseTS(ua)
		out = append(out, jr)
	}
	return out, rows.Err()
}

func (s *Store) CreateDataSource(ctx context.Context, ds ports.DataSource) error {
	if ds.CreatedAt.IsZero() {
		ds.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO datasources(id, workspace_id, project_id, name, engine, dsn_ref, read_only_allowed, allowed_tables_json, sensitive_cols_json, environment, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		ds.ID, ds.WorkspaceID, ds.ProjectID, ds.Name, ds.Engine, ds.DSNRef, boolToInt(ds.ReadOnlyAllowed), mustJSON(ds.AllowedTables), mustJSON(ds.SensitiveCols), ds.Environment, ts(ds.CreatedAt))
	return mapConflict(err, "datasource already exists")
}

func (s *Store) GetDataSource(ctx context.Context, workspaceID, id string) (ports.DataSource, error) {
	var ds ports.DataSource
	var ro int
	var atJSON, scJSON, ca string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, name, engine, dsn_ref, read_only_allowed, allowed_tables_json, sensitive_cols_json, environment, created_at
		FROM datasources WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(
		&ds.ID, &ds.WorkspaceID, &ds.ProjectID, &ds.Name, &ds.Engine, &ds.DSNRef, &ro, &atJSON, &scJSON, &ds.Environment, &ca)
	if errors.Is(err, sql.ErrNoRows) {
		return ds, kernel.NewError(kernel.ErrCodeNotFound, "datasource not found")
	}
	ds.ReadOnlyAllowed = ro != 0
	_ = json.Unmarshal([]byte(atJSON), &ds.AllowedTables)
	_ = json.Unmarshal([]byte(scJSON), &ds.SensitiveCols)
	ds.CreatedAt = parseTS(ca)
	return ds, err
}

func (s *Store) ListDataSources(ctx context.Context, workspaceID string) ([]ports.DataSource, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, name, engine, dsn_ref, read_only_allowed, allowed_tables_json, sensitive_cols_json, environment, created_at
		FROM datasources WHERE workspace_id=? ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DataSource{}
	for rows.Next() {
		var ds ports.DataSource
		var ro int
		var atJSON, scJSON, ca string
		if err := rows.Scan(&ds.ID, &ds.WorkspaceID, &ds.ProjectID, &ds.Name, &ds.Engine, &ds.DSNRef, &ro, &atJSON, &scJSON, &ds.Environment, &ca); err != nil {
			return nil, err
		}
		ds.ReadOnlyAllowed = ro != 0
		_ = json.Unmarshal([]byte(atJSON), &ds.AllowedTables)
		_ = json.Unmarshal([]byte(scJSON), &ds.SensitiveCols)
		ds.CreatedAt = parseTS(ca)
		out = append(out, ds)
	}
	return out, rows.Err()
}

func (s *Store) CreateSQLTicket(ctx context.Context, t ports.SQLTicket) error {
	now := time.Now().UTC()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	if t.UpdatedAt.IsZero() {
		t.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sql_tickets(id, workspace_id, project_id, datasource_id, sql_text, risk_level, reversible, approval_id, status, affected_rows, execution_note, applicant_id, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.WorkspaceID, t.ProjectID, t.DataSourceID, t.SQLText, t.RiskLevel, boolToInt(t.Reversible), t.ApprovalID, t.Status, t.AffectedRows, t.ExecutionNote, t.ApplicantID, ts(t.CreatedAt), ts(t.UpdatedAt))
	return mapConflict(err, "sql ticket already exists")
}

func (s *Store) GetSQLTicket(ctx context.Context, workspaceID, id string) (ports.SQLTicket, error) {
	var t ports.SQLTicket
	var rev int
	var ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, datasource_id, sql_text, risk_level, reversible, approval_id, status, affected_rows, execution_note, applicant_id, created_at, updated_at
		FROM sql_tickets WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(
		&t.ID, &t.WorkspaceID, &t.ProjectID, &t.DataSourceID, &t.SQLText, &t.RiskLevel, &rev, &t.ApprovalID, &t.Status, &t.AffectedRows, &t.ExecutionNote, &t.ApplicantID, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return t, kernel.NewError(kernel.ErrCodeNotFound, "sql ticket not found")
	}
	t.Reversible = rev != 0
	t.CreatedAt = parseTS(ca)
	t.UpdatedAt = parseTS(ua)
	return t, err
}

func (s *Store) UpdateSQLTicket(ctx context.Context, workspaceID, id, status string, affected int64, note string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sql_tickets SET status=?, affected_rows=?, execution_note=?, updated_at=? WHERE workspace_id=? AND id=?`,
		status, affected, note, ts(time.Now().UTC()), workspaceID, id)
	return err
}

func (s *Store) ListSQLTickets(ctx context.Context, workspaceID string) ([]ports.SQLTicket, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, datasource_id, sql_text, risk_level, reversible, approval_id, status, affected_rows, execution_note, applicant_id, created_at, updated_at
		FROM sql_tickets WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.SQLTicket{}
	for rows.Next() {
		var t ports.SQLTicket
		var rev int
		var ca, ua string
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.ProjectID, &t.DataSourceID, &t.SQLText, &t.RiskLevel, &rev, &t.ApprovalID, &t.Status, &t.AffectedRows, &t.ExecutionNote, &t.ApplicantID, &ca, &ua); err != nil {
			return nil, err
		}
		t.Reversible = rev != 0
		t.CreatedAt = parseTS(ca)
		t.UpdatedAt = parseTS(ua)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateTempGrant(ctx context.Context, g ports.TempGrant) error {
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO temp_grants(id, workspace_id, project_id, principal_id, target_id, action, reason, is_emergency, review_needed, policy_rule_id, status, expires_at, granted_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		g.ID, g.WorkspaceID, g.ProjectID, g.PrincipalID, g.TargetID, g.Action, g.Reason, boolToInt(g.IsEmergency), boolToInt(g.ReviewNeeded), g.PolicyRuleID, g.Status, ts(g.ExpiresAt), g.GrantedBy, ts(g.CreatedAt))
	return mapConflict(err, "temp grant already exists")
}

func (s *Store) ListTempGrants(ctx context.Context, workspaceID string) ([]ports.TempGrant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, principal_id, target_id, action, reason, is_emergency, review_needed, policy_rule_id, status, expires_at, granted_by, created_at
		FROM temp_grants WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.TempGrant{}
	for rows.Next() {
		var g ports.TempGrant
		var em, rn int
		var ea, ca string
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.ProjectID, &g.PrincipalID, &g.TargetID, &g.Action, &g.Reason, &em, &rn, &g.PolicyRuleID, &g.Status, &ea, &g.GrantedBy, &ca); err != nil {
			return nil, err
		}
		g.IsEmergency = em != 0
		g.ReviewNeeded = rn != 0
		g.ExpiresAt = parseTS(ea)
		g.CreatedAt = parseTS(ca)
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTempGrantStatus(ctx context.Context, workspaceID, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE temp_grants SET status=? WHERE workspace_id=? AND id=?`, status, workspaceID, id)
	return err
}

func (s *Store) CreateGatewayDomain(ctx context.Context, d ports.GatewayDomain) error {
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO gateway_domains(id, workspace_id, project_id, domain, tls_mode, cert_expires_at, dns_provider, created_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		d.ID, d.WorkspaceID, d.ProjectID, d.Domain, d.TLSMode, ts(d.CertExpiresAt), d.DNSProvider, ts(d.CreatedAt))
	return mapConflict(err, "domain already exists")
}

func (s *Store) ListGatewayDomains(ctx context.Context, workspaceID string) ([]ports.GatewayDomain, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, domain, tls_mode, cert_expires_at, dns_provider, created_at FROM gateway_domains WHERE workspace_id=? ORDER BY domain`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GatewayDomain{}
	for rows.Next() {
		var d ports.GatewayDomain
		var ce, ca string
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.ProjectID, &d.Domain, &d.TLSMode, &ce, &d.DNSProvider, &ca); err != nil {
			return nil, err
		}
		d.CertExpiresAt = parseTS(ce)
		d.CreatedAt = parseTS(ca)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CreateGatewayRoute(ctx context.Context, r ports.GatewayRoute) error {
	if r.UpdatedAt.IsZero() {
		r.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO gateway_routes(id, workspace_id, project_id, domain_id, path_prefix, upstream_svc, canary_weight, canary_svc, status, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.WorkspaceID, r.ProjectID, r.DomainID, r.PathPrefix, r.UpstreamSvc, r.CanaryWeight, r.CanarySvc, r.Status, ts(r.UpdatedAt))
	return mapConflict(err, "route already exists")
}

func (s *Store) ListGatewayRoutes(ctx context.Context, workspaceID string) ([]ports.GatewayRoute, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, domain_id, path_prefix, upstream_svc, canary_weight, canary_svc, status, updated_at FROM gateway_routes WHERE workspace_id=? ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GatewayRoute{}
	for rows.Next() {
		var r ports.GatewayRoute
		var ua string
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.ProjectID, &r.DomainID, &r.PathPrefix, &r.UpstreamSvc, &r.CanaryWeight, &r.CanarySvc, &r.Status, &ua); err != nil {
			return nil, err
		}
		r.UpdatedAt = parseTS(ua)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateCIPipeline(ctx context.Context, p ports.CIPipeline) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO ci_pipelines(id, workspace_id, project_id, name, repo_url, build_command, output_type, retention_max, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		p.ID, p.WorkspaceID, p.ProjectID, p.Name, p.RepoURL, p.BuildCommand, p.OutputType, p.RetentionMax, ts(p.CreatedAt))
	return mapConflict(err, "pipeline already exists")
}

func (s *Store) ListCIPipelines(ctx context.Context, workspaceID string) ([]ports.CIPipeline, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, name, repo_url, build_command, output_type, retention_max, created_at FROM ci_pipelines WHERE workspace_id=? ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CIPipeline{}
	for rows.Next() {
		var p ports.CIPipeline
		var ca string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.ProjectID, &p.Name, &p.RepoURL, &p.BuildCommand, &p.OutputType, &p.RetentionMax, &ca); err != nil {
			return nil, err
		}
		p.CreatedAt = parseTS(ca)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateCIRun(ctx context.Context, r ports.CIRun) error {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO ci_runs(id, workspace_id, pipeline_id, commit_sha, status, artifact_digest, sbom_verified, log_summary, triggered_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.WorkspaceID, r.PipelineID, r.CommitSHA, r.Status, r.ArtifactDigest, boolToInt(r.SBOMVerified), r.LogSummary, r.TriggeredBy, ts(r.CreatedAt))
	return mapConflict(err, "ci run already exists")
}

func (s *Store) ListCIRuns(ctx context.Context, workspaceID, pipelineID string) ([]ports.CIRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, pipeline_id, commit_sha, status, artifact_digest, sbom_verified, log_summary, triggered_by, created_at
		FROM ci_runs WHERE workspace_id=? AND (?='' OR pipeline_id=?) ORDER BY created_at DESC`, workspaceID, pipelineID, pipelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CIRun{}
	for rows.Next() {
		var r ports.CIRun
		var sb int
		var ca string
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.PipelineID, &r.CommitSHA, &r.Status, &r.ArtifactDigest, &sb, &r.LogSummary, &r.TriggeredBy, &ca); err != nil {
			return nil, err
		}
		r.SBOMVerified = sb != 0
		r.CreatedAt = parseTS(ca)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateChangeWindow(ctx context.Context, cw ports.ChangeWindow) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO change_windows(id, workspace_id, name, kind, environment, starts_at, ends_at, reason) VALUES(?,?,?,?,?,?,?,?)`,
		cw.ID, cw.WorkspaceID, cw.Name, cw.Kind, cw.Environment, ts(cw.StartsAt), ts(cw.EndsAt), cw.Reason)
	return mapConflict(err, "change window already exists")
}

func (s *Store) ListChangeWindows(ctx context.Context, workspaceID string) ([]ports.ChangeWindow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, name, kind, environment, starts_at, ends_at, reason FROM change_windows WHERE workspace_id=? ORDER BY starts_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ChangeWindow{}
	for rows.Next() {
		var cw ports.ChangeWindow
		var sa, ea string
		if err := rows.Scan(&cw.ID, &cw.WorkspaceID, &cw.Name, &cw.Kind, &cw.Environment, &sa, &ea, &cw.Reason); err != nil {
			return nil, err
		}
		cw.StartsAt = parseTS(sa)
		cw.EndsAt = parseTS(ea)
		out = append(out, cw)
	}
	return out, rows.Err()
}
