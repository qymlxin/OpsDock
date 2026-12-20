package postgres

import (
	"context"
	"encoding/json"
	"time"

	"example.com/opsdock/internal/ports"
)

func (s *Store) CreateResourceRelation(ctx context.Context, r ports.ResourceRelation) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO resource_relations(id,workspace_id,project_id,from_kind,from_id,to_kind,to_id,relation_type,source,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		r.ID, r.WorkspaceID, r.ProjectID, r.FromKind, r.FromID, r.ToKind, r.ToID, r.RelationType, r.Source, r.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListResourceRelations(ctx context.Context, workspaceID string) ([]ports.ResourceRelation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,from_kind,from_id,to_kind,to_id,relation_type,source,created_at FROM resource_relations WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ResourceRelation{}
	for rows.Next() {
		var r ports.ResourceRelation
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.ProjectID, &r.FromKind, &r.FromID, &r.ToKind, &r.ToID, &r.RelationType, &r.Source, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateApprovalPolicy(ctx context.Context, p ports.ApprovalPolicy) error {
	rolesJSON, _ := json.Marshal(p.ApproverRoles)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO approval_policies(id,workspace_id,name,version,environment,service_tier,action,mode,required_approvals,approver_roles_json,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		p.ID, p.WorkspaceID, p.Name, p.Version, p.Environment, p.ServiceTier, p.Action, p.Mode, p.RequiredApprovals, string(rolesJSON), p.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListApprovalPolicies(ctx context.Context, workspaceID string) ([]ports.ApprovalPolicy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,name,version,environment,service_tier,action,mode,required_approvals,approver_roles_json,created_at FROM approval_policies WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ApprovalPolicy{}
	for rows.Next() {
		var p ports.ApprovalPolicy
		var rolesJSON string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Version, &p.Environment, &p.ServiceTier, &p.Action, &p.Mode, &p.RequiredApprovals, &rolesJSON, &p.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rolesJSON), &p.ApproverRoles)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateApprovalVote(ctx context.Context, v ports.ApprovalVote) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO approval_votes(id,workspace_id,approval_id,voter_id,decision,comment,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`,
		v.ID, v.WorkspaceID, v.ApprovalID, v.VoterID, v.Decision, v.Comment, v.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListApprovalVotes(ctx context.Context, workspaceID, approvalID string) ([]ports.ApprovalVote, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,approval_id,voter_id,decision,comment,created_at FROM approval_votes WHERE workspace_id=$1 AND approval_id=$2 ORDER BY created_at ASC`, workspaceID, approvalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ApprovalVote{}
	for rows.Next() {
		var v ports.ApprovalVote
		if err := rows.Scan(&v.ID, &v.WorkspaceID, &v.ApprovalID, &v.VoterID, &v.Decision, &v.Comment, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) UpsertAlertIncident(ctx context.Context, a ports.AlertIncident) (ports.AlertIncident, error) {
	now := a.UpdatedAt.UTC()
	var out ports.AlertIncident
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO alert_incidents(id,workspace_id,project_id,target_id,fingerprint,severity,summary,status,repeat_count,ack_by,silence_id,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,'',$9,$10,$11)
		ON CONFLICT(workspace_id, fingerprint) DO UPDATE SET
		  severity=EXCLUDED.severity,
		  summary=EXCLUDED.summary,
		  status=EXCLUDED.status,
		  silence_id=EXCLUDED.silence_id,
		  repeat_count=alert_incidents.repeat_count+1,
		  updated_at=EXCLUDED.updated_at
		RETURNING id,workspace_id,project_id,target_id,fingerprint,severity,summary,status,repeat_count,ack_by,silence_id,created_at,updated_at`,
		a.ID, a.WorkspaceID, a.ProjectID, a.TargetID, a.Fingerprint, a.Severity, a.Summary, a.Status, a.SilenceID, now, now,
	).Scan(&out.ID, &out.WorkspaceID, &out.ProjectID, &out.TargetID, &out.Fingerprint, &out.Severity, &out.Summary, &out.Status, &out.RepeatCount, &out.AckBy, &out.SilenceID, &out.CreatedAt, &out.UpdatedAt)
	return out, err
}

func (s *Store) ListAlertIncidents(ctx context.Context, workspaceID string) ([]ports.AlertIncident, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,target_id,fingerprint,severity,summary,status,repeat_count,ack_by,silence_id,created_at,updated_at FROM alert_incidents WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.AlertIncident{}
	for rows.Next() {
		var a ports.AlertIncident
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.ProjectID, &a.TargetID, &a.Fingerprint, &a.Severity, &a.Summary, &a.Status, &a.RepeatCount, &a.AckBy, &a.SilenceID, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) AckAlertIncident(ctx context.Context, workspaceID, id, actorID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE alert_incidents SET status='acked', ack_by=$1, updated_at=$2 WHERE workspace_id=$3 AND id=$4`,
		actorID, time.Now().UTC(), workspaceID, id,
	)
	return err
}

func (s *Store) CreateAlertSilence(ctx context.Context, sil ports.AlertSilence) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO alert_silences(id,workspace_id,project_id,target_id,reason,created_by,starts_at,ends_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		sil.ID, sil.WorkspaceID, sil.ProjectID, sil.TargetID, sil.Reason, sil.CreatedBy, sil.StartsAt.UTC(), sil.EndsAt.UTC(),
	)
	return err
}

func (s *Store) ListAlertSilences(ctx context.Context, workspaceID string) ([]ports.AlertSilence, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,project_id,target_id,reason,created_by,starts_at,ends_at FROM alert_silences WHERE workspace_id=$1 ORDER BY ends_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.AlertSilence{}
	for rows.Next() {
		var sil ports.AlertSilence
		if err := rows.Scan(&sil.ID, &sil.WorkspaceID, &sil.ProjectID, &sil.TargetID, &sil.Reason, &sil.CreatedBy, &sil.StartsAt, &sil.EndsAt); err != nil {
			return nil, err
		}
		out = append(out, sil)
	}
	return out, rows.Err()
}

func (s *Store) CountJobsByStatus(ctx context.Context, workspaceID string) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM jobs WHERE workspace_id=$1 GROUP BY status`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var cnt int
		if err := rows.Scan(&st, &cnt); err != nil {
			return nil, err
		}
		out[st] = cnt
	}
	return out, rows.Err()
}
