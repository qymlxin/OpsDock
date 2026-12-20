package sqlite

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

// --- Release Plans, Releases, Events & Approvals ---

func (s *Store) CreateReleasePlan(ctx context.Context, p ports.ReleasePlan) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO release_plans(workspace_id, id, project_id, bundle_id, bundle_revision, service_id, unit_id, plan_digest, policy_version, approval_required, approval_provider, plan_json, status, created_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.WorkspaceID, p.ID, p.ProjectID, p.BundleID, p.BundleRevision, p.ServiceID, p.UnitID, p.PlanDigest, p.PolicyVersion, boolToInt(p.ApprovalRequired), p.ApprovalProvider, mustJSON(p), p.Status, p.CreatedBy, ts(p.CreatedAt))
	if err != nil {
		return mapConflict(err, "release plan already exists")
	}
	for _, tp := range p.TargetPlans {
		for _, eb := range tp.Bindings {
			_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO material_version_refs(workspace_id, version_id, ref_kind, ref_id) VALUES(?,?,?,?)`,
				p.WorkspaceID, eb.VersionID, "plan", p.ID)
		}
	}
	return tx.Commit()
}

func (s *Store) GetReleasePlan(ctx context.Context, workspaceID, id string) (ports.ReleasePlan, error) {
	var p ports.ReleasePlan
	var planJSON string
	err := s.db.QueryRowContext(ctx, `SELECT plan_json FROM release_plans WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(&planJSON)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO releases(workspace_id, id, project_id, plan_id, plan_digest, service_id, unit_id, status, version, current_batch, approval_id, is_rollback, parent_release_id, rollback_scope, execution_label, last_event_seq, created_by, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.WorkspaceID, r.ID, r.ProjectID, r.PlanID, r.PlanDigest, r.ServiceID, r.UnitID, string(r.Status), r.Version, r.CurrentBatch, r.ApprovalID, boolToInt(r.IsRollback), r.ParentReleaseID, r.RollbackScope, r.ExecutionLabel, r.LastEventSeq, r.CreatedBy, ts(r.CreatedAt), ts(r.UpdatedAt))
	if err != nil {
		return mapConflict(err, "release already exists")
	}
	for _, rt := range targets {
		if rt.UpdatedAt.IsZero() {
			rt.UpdatedAt = now
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO release_targets(release_id, target_id, batch_index, status, baseline_versions_json, desired_versions_json, actual_versions_json, operation_id, external_run_id, health_status, last_error, evidence, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			r.ID, rt.TargetID, rt.BatchIndex, rt.Status, mustJSON(rt.BaselineVersions), mustJSON(rt.DesiredVersions), mustJSON(rt.ActualVersions), rt.OperationID, rt.ExternalRunID, rt.HealthStatus, rt.LastError, rt.Evidence, ts(rt.UpdatedAt))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetRelease(ctx context.Context, workspaceID, id string) (ports.Release, error) {
	var r ports.Release
	var st, ca, ua string
	var isRb int
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, id, project_id, plan_id, plan_digest, service_id, unit_id, status, version, current_batch, approval_id, is_rollback, parent_release_id, rollback_scope, execution_label, last_event_seq, created_by, created_at, updated_at
		FROM releases WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(
		&r.WorkspaceID, &r.ID, &r.ProjectID, &r.PlanID, &r.PlanDigest, &r.ServiceID, &r.UnitID, &st, &r.Version, &r.CurrentBatch, &r.ApprovalID, &isRb, &r.ParentReleaseID, &r.RollbackScope, &r.ExecutionLabel, &r.LastEventSeq, &r.CreatedBy, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return r, kernel.NewError(kernel.ErrCodeNotFound, "release not found")
	}
	if err != nil {
		return r, err
	}
	r.Status = ports.ReleaseStatus(st)
	r.IsRollback = isRb != 0
	r.CreatedAt = parseTS(ca)
	r.UpdatedAt = parseTS(ua)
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
		FROM releases WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Release{}
	for rows.Next() {
		var r ports.Release
		var st, ca, ua string
		var isRb int
		if err := rows.Scan(&r.WorkspaceID, &r.ID, &r.ProjectID, &r.PlanID, &r.PlanDigest, &r.ServiceID, &r.UnitID, &st, &r.Version, &r.CurrentBatch, &r.ApprovalID, &isRb, &r.ParentReleaseID, &r.RollbackScope, &r.ExecutionLabel, &r.LastEventSeq, &r.CreatedBy, &ca, &ua); err != nil {
			return nil, err
		}
		r.Status = ports.ReleaseStatus(st)
		r.IsRollback = isRb != 0
		r.CreatedAt = parseTS(ca)
		r.UpdatedAt = parseTS(ua)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateReleaseStatus(ctx context.Context, workspaceID, id string, expectedVersion int, status ports.ReleaseStatus, currentBatch int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `UPDATE releases SET status=?, current_batch=?, version=version+1, updated_at=?
		WHERE workspace_id=? AND id=? AND version=?`,
		string(status), currentBatch, ts(time.Now().UTC()), workspaceID, id, expectedVersion)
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
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(release_id, target_id) DO UPDATE SET batch_index=excluded.batch_index, status=excluded.status,
		baseline_versions_json=excluded.baseline_versions_json, desired_versions_json=excluded.desired_versions_json,
		actual_versions_json=excluded.actual_versions_json, operation_id=excluded.operation_id,
		external_run_id=excluded.external_run_id, health_status=excluded.health_status,
		last_error=excluded.last_error, evidence=excluded.evidence, updated_at=excluded.updated_at`,
		rt.ReleaseID, rt.TargetID, rt.BatchIndex, rt.Status, mustJSON(rt.BaselineVersions), mustJSON(rt.DesiredVersions), mustJSON(rt.ActualVersions), rt.OperationID, rt.ExternalRunID, rt.HealthStatus, rt.LastError, rt.Evidence, ts(rt.UpdatedAt))
	return err
}

func (s *Store) ListReleaseTargets(ctx context.Context, releaseID string) ([]ports.ReleaseTargetState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT release_id, target_id, batch_index, status, baseline_versions_json, desired_versions_json, actual_versions_json, operation_id, external_run_id, health_status, last_error, evidence, updated_at
		FROM release_targets WHERE release_id=? ORDER BY batch_index, target_id`, releaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ReleaseTargetState{}
	for rows.Next() {
		var rt ports.ReleaseTargetState
		var bJSON, dJSON, aJSON, ua string
		if err := rows.Scan(&rt.ReleaseID, &rt.TargetID, &rt.BatchIndex, &rt.Status, &bJSON, &dJSON, &aJSON, &rt.OperationID, &rt.ExternalRunID, &rt.HealthStatus, &rt.LastError, &rt.Evidence, &ua); err != nil {
			return nil, err
		}
		rt.BaselineVersions = map[string]string{}
		rt.DesiredVersions = map[string]string{}
		rt.ActualVersions = map[string]string{}
		_ = json.Unmarshal([]byte(bJSON), &rt.BaselineVersions)
		_ = json.Unmarshal([]byte(dJSON), &rt.DesiredVersions)
		_ = json.Unmarshal([]byte(aJSON), &rt.ActualVersions)
		rt.UpdatedAt = parseTS(ua)
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *Store) AppendReleaseEvent(ctx context.Context, releaseID, eventType, targetID, payload string) (ports.ReleaseEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ports.ReleaseEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var seq int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_seq FROM releases WHERE id=?`, releaseID).Scan(&seq); err != nil {
		return ports.ReleaseEvent{}, err
	}
	seq++
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE releases SET last_event_seq=?, updated_at=? WHERE id=?`, seq, ts(now), releaseID); err != nil {
		return ports.ReleaseEvent{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO release_events(release_id, seq, event_type, target_id, payload_json, created_at) VALUES(?,?,?,?,?,?)`,
		releaseID, seq, eventType, targetID, payload, ts(now)); err != nil {
		return ports.ReleaseEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return ports.ReleaseEvent{}, err
	}
	return ports.ReleaseEvent{
		ReleaseID: releaseID,
		Seq:       seq,
		EventType: eventType,
		TargetID:  targetID,
		Payload:   payload,
		CreatedAt: now,
	}, nil
}

func (s *Store) ListReleaseEvents(ctx context.Context, releaseID string, afterSeq int64, limit int) ([]ports.ReleaseEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT release_id, seq, event_type, target_id, payload_json, created_at
		FROM release_events WHERE release_id=? AND seq>? ORDER BY seq ASC LIMIT ?`, releaseID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ReleaseEvent{}
	for rows.Next() {
		var ev ports.ReleaseEvent
		var ca string
		if err := rows.Scan(&ev.ReleaseID, &ev.Seq, &ev.EventType, &ev.TargetID, &ev.Payload, &ca); err != nil {
			return nil, err
		}
		ev.CreatedAt = parseTS(ca)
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
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.WorkspaceID, a.ID, a.ProjectID, a.ReleaseID, a.PlanID, a.PlanDigest, a.PolicyVersion, a.Provider, a.ExternalID, a.DeepLink, a.ApplicantID, a.ApproverID, string(a.Status), a.Reason, ts(a.ExpiresAt), ts(a.CreatedAt), ts(a.UpdatedAt))
	return mapConflict(err, "approval already exists")
}

func (s *Store) GetApproval(ctx context.Context, workspaceID, id string) (ports.Approval, error) {
	var a ports.Approval
	var st, ea, ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at
		FROM approvals WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(
		&a.WorkspaceID, &a.ID, &a.ProjectID, &a.ReleaseID, &a.PlanID, &a.PlanDigest, &a.PolicyVersion, &a.Provider, &a.ExternalID, &a.DeepLink, &a.ApplicantID, &a.ApproverID, &st, &a.Reason, &ea, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return a, kernel.NewError(kernel.ErrCodeNotFound, "approval not found")
	}
	a.Status = ports.ApprovalStatus(st)
	a.ExpiresAt = parseTS(ea)
	a.CreatedAt = parseTS(ca)
	a.UpdatedAt = parseTS(ua)
	return a, err
}

func (s *Store) GetApprovalByExternalID(ctx context.Context, provider, externalID string) (ports.Approval, error) {
	var a ports.Approval
	var st, ea, ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at
		FROM approvals WHERE provider=? AND external_id=?`, provider, externalID).Scan(
		&a.WorkspaceID, &a.ID, &a.ProjectID, &a.ReleaseID, &a.PlanID, &a.PlanDigest, &a.PolicyVersion, &a.Provider, &a.ExternalID, &a.DeepLink, &a.ApplicantID, &a.ApproverID, &st, &a.Reason, &ea, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return a, kernel.NewError(kernel.ErrCodeNotFound, "approval not found")
	}
	a.Status = ports.ApprovalStatus(st)
	a.ExpiresAt = parseTS(ea)
	a.CreatedAt = parseTS(ca)
	a.UpdatedAt = parseTS(ua)
	return a, err
}

func (s *Store) ListApprovals(ctx context.Context, workspaceID string) ([]ports.Approval, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, project_id, release_id, plan_id, plan_digest, policy_version, provider, external_id, deep_link, applicant_id, approver_id, status, reason, expires_at, created_at, updated_at
		FROM approvals WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Approval{}
	for rows.Next() {
		var a ports.Approval
		var st, ea, ca, ua string
		if err := rows.Scan(&a.WorkspaceID, &a.ID, &a.ProjectID, &a.ReleaseID, &a.PlanID, &a.PlanDigest, &a.PolicyVersion, &a.Provider, &a.ExternalID, &a.DeepLink, &a.ApplicantID, &a.ApproverID, &st, &a.Reason, &ea, &ca, &ua); err != nil {
			return nil, err
		}
		a.Status = ports.ApprovalStatus(st)
		a.ExpiresAt = parseTS(ea)
		a.CreatedAt = parseTS(ca)
		a.UpdatedAt = parseTS(ua)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateApprovalStatus(ctx context.Context, workspaceID, id string, status ports.ApprovalStatus, approverID, reason string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE approvals SET status=?, approver_id=?, reason=?, updated_at=? WHERE workspace_id=? AND id=? AND status='pending'`,
		string(status), approverID, reason, ts(time.Now().UTC()), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("approval %s is already finalized or missing", id))
	}
	return nil
}
