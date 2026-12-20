package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertRBACRole(ctx context.Context, role ports.RBACRole) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	act, _ := json.Marshal(role.Actions)
	bi := 0
	if role.Builtin {
		bi = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rbac_roles(id,workspace_id,name,description,actions_json,builtin,created_at)
		 VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name,description=excluded.description,actions_json=excluded.actions_json`,
		role.ID, role.WorkspaceID, role.Name, role.Description, string(act), bi, role.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListRBACRoles(ctx context.Context, workspaceID string) ([]ports.RBACRole, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,description,actions_json,builtin,created_at FROM rbac_roles WHERE workspace_id=? ORDER BY builtin DESC, id ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RBACRole{}
	for rows.Next() {
		var x ports.RBACRole
		var act, ts string
		var bi int
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Name, &x.Description, &act, &bi, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(act), &x.Actions)
		x.Builtin = bi != 0
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CreateRBACBinding(ctx context.Context, b ports.RBACBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rbac_bindings(id,workspace_id,subject,role_id,project_id,target_id,effect,created_by,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		b.ID, b.WorkspaceID, b.Subject, b.RoleID, b.ProjectID, b.TargetID, b.Effect, b.CreatedBy, b.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListRBACBindings(ctx context.Context, workspaceID string) ([]ports.RBACBinding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,subject,role_id,project_id,target_id,effect,created_by,created_at FROM rbac_bindings WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RBACBinding{}
	for rows.Next() {
		var x ports.RBACBinding
		var ts string
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.Subject, &x.RoleID, &x.ProjectID, &x.TargetID, &x.Effect, &x.CreatedBy, &ts); err != nil {
			return nil, err
		}
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) DeleteRBACBinding(ctx context.Context, workspaceID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM rbac_bindings WHERE workspace_id=? AND id=?`, workspaceID, id)
	return err
}

func (s *Store) CreateConsoleSession(ctx context.Context, sess ports.ConsoleSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO console_sessions(id,workspace_id,target_id,actor_id,reason,status,created_at)
		 VALUES(?,?,?,?,?,?,?)`,
		sess.ID, sess.WorkspaceID, sess.TargetID, sess.ActorID, sess.Reason, sess.Status, sess.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) GetConsoleSession(ctx context.Context, workspaceID, id string) (ports.ConsoleSession, error) {
	var x ports.ConsoleSession
	var ts string
	var closed sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,workspace_id,target_id,actor_id,reason,status,created_at,closed_at FROM console_sessions WHERE workspace_id=? AND id=?`, workspaceID, id).
		Scan(&x.ID, &x.WorkspaceID, &x.TargetID, &x.ActorID, &x.Reason, &x.Status, &ts, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return x, kernel.NewError(kernel.ErrCodeNotFound, "console session not found")
	}
	if err != nil {
		return x, err
	}
	x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
	if closed.Valid && closed.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, closed.String)
		x.ClosedAt = &t
	}
	return x, nil
}

func (s *Store) ListConsoleSessions(ctx context.Context, workspaceID string) ([]ports.ConsoleSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,target_id,actor_id,reason,status,created_at,closed_at FROM console_sessions WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ConsoleSession{}
	for rows.Next() {
		var x ports.ConsoleSession
		var ts string
		var closed sql.NullString
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.TargetID, &x.ActorID, &x.Reason, &x.Status, &ts, &closed); err != nil {
			return nil, err
		}
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		if closed.Valid && closed.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, closed.String)
			x.ClosedAt = &t
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) AppendConsoleTranscript(ctx context.Context, entry ports.ConsoleTranscriptEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO console_transcripts(id,session_id,seq,actor_id,command,outcome,output,created_at)
		 VALUES(?,?,?,?,?,?,?,?)`,
		entry.ID, entry.SessionID, entry.Seq, entry.ActorID, entry.Command, entry.Outcome, entry.Output, entry.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListConsoleTranscripts(ctx context.Context, sessionID string) ([]ports.ConsoleTranscriptEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,session_id,seq,actor_id,command,outcome,output,created_at FROM console_transcripts WHERE session_id=? ORDER BY seq ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ConsoleTranscriptEntry{}
	for rows.Next() {
		var x ports.ConsoleTranscriptEntry
		var ts string
		if err := rows.Scan(&x.ID, &x.SessionID, &x.Seq, &x.ActorID, &x.Command, &x.Outcome, &x.Output, &ts); err != nil {
			return nil, err
		}
		x.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}
