package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.ProjectID, &g.PrincipalID, &g.TargetID, &g.Action, &g.Reason, &g.IsEmergency, &g.ReviewNeeded, &g.PolicyRuleID, &g.Status, &g.ExpiresAt, &g.GrantedBy, &g.CreatedAt); err != nil {
			return nil, err
		}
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
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Name, &x.CronExpr, &x.Timezone, &x.TemplateID, &x.Dangerous, &x.MissedPolicy, &x.Status, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// --- QuotaStore ---

func (s *Store) UpsertResourceQuota(ctx context.Context, q ports.ResourceQuota) error {
	if q.UpdatedAt.IsZero() {
		q.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO resource_quotas(id,workspace_id,scope_type,scope_id,resource,limit_value,reason,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(workspace_id,scope_type,scope_id,resource) DO UPDATE SET
		   limit_value=EXCLUDED.limit_value,reason=EXCLUDED.reason,updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`,
		q.ID, q.WorkspaceID, q.ScopeType, q.ScopeID, q.Resource, q.LimitValue, q.Reason, q.UpdatedBy, q.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListResourceQuotas(ctx context.Context, workspaceID string) ([]ports.ResourceQuota, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,scope_type,scope_id,resource,limit_value,reason,updated_by,updated_at
		 FROM resource_quotas WHERE workspace_id=$1 ORDER BY scope_type,scope_id,resource`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ResourceQuota{}
	for rows.Next() {
		var q ports.ResourceQuota
		if err := rows.Scan(&q.ID, &q.WorkspaceID, &q.ScopeType, &q.ScopeID, &q.Resource, &q.LimitValue, &q.Reason, &q.UpdatedBy, &q.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) DeleteResourceQuota(ctx context.Context, workspaceID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM resource_quotas WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	return err
}

func (s *Store) CountTargetsInWorkspace(ctx context.Context, workspaceID string) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM targets WHERE workspace_id=$1`, workspaceID).Scan(&n)
	return n, err
}

func (s *Store) CountUsersInWorkspace(ctx context.Context, workspaceID string) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM iam_users WHERE workspace_id=$1 AND status='active'`, workspaceID).Scan(&n)
	return n, err
}

func (s *Store) CountActiveJobRuns(ctx context.Context, workspaceID, projectID, principalID string) (int64, error) {
	q := `SELECT COUNT(1) FROM job_runs WHERE workspace_id=$1 AND status IN ('queued','running')`
	args := []any{workspaceID}
	idx := 2
	if projectID != "" {
		q += fmt.Sprintf(` AND project_id=$%d`, idx)
		args = append(args, projectID)
		idx++
	}
	if principalID != "" {
		q += fmt.Sprintf(` AND actor_id=$%d`, idx)
		args = append(args, principalID)
	}
	var n int64
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

func (s *Store) CountActiveReleases(ctx context.Context, workspaceID, projectID, principalID string) (int64, error) {
	q := `SELECT COUNT(1) FROM releases WHERE workspace_id=$1 AND status IN ('queued','running','pending_approval','scheduled')`
	args := []any{workspaceID}
	idx := 2
	if projectID != "" {
		q += fmt.Sprintf(` AND project_id=$%d`, idx)
		args = append(args, projectID)
		idx++
	}
	if principalID != "" {
		q += fmt.Sprintf(` AND created_by=$%d`, idx)
		args = append(args, principalID)
	}
	var n int64
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

// --- GPUStore ---

func (s *Store) UpsertGPUDevice(ctx context.Context, d ports.GPUDevice) error {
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
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_devices(id,workspace_id,node_name,uuid,model,vram_mib,cuda_version,mig_profile,collector_source,health_status,cordoned,cordon_reason,labels_json,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		 ON CONFLICT(workspace_id,uuid) DO UPDATE SET
		   node_name=EXCLUDED.node_name,model=EXCLUDED.model,vram_mib=EXCLUDED.vram_mib,cuda_version=EXCLUDED.cuda_version,
		   mig_profile=EXCLUDED.mig_profile,collector_source=EXCLUDED.collector_source,health_status=EXCLUDED.health_status,
		   cordoned=EXCLUDED.cordoned,cordon_reason=EXCLUDED.cordon_reason,labels_json=EXCLUDED.labels_json,updated_at=EXCLUDED.updated_at`,
		d.ID, d.WorkspaceID, d.NodeName, d.UUID, d.Model, d.VRAMMiB, d.CUDAVersion, d.MIGProfile, d.CollectorSource, d.HealthStatus, d.Cordoned, d.CordonReason, string(lbl), d.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListGPUDevices(ctx context.Context, workspaceID string) ([]ports.GPUDevice, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,node_name,uuid,model,vram_mib,cuda_version,mig_profile,collector_source,health_status,cordoned,cordon_reason,labels_json,updated_at
		 FROM gpu_devices WHERE workspace_id=$1 ORDER BY node_name,uuid`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPUDevice{}
	for rows.Next() {
		var d ports.GPUDevice
		var lbl string
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.NodeName, &d.UUID, &d.Model, &d.VRAMMiB, &d.CUDAVersion, &d.MIGProfile, &d.CollectorSource, &d.HealthStatus, &d.Cordoned, &d.CordonReason, &lbl, &d.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lbl), &d.Labels)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SetGPUDeviceCordon(ctx context.Context, workspaceID, uuid string, cordoned bool, reason, healthStatus string) error {
	if healthStatus == "" {
		if cordoned {
			healthStatus = "faulty"
		} else {
			healthStatus = "healthy"
		}
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE gpu_devices SET cordoned=$1,cordon_reason=$2,health_status=$3,updated_at=$4 WHERE workspace_id=$5 AND uuid=$6`,
		cordoned, reason, healthStatus, time.Now().UTC(), workspaceID, uuid,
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
	if q.UpdatedAt.IsZero() {
		q.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_quotas(id,workspace_id,scope_type,scope_id,max_cards,max_vram_mib,max_mig_slices,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(workspace_id,scope_type,scope_id) DO UPDATE SET
		   max_cards=EXCLUDED.max_cards,max_vram_mib=EXCLUDED.max_vram_mib,max_mig_slices=EXCLUDED.max_mig_slices,
		   updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`,
		q.ID, q.WorkspaceID, q.ScopeType, q.ScopeID, q.MaxCards, q.MaxVRAMMiB, q.MaxMIGSlices, q.UpdatedBy, q.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListGPUQuotas(ctx context.Context, workspaceID string) ([]ports.GPUQuota, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,scope_type,scope_id,max_cards,max_vram_mib,max_mig_slices,updated_by,updated_at
		 FROM gpu_quotas WHERE workspace_id=$1 ORDER BY scope_type,scope_id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPUQuota{}
	for rows.Next() {
		var q ports.GPUQuota
		if err := rows.Scan(&q.ID, &q.WorkspaceID, &q.ScopeType, &q.ScopeID, &q.MaxCards, &q.MaxVRAMMiB, &q.MaxMIGSlices, &q.UpdatedBy, &q.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) CreateGPULease(ctx context.Context, l ports.GPULease) error {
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
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_leases(id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		l.ID, l.WorkspaceID, l.ProjectID, l.PrincipalID, string(devJSON), l.Cards, l.VRAMMiB, l.MIGProfile, l.MIGSlices, l.Priority, l.PreemptionProtected, l.Status, l.Reason, l.ExpiresAt.UTC(), l.CreatedAt.UTC(), l.UpdatedAt.UTC(),
	)
	return err
}

func scanPGGPULeaseRow(scan func(dest ...any) error) (ports.GPULease, error) {
	var l ports.GPULease
	var devJSON string
	if err := scan(&l.ID, &l.WorkspaceID, &l.ProjectID, &l.PrincipalID, &devJSON, &l.Cards, &l.VRAMMiB, &l.MIGProfile, &l.MIGSlices, &l.Priority, &l.PreemptionProtected, &l.Status, &l.Reason, &l.ExpiresAt, &l.CreatedAt, &l.UpdatedAt); err != nil {
		return l, err
	}
	_ = json.Unmarshal([]byte(devJSON), &l.DeviceIDs)
	if l.DeviceIDs == nil {
		l.DeviceIDs = []string{}
	}
	return l, nil
}

func (s *Store) GetGPULease(ctx context.Context, workspaceID, id string) (ports.GPULease, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at
		 FROM gpu_leases WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	l, err := scanPGGPULeaseRow(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return l, kernel.NewError(kernel.ErrCodeNotFound, "gpu lease not found")
	}
	return l, err
}

func (s *Store) ListGPULeases(ctx context.Context, workspaceID string) ([]ports.GPULease, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,principal_id,device_ids_json,cards,vram_mib,mig_profile,mig_slices,priority,preemption_protected,status,reason,expires_at,created_at,updated_at
		 FROM gpu_leases WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPULease{}
	for rows.Next() {
		l, err := scanPGGPULeaseRow(rows.Scan)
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
		l, err := scanPGGPULeaseRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) UpdateGPULease(ctx context.Context, l ports.GPULease) error {
	if l.UpdatedAt.IsZero() {
		l.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE gpu_leases SET status=$1,expires_at=$2,preemption_protected=$3,reason=$4,updated_at=$5 WHERE workspace_id=$6 AND id=$7`,
		l.Status, l.ExpiresAt.UTC(), l.PreemptionProtected, l.Reason, l.UpdatedAt.UTC(), l.WorkspaceID, l.ID,
	)
	return err
}

func (s *Store) RecordGPUTelemetry(ctx context.Context, sample ports.GPUTelemetrySample) error {
	if sample.SampledAt.IsZero() {
		sample.SampledAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gpu_telemetry_samples(id,workspace_id,device_uuid,node_name,utilization_pct,memory_used_mib,memory_total_mib,temperature_c,ecc_sbe,ecc_dbe,xid_code,sampled_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		sample.ID, sample.WorkspaceID, sample.DeviceUUID, sample.NodeName, sample.UtilizationPct, sample.MemoryUsedMiB, sample.MemoryTotalMiB, sample.TemperatureC, sample.ECCSBE, sample.ECCDBE, sample.XIDCode, sample.SampledAt.UTC(),
	)
	return err
}

func (s *Store) ListGPUTelemetry(ctx context.Context, workspaceID, deviceUUID string, limit int) ([]ports.GPUTelemetrySample, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id,workspace_id,device_uuid,node_name,utilization_pct,memory_used_mib,memory_total_mib,temperature_c,ecc_sbe,ecc_dbe,xid_code,sampled_at
	      FROM gpu_telemetry_samples WHERE workspace_id=$1`
	args := []any{workspaceID}
	if deviceUUID != "" {
		q += ` AND device_uuid=$2 ORDER BY sampled_at DESC LIMIT $3`
		args = append(args, deviceUUID, limit)
	} else {
		q += ` ORDER BY sampled_at DESC LIMIT $2`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GPUTelemetrySample{}
	for rows.Next() {
		var x ports.GPUTelemetrySample
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.DeviceUUID, &x.NodeName, &x.UtilizationPct, &x.MemoryUsedMiB, &x.MemoryTotalMiB, &x.TemperatureC, &x.ECCSBE, &x.ECCDBE, &x.XIDCode, &x.SampledAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// --- JobIdempotencyStore ---

func (s *Store) GetJobIdempotency(ctx context.Context, key string) (ports.JobIdempotencyRecord, bool, error) {
	var rec ports.JobIdempotencyRecord
	err := s.db.QueryRowContext(ctx,
		`SELECT idempotency_key,executor_id,target_id,status,exit_code,evidence,error_message,created_at,updated_at
		 FROM job_idempotency_records WHERE idempotency_key=$1`, key,
	).Scan(&rec.IdempotencyKey, &rec.ExecutorID, &rec.TargetID, &rec.Status, &rec.ExitCode, &rec.Evidence, &rec.ErrorMessage, &rec.CreatedAt, &rec.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	return rec, true, nil
}

func (s *Store) SaveJobIdempotency(ctx context.Context, rec ports.JobIdempotencyRecord) error {
	now := time.Now().UTC()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO job_idempotency_records(idempotency_key,executor_id,target_id,status,exit_code,evidence,error_message,created_at,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(idempotency_key) DO UPDATE SET
		   status=EXCLUDED.status,exit_code=EXCLUDED.exit_code,evidence=EXCLUDED.evidence,error_message=EXCLUDED.error_message,updated_at=EXCLUDED.updated_at`,
		rec.IdempotencyKey, rec.ExecutorID, rec.TargetID, rec.Status, rec.ExitCode, rec.Evidence, rec.ErrorMessage, rec.CreatedAt.UTC(), rec.UpdatedAt.UTC(),
	)
	return err
}
