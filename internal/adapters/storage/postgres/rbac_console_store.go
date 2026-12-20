package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertRBACRole(ctx context.Context, role ports.RBACRole) error {
	act, _ := json.Marshal(role.Actions)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rbac_roles(id,workspace_id,name,description,actions_json,builtin,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7)
		 ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description,actions_json=EXCLUDED.actions_json`,
		role.ID, role.WorkspaceID, role.Name, role.Description, string(act), role.Builtin, role.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListRBACRoles(ctx context.Context, workspaceID string) ([]ports.RBACRole, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,description,actions_json,builtin,created_at FROM rbac_roles WHERE workspace_id=$1 ORDER BY builtin DESC, id ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RBACRole{}
	for rows.Next() {
		var x ports.RBACRole
		var act string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Name, &x.Description, &act, &x.Builtin, &x.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(act), &x.Actions)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateRBACBinding(ctx context.Context, b ports.RBACBinding) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rbac_bindings(id,workspace_id,subject,role_id,project_id,target_id,effect,created_by,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		b.ID, b.WorkspaceID, b.Subject, b.RoleID, b.ProjectID, b.TargetID, b.Effect, b.CreatedBy, b.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListRBACBindings(ctx context.Context, workspaceID string) ([]ports.RBACBinding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,subject,role_id,project_id,target_id,effect,created_by,created_at FROM rbac_bindings WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RBACBinding{}
	for rows.Next() {
		var x ports.RBACBinding
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Subject, &x.RoleID, &x.ProjectID, &x.TargetID, &x.Effect, &x.CreatedBy, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) DeleteRBACBinding(ctx context.Context, workspaceID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM rbac_bindings WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	return err
}

func (s *Store) CreateConsoleSession(ctx context.Context, sess ports.ConsoleSession) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO console_sessions(id,workspace_id,target_id,actor_id,reason,status,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7)`,
		sess.ID, sess.WorkspaceID, sess.TargetID, sess.ActorID, sess.Reason, sess.Status, sess.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) GetConsoleSession(ctx context.Context, workspaceID, id string) (ports.ConsoleSession, error) {
	var x ports.ConsoleSession
	var closed sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT id,workspace_id,target_id,actor_id,reason,status,created_at,closed_at FROM console_sessions WHERE workspace_id=$1 AND id=$2`, workspaceID, id).
		Scan(&x.ID, &x.WorkspaceID, &x.TargetID, &x.ActorID, &x.Reason, &x.Status, &x.CreatedAt, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return x, kernel.NewError(kernel.ErrCodeNotFound, "console session not found")
	}
	if err != nil {
		return x, err
	}
	if closed.Valid {
		t := closed.Time
		x.ClosedAt = &t
	}
	return x, nil
}

func (s *Store) ListConsoleSessions(ctx context.Context, workspaceID string) ([]ports.ConsoleSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,target_id,actor_id,reason,status,created_at,closed_at FROM console_sessions WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ConsoleSession{}
	for rows.Next() {
		var x ports.ConsoleSession
		var closed sql.NullTime
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.TargetID, &x.ActorID, &x.Reason, &x.Status, &x.CreatedAt, &closed); err != nil {
			return nil, err
		}
		if closed.Valid {
			t := closed.Time
			x.ClosedAt = &t
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) AppendConsoleTranscript(ctx context.Context, entry ports.ConsoleTranscriptEntry) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO console_transcripts(id,session_id,seq,actor_id,command,outcome,output,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		entry.ID, entry.SessionID, entry.Seq, entry.ActorID, entry.Command, entry.Outcome, entry.Output, entry.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListConsoleTranscripts(ctx context.Context, sessionID string) ([]ports.ConsoleTranscriptEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,session_id,seq,actor_id,command,outcome,output,created_at FROM console_transcripts WHERE session_id=$1 ORDER BY seq ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ConsoleTranscriptEntry{}
	for rows.Next() {
		var x ports.ConsoleTranscriptEntry
		if err := rows.Scan(&x.ID, &x.SessionID, &x.Seq, &x.ActorID, &x.Command, &x.Outcome, &x.Output, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
