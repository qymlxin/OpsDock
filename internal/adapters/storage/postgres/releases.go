package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// --- Release Plans, Releases, Events, Approvals, Jobs (SKIP LOCKED), Audit ---

func (s *Store) CreateReleasePlan(ctx context.Context, p ports.ReleasePlan) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO release_plans(workspace_id, id, project_id, bundle_id, bundle_revision, service_id, unit_id, plan_digest, policy_version, approval_required, approval_provider, plan_json, status, created_by, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		p.WorkspaceID, p.ID, p.ProjectID, p.BundleID, p.BundleRevision, p.ServiceID, p.UnitID, p.PlanDigest, p.PolicyVersion, p.ApprovalRequired, p.ApprovalProvider, mustJSON(p), p.Status, p.CreatedBy, p.CreatedAt.UTC())
	if err != nil {
		return mapConflict(err, "release plan already exists")
	}
	for _, tp := range p.TargetPlans {
		for _, eb := range tp.Bindings {
			_, _ = tx.ExecContext(ctx, `INSERT INTO material_version_refs(workspace_id, version_id, ref_kind, ref_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
				p.WorkspaceID, eb.VersionID, "plan", p.ID)
		}
	}
	return tx.Commit()
}

func (s *Store) GetReleasePlan(ctx context.Context, workspaceID, id string) (ports.ReleasePlan, error) {
	var p ports.ReleasePlan
	var planJSON string
	err := s.db.QueryRowContext(ctx, `SELECT plan_json FROM release_plans WHERE workspace_id=$1 AND id=$2`, workspaceID, id).Scan(&planJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return p, kernel.NewError(kernel.ErrCodeNotFound, "release plan not found")
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(planJSON), &p); err != nil {
		return p, err
	}
	return p, nil
}

func (s *Store) CreateRelease(ctx context.Context, r ports.Release, targets []ports.ReleaseTargetState) error {
	now := time.Now().UTC()
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	if r.UpdatedAt.IsZero() {
		r.UpdatedAt = now
	}
	if r.Version <= 0 {
		r.Version = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO releases(workspace_id, id, project_id, plan_id, plan_digest, service_id, unit_id, status, version, current_batch, approval_id, is_rollback, parent_release_id, rollback_scope, execution_label, last_event_seq, created_by, created_at, updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		r.WorkspaceID, r.ID, r.ProjectID, r.PlanID, r.PlanDigest, r.ServiceID, r.UnitID, string(r.Status), r.Version, r.CurrentBatch, r.ApprovalID, r.IsRollback, r.ParentReleaseID, r.RollbackScope, r.ExecutionLabel, r.LastEventSeq, r.CreatedBy, r.CreatedAt.UTC(), r.UpdatedAt.UTC())
	if err != nil {
		return mapConflict(err, "release already exists")
	}
	for _, rt := range targets {
		if rt.UpdatedAt.IsZero() {
			rt.UpdatedAt = now
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO release_targets(release_id, target_id, batch_index, status, baseline_versions_json, desired_versions_json, actual_versions_json, operation_id, external_run_id, health_status, last_error, evidence, updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			r.ID, rt.TargetID, rt.BatchIndex, rt.Status, mustJSON(rt.BaselineVersions), mustJSON(rt.DesiredVersions), mustJSON(rt.ActualVersions), rt.OperationID, rt.ExternalRunID, rt.HealthStatus, rt.LastError, rt.Evidence, rt.UpdatedAt.UTC())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetRelease(ctx context.Context, workspaceID, id string) (ports.Release, error) {
	var r ports.Release
	var st string
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, id, project_id, plan_id, plan_digest, service_id, unit_id, status, version, current_batch, approval_id, is_rollback, parent_release_id, rollback_scope, execution_label, last_event_seq, created_by, created_at, updated_at
		FROM releases WHERE workspace_id=$1 AND id=$2`, workspaceID, id).Scan(
		&r.WorkspaceID, &r.ID, &r.ProjectID, &r.PlanID, &r.PlanDigest, &r.ServiceID, &r.UnitID, &st, &r.Version, &r.CurrentBatch, &r.ApprovalID, &r.IsRollback, &r.ParentReleaseID, &r.RollbackScope, &r.ExecutionLabel, &r.LastEventSeq, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, kernel.NewError(kernel.ErrCodeNotFound, "release not found")
	}
	r.Status = ports.ReleaseStatus(st)
	targets, err := s.ListReleaseTargets(ctx, r.ID)
	if err == nil {
		r.Targets = make(map[string]ports.ReleaseTargetState, len(targets))
		for _, t := range targets {
			r.Targets[t.TargetID] = t
		}
	}
	return r, nil
}

func (s *Store) ListReleases(ctx context.Context, workspaceID string) ([]ports.Release, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, project_id, plan_id, plan_digest, service_id, unit_id, status, version, current_batch, approval_id, is_rollback, parent_release_id, rollback_scope, execution_label, last_event_seq, created_by, created_at, updated_at
		FROM releases WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Release{}
	for rows.Next() {
		var r ports.Release
		var st string
		if err := rows.Scan(&r.WorkspaceID, &r.ID, &r.ProjectID, &r.PlanID, &r.PlanDigest, &r.ServiceID, &r.UnitID, &st, &r.Version, &r.CurrentBatch, &r.ApprovalID, &r.IsRollback, &r.ParentReleaseID, &r.RollbackScope, &r.ExecutionLabel, &r.LastEventSeq, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Status = ports.ReleaseStatus(st)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateReleaseStatus(ctx context.Context, workspaceID, id string, expectedVersion int, status ports.ReleaseStatus, currentBatch int) error {
	res, err := s.db.ExecContext(ctx, `UPDATE releases SET status=$1, current_batch=$2, version=version+1, updated_at=NOW()
		WHERE workspace_id=$3 AND id=$4 AND version=$5`,
		string(status), currentBatch, workspaceID, id, expectedVersion)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeConflict, "release version conflict; reload before retrying")
	}
	return nil
}

func (s *Store) UpsertReleaseTarget(ctx context.Context, rt ports.ReleaseTargetState) error {
	if rt.UpdatedAt.IsZero() {
		rt.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO release_targets(release_id, target_id, batch_index, status, baseline_versions_json, desired_versions_json, actual_versions_json, operation_id, external_run_id, health_status, last_error, evidence, updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT(release_id, target_id) DO UPDATE SET batch_index=EXCLUDED.batch_index, status=EXCLUDED.status,
		baseline_versions_json=EXCLUDED.baseline_versions_json, desired_versions_json=EXCLUDED.desired_versions_json,
		actual_versions_json=EXCLUDED.actual_versions_json, operation_id=EXCLUDED.operation_id,
		external_run_id=EXCLUDED.external_run_id, health_status=EXCLUDED.health_status,
		last_error=EXCLUDED.last_error, evidence=EXCLUDED.evidence, updated_at=EXCLUDED.updated_at`,
		rt.ReleaseID, rt.TargetID, rt.BatchIndex, rt.Status, mustJSON(rt.BaselineVersions), mustJSON(rt.DesiredVersions), mustJSON(rt.ActualVersions), rt.OperationID, rt.ExternalRunID, rt.HealthStatus, rt.LastError, rt.Evidence, rt.UpdatedAt.UTC())
	return err
}

func (s *Store) ListReleaseTargets(ctx context.Context, releaseID string) ([]ports.ReleaseTargetState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT release_id, target_id, batch_index, status, baseline_versions_json, desired_versions_json, actual_versions_json, operation_id, external_run_id, health_status, last_error, evidence, updated_at
		FROM release_targets WHERE release_id=$1 ORDER BY batch_index, target_id`, releaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ReleaseTargetState{}
	for rows.Next() {
		var rt ports.ReleaseTargetState
		var bJSON, dJSON, aJSON string
		if err := rows.Scan(&rt.ReleaseID, &rt.TargetID, &rt.BatchIndex, &rt.Status, &bJSON, &dJSON, &aJSON, &rt.OperationID, &rt.ExternalRunID, &rt.HealthStatus, &rt.LastError, &rt.Evidence, &rt.UpdatedAt); err != nil {
			return nil, err
		}
		rt.BaselineVersions = map[string]string{}
		rt.DesiredVersions = map[string]string{}
		rt.ActualVersions = map[string]string{}
		_ = json.Unmarshal([]byte(bJSON), &rt.BaselineVersions)
		_ = json.Unmarshal([]byte(dJSON), &rt.DesiredVersions)
		_ = json.Unmarshal([]byte(aJSON), &rt.ActualVersions)
		out = append(out, rt)
	}
	return out, rows.Err()
}

// AppendReleaseEvent locks the parent release row inside a transaction to guarantee strictly monotonic event seq across replicas (ARC-11).
func (s *Store) AppendReleaseEvent(ctx context.Context, releaseID, eventType, targetID, payload string) (ports.ReleaseEvent, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ports.ReleaseEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var seq int64
	if err := tx.QueryRowContext(ctx, `UPDATE releases SET last_event_seq=last_event_seq+1, updated_at=NOW() WHERE id=$1 RETURNING last_event_seq`, releaseID).Scan(&seq); err != nil {
		return ports.ReleaseEvent{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO release_events(release_id, seq, event_type, target_id, payload_json, created_at) VALUES($1,$2,$3,$4,$5,$6)`,
		releaseID, seq, eventType, targetID, payload, now); err != nil {
		return ports.ReleaseEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return ports.ReleaseEvent{}, err
	}
	return ports.ReleaseEvent{ReleaseID: releaseID, Seq: seq, EventType: eventType, TargetID: targetID, Payload: payload, CreatedAt: now}, nil
}

func (s *Store) ListReleaseEvents(ctx context.Context, releaseID string, afterSeq int64, limit int) ([]ports.ReleaseEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT release_id, seq, event_type, target_id, payload_json, created_at
		FROM release_events WHERE release_id=$1 AND seq>$2 ORDER BY seq ASC LIMIT $3`, releaseID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ReleaseEvent{}
	for rows.Next() {
		var ev ports.ReleaseEvent
		if err := rows.Scan(&ev.ReleaseID, &ev.Seq, &ev.EventType, &ev.TargetID, &ev.Payload, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) CreateApproval(ctx context.Context, a ports.Approval) error {
	now := time.Now().UTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	if a.UpdatedAt.IsZero() {
		a.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO approvals(workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		a.WorkspaceID, a.ID, a.ProjectID, a.ReleaseID, a.PlanID, a.PlanDigest, a.PolicyVersion, a.Provider, a.ExternalID, a.DeepLink, a.ApplicantID, a.ApproverID, string(a.Status), a.Reason, a.ExpiresAt.UTC(), a.CreatedAt.UTC(), a.UpdatedAt.UTC())
	return mapConflict(err, "approval already exists")
}

func (s *Store) GetApproval(ctx context.Context, workspaceID, id string) (ports.Approval, error) {
	var a ports.Approval
	var st string
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at
		FROM approvals WHERE workspace_id=$1 AND id=$2`, workspaceID, id).Scan(
		&a.WorkspaceID, &a.ID, &a.ProjectID, &a.ReleaseID, &a.PlanID, &a.PlanDigest, &a.PolicyVersion, &a.Provider, &a.ExternalID, &a.DeepLink, &a.ApplicantID, &a.ApproverID, &st, &a.Reason, &a.ExpiresAt, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return a, kernel.NewError(kernel.ErrCodeNotFound, "approval not found")
	}
	a.Status = ports.ApprovalStatus(st)
	return a, err
}

func (s *Store) GetApprovalByExternalID(ctx context.Context, provider, externalID string) (ports.Approval, error) {
	var a ports.Approval
	var st string
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at
		FROM approvals WHERE provider=$1 AND external_id=$2`, provider, externalID).Scan(
		&a.WorkspaceID, &a.ID, &a.ProjectID, &a.ReleaseID, &a.PlanID, &a.PlanDigest, &a.PolicyVersion, &a.Provider, &a.ExternalID, &a.DeepLink, &a.ApplicantID, &a.ApproverID, &st, &a.Reason, &a.ExpiresAt, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return a, kernel.NewError(kernel.ErrCodeNotFound, "approval not found")
	}
	a.Status = ports.ApprovalStatus(st)
	return a, err
}

func (s *Store) ListApprovals(ctx context.Context, workspaceID string) ([]ports.Approval, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at
		FROM approvals WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Approval{}
	for rows.Next() {
		var a ports.Approval
		var st string
		if err := rows.Scan(&a.WorkspaceID, &a.ID, &a.ProjectID, &a.ReleaseID, &a.PlanID, &a.PlanDigest, &a.PolicyVersion, &a.Provider, &a.ExternalID, &a.DeepLink, &a.ApplicantID, &a.ApproverID, &st, &a.Reason, &a.ExpiresAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.Status = ports.ApprovalStatus(st)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateApprovalStatus(ctx context.Context, workspaceID, id string, status ports.ApprovalStatus, approverID, reason string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE approvals SET status=$1, approver_id=$2, reason=$3, updated_at=NOW() WHERE workspace_id=$4 AND id=$5 AND status='pending'`,
		string(status), approverID, reason, workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("approval %s already finalized or missing", id))
	}
	return nil
}

// --- Jobs (FOR UPDATE SKIP LOCKED + DB clock lease) ---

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
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		j.ID, j.WorkspaceID, j.Kind, j.PluginID, j.PluginVersion, j.NetworkZone, j.ResourceKey, j.OperationID, j.PayloadJSON, j.Status, j.OwnerNode, j.ClaimGeneration, j.Attempts, j.MaxAttempts, nullTime(j.LeaseUntil), j.LastError, j.CreatedAt.UTC(), j.UpdatedAt.UTC())
	return mapConflict(err, "job already exists")
}

func (s *Store) ClaimNextJob(ctx context.Context, nodeID string, plugins []string, networkZone string, leaseDur time.Duration) (ports.Job, bool, error) {
	if rec, _ := s.IsRecoveryMode(ctx); rec {
		return ports.Job{}, false, nil
	}
	if leaseDur <= 0 {
		leaseDur = 30 * time.Second
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ports.Job{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	// Build capability filter
	args := []any{}
	conds := []string{"(status='pending' OR (status='leased' AND lease_until IS NOT NULL AND lease_until <= NOW()))"}
	if len(plugins) > 0 {
		ph := make([]string, len(plugins))
		for i, p := range plugins {
			args = append(args, p)
			ph[i] = fmt.Sprintf("$%d", len(args))
		}
		conds = append(conds, fmt.Sprintf("(plugin_id='' OR plugin_id IN (%s))", strings.Join(ph, ",")))
	}
	if networkZone != "" {
		args = append(args, networkZone)
		conds = append(conds, fmt.Sprintf("(network_zone='' OR network_zone=$%d)", len(args)))
	}

	q := fmt.Sprintf(`SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE %s ORDER BY created_at ASC LIMIT 1 FOR UPDATE SKIP LOCKED`, strings.Join(conds, " AND "))

	var j ports.Job
	var lu sql.NullTime
	err = tx.QueryRowContext(ctx, q, args...).Scan(
		&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.Job{}, false, nil
	}
	if err != nil {
		return ports.Job{}, false, err
	}

	var newLease time.Time
	err = tx.QueryRowContext(ctx, `UPDATE jobs SET status='leased', owner_node=$1, claim_generation=claim_generation+1, attempts=attempts+1,
		lease_until=NOW() + ($2 || ' milliseconds')::interval, updated_at=NOW()
		WHERE id=$3 RETURNING claim_generation, attempts, lease_until`,
		nodeID, fmt.Sprintf("%d", leaseDur.Milliseconds()), j.ID).Scan(&j.ClaimGeneration, &j.Attempts, &newLease)
	if err != nil {
		return ports.Job{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return ports.Job{}, false, err
	}
	j.Status = "leased"
	j.OwnerNode = nodeID
	j.LeaseUntil = newLease
	return j, true, nil
}

func (s *Store) RenewJobLease(ctx context.Context, jobID, nodeID string, generation int64, leaseDur time.Duration) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET lease_until=NOW() + ($1 || ' milliseconds')::interval, updated_at=NOW()
		WHERE id=$2 AND owner_node=$3 AND claim_generation=$4 AND status='leased' AND lease_until > NOW()`,
		fmt.Sprintf("%d", leaseDur.Milliseconds()), jobID, nodeID, generation)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) CompleteJob(ctx context.Context, jobID, nodeID string, generation int64, status, lastError string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET status=$1, last_error=$2, lease_until=NULL, updated_at=NOW()
		WHERE id=$3 AND owner_node=$4 AND claim_generation=$5 AND status='leased'`,
		status, lastError, jobID, nodeID, generation)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) GetJob(ctx context.Context, id string) (ports.Job, error) {
	var j ports.Job
	var lu sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE id=$1`, id).Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return j, kernel.NewError(kernel.ErrCodeNotFound, "job not found")
	}
	if lu.Valid {
		j.LeaseUntil = lu.Time
	}
	return j, err
}

func (s *Store) ListJobsByStatus(ctx context.Context, statuses []string) ([]ports.Job, error) {
	if len(statuses) == 0 {
		return []ports.Job{}, nil
	}
	ph := make([]string, len(statuses))
	args := make([]any, len(statuses))
	for i, st := range statuses {
		ph[i] = fmt.Sprintf("$%d", i+1)
		args[i] = st
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE status IN (%s) ORDER BY created_at ASC`, strings.Join(ph, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Job{}
	for rows.Next() {
		var j ports.Job
		var lu sql.NullTime
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		if lu.Valid {
			j.LeaseUntil = lu.Time
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) ListAllJobs(ctx context.Context, workspaceID string) ([]ports.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
		FROM jobs WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Job{}
	for rows.Next() {
		var j ports.Job
		var lu sql.NullTime
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.PluginID, &j.PluginVersion, &j.NetworkZone, &j.ResourceKey, &j.OperationID, &j.PayloadJSON, &j.Status, &j.OwnerNode, &j.ClaimGeneration, &j.Attempts, &j.MaxAttempts, &lu, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		if lu.Valid {
			j.LeaseUntil = lu.Time
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) AcquireResourceLock(ctx context.Context, resourceKey, ownerID string, ttl time.Duration) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO resource_locks(resource_key, owner_id, expires_at)
		VALUES($1, $2, NOW() + ($3 || ' milliseconds')::interval)
		ON CONFLICT(resource_key) DO UPDATE SET owner_id=EXCLUDED.owner_id, expires_at=EXCLUDED.expires_at
		WHERE resource_locks.expires_at <= NOW() OR resource_locks.owner_id = $2`,
		resourceKey, ownerID, fmt.Sprintf("%d", ttl.Milliseconds()))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) ReleaseResourceLock(ctx context.Context, resourceKey, ownerID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM resource_locks WHERE resource_key=$1 AND owner_id=$2`, resourceKey, ownerID)
	return err
}

func (s *Store) GetIdempotency(ctx context.Context, wsID, actorID, op, key string) (ports.IdempotencyRecord, bool, error) {
	var rec ports.IdempotencyRecord
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, actor_id, operation, idem_key, request_hash, status_code, response_body, created_at
		FROM idempotency_keys WHERE workspace_id=$1 AND actor_id=$2 AND operation=$3 AND idem_key=$4`,
		wsID, actorID, op, key).Scan(&rec.WorkspaceID, &rec.ActorID, &rec.Operation, &rec.Key, &rec.RequestHash, &rec.StatusCode, &rec.ResponseBody, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, false, nil
	}
	return rec, err == nil, err
}

func (s *Store) SaveIdempotency(ctx context.Context, rec ports.IdempotencyRecord) error {
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO idempotency_keys(workspace_id, actor_id, operation, idem_key, request_hash, status_code, response_body, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING`,
		rec.WorkspaceID, rec.ActorID, rec.Operation, rec.Key, rec.RequestHash, rec.StatusCode, rec.ResponseBody, rec.CreatedAt.UTC())
	return err
}

func (s *Store) RecordExternalEvent(ctx context.Context, rec ports.ExternalEventRecord) (bool, error) {
	if rec.ProcessedAt.IsZero() {
		rec.ProcessedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO external_events(provider, org, event_id, payload_hash, processed_at)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
		rec.Provider, rec.Org, rec.EventID, rec.PayloadHash, rec.ProcessedAt.UTC())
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
	res, err := s.db.ExecContext(ctx, `INSERT INTO schedules(id, workspace_id, plan_id, plan_digest, generation, scheduled_at, timezone, status, release_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`,
		sc.ID, sc.WorkspaceID, sc.PlanID, sc.PlanDigest, sc.Generation, sc.ScheduledAt.UTC(), sc.Timezone, sc.Status, sc.ReleaseID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) ListDueSchedules(ctx context.Context, now time.Time) ([]ports.ScheduleRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, plan_id, plan_digest, generation, scheduled_at, timezone, status, release_id
		FROM schedules WHERE status='pending' AND scheduled_at <= $1 ORDER BY scheduled_at ASC`, now.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ScheduleRecord{}
	for rows.Next() {
		var sc ports.ScheduleRecord
		if err := rows.Scan(&sc.ID, &sc.WorkspaceID, &sc.PlanID, &sc.PlanDigest, &sc.Generation, &sc.ScheduledAt, &sc.Timezone, &sc.Status, &sc.ReleaseID); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) MarkScheduleTriggered(ctx context.Context, id, releaseID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE schedules SET status='triggered', release_id=$1 WHERE id=$2 AND status='pending'`, releaseID, id)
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
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT(node_id) DO UPDATE SET roles_json=EXCLUDED.roles_json, network_zone=EXCLUDED.network_zone,
		config_epoch=EXCLUDED.config_epoch, plugins_json=EXCLUDED.plugins_json, versions_json=EXCLUDED.versions_json,
		healthy=EXCLUDED.healthy, heartbeat_at=EXCLUDED.heartbeat_at`,
		nc.NodeID, mustJSON(nc.Roles), nc.NetworkZone, nc.ConfigEpoch, mustJSON(nc.Plugins), mustJSON(nc.Versions), nc.Healthy, nc.HeartbeatAt.UTC())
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
		var rJSON, pJSON, vJSON string
		if err := rows.Scan(&nc.NodeID, &rJSON, &nc.NetworkZone, &nc.ConfigEpoch, &pJSON, &vJSON, &nc.Healthy, &nc.HeartbeatAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rJSON), &nc.Roles)
		_ = json.Unmarshal([]byte(pJSON), &nc.Plugins)
		_ = json.Unmarshal([]byte(vJSON), &nc.Versions)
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
	_, err := s.db.ExecContext(ctx, `INSERT INTO system_state(key, value, updated_at) VALUES('cluster_config',$1,$2)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value, updated_at=EXCLUDED.updated_at`,
		mustJSON(st), st.UpdatedAt.UTC())
	return err
}

func (s *Store) RecordAudit(ctx context.Context, evt ports.AuditEvent) error {
	if evt.CreatedAt.IsZero() {
		evt.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_events(id, workspace_id, project_id, target_id, change_id, actor_id, actor_name, action, resource, resource_id, outcome, reason, request_id, details_json, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		evt.ID, evt.WorkspaceID, evt.ProjectID, evt.TargetID, evt.ChangeID, evt.ActorID, evt.ActorName, evt.Action, evt.Resource, evt.ResourceID, evt.Outcome, evt.Reason, evt.RequestID, evt.DetailsJSON, evt.CreatedAt.UTC())
	return err
}

func (s *Store) ListAudit(ctx context.Context, filter ports.AuditFilter) ([]ports.AuditEvent, error) {
	q := `SELECT id, workspace_id, project_id, target_id, change_id, actor_id, actor_name, action, resource, resource_id, outcome, reason, request_id, details_json, created_at
		FROM audit_events WHERE workspace_id=$1`
	args := []any{filter.WorkspaceID}
	if filter.ProjectID != "" {
		args = append(args, filter.ProjectID)
		q += fmt.Sprintf(` AND project_id=$%d`, len(args))
	}
	if filter.TargetID != "" {
		args = append(args, filter.TargetID)
		q += fmt.Sprintf(` AND target_id=$%d`, len(args))
	}
	if filter.ChangeID != "" {
		args = append(args, filter.ChangeID)
		q += fmt.Sprintf(` AND change_id=$%d`, len(args))
	}
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	args = append(args, limit)
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, len(args))
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.AuditEvent{}
	for rows.Next() {
		var e ports.AuditEvent
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.ProjectID, &e.TargetID, &e.ChangeID, &e.ActorID, &e.ActorName, &e.Action, &e.Resource, &e.ResourceID, &e.Outcome, &e.Reason, &e.RequestID, &e.DetailsJSON, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) SetRecoveryMode(ctx context.Context, enabled bool) error {
	v := "false"
	if enabled {
		v = "true"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO system_state(key, value, updated_at) VALUES('recovery_mode',$1,NOW())
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()`, v)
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
