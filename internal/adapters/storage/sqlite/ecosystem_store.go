package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertIncident(ctx context.Context, inc ports.Incident) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ai, _ := json.Marshal(inc.ActionItems)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO incidents(id,workspace_id,service_id,severity,commander,on_call,linked_release_id,summary,action_items_json,status,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET severity=excluded.severity,commander=excluded.commander,summary=excluded.summary,action_items_json=excluded.action_items_json,status=excluded.status`,
		inc.ID, inc.WorkspaceID, inc.ServiceID, inc.Severity, inc.Commander, inc.OnCall, inc.LinkedReleaseID, inc.Summary, string(ai), inc.Status, inc.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListIncidents(ctx context.Context, workspaceID string) ([]ports.Incident, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,severity,commander,on_call,linked_release_id,summary,action_items_json,status,created_at FROM incidents WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Incident{}
	for rows.Next() {
		var x ports.Incident
		var ai, ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Severity, &x.Commander, &x.OnCall, &x.LinkedReleaseID, &x.Summary, &ai, &x.Status, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ai), &x.ActionItems)
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertSLO(ctx context.Context, slo ports.SLODefinition) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rr := 0
	if slo.ReleaseRestricted {
		rr = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO slo_definitions(id,workspace_id,service_id,target_availability,budget_remaining_pct,traffic_state,release_restricted,updated_at)
		 VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET target_availability=excluded.target_availability,budget_remaining_pct=excluded.budget_remaining_pct,traffic_state=excluded.traffic_state,release_restricted=excluded.release_restricted,updated_at=excluded.updated_at`,
		slo.ID, slo.WorkspaceID, slo.ServiceID, slo.TargetAvailability, slo.BudgetRemainingPct, slo.TrafficState, rr, slo.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListSLOs(ctx context.Context, workspaceID string) ([]ports.SLODefinition, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,target_availability,budget_remaining_pct,traffic_state,release_restricted,updated_at FROM slo_definitions WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.SLODefinition{}
	for rows.Next() {
		var x ports.SLODefinition
		var rr int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.TargetAvailability, &x.BudgetRemainingPct, &x.TrafficState, &rr, &ts); err != nil {
			return nil, err
		}
		x.ReleaseRestricted = rr != 0
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertMQTopic(ctx context.Context, t ports.MQTopic) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mq_topics(id,workspace_id,broker,topic,consumer_group,lag,dlq_count,updated_at)
		 VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET lag=excluded.lag,dlq_count=excluded.dlq_count,updated_at=excluded.updated_at`,
		t.ID, t.WorkspaceID, t.Broker, t.Topic, t.ConsumerGroup, t.Lag, t.DLQCount, t.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListMQTopics(ctx context.Context, workspaceID string) ([]ports.MQTopic, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,broker,topic,consumer_group,lag,dlq_count,updated_at FROM mq_topics WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MQTopic{}
	for rows.Next() {
		var x ports.MQTopic
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Broker, &x.Topic, &x.ConsumerGroup, &x.Lag, &x.DLQCount, &ts); err != nil {
			return nil, err
		}
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateDBRestoreDrill(ctx context.Context, d ports.DBRestoreDrill) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	bs, ir := 0, 0
	if d.BackupSuccess {
		bs = 1
	}
	if d.IsolatedRestoreOK {
		ir = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO db_restore_drills(id,workspace_id,datasource_id,backup_success,isolated_restore_ok,recovery_seconds,prod_switch_approval_id,executed_at) VALUES(?,?,?,?,?,?,?,?)`,
		d.ID, d.WorkspaceID, d.DataSourceID, bs, ir, d.RecoverySeconds, d.ProdSwitchApprID, d.ExecutedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListDBRestoreDrills(ctx context.Context, workspaceID string) ([]ports.DBRestoreDrill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,datasource_id,backup_success,isolated_restore_ok,recovery_seconds,prod_switch_approval_id,executed_at FROM db_restore_drills WHERE workspace_id=? ORDER BY executed_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DBRestoreDrill{}
	for rows.Next() {
		var x ports.DBRestoreDrill
		var bs, ir int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.DataSourceID, &bs, &ir, &x.RecoverySeconds, &x.ProdSwitchApprID, &ts); err != nil {
			return nil, err
		}
		x.BackupSuccess = bs != 0
		x.IsolatedRestoreOK = ir != 0
		x.ExecutedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertExternalConfigSync(ctx context.Context, cfg ports.ExternalConfigSync) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dr := 0
	if cfg.DriftDetected {
		dr = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO external_config_syncs(id,workspace_id,provider,config_key,single_writer,expected_digest,actual_digest,drift_detected,status,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET expected_digest=excluded.expected_digest,actual_digest=excluded.actual_digest,drift_detected=excluded.drift_detected,status=excluded.status,updated_at=excluded.updated_at`,
		cfg.ID, cfg.WorkspaceID, cfg.Provider, cfg.ConfigKey, cfg.SingleWriter, cfg.ExpectedDigest, cfg.ActualDigest, dr, cfg.Status, cfg.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListExternalConfigSyncs(ctx context.Context, workspaceID string) ([]ports.ExternalConfigSync, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,provider,config_key,single_writer,expected_digest,actual_digest,drift_detected,status,updated_at FROM external_config_syncs WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ExternalConfigSync{}
	for rows.Next() {
		var x ports.ExternalConfigSync
		var dr int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Provider, &x.ConfigKey, &x.SingleWriter, &x.ExpectedDigest, &x.ActualDigest, &dr, &x.Status, &ts); err != nil {
			return nil, err
		}
		x.DriftDetected = dr != 0
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertGitOpsSyncState(ctx context.Context, g ports.GitOpsSyncState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gm, wr := 0, 0
	if g.GitMerged {
		gm = 1
	}
	if g.WorkloadReady {
		wr = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gitops_sync_states(id,workspace_id,tool,application,git_merged,workload_ready,release_status,checked_at)
		 VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET git_merged=excluded.git_merged,workload_ready=excluded.workload_ready,release_status=excluded.release_status,checked_at=excluded.checked_at`,
		g.ID, g.WorkspaceID, g.Tool, g.Application, gm, wr, g.ReleaseStatus, g.CheckedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListGitOpsSyncStates(ctx context.Context, workspaceID string) ([]ports.GitOpsSyncState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,tool,application,git_merged,workload_ready,release_status,checked_at FROM gitops_sync_states WHERE workspace_id=? ORDER BY checked_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GitOpsSyncState{}
	for rows.Next() {
		var x ports.GitOpsSyncState
		var gm, wr int
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Tool, &x.Application, &gm, &wr, &x.ReleaseStatus, &ts); err != nil {
			return nil, err
		}
		x.GitMerged = gm != 0
		x.WorkloadReady = wr != 0
		x.CheckedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertOSPatchBatch(ctx context.Context, b ports.OSPatchBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tn, _ := json.Marshal(b.TargetNodes)
	fn, _ := json.Marshal(b.FailedNodes)
	in, _ := json.Marshal(b.IncompleteNodes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO os_patch_batches(id,workspace_id,batch_name,baseline_version,target_nodes_json,failed_nodes_json,incomplete_nodes_json,status,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET failed_nodes_json=excluded.failed_nodes_json,incomplete_nodes_json=excluded.incomplete_nodes_json,status=excluded.status,updated_at=excluded.updated_at`,
		b.ID, b.WorkspaceID, b.BatchName, b.BaselineVersion, string(tn), string(fn), string(in), b.Status, b.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListOSPatchBatches(ctx context.Context, workspaceID string) ([]ports.OSPatchBatch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,batch_name,baseline_version,target_nodes_json,failed_nodes_json,incomplete_nodes_json,status,updated_at FROM os_patch_batches WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.OSPatchBatch{}
	for rows.Next() {
		var x ports.OSPatchBatch
		var tn, fn, in, ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.BatchName, &x.BaselineVersion, &tn, &fn, &in, &x.Status, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tn), &x.TargetNodes)
		_ = json.Unmarshal([]byte(fn), &x.FailedNodes)
		_ = json.Unmarshal([]byte(in), &x.IncompleteNodes)
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertRunnerQuotaPool(ctx context.Context, q ports.RunnerQuotaPool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lbl, _ := json.Marshal(q.Labels)
	pp := 0
	if q.ProtectedPool {
		pp = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO runner_quota_pools(id,workspace_id,project_id,labels_json,priority,max_concurrent,active_jobs,protected_pool,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET priority=excluded.priority,max_concurrent=excluded.max_concurrent,active_jobs=excluded.active_jobs,protected_pool=excluded.protected_pool,updated_at=excluded.updated_at`,
		q.ID, q.WorkspaceID, q.ProjectID, string(lbl), q.Priority, q.MaxConcurrent, q.ActiveJobs, pp, q.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListRunnerQuotaPools(ctx context.Context, workspaceID string) ([]ports.RunnerQuotaPool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,labels_json,priority,max_concurrent,active_jobs,protected_pool,updated_at FROM runner_quota_pools WHERE workspace_id=? ORDER BY priority DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RunnerQuotaPool{}
	for rows.Next() {
		var x ports.RunnerQuotaPool
		var lbl, ts string
		var pp int
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ProjectID, &lbl, &x.Priority, &x.MaxConcurrent, &x.ActiveJobs, &pp, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lbl), &x.Labels)
		x.ProtectedPool = pp != 0
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCredentialRotation(ctx context.Context, r ports.CredentialRotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rem, _ := json.Marshal(r.RemainingTargets)
	nv, or := 0, 0
	if r.NewCredVerified {
		nv = 1
	}
	if r.OldCredRetired {
		or = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO credential_rotations(id,workspace_id,kind,target_id,new_cred_verified,old_cred_retired,remaining_targets_json,status,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET new_cred_verified=excluded.new_cred_verified,old_cred_retired=excluded.old_cred_retired,remaining_targets_json=excluded.remaining_targets_json,status=excluded.status,updated_at=excluded.updated_at`,
		r.ID, r.WorkspaceID, r.Kind, r.TargetID, nv, or, string(rem), r.Status, r.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListCredentialRotations(ctx context.Context, workspaceID string) ([]ports.CredentialRotation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,kind,target_id,new_cred_verified,old_cred_retired,remaining_targets_json,status,updated_at FROM credential_rotations WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CredentialRotation{}
	for rows.Next() {
		var x ports.CredentialRotation
		var rem, ts string
		var nv, or int
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Kind, &x.TargetID, &nv, &or, &rem, &x.Status, &ts); err != nil {
			return nil, err
		}
		x.NewCredVerified = nv != 0
		x.OldCredRetired = or != 0
		_ = json.Unmarshal([]byte(rem), &x.RemainingTargets)
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}
