package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertServiceLifecycle(ctx context.Context, sl ports.ServiceLifecycle) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO service_lifecycles(id,workspace_id,service_id,purpose,cost_center,retention_days,status,updated_at)
		 VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET purpose=excluded.purpose,cost_center=excluded.cost_center,retention_days=excluded.retention_days,status=excluded.status,updated_at=excluded.updated_at`,
		sl.ID, sl.WorkspaceID, sl.ServiceID, sl.Purpose, sl.CostCenter, sl.RetentionDays, sl.Status, sl.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListServiceLifecycles(ctx context.Context, workspaceID string) ([]ports.ServiceLifecycle, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,purpose,cost_center,retention_days,status,updated_at FROM service_lifecycles WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ServiceLifecycle{}
	for rows.Next() {
		var x ports.ServiceLifecycle
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Purpose, &x.CostCenter, &x.RetentionDays, &x.Status, &ts); err != nil {
			return nil, err
		}
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateEphemeralEnv(ctx context.Context, env ports.EphemeralEnv) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := ""
	if env.ReclaimedAt != nil {
		rec = env.ReclaimedAt.UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO ephemeral_envs(id,workspace_id,branch,pr_number,namespace,domain,status,created_at,reclaimed_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		env.ID, env.WorkspaceID, env.Branch, env.PRNumber, env.Namespace, env.Domain, env.Status, env.CreatedAt.UTC().Format(time.RFC3339Nano), rec,
	)
	return err
}

func (s *Store) ListEphemeralEnvs(ctx context.Context, workspaceID string) ([]ports.EphemeralEnv, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,branch,pr_number,namespace,domain,status,created_at,reclaimed_at FROM ephemeral_envs WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.EphemeralEnv{}
	for rows.Next() {
		var x ports.EphemeralEnv
		var cts, rts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Branch, &x.PRNumber, &x.Namespace, &x.Domain, &x.Status, &cts, &rts); err != nil {
			return nil, err
		}
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, cts)
		if rts != "" {
			if t, err := time.Parse(time.RFC3339Nano, rts); err == nil {
				x.ReclaimedAt = &t
			}
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) ReclaimEphemeralEnv(ctx context.Context, workspaceID, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE ephemeral_envs SET status='reclaimed', reclaimed_at=? WHERE workspace_id=? AND id=?`, at.UTC().Format(time.RFC3339Nano), workspaceID, id)
	return err
}

func (s *Store) UpsertScheduledJob(ctx context.Context, j ports.ScheduledJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := 0
	if j.Dangerous {
		d = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO scheduled_jobs(id,workspace_id,name,cron_expr,timezone,template_id,dangerous,missed_policy,status,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET cron_expr=excluded.cron_expr,timezone=excluded.timezone,dangerous=excluded.dangerous,missed_policy=excluded.missed_policy,status=excluded.status,updated_at=excluded.updated_at`,
		j.ID, j.WorkspaceID, j.Name, j.CronExpr, j.Timezone, j.TemplateID, d, j.MissedPolicy, j.Status, j.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListScheduledJobs(ctx context.Context, workspaceID string) ([]ports.ScheduledJob, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,cron_expr,timezone,template_id,dangerous,missed_policy,status,updated_at FROM scheduled_jobs WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ScheduledJob{}
	for rows.Next() {
		var x ports.ScheduledJob
		var d int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Name, &x.CronExpr, &x.Timezone, &x.TemplateID, &d, &x.MissedPolicy, &x.Status, &ts); err != nil {
			return nil, err
		}
		x.Dangerous = d != 0
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateFileDistribution(ctx context.Context, fd ports.FileDistribution) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := 0
	if fd.Verified {
		v = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO file_distributions(id,workspace_id,target_host,dest_path,sha256,backup_path,status,verified,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		fd.ID, fd.WorkspaceID, fd.TargetHost, fd.DestPath, fd.SHA256, fd.BackupPath, fd.Status, v, fd.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListFileDistributions(ctx context.Context, workspaceID string) ([]ports.FileDistribution, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,target_host,dest_path,sha256,backup_path,status,verified,created_at FROM file_distributions WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FileDistribution{}
	for rows.Next() {
		var x ports.FileDistribution
		var v int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.TargetHost, &x.DestPath, &x.SHA256, &x.BackupPath, &x.Status, &v, &ts); err != nil {
			return nil, err
		}
		x.Verified = v != 0
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIContract(ctx context.Context, c ports.APIContract) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rf, _ := json.Marshal(c.RequiredFields)
	cs, _ := json.Marshal(c.Consumers)
	bc, _ := json.Marshal(c.BreakingChanges)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO api_contracts(id,workspace_id,service_id,version,required_fields_json,consumers_json,breaking_changes_json,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		c.ID, c.WorkspaceID, c.ServiceID, c.Version, string(rf), string(cs), string(bc), c.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListAPIContracts(ctx context.Context, workspaceID string) ([]ports.APIContract, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,version,required_fields_json,consumers_json,breaking_changes_json,created_at FROM api_contracts WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.APIContract{}
	for rows.Next() {
		var x ports.APIContract
		var rf, cs, bc, ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Version, &rf, &cs, &bc, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rf), &x.RequiredFields)
		_ = json.Unmarshal([]byte(cs), &x.Consumers)
		_ = json.Unmarshal([]byte(bc), &x.BreakingChanges)
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertThirdPartyAPI(ctx context.Context, api ports.ThirdPartyAPI) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO third_party_apis(id,workspace_id,service_id,vendor,cred_ref,daily_quota,used_quota,key_expires_at,status,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET daily_quota=excluded.daily_quota,used_quota=excluded.used_quota,key_expires_at=excluded.key_expires_at,status=excluded.status,updated_at=excluded.updated_at`,
		api.ID, api.WorkspaceID, api.ServiceID, api.Vendor, api.CredRef, api.DailyQuota, api.UsedQuota, api.KeyExpiresAt.UTC().Format(time.RFC3339Nano), api.Status, api.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListThirdPartyAPIs(ctx context.Context, workspaceID string) ([]ports.ThirdPartyAPI, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,vendor,cred_ref,daily_quota,used_quota,key_expires_at,status,updated_at FROM third_party_apis WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ThirdPartyAPI{}
	for rows.Next() {
		var x ports.ThirdPartyAPI
		var exp, uts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Vendor, &x.CredRef, &x.DailyQuota, &x.UsedQuota, &exp, &x.Status, &uts); err != nil {
			return nil, err
		}
		x.KeyExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, uts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertEdgeNode(ctx context.Context, n ports.EdgeNode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	on, busy := 0, 0
	if n.Online {
		on = 1
	}
	if n.BusyWindow {
		busy = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edge_nodes(id,workspace_id,region,site,device_group,arch,current_version,online,busy_window,last_seen_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET current_version=excluded.current_version,online=excluded.online,busy_window=excluded.busy_window,last_seen_at=excluded.last_seen_at`,
		n.ID, n.WorkspaceID, n.Region, n.Site, n.DeviceGroup, n.Arch, n.CurrentVersion, on, busy, n.LastSeenAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListEdgeNodes(ctx context.Context, workspaceID string) ([]ports.EdgeNode, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,region,site,device_group,arch,current_version,online,busy_window,last_seen_at FROM edge_nodes WHERE workspace_id=? ORDER BY last_seen_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.EdgeNode{}
	for rows.Next() {
		var x ports.EdgeNode
		var on, busy int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Region, &x.Site, &x.DeviceGroup, &x.Arch, &x.CurrentVersion, &on, &busy, &ts); err != nil {
			return nil, err
		}
		x.Online = on != 0
		x.BusyWindow = busy != 0
		x.LastSeenAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateEdgeRollout(ctx context.Context, r ports.EdgeRollout) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fr := 0
	if r.ForceReboot {
		fr = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edge_rollouts(id,workspace_id,target_group,version,arch,max_concurrency,expires_at,force_reboot,status,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.WorkspaceID, r.TargetGroup, r.Version, r.Arch, r.MaxConcurrency, r.ExpiresAt.UTC().Format(time.RFC3339Nano), fr, r.Status, r.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListEdgeRollouts(ctx context.Context, workspaceID string) ([]ports.EdgeRollout, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,target_group,version,arch,max_concurrency,expires_at,force_reboot,status,created_at FROM edge_rollouts WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.EdgeRollout{}
	for rows.Next() {
		var x ports.EdgeRollout
		var fr int
		var exp, cts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.TargetGroup, &x.Version, &x.Arch, &x.MaxConcurrency, &exp, &fr, &x.Status, &cts); err != nil {
			return nil, err
		}
		x.ForceReboot = fr != 0
		x.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, cts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertRemediationRule(ctx context.Context, r ports.RemediationRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	co := 0
	if r.CircuitOpen {
		co = 1
	}
	la := ""
	if !r.LastActionAt.IsZero() {
		la = r.LastActionAt.UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO remediation_rules(id,workspace_id,alert_fingerprint,runbook_id,cooldown_sec,max_retries,trigger_count,circuit_open,last_action_at,status)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET cooldown_sec=excluded.cooldown_sec,max_retries=excluded.max_retries,trigger_count=excluded.trigger_count,circuit_open=excluded.circuit_open,last_action_at=excluded.last_action_at,status=excluded.status`,
		r.ID, r.WorkspaceID, r.AlertFingerprint, r.RunbookID, r.CooldownSec, r.MaxRetries, r.TriggerCount, co, la, r.Status,
	)
	return err
}

func (s *Store) ListRemediationRules(ctx context.Context, workspaceID string) ([]ports.RemediationRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,alert_fingerprint,runbook_id,cooldown_sec,max_retries,trigger_count,circuit_open,last_action_at,status FROM remediation_rules WHERE workspace_id=? ORDER BY id ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RemediationRule{}
	for rows.Next() {
		var x ports.RemediationRule
		var co int
		var la string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.AlertFingerprint, &x.RunbookID, &x.CooldownSec, &x.MaxRetries, &x.TriggerCount, &co, &la, &x.Status); err != nil {
			return nil, err
		}
		x.CircuitOpen = co != 0
		if la != "" {
			x.LastActionAt, _ = time.Parse(time.RFC3339Nano, la)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertIaCPlan(ctx context.Context, p ports.IaCPlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	bv := 0
	if p.BackupVerified {
		bv = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iac_plans(id,workspace_id,provider,plan_digest,estimated_delta_usd,destroy_count,backup_verified,approval_id,status,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET plan_digest=excluded.plan_digest,destroy_count=excluded.destroy_count,backup_verified=excluded.backup_verified,approval_id=excluded.approval_id,status=excluded.status`,
		p.ID, p.WorkspaceID, p.Provider, p.PlanDigest, p.EstimatedDeltaUSD, p.DestroyCount, bv, p.ApprovalID, p.Status, p.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListIaCPlans(ctx context.Context, workspaceID string) ([]ports.IaCPlan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,provider,plan_digest,estimated_delta_usd,destroy_count,backup_verified,approval_id,status,created_at FROM iac_plans WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IaCPlan{}
	for rows.Next() {
		var x ports.IaCPlan
		var bv int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Provider, &x.PlanDigest, &x.EstimatedDeltaUSD, &x.DestroyCount, &bv, &x.ApprovalID, &x.Status, &ts); err != nil {
			return nil, err
		}
		x.BackupVerified = bv != 0
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateDRDrill(ctx context.Context, d ports.DRDrill) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := 0
	if d.ConsistencyOK {
		ok = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO dr_drills(id,workspace_id,source_region,target_region,rpo_seconds,rto_seconds,replication_lag_sec,consistency_ok,status,executed_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.WorkspaceID, d.SourceRegion, d.TargetRegion, d.RPOSeconds, d.RTOSeconds, d.ReplicationLagSec, ok, d.Status, d.ExecutedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListDRDrills(ctx context.Context, workspaceID string) ([]ports.DRDrill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,source_region,target_region,rpo_seconds,rto_seconds,replication_lag_sec,consistency_ok,status,executed_at FROM dr_drills WHERE workspace_id=? ORDER BY executed_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DRDrill{}
	for rows.Next() {
		var x ports.DRDrill
		var ok int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.SourceRegion, &x.TargetRegion, &x.RPOSeconds, &x.RTOSeconds, &x.ReplicationLagSec, &ok, &x.Status, &ts); err != nil {
			return nil, err
		}
		x.ConsistencyOK = ok != 0
		x.ExecutedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}
