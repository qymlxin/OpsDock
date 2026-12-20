package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// --- Jobs, Locks, Idempotency, External Events, Schedules, Audit ---

func (s *Store) EnqueueJob(ctx context.Context, j ports.Job) error {
	now := time.Now().UTC()
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	if j.UpdatedAt.IsZero() {
		j.UpdatedAt = now
	}
	if j.Status == "" {
		j.Status = "pending"
	}
	if j.MaxAttempts <= 0 {
		j.MaxAttempts = 3
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO jobs(id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.ID, j.WorkspaceID, j.Kind, j.PluginID, j.PluginVersion, j.NetworkZone, j.ResourceKey, j.OperationID, j.PayloadJSON, j.Status, j.OwnerNode, j.ClaimGeneration, j.Attempts, j.MaxAttempts, ts(j.LeaseUntil), j.LastError, ts(j.CreatedAt), ts(j.UpdatedAt))
	return mapConflict(err, "job already exists")
}

func (s *Store) ClaimNextJob(ctx context.Context, nodeID string, plugins []string, networkZone string, leaseDur time.Duration) (ports.Job, bool, error) {
	if rec, _ := s.IsRecoveryMode(ctx); rec {
		return ports.Job{}, false, nil
	}
	if leaseDur <= 0 {
		leaseDur = 30 * time.Second
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ports.Job{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	nowStr := ts(now)

	rows, err := tx.QueryContext(ctx, `SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE status='pending' OR (status='leased' AND lease_until <> '' AND lease_until <= ?)
		ORDER BY created_at ASC`, nowStr)
	if err != nil {
		return ports.Job{}, false, err
	}
	var candidates []ports.Job
	for rows.Next() {
		var j ports.Job
		var lu, ca, ua string
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &ca, &ua); err != nil {
			rows.Close()
			return ports.Job{}, false, err
		}
		j.LeaseUntil = parseTS(lu)
		j.CreatedAt = parseTS(ca)
		j.UpdatedAt = parseTS(ua)
		candidates = append(candidates, j)
	}
	rows.Close()

	pluginSet := make(map[string]bool, len(plugins))
	for _, p := range plugins {
		pluginSet[p] = true
	}

	var chosen *ports.Job
	for i := range candidates {
		c := &candidates[i]
		if c.PluginID != "" && len(pluginSet) > 0 && !pluginSet[c.PluginID] {
			continue
		}
		if c.NetworkZone != "" && networkZone != "" && c.NetworkZone != networkZone {
			continue
		}
		chosen = c
		break
	}
	if chosen == nil {
		return ports.Job{}, false, nil
	}

	newGen := chosen.ClaimGeneration + 1
	leaseUntil := now.Add(leaseDur)
	res, err := tx.ExecContext(ctx, `UPDATE jobs SET status='leased', owner_node=?, claim_generation=?, attempts=attempts+1, lease_until=?, updated_at=?
		WHERE id=? AND claim_generation=?`, nodeID, newGen, ts(leaseUntil), nowStr, chosen.ID, chosen.ClaimGeneration)
	if err != nil {
		return ports.Job{}, false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ports.Job{}, false, nil
	}
	if err := tx.Commit(); err != nil {
		return ports.Job{}, false, err
	}
	chosen.Status = "leased"
	chosen.OwnerNode = nodeID
	chosen.ClaimGeneration = newGen
	chosen.Attempts++
	chosen.LeaseUntil = leaseUntil
	chosen.UpdatedAt = now
	return *chosen, true, nil
}

func (s *Store) RenewJobLease(ctx context.Context, jobID, nodeID string, generation int64, leaseDur time.Duration) (bool, error) {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET lease_until=?, updated_at=?
		WHERE id=? AND owner_node=? AND claim_generation=? AND status='leased' AND lease_until > ?`,
		ts(now.Add(leaseDur)), ts(now), jobID, nodeID, generation, ts(now))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) CompleteJob(ctx context.Context, jobID, nodeID string, generation int64, status, lastError string) (bool, error) {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET status=?, last_error=?, lease_until='', updated_at=?
		WHERE id=? AND owner_node=? AND claim_generation=? AND status='leased'`,
		status, lastError, ts(now), jobID, nodeID, generation)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) GetJob(ctx context.Context, id string) (ports.Job, error) {
	var j ports.Job
	var lu, ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE id=?`, id).Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return j, kernel.NewError(kernel.ErrCodeNotFound, "job not found")
	}
	j.LeaseUntil = parseTS(lu)
	j.CreatedAt = parseTS(ca)
	j.UpdatedAt = parseTS(ua)
	return j, err
}

func (s *Store) ListJobsByStatus(ctx context.Context, statuses []string) ([]ports.Job, error) {
	if len(statuses) == 0 {
		return []ports.Job{}, nil
	}
	placeholders := make([]string, len(statuses))
	args := make([]any, len(statuses))
	for i, st := range statuses {
		placeholders[i] = "?"
		args[i] = st
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE status IN (`+strings.Join(placeholders, ",")+`) ORDER BY created_at ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Job{}
	for rows.Next() {
		var j ports.Job
		var lu, ca, ua string
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &ca, &ua); err != nil {
			return nil, err
		}
		j.LeaseUntil = parseTS(lu)
		j.CreatedAt = parseTS(ca)
		j.UpdatedAt = parseTS(ua)
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) ListAllJobs(ctx context.Context, workspaceID string) ([]ports.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Job{}
	for rows.Next() {
		var j ports.Job
		var lu, ca, ua string
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &ca, &ua); err != nil {
			return nil, err
		}
		j.LeaseUntil = parseTS(lu)
		j.CreatedAt = parseTS(ca)
		j.UpdatedAt = parseTS(ua)
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) AcquireResourceLock(ctx context.Context, resourceKey, ownerID string, ttl time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	exp := now.Add(ttl)
	_, err := s.db.ExecContext(ctx, `DELETE FROM resource_locks WHERE resource_key=? AND expires_at <= ?`, resourceKey, ts(now))
	if err != nil {
		return false, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO resource_locks(resource_key, owner_id, expires_at) VALUES(?,?,?)`, resourceKey, ownerID, ts(exp))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		return true, nil
	}
	// Allow re-entrant renewal by same owner
	res, err = s.db.ExecContext(ctx, `UPDATE resource_locks SET expires_at=? WHERE resource_key=? AND owner_id=?`, ts(exp), resourceKey, ownerID)
	if err != nil {
		return false, err
	}
	n, _ = res.RowsAffected()
	return n > 0, nil
}

func (s *Store) ReleaseResourceLock(ctx context.Context, resourceKey, ownerID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM resource_locks WHERE resource_key=? AND owner_id=?`, resourceKey, ownerID)
	return err
}

func (s *Store) GetIdempotency(ctx context.Context, wsID, actorID, op, key string) (ports.IdempotencyRecord, bool, error) {
	var rec ports.IdempotencyRecord
	var ca string
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, actor_id, operation, idem_key, request_hash, status_code, response_body, created_at
		FROM idempotency_keys WHERE workspace_id=? AND actor_id=? AND operation=? AND idem_key=?`,
		wsID, actorID, op, key).Scan(&rec.WorkspaceID, &rec.ActorID, &rec.Operation, &rec.Key, &rec.RequestHash, &rec.StatusCode, &rec.ResponseBody, &ca)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, false, nil
	}
	rec.CreatedAt = parseTS(ca)
	return rec, err == nil, err
}

func (s *Store) SaveIdempotency(ctx context.Context, rec ports.IdempotencyRecord) error {
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO idempotency_keys(workspace_id, actor_id, operation, idem_key, request_hash, status_code, response_body, created_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		rec.WorkspaceID, rec.ActorID, rec.Operation, rec.Key, rec.RequestHash, rec.StatusCode, rec.ResponseBody, ts(rec.CreatedAt))
	return err
}

func (s *Store) RecordExternalEvent(ctx context.Context, rec ports.ExternalEventRecord) (bool, error) {
	if rec.ProcessedAt.IsZero() {
		rec.ProcessedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO external_events(provider, org, event_id, payload_hash, processed_at) VALUES(?,?,?,?,?)`,
		rec.Provider, rec.Org, rec.EventID, rec.PayloadHash, ts(rec.ProcessedAt))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) CreateSchedule(ctx context.Context, sc ports.ScheduleRecord) (bool, error) {
	if sc.Status == "" {
		sc.Status = "pending"
	}
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO schedules(id, workspace_id, plan_id, plan_digest, generation, scheduled_at, timezone, status, release_id)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		sc.ID, sc.WorkspaceID, sc.PlanID, sc.PlanDigest, sc.Generation, ts(sc.ScheduledAt), sc.Timezone, sc.Status, sc.ReleaseID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) ListDueSchedules(ctx context.Context, now time.Time) ([]ports.ScheduleRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, plan_id, plan_digest, generation, scheduled_at, timezone, status, release_id
		FROM schedules WHERE status='pending' AND scheduled_at <= ? ORDER BY scheduled_at ASC`, ts(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ScheduleRecord{}
	for rows.Next() {
		var sc ports.ScheduleRecord
		var sa string
		if err := rows.Scan(&sc.ID, &sc.WorkspaceID, &sc.PlanID, &sc.PlanDigest, &sc.Generation, &sa, &sc.Timezone, &sc.Status, &sc.ReleaseID); err != nil {
			return nil, err
		}
		sc.ScheduledAt = parseTS(sa)
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) MarkScheduleTriggered(ctx context.Context, id, releaseID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE schedules SET status='triggered', release_id=? WHERE id=? AND status='pending'`, releaseID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) UpsertNodeCapability(ctx context.Context, nc ports.NodeCapability) error {
	if nc.HeartbeatAt.IsZero() {
		nc.HeartbeatAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO node_capabilities(node_id, roles_json, network_zone, config_epoch, plugins_json, versions_json, healthy, heartbeat_at)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(node_id) DO UPDATE SET roles_json=excluded.roles_json, network_zone=excluded.network_zone,
		config_epoch=excluded.config_epoch, plugins_json=excluded.plugins_json, versions_json=excluded.versions_json,
		healthy=excluded.healthy, heartbeat_at=excluded.heartbeat_at`,
		nc.NodeID, mustJSON(nc.Roles), nc.NetworkZone, nc.ConfigEpoch, mustJSON(nc.Plugins), mustJSON(nc.Versions), boolToInt(nc.Healthy), ts(nc.HeartbeatAt))
	return err
}

func (s *Store) ListNodeCapabilities(ctx context.Context) ([]ports.NodeCapability, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT node_id, roles_json, network_zone, config_epoch, plugins_json, versions_json, healthy, heartbeat_at FROM node_capabilities ORDER BY node_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.NodeCapability{}
	for rows.Next() {
		var nc ports.NodeCapability
		var rJSON, pJSON, vJSON, hb string
		var healthy int
		if err := rows.Scan(&nc.NodeID, &rJSON, &nc.NetworkZone, &nc.ConfigEpoch, &pJSON, &vJSON, &healthy, &hb); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rJSON), &nc.Roles)
		_ = json.Unmarshal([]byte(pJSON), &nc.Plugins)
		_ = json.Unmarshal([]byte(vJSON), &nc.Versions)
		nc.Healthy = healthy != 0
		nc.HeartbeatAt = parseTS(hb)
		out = append(out, nc)
	}
	return out, rows.Err()
}

func (s *Store) GetClusterConfigState(ctx context.Context) (ports.ClusterConfigState, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM system_state WHERE key='cluster_config'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.ClusterConfigState{DesiredEpoch: 1, EffectiveEpoch: 1, DisabledPlugins: []string{}}, nil
	}
	var st ports.ClusterConfigState
	_ = json.Unmarshal([]byte(raw), &st)
	return st, err
}

func (s *Store) UpdateClusterConfigState(ctx context.Context, st ports.ClusterConfigState) error {
	if st.UpdatedAt.IsZero() {
		st.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO system_state(key, value, updated_at) VALUES('cluster_config',?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		mustJSON(st), ts(st.UpdatedAt))
	return err
}

func (s *Store) RecordAudit(ctx context.Context, evt ports.AuditEvent) error {
	if evt.CreatedAt.IsZero() {
		evt.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_events(id, workspace_id, project_id, target_id, change_id, actor_id, actor_name, action, resource, resource_id, outcome, reason, request_id, details_json, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		evt.ID, evt.WorkspaceID, evt.ProjectID, evt.TargetID, evt.ChangeID, evt.ActorID, evt.ActorName, evt.Action, evt.Resource, evt.ResourceID, evt.Outcome, evt.Reason, evt.RequestID, evt.DetailsJSON, ts(evt.CreatedAt))
	return err
}

func (s *Store) ListAudit(ctx context.Context, filter ports.AuditFilter) ([]ports.AuditEvent, error) {
	q := `SELECT id, workspace_id, project_id, target_id, change_id, actor_id, actor_name, action, resource, resource_id, outcome, reason, request_id, details_json, created_at
		FROM audit_events WHERE workspace_id=?`
	args := []any{filter.WorkspaceID}
	if filter.ProjectID != "" {
		q += ` AND project_id=?`
		args = append(args, filter.ProjectID)
	}
	if filter.TargetID != "" {
		q += ` AND target_id=?`
		args = append(args, filter.TargetID)
	}
	if filter.ChangeID != "" {
		q += ` AND change_id=?`
		args = append(args, filter.ChangeID)
	}
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.AuditEvent{}
	for rows.Next() {
		var e ports.AuditEvent
		var ca string
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.ProjectID, &e.TargetID, &e.ChangeID, &e.ActorID, &e.ActorName, &e.Action, &e.Resource, &e.ResourceID, &e.Outcome, &e.Reason, &e.RequestID, &e.DetailsJSON, &ca); err != nil {
			return nil, err
		}
		e.CreatedAt = parseTS(ca)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) SetRecoveryMode(ctx context.Context, enabled bool) error {
	v := "false"
	if enabled {
		v = "true"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO system_state(key, value, updated_at) VALUES('recovery_mode',?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, v, ts(time.Now().UTC()))
	return err
}

func (s *Store) IsRecoveryMode(ctx context.Context) (bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM system_state WHERE key='recovery_mode'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return v == "true", err
}
