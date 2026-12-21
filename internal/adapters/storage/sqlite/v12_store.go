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

// --- TempGrantReaperStore & ScheduledJobStoreExtension ---

func (s *Store) ListActiveTempGrants(ctx context.Context) ([]ports.TempGrant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,principal_id,target_id,action,reason,is_emergency,review_needed,policy_rule_id,status,expires_at,granted_by,created_at
		 FROM temp_grants WHERE status='active' ORDER BY expires_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.TempGrant{}
	for rows.Next() {
		var g ports.TempGrant
		var isE, rev int
		var exp, cr string
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.ProjectID, &g.PrincipalID, &g.TargetID, &g.Action, &g.Reason, &isE, &rev, &g.PolicyRuleID, &g.Status, &exp, &g.GrantedBy, &cr); err != nil {
			return nil, err
		}
		g.IsEmergency = isE != 0
		g.ReviewNeeded = rev != 0
		g.ExpiresAt = parseTS(exp)
		g.CreatedAt = parseTS(cr)
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) ListAllScheduledJobs(ctx context.Context) ([]ports.ScheduledJob, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,name,cron_expr,timezone,template_id,dangerous,missed_policy,status,updated_at
		 FROM scheduled_jobs ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ScheduledJob{}
	for rows.Next() {
		var x ports.ScheduledJob
		var d int
		var upd string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Name, &x.CronExpr, &x.Timezone, &x.TemplateID, &d, &x.MissedPolicy, &x.Status, &upd); err != nil {
			return nil, err
		}
		x.Dangerous = d != 0
		x.UpdatedAt = parseTS(upd)
		out = append(out, x)
	}
	return out, rows.Err()
}

// --- QuotaStore ---

func (s *Store) UpsertResourceQuota(ctx context.Context, q ports.ResourceQuota) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.UpdatedAt.IsZero() {
		q.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO resource_quotas(id,workspace_id,scope_type,scope_id,resource,limit_value,reason,updated_by,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(workspace_id,scope_type,scope_id,resource) DO UPDATE SET
		   limit_value=excluded.limit_value,reason=excluded.reason,updated_by=excluded.updated_by,updated_at=excluded.updated_at`,
		q.ID, q.WorkspaceID, q.ScopeType, q.ScopeID, q.Resource, q.LimitValue, q.Reason, q.UpdatedBy, ts(q.UpdatedAt),
	)
	return err
}

func (s *Store) ListResourceQuotas(ctx context.Context, workspaceID string) ([]ports.ResourceQuota, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,scope_type,scope_id,resource,limit_value,reason,updated_by,updated_at
		 FROM resource_quotas WHERE workspace_id=? ORDER BY scope_type,scope_id,resource`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ResourceQuota{}
	for rows.Next() {
		var q ports.ResourceQuota
		var upd string
		if err := rows.Scan(&q.ID, &q.WorkspaceID, &q.ScopeType, &q.ScopeID, &q.Resource, &q.LimitValue, &q.Reason, &q.UpdatedBy, &upd); err != nil {
			return nil, err
		}
		q.UpdatedAt = parseTS(upd)
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) DeleteResourceQuota(ctx context.Context, workspaceID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM resource_quotas WHERE workspace_id=? AND id=?`, workspaceID, id)
	return err
}

func (s *Store) CountTargetsInWorkspace(ctx context.Context, workspaceID string) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM targets WHERE workspace_id=?`, workspaceID).Scan(&n)
	return n, err
}

func (s *Store) CountUsersInWorkspace(ctx context.Context, workspaceID string) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM iam_users WHERE workspace_id=? AND status='active'`, workspaceID).Scan(&n)
	return n, err
}

func (s *Store) CountActiveJobRuns(ctx context.Context, workspaceID, projectID, principalID string) (int64, error) {
	q := `SELECT COUNT(1) FROM job_runs WHERE workspace_id=? AND status IN ('queued','running')`
	args := []any{workspaceID}
	if projectID != "" {
		q += ` AND project_id=?`
		args = append(args, projectID)
	}
	if principalID != "" {
		q += ` AND actor_id=?`
		args = append(args, principalID)
	}
	var n int64
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

func (s *Store) CountActiveReleases(ctx context.Context, workspaceID, projectID, principalID string) (int64, error) {
	q := `SELECT COUNT(1) FROM releases WHERE workspace_id=? AND status IN ('queued','running','pending_approval','scheduled')`
	args := []any{workspaceID}
	if projectID != "" {
		q += ` AND project_id=?`
		args = append(args, projectID)
	}
	if principalID != "" {
		q += ` AND created_by=?`
		args = append(args, principalID)
	}
	var n int64
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

// --- GPUStore ---

func (s *Store) UpsertGPUDevice(ctx context.Context, d ports.GPUDevice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = time.Now().UTC()
	}
	if d.HealthStatus == "" {
		d.HealthStatus = "healthy"
	}
	if d.CollectorSource == "" {
		d.CollectorSource = "sandbox"
	}
	lbl, _ := json.Marshal(d.Labels)
	if len(lbl) == 0 || string(lbl) == "null" {
		lbl = []byte("{}")
	}
	cord := 0
	if d.Cordoned {
		cord = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_devices(id,workspace_id,node_name,uuid,model,vram_mib,cuda_version,mig_profile,collector_source,health_status,cordoned,cordon_reason,labels_json,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(workspace_id,uuid) DO UPDATE SET
		   node_name=excluded.node_name,model=excluded.model,vram_mib=excluded.vram_mib,cuda_version=excluded.cuda_version,
		   mig_profile=excluded.mig_profile,collector_source=excluded.collector_source,health_status=excluded.health_status,
		   cordoned=excluded.cordoned,cordon_reason=excluded.cordon_reason,labels_json=excluded.labels_json,updated_at=excluded.updated_at`,
		d.ID, d.WorkspaceID, d.NodeName, d.UUID, d.Model, d.VRAMMiB, d.CUDAVersion, d.MIGProfile, d.CollectorSource, d.HealthStatus, cord, d.CordonReason, string(lbl), ts(d.UpdatedAt),
	)
	return err
}

func (s *Store) ListGPUDevices(ctx context.Context, workspaceID string) ([]ports.GPUDevice, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,node_name,uuid,model,vram_mib,cuda_version,mig_profile,collector_source,health_status,cordoned,cordon_reason,labels_json,updated_at
		 FROM gpu_devices WHERE workspace_id=? ORDER BY node_name,uuid`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPUDevice{}
	for rows.Next() {
		var d ports.GPUDevice
		var cord int
		var lbl, upd string
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.NodeName, &d.UUID, &d.Model, &d.VRAMMiB, &d.CUDAVersion, &d.MIGProfile, &d.CollectorSource, &d.HealthStatus, &cord, &d.CordonReason, &lbl, &upd); err != nil {
			return nil, err
		}
		d.Cordoned = cord != 0
		_ = json.Unmarshal([]byte(lbl), &d.Labels)
		d.UpdatedAt = parseTS(upd)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SetGPUDeviceCordon(ctx context.Context, workspaceID, uuid string, cordoned bool, reason, healthStatus string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cord := 0
	if cordoned {
		cord = 1
	}
	if healthStatus == "" {
		if cordoned {
			healthStatus = "faulty"
		} else {
			healthStatus = "healthy"
		}
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE gpu_devices SET cordoned=?,cordon_reason=?,health_status=?,updated_at=? WHERE workspace_id=? AND uuid=?`,
		cord, reason, healthStatus, ts(time.Now().UTC()), workspaceID, uuid,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return kernel.NewError(kernel.ErrCodeNotFound, "gpu device not found")
	}
	return nil
}

func (s *Store) UpsertGPUQuota(ctx context.Context, q ports.GPUQuota) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.UpdatedAt.IsZero() {
		q.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_quotas(id,workspace_id,scope_type,scope_id,max_cards,max_vram_mib,max_mig_slices,updated_by,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(workspace_id,scope_type,scope_id) DO UPDATE SET
		   max_cards=excluded.max_cards,max_vram_mib=excluded.max_vram_mib,max_mig_slices=excluded.max_mig_slices,
		   updated_by=excluded.updated_by,updated_at=excluded.updated_at`,
		q.ID, q.WorkspaceID, q.ScopeType, q.ScopeID, q.MaxCards, q.MaxVRAMMiB, q.MaxMIGSlices, q.UpdatedBy, ts(q.UpdatedAt),
	)
	return err
}

func (s *Store) ListGPUQuotas(ctx context.Context, workspaceID string) ([]ports.GPUQuota, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,scope_type,scope_id,max_cards,max_vram_mib,max_mig_slices,updated_by,updated_at
		 FROM gpu_quotas WHERE workspace_id=? ORDER BY scope_type,scope_id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPUQuota{}
	for rows.Next() {
		var q ports.GPUQuota
		var upd string
		if err := rows.Scan(&q.ID, &q.WorkspaceID, &q.ScopeType, &q.ScopeID, &q.MaxCards, &q.MaxVRAMMiB, &q.MaxMIGSlices, &q.UpdatedBy, &upd); err != nil {
			return nil, err
		}
		q.UpdatedAt = parseTS(upd)
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) CreateGPULease(ctx context.Context, l ports.GPULease) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if l.CreatedAt.IsZero() {
		l.CreatedAt = now
	}
	if l.UpdatedAt.IsZero() {
		l.UpdatedAt = now
	}
	if l.Status == "" {
		l.Status = "active"
	}
	devJSON, _ := json.Marshal(l.DeviceIDs)
	if len(devJSON) == 0 || string(devJSON) == "null" {
		devJSON = []byte("[]")
	}
	prot := 0
	if l.PreemptionProtected {
		prot = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_leases(id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		l.ID, l.WorkspaceID, l.ProjectID, l.PrincipalID, string(devJSON), l.Cards, l.VRAMMiB, l.MIGProfile, l.MIGSlices, l.Priority, prot, l.Status, l.Reason, ts(l.ExpiresAt), ts(l.CreatedAt), ts(l.UpdatedAt),
	)
	return err
}

func scanGPULeaseRow(scan func(dest ...any) error) (ports.GPULease, error) {
	var l ports.GPULease
	var devJSON, exp, cr, upd string
	var prot int
	if err := scan(&l.ID, &l.WorkspaceID, &l.ProjectID, &l.PrincipalID, &devJSON, &l.Cards, &l.VRAMMiB, &l.MIGProfile, &l.MIGSlices, &l.Priority, &prot, &l.Status, &l.Reason, &exp, &cr, &upd); err != nil {
		return l, err
	}
	l.PreemptionProtected = prot != 0
	_ = json.Unmarshal([]byte(devJSON), &l.DeviceIDs)
	if l.DeviceIDs == nil {
		l.DeviceIDs = []string{}
	}
	l.ExpiresAt = parseTS(exp)
	l.CreatedAt = parseTS(cr)
	l.UpdatedAt = parseTS(upd)
	return l, nil
}

func (s *Store) GetGPULease(ctx context.Context, workspaceID, id string) (ports.GPULease, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at
		 FROM gpu_leases WHERE workspace_id=? AND id=?`, workspaceID, id)
	l, err := scanGPULeaseRow(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return l, kernel.NewError(kernel.ErrCodeNotFound, "gpu lease not found")
	}
	return l, err
}

func (s *Store) ListGPULeases(ctx context.Context, workspaceID string) ([]ports.GPULease, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at
		 FROM gpu_leases WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPULease{}
	for rows.Next() {
		l, err := scanGPULeaseRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) ListAllActiveGPULeases(ctx context.Context) ([]ports.GPULease, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at
		 FROM gpu_leases WHERE status='active' ORDER BY expires_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPULease{}
	for rows.Next() {
		l, err := scanGPULeaseRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) UpdateGPULease(ctx context.Context, l ports.GPULease) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.UpdatedAt.IsZero() {
		l.UpdatedAt = time.Now().UTC()
	}
	prot := 0
	if l.PreemptionProtected {
		prot = 1
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE gpu_leases SET status=?,expires_at=?,preemption_protected=?,reason=?,updated_at=? WHERE workspace_id=? AND id=?`,
		l.Status, ts(l.ExpiresAt), prot, l.Reason, ts(l.UpdatedAt), l.WorkspaceID, l.ID,
	)
	return err
}

func (s *Store) RecordGPUTelemetry(ctx context.Context, sample ports.GPUTelemetrySample) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sample.SampledAt.IsZero() {
		sample.SampledAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_telemetry_samples(id,workspace_id,device_uuid,node_name,utilization_pct,memory_used_mib,memory_total_mib,temperature_c,ecc_sbe,ecc_dbe,xid_code,sampled_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		sample.ID, sample.WorkspaceID, sample.DeviceUUID, sample.NodeName, sample.UtilizationPct, sample.MemoryUsedMiB, sample.MemoryTotalMiB, sample.TemperatureC, sample.ECCSBE, sample.ECCDBE, sample.XIDCode, ts(sample.SampledAt),
	)
	return err
}

func (s *Store) ListGPUTelemetry(ctx context.Context, workspaceID, deviceUUID string, limit int) ([]ports.GPUTelemetrySample, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id,workspace_id,device_uuid,node_name,utilization_pct,memory_used_mib,memory_total_mib,temperature_c,ecc_sbe,ecc_dbe,xid_code,sampled_at
	      FROM gpu_telemetry_samples WHERE workspace_id=?`
	args := []any{workspaceID}
	if deviceUUID != "" {
		q += ` AND device_uuid=?`
		args = append(args, deviceUUID)
	}
	q += ` ORDER BY sampled_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPUTelemetrySample{}
	for rows.Next() {
		var x ports.GPUTelemetrySample
		var st string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.DeviceUUID, &x.NodeName, &x.UtilizationPct, &x.MemoryUsedMiB, &x.MemoryTotalMiB, &x.TemperatureC, &x.ECCSBE, &x.ECCDBE, &x.XIDCode, &st); err != nil {
			return nil, err
		}
		x.SampledAt = parseTS(st)
		out = append(out, x)
	}
	return out, rows.Err()
}

// --- JobIdempotencyStore ---

func (s *Store) GetJobIdempotency(ctx context.Context, key string) (ports.JobIdempotencyRecord, bool, error) {
	var rec ports.JobIdempotencyRecord
	var cr, upd string
	err := s.db.QueryRowContext(ctx,
		`SELECT idempotency_key,executor_id,target_id,status,exit_code,evidence,error_message,created_at,updated_at
		 FROM job_idempotency_records WHERE idempotency_key=?`, key,
	).Scan(&rec.IdempotencyKey, &rec.ExecutorID, &rec.TargetID, &rec.Status, &rec.ExitCode, &rec.Evidence, &rec.ErrorMessage, &cr, &upd)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	rec.CreatedAt = parseTS(cr)
	rec.UpdatedAt = parseTS(upd)
	return rec, true, nil
}

func (s *Store) SaveJobIdempotency(ctx context.Context, rec ports.JobIdempotencyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO job_idempotency_records(idempotency_key,executor_id,target_id,status,exit_code,evidence,error_message,created_at,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(idempotency_key) DO UPDATE SET
		   status=excluded.status,exit_code=excluded.exit_code,evidence=excluded.evidence,error_message=excluded.error_message,updated_at=excluded.updated_at`,
		rec.IdempotencyKey, rec.ExecutorID, rec.TargetID, rec.Status, rec.ExitCode, rec.Evidence, rec.ErrorMessage, ts(rec.CreatedAt), ts(rec.UpdatedAt),
	)
	return err
}
