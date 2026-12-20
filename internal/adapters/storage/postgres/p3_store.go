package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertServiceLifecycle(ctx context.Context, sl ports.ServiceLifecycle) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO service_lifecycles(id,workspace_id,service_id,purpose,cost_center,retention_days,status,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT(id) DO UPDATE SET purpose=EXCLUDED.purpose,cost_center=EXCLUDED.cost_center,retention_days=EXCLUDED.retention_days,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`,
		sl.ID, sl.WorkspaceID, sl.ServiceID, sl.Purpose, sl.CostCenter, sl.RetentionDays, sl.Status, sl.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListServiceLifecycles(ctx context.Context, workspaceID string) ([]ports.ServiceLifecycle, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,purpose,cost_center,retention_days,status,updated_at FROM service_lifecycles WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ServiceLifecycle{}
	for rows.Next() {
		var x ports.ServiceLifecycle
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Purpose, &x.CostCenter, &x.RetentionDays, &x.Status, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateEphemeralEnv(ctx context.Context, env ports.EphemeralEnv) error {
	var rec sql.NullTime
	if env.ReclaimedAt != nil {
		rec = sql.NullTime{Time: env.ReclaimedAt.UTC(), Valid: true}
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO ephemeral_envs(id,workspace_id,branch,pr_number,namespace,domain,status,created_at,reclaimed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		env.ID, env.WorkspaceID, env.Branch, env.PRNumber, env.Namespace, env.Domain, env.Status, env.CreatedAt.UTC(), rec,
	)
	return err
}

func (s *Store) ListEphemeralEnvs(ctx context.Context, workspaceID string) ([]ports.EphemeralEnv, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,branch,pr_number,namespace,domain,status,created_at,reclaimed_at FROM ephemeral_envs WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.EphemeralEnv{}
	for rows.Next() {
		var x ports.EphemeralEnv
		var rec sql.NullTime
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Branch, &x.PRNumber, &x.Namespace, &x.Domain, &x.Status, &x.CreatedAt, &rec); err != nil {
			return nil, err
		}
		if rec.Valid {
			t := rec.Time
			x.ReclaimedAt = &t
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) ReclaimEphemeralEnv(ctx context.Context, workspaceID, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE ephemeral_envs SET status='reclaimed', reclaimed_at=$1 WHERE workspace_id=$2 AND id=$3`, at.UTC(), workspaceID, id)
	return err
}

func (s *Store) UpsertScheduledJob(ctx context.Context, j ports.ScheduledJob) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO scheduled_jobs(id,workspace_id,name,cron_expr,timezone,template_id,dangerous,missed_policy,status,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(id) DO UPDATE SET cron_expr=EXCLUDED.cron_expr,timezone=EXCLUDED.timezone,dangerous=EXCLUDED.dangerous,missed_policy=EXCLUDED.missed_policy,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`,
		j.ID, j.WorkspaceID, j.Name, j.CronExpr, j.Timezone, j.TemplateID, j.Dangerous, j.MissedPolicy, j.Status, j.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListScheduledJobs(ctx context.Context, workspaceID string) ([]ports.ScheduledJob, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,cron_expr,timezone,template_id,dangerous,missed_policy,status,updated_at FROM scheduled_jobs WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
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

func (s *Store) CreateFileDistribution(ctx context.Context, fd ports.FileDistribution) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO file_distributions(id,workspace_id,target_host,dest_path,sha256,backup_path,status,verified,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		fd.ID, fd.WorkspaceID, fd.TargetHost, fd.DestPath, fd.SHA256, fd.BackupPath, fd.Status, fd.Verified, fd.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListFileDistributions(ctx context.Context, workspaceID string) ([]ports.FileDistribution, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,target_host,dest_path,sha256,backup_path,status,verified,created_at FROM file_distributions WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FileDistribution{}
	for rows.Next() {
		var x ports.FileDistribution
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.TargetHost, &x.DestPath, &x.SHA256, &x.BackupPath, &x.Status, &x.Verified, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIContract(ctx context.Context, c ports.APIContract) error {
	rf, _ := json.Marshal(c.RequiredFields)
	cs, _ := json.Marshal(c.Consumers)
	bc, _ := json.Marshal(c.BreakingChanges)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO api_contracts(id,workspace_id,service_id,version,required_fields_json,consumers_json,breaking_changes_json,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		c.ID, c.WorkspaceID, c.ServiceID, c.Version, string(rf), string(cs), string(bc), c.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListAPIContracts(ctx context.Context, workspaceID string) ([]ports.APIContract, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,version,required_fields_json,consumers_json,breaking_changes_json,created_at FROM api_contracts WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.APIContract{}
	for rows.Next() {
		var x ports.APIContract
		var rf, cs, bc string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Version, &rf, &cs, &bc, &x.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rf), &x.RequiredFields)
		_ = json.Unmarshal([]byte(cs), &x.Consumers)
		_ = json.Unmarshal([]byte(bc), &x.BreakingChanges)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertThirdPartyAPI(ctx context.Context, api ports.ThirdPartyAPI) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO third_party_apis(id,workspace_id,service_id,vendor,cred_ref,daily_quota,used_quota,key_expires_at,status,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(id) DO UPDATE SET daily_quota=EXCLUDED.daily_quota,used_quota=EXCLUDED.used_quota,key_expires_at=EXCLUDED.key_expires_at,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`,
		api.ID, api.WorkspaceID, api.ServiceID, api.Vendor, api.CredRef, api.DailyQuota, api.UsedQuota, api.KeyExpiresAt.UTC(), api.Status, api.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListThirdPartyAPIs(ctx context.Context, workspaceID string) ([]ports.ThirdPartyAPI, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,vendor,cred_ref,daily_quota,used_quota,key_expires_at,status,updated_at FROM third_party_apis WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ThirdPartyAPI{}
	for rows.Next() {
		var x ports.ThirdPartyAPI
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Vendor, &x.CredRef, &x.DailyQuota, &x.UsedQuota, &x.KeyExpiresAt, &x.Status, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertEdgeNode(ctx context.Context, n ports.EdgeNode) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edge_nodes(id,workspace_id,region,site,device_group,arch,current_version,online,busy_window,last_seen_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(id) DO UPDATE SET current_version=EXCLUDED.current_version,online=EXCLUDED.online,busy_window=EXCLUDED.busy_window,last_seen_at=EXCLUDED.last_seen_at`,
		n.ID, n.WorkspaceID, n.Region, n.Site, n.DeviceGroup, n.Arch, n.CurrentVersion, n.Online, n.BusyWindow, n.LastSeenAt.UTC(),
	)
	return err
}

func (s *Store) ListEdgeNodes(ctx context.Context, workspaceID string) ([]ports.EdgeNode, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,region,site,device_group,arch,current_version,online,busy_window,last_seen_at FROM edge_nodes WHERE workspace_id=$1 ORDER BY last_seen_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.EdgeNode{}
	for rows.Next() {
		var x ports.EdgeNode
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Region, &x.Site, &x.DeviceGroup, &x.Arch, &x.CurrentVersion, &x.Online, &x.BusyWindow, &x.LastSeenAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateEdgeRollout(ctx context.Context, r ports.EdgeRollout) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edge_rollouts(id,workspace_id,target_group,version,arch,max_concurrency,expires_at,force_reboot,status,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		r.ID, r.WorkspaceID, r.TargetGroup, r.Version, r.Arch, r.MaxConcurrency, r.ExpiresAt.UTC(), r.ForceReboot, r.Status, r.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListEdgeRollouts(ctx context.Context, workspaceID string) ([]ports.EdgeRollout, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,target_group,version,arch,max_concurrency,expires_at,force_reboot,status,created_at FROM edge_rollouts WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.EdgeRollout{}
	for rows.Next() {
		var x ports.EdgeRollout
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.TargetGroup, &x.Version, &x.Arch, &x.MaxConcurrency, &x.ExpiresAt, &x.ForceReboot, &x.Status, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertRemediationRule(ctx context.Context, r ports.RemediationRule) error {
	var la sql.NullTime
	if !r.LastActionAt.IsZero() {
		la = sql.NullTime{Time: r.LastActionAt.UTC(), Valid: true}
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO remediation_rules(id,workspace_id,alert_fingerprint,runbook_id,cooldown_sec,max_retries,trigger_count,circuit_open,last_action_at,status)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(id) DO UPDATE SET cooldown_sec=EXCLUDED.cooldown_sec,max_retries=EXCLUDED.max_retries,trigger_count=EXCLUDED.trigger_count,circuit_open=EXCLUDED.circuit_open,last_action_at=EXCLUDED.last_action_at,status=EXCLUDED.status`,
		r.ID, r.WorkspaceID, r.AlertFingerprint, r.RunbookID, r.CooldownSec, r.MaxRetries, r.TriggerCount, r.CircuitOpen, la, r.Status,
	)
	return err
}

func (s *Store) ListRemediationRules(ctx context.Context, workspaceID string) ([]ports.RemediationRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,alert_fingerprint,runbook_id,cooldown_sec,max_retries,trigger_count,circuit_open,last_action_at,status FROM remediation_rules WHERE workspace_id=$1 ORDER BY id ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RemediationRule{}
	for rows.Next() {
		var x ports.RemediationRule
		var la sql.NullTime
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.AlertFingerprint, &x.RunbookID, &x.CooldownSec, &x.MaxRetries, &x.TriggerCount, &x.CircuitOpen, &la, &x.Status); err != nil {
			return nil, err
		}
		if la.Valid {
			x.LastActionAt = la.Time
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertIaCPlan(ctx context.Context, p ports.IaCPlan) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iac_plans(id,workspace_id,provider,plan_digest,estimated_delta_usd,destroy_count,backup_verified,approval_id,status,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(id) DO UPDATE SET plan_digest=EXCLUDED.plan_digest,destroy_count=EXCLUDED.destroy_count,backup_verified=EXCLUDED.backup_verified,approval_id=EXCLUDED.approval_id,status=EXCLUDED.status`,
		p.ID, p.WorkspaceID, p.Provider, p.PlanDigest, p.EstimatedDeltaUSD, p.DestroyCount, p.BackupVerified, p.ApprovalID, p.Status, p.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListIaCPlans(ctx context.Context, workspaceID string) ([]ports.IaCPlan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,provider,plan_digest,estimated_delta_usd,destroy_count,backup_verified,approval_id,status,created_at FROM iac_plans WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IaCPlan{}
	for rows.Next() {
		var x ports.IaCPlan
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Provider, &x.PlanDigest, &x.EstimatedDeltaUSD, &x.DestroyCount, &x.BackupVerified, &x.ApprovalID, &x.Status, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateDRDrill(ctx context.Context, d ports.DRDrill) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO dr_drills(id,workspace_id,source_region,target_region,rpo_seconds,rto_seconds,replication_lag_sec,consistency_ok,status,executed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		d.ID, d.WorkspaceID, d.SourceRegion, d.TargetRegion, d.RPOSeconds, d.RTOSeconds, d.ReplicationLagSec, d.ConsistencyOK, d.Status, d.ExecutedAt.UTC(),
	)
	return err
}

func (s *Store) ListDRDrills(ctx context.Context, workspaceID string) ([]ports.DRDrill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,source_region,target_region,rpo_seconds,rto_seconds,replication_lag_sec,consistency_ok,status,executed_at FROM dr_drills WHERE workspace_id=$1 ORDER BY executed_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DRDrill{}
	for rows.Next() {
		var x ports.DRDrill
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.SourceRegion, &x.TargetRegion, &x.RPOSeconds, &x.RTOSeconds, &x.ReplicationLagSec, &x.ConsistencyOK, &x.Status, &x.ExecutedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
