package postgres

import (
	"context"
	"encoding/json"

	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertIncident(ctx context.Context, inc ports.Incident) error {
	ai, _ := json.Marshal(inc.ActionItems)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO incidents(id,workspace_id,service_id,severity,commander,on_call,linked_release_id,summary,action_items_json,status,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		 ON CONFLICT(id) DO UPDATE SET severity=EXCLUDED.severity,commander=EXCLUDED.commander,summary=EXCLUDED.summary,action_items_json=EXCLUDED.action_items_json,status=EXCLUDED.status`,
		inc.ID, inc.WorkspaceID, inc.ServiceID, inc.Severity, inc.Commander, inc.OnCall, inc.LinkedReleaseID, inc.Summary, string(ai), inc.Status, inc.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListIncidents(ctx context.Context, workspaceID string) ([]ports.Incident, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,severity,commander,on_call,linked_release_id,summary,action_items_json,status,created_at FROM incidents WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Incident{}
	for rows.Next() {
		var x ports.Incident
		var ai string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.Severity, &x.Commander, &x.OnCall, &x.LinkedReleaseID, &x.Summary, &ai, &x.Status, &x.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ai), &x.ActionItems)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertSLO(ctx context.Context, slo ports.SLODefinition) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO slo_definitions(id,workspace_id,service_id,target_availability,budget_remaining_pct,traffic_state,release_restricted,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT(id) DO UPDATE SET target_availability=EXCLUDED.target_availability,budget_remaining_pct=EXCLUDED.budget_remaining_pct,traffic_state=EXCLUDED.traffic_state,release_restricted=EXCLUDED.release_restricted,updated_at=EXCLUDED.updated_at`,
		slo.ID, slo.WorkspaceID, slo.ServiceID, slo.TargetAvailability, slo.BudgetRemainingPct, slo.TrafficState, slo.ReleaseRestricted, slo.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListSLOs(ctx context.Context, workspaceID string) ([]ports.SLODefinition, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,target_availability,budget_remaining_pct,traffic_state,release_restricted,updated_at FROM slo_definitions WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.SLODefinition{}
	for rows.Next() {
		var x ports.SLODefinition
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.TargetAvailability, &x.BudgetRemainingPct, &x.TrafficState, &x.ReleaseRestricted, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertMQTopic(ctx context.Context, t ports.MQTopic) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mq_topics(id,workspace_id,broker,topic,consumer_group,lag,dlq_count,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT(id) DO UPDATE SET lag=EXCLUDED.lag,dlq_count=EXCLUDED.dlq_count,updated_at=EXCLUDED.updated_at`,
		t.ID, t.WorkspaceID, t.Broker, t.Topic, t.ConsumerGroup, t.Lag, t.DLQCount, t.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListMQTopics(ctx context.Context, workspaceID string) ([]ports.MQTopic, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,broker,topic,consumer_group,lag,dlq_count,updated_at FROM mq_topics WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MQTopic{}
	for rows.Next() {
		var x ports.MQTopic
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Broker, &x.Topic, &x.ConsumerGroup, &x.Lag, &x.DLQCount, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateDBRestoreDrill(ctx context.Context, d ports.DBRestoreDrill) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO db_restore_drills(id,workspace_id,datasource_id,backup_success,isolated_restore_ok,recovery_seconds,prod_switch_approval_id,executed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		d.ID, d.WorkspaceID, d.DataSourceID, d.BackupSuccess, d.IsolatedRestoreOK, d.RecoverySeconds, d.ProdSwitchApprID, d.ExecutedAt.UTC(),
	)
	return err
}

func (s *Store) ListDBRestoreDrills(ctx context.Context, workspaceID string) ([]ports.DBRestoreDrill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,datasource_id,backup_success,isolated_restore_ok,recovery_seconds,prod_switch_approval_id,executed_at FROM db_restore_drills WHERE workspace_id=$1 ORDER BY executed_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DBRestoreDrill{}
	for rows.Next() {
		var x ports.DBRestoreDrill
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.DataSourceID, &x.BackupSuccess, &x.IsolatedRestoreOK, &x.RecoverySeconds, &x.ProdSwitchApprID, &x.ExecutedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertExternalConfigSync(ctx context.Context, cfg ports.ExternalConfigSync) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO external_config_syncs(id,workspace_id,provider,config_key,single_writer,expected_digest,actual_digest,drift_detected,status,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(id) DO UPDATE SET expected_digest=EXCLUDED.expected_digest,actual_digest=EXCLUDED.actual_digest,drift_detected=EXCLUDED.drift_detected,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`,
		cfg.ID, cfg.WorkspaceID, cfg.Provider, cfg.ConfigKey, cfg.SingleWriter, cfg.ExpectedDigest, cfg.ActualDigest, cfg.DriftDetected, cfg.Status, cfg.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListExternalConfigSyncs(ctx context.Context, workspaceID string) ([]ports.ExternalConfigSync, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,provider,config_key,single_writer,expected_digest,actual_digest,drift_detected,status,updated_at FROM external_config_syncs WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ExternalConfigSync{}
	for rows.Next() {
		var x ports.ExternalConfigSync
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Provider, &x.ConfigKey, &x.SingleWriter, &x.ExpectedDigest, &x.ActualDigest, &x.DriftDetected, &x.Status, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertGitOpsSyncState(ctx context.Context, g ports.GitOpsSyncState) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gitops_sync_states(id,workspace_id,tool,application,git_merged,workload_ready,release_status,checked_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT(id) DO UPDATE SET git_merged=EXCLUDED.git_merged,workload_ready=EXCLUDED.workload_ready,release_status=EXCLUDED.release_status,checked_at=EXCLUDED.checked_at`,
		g.ID, g.WorkspaceID, g.Tool, g.Application, g.GitMerged, g.WorkloadReady, g.ReleaseStatus, g.CheckedAt.UTC(),
	)
	return err
}

func (s *Store) ListGitOpsSyncStates(ctx context.Context, workspaceID string) ([]ports.GitOpsSyncState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,tool,application,git_merged,workload_ready,release_status,checked_at FROM gitops_sync_states WHERE workspace_id=$1 ORDER BY checked_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.GitOpsSyncState{}
	for rows.Next() {
		var x ports.GitOpsSyncState
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Tool, &x.Application, &x.GitMerged, &x.WorkloadReady, &x.ReleaseStatus, &x.CheckedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertOSPatchBatch(ctx context.Context, b ports.OSPatchBatch) error {
	tn, _ := json.Marshal(b.TargetNodes)
	fn, _ := json.Marshal(b.FailedNodes)
	in, _ := json.Marshal(b.IncompleteNodes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO os_patch_batches(id,workspace_id,batch_name,baseline_version,target_nodes_json,failed_nodes_json,incomplete_nodes_json,status,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(id) DO UPDATE SET failed_nodes_json=EXCLUDED.failed_nodes_json,incomplete_nodes_json=EXCLUDED.incomplete_nodes_json,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`,
		b.ID, b.WorkspaceID, b.BatchName, b.BaselineVersion, string(tn), string(fn), string(in), b.Status, b.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListOSPatchBatches(ctx context.Context, workspaceID string) ([]ports.OSPatchBatch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,batch_name,baseline_version,target_nodes_json,failed_nodes_json,incomplete_nodes_json,status,updated_at FROM os_patch_batches WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.OSPatchBatch{}
	for rows.Next() {
		var x ports.OSPatchBatch
		var tn, fn, in string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.BatchName, &x.BaselineVersion, &tn, &fn, &in, &x.Status, &x.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tn), &x.TargetNodes)
		_ = json.Unmarshal([]byte(fn), &x.FailedNodes)
		_ = json.Unmarshal([]byte(in), &x.IncompleteNodes)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertRunnerQuotaPool(ctx context.Context, q ports.RunnerQuotaPool) error {
	lbl, _ := json.Marshal(q.Labels)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO runner_quota_pools(id,workspace_id,project_id,labels_json,priority,max_concurrent,active_jobs,protected_pool,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(id) DO UPDATE SET priority=EXCLUDED.priority,max_concurrent=EXCLUDED.max_concurrent,active_jobs=EXCLUDED.active_jobs,protected_pool=EXCLUDED.protected_pool,updated_at=EXCLUDED.updated_at`,
		q.ID, q.WorkspaceID, q.ProjectID, string(lbl), q.Priority, q.MaxConcurrent, q.ActiveJobs, q.ProtectedPool, q.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListRunnerQuotaPools(ctx context.Context, workspaceID string) ([]ports.RunnerQuotaPool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,labels_json,priority,max_concurrent,active_jobs,protected_pool,updated_at FROM runner_quota_pools WHERE workspace_id=$1 ORDER BY priority DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RunnerQuotaPool{}
	for rows.Next() {
		var x ports.RunnerQuotaPool
		var lbl string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.ProjectID, &lbl, &x.Priority, &x.MaxConcurrent, &x.ActiveJobs, &x.ProtectedPool, &x.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lbl), &x.Labels)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCredentialRotation(ctx context.Context, r ports.CredentialRotation) error {
	rem, _ := json.Marshal(r.RemainingTargets)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO credential_rotations(id,workspace_id,kind,target_id,new_cred_verified,old_cred_retired,remaining_targets_json,status,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(id) DO UPDATE SET new_cred_verified=EXCLUDED.new_cred_verified,old_cred_retired=EXCLUDED.old_cred_retired,remaining_targets_json=EXCLUDED.remaining_targets_json,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`,
		r.ID, r.WorkspaceID, r.Kind, r.TargetID, r.NewCredVerified, r.OldCredRetired, string(rem), r.Status, r.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListCredentialRotations(ctx context.Context, workspaceID string) ([]ports.CredentialRotation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,kind,target_id,new_cred_verified,old_cred_retired,remaining_targets_json,status,updated_at FROM credential_rotations WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CredentialRotation{}
	for rows.Next() {
		var x ports.CredentialRotation
		var rem string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Kind, &x.TargetID, &x.NewCredVerified, &x.OldCredRetired, &rem, &x.Status, &x.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rem), &x.RemainingTargets)
		out = append(out, x)
	}
	return out, rows.Err()
}
