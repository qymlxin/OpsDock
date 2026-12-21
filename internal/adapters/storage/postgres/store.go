package postgres

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"example.com/opsdock/internal/adapters/storage/postgres/sqlcgen"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

const migrateAdvisoryLockID int64 = 7249182734

// Store implements ports.Store on PostgreSQL using pgx/v5 stdlib, advisory-locked migrations, and SKIP LOCKED job claims.
type Store struct {
	db        *sql.DB
	dsn       string
	policyRev atomic.Uint64
}

func (s *Store) PolicyRevision() uint64 { return s.policyRev.Load() }

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(15 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{db: db, dsn: dsn}, nil
}

func (s *Store) Driver() string { return "postgres" }
func (s *Store) RawDB() *sql.DB { return s.db }
func (s *Store) Close() error   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) Migrate(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, migrateAdvisoryLockID); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, migrateAdvisoryLockID) }()

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.UpContext(ctx, s.db, "migrations")
}

func (s *Store) CheckSchemaCompatibility(ctx context.Context) error {
	var v int64
	err := s.db.QueryRowContext(ctx, `SELECT version_id FROM goose_db_version WHERE is_applied = TRUE ORDER BY id DESC LIMIT 1`).Scan(&v)
	if err != nil {
		return kernel.WrapError(kernel.ErrCodeUnavailable, "postgres schema not initialized; run `opsdock migrate` first", err)
	}
	if v < 1 {
		return kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("postgres schema version %d incompatible", v))
	}
	return nil
}

func mustJSON(v any) string {
	if v == nil {
		return "{}"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func mapConflict(err error, msg string) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
		return kernel.WrapError(kernel.ErrCodeConflict, msg, err)
	}
	return err
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC()
}

// --- Workspaces / Projects / Catalog ---

func (s *Store) EnsureWorkspace(ctx context.Context, ws ports.Workspace) error {
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO workspaces(id, name, created_at) VALUES($1,$2,$3) ON CONFLICT (id) DO NOTHING`, ws.ID, ws.Name, ws.CreatedAt.UTC())
	return err
}

func (s *Store) GetWorkspace(ctx context.Context, id string) (ports.Workspace, error) {
	row, err := sqlcgen.New(s.db).GetWorkspace(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.Workspace{}, kernel.NewError(kernel.ErrCodeNotFound, "workspace not found")
	}
	return ports.Workspace{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt}, err
}

func (s *Store) CreateProject(ctx context.Context, p ports.Project) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO projects(id, workspace_id, name, owner, created_at) VALUES($1,$2,$3,$4,$5)`,
		p.ID, p.WorkspaceID, p.Name, p.Owner, p.CreatedAt.UTC())
	return mapConflict(err, "project already exists")
}

func (s *Store) ListProjects(ctx context.Context, workspaceID string) ([]ports.Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, name, owner, created_at FROM projects WHERE workspace_id=$1 ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Project{}
	for rows.Next() {
		var p ports.Project
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Owner, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateService(ctx context.Context, svc ports.Service) error {
	now := time.Now().UTC()
	if svc.CreatedAt.IsZero() {
		svc.CreatedAt = now
	}
	if svc.UpdatedAt.IsZero() {
		svc.UpdatedAt = now
	}
	if svc.Revision <= 0 {
		svc.Revision = 1
	}
	if svc.Tier == "" {
		svc.Tier = "P1"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO services(id, workspace_id, project_id, name, description, owner, on_call_group, repo_url, ci_source, tier, revision, created_at, updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		svc.ID, svc.WorkspaceID, svc.ProjectID, svc.Name, svc.Description, svc.Owner, svc.OnCallGroup, svc.RepoURL, svc.CISource, svc.Tier, svc.Revision, svc.CreatedAt.UTC(), svc.UpdatedAt.UTC())
	return mapConflict(err, "service already exists")
}

func (s *Store) GetService(ctx context.Context, workspaceID, id string) (ports.Service, error) {
	var svc ports.Service
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, name, description, owner, on_call_group, repo_url, ci_source, tier, revision, created_at, updated_at
		FROM services WHERE workspace_id=$1 AND id=$2`, workspaceID, id).Scan(
		&svc.ID, &svc.WorkspaceID, &svc.ProjectID, &svc.Name, &svc.Description, &svc.Owner, &svc.OnCallGroup, &svc.RepoURL, &svc.CISource, &svc.Tier, &svc.Revision, &svc.CreatedAt, &svc.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return svc, kernel.NewError(kernel.ErrCodeNotFound, "service not found")
	}
	return svc, err
}

func (s *Store) ListServices(ctx context.Context, workspaceID string) ([]ports.Service, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, name, description, owner, on_call_group, repo_url, ci_source, tier, revision, created_at, updated_at
		FROM services WHERE workspace_id=$1 ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Service{}
	for rows.Next() {
		var svc ports.Service
		if err := rows.Scan(&svc.ID, &svc.WorkspaceID, &svc.ProjectID, &svc.Name, &svc.Description, &svc.Owner, &svc.OnCallGroup, &svc.RepoURL, &svc.CISource, &svc.Tier, &svc.Revision, &svc.CreatedAt, &svc.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, svc)
	}
	return out, rows.Err()
}

func (s *Store) CreateUnit(ctx context.Context, u ports.DeploymentUnit) error {
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO deployment_units(id, workspace_id, service_id, name, kind, deployer, created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`,
		u.ID, u.WorkspaceID, u.ServiceID, u.Name, u.Kind, u.Deployer, u.CreatedAt.UTC())
	return mapConflict(err, "deployment unit already exists")
}

func (s *Store) ListUnits(ctx context.Context, workspaceID, serviceID string) ([]ports.DeploymentUnit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, service_id, name, kind, deployer, created_at FROM deployment_units WHERE workspace_id=$1 AND service_id=$2 ORDER BY created_at`, workspaceID, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DeploymentUnit{}
	for rows.Next() {
		var u ports.DeploymentUnit
		if err := rows.Scan(&u.ID, &u.WorkspaceID, &u.ServiceID, &u.Name, &u.Kind, &u.Deployer, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CreateTarget(ctx context.Context, t ports.Target) error {
	now := time.Now().UTC()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	if t.UpdatedAt.IsZero() {
		t.UpdatedAt = now
	}
	if t.BindingRevision <= 0 {
		t.BindingRevision = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO targets(id, workspace_id, project_id, service_id, unit_id, name, environment, cluster, namespace, deployer, network_zone, is_production, binding_revision, facts_json, current_bindings_json, created_at, updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		t.ID, t.WorkspaceID, t.ProjectID, t.ServiceID, t.UnitID, t.Name, t.Environment, t.Cluster, t.Namespace, t.Deployer, t.NetworkZone, t.IsProduction, t.BindingRevision, mustJSON(t.Facts), mustJSON(t.CurrentBindings), t.CreatedAt.UTC(), t.UpdatedAt.UTC())
	return mapConflict(err, "target already exists")
}

func (s *Store) GetTarget(ctx context.Context, workspaceID, id string) (ports.Target, error) {
	var t ports.Target
	var factsJSON, curJSON string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, service_id, unit_id, name, environment, cluster, namespace, deployer, network_zone, is_production, binding_revision, facts_json, current_bindings_json, created_at, updated_at
		FROM targets WHERE workspace_id=$1 AND id=$2`, workspaceID, id).Scan(
		&t.ID, &t.WorkspaceID, &t.ProjectID, &t.ServiceID, &t.UnitID, &t.Name, &t.Environment, &t.Cluster, &t.Namespace, &t.Deployer, &t.NetworkZone, &t.IsProduction, &t.BindingRevision, &factsJSON, &curJSON, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, kernel.NewError(kernel.ErrCodeNotFound, "target not found")
	}
	t.Facts = map[string]any{}
	_ = json.Unmarshal([]byte(factsJSON), &t.Facts)
	t.CurrentBindings = map[string]any{}
	_ = json.Unmarshal([]byte(curJSON), &t.CurrentBindings)
	return t, err
}

func (s *Store) ListTargets(ctx context.Context, workspaceID string) ([]ports.Target, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, service_id, unit_id, name, environment, cluster, namespace, deployer, network_zone, is_production, binding_revision, facts_json, current_bindings_json, created_at, updated_at
		FROM targets WHERE workspace_id=$1 ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Target{}
	for rows.Next() {
		var t ports.Target
		var factsJSON, curJSON string
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.ProjectID, &t.ServiceID, &t.UnitID, &t.Name, &t.Environment, &t.Cluster, &t.Namespace, &t.Deployer, &t.NetworkZone, &t.IsProduction, &t.BindingRevision, &factsJSON, &curJSON, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Facts = map[string]any{}
		_ = json.Unmarshal([]byte(factsJSON), &t.Facts)
		t.CurrentBindings = map[string]any{}
		_ = json.Unmarshal([]byte(curJSON), &t.CurrentBindings)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTarget(ctx context.Context, t ports.Target, expectedRevision int) error {
	t.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE targets SET name=$1, environment=$2, cluster=$3, namespace=$4, deployer=$5, network_zone=$6, is_production=$7, binding_revision=$8, facts_json=$9, current_bindings_json=$10, updated_at=$11
		WHERE workspace_id=$12 AND id=$13 AND binding_revision=$14`,
		t.Name, t.Environment, t.Cluster, t.Namespace, t.Deployer, t.NetworkZone, t.IsProduction, t.BindingRevision, mustJSON(t.Facts), mustJSON(t.CurrentBindings), t.UpdatedAt,
		t.WorkspaceID, t.ID, expectedRevision)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeConflict, "target bindingRevision mismatch")
	}
	return nil
}

// --- Sessions & Policies ---

func (s *Store) CreateSession(ctx context.Context, sess ports.Session) error {
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = time.Now().UTC()
	}
	rolesJSON, _ := json.Marshal(sess.Roles)
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash, principal_id, workspace_id, roles_json, is_admin, source, expires_at, revoked, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		sess.TokenHash, sess.PrincipalID, sess.WorkspaceID, string(rolesJSON), sess.IsAdmin, sess.Source, sess.ExpiresAt.UTC(), sess.Revoked, sess.CreatedAt.UTC())
	return err
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (ports.Session, error) {
	var sess ports.Session
	var rolesJSON string
	err := s.db.QueryRowContext(ctx, `SELECT token_hash, principal_id, workspace_id, roles_json, is_admin, source, expires_at, revoked, created_at
		FROM sessions WHERE token_hash=$1`, tokenHash).Scan(
		&sess.TokenHash, &sess.PrincipalID, &sess.WorkspaceID, &rolesJSON, &sess.IsAdmin, &sess.Source, &sess.ExpiresAt, &sess.Revoked, &sess.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return sess, kernel.NewError(kernel.ErrCodeUnauthorized, "session not found")
	}
	_ = json.Unmarshal([]byte(rolesJSON), &sess.Roles)
	return sess, err
}

func (s *Store) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked=TRUE WHERE token_hash=$1`, tokenHash)
	return err
}

func (s *Store) RevokePrincipalSessions(ctx context.Context, workspaceID, principalID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked=TRUE WHERE workspace_id=$1 AND principal_id=$2`, workspaceID, principalID)
	return err
}

func (s *Store) AddPolicyRule(ctx context.Context, r ports.PolicyRule) error {
	if r.Effect == "" {
		r.Effect = "allow"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO policy_rules(id, workspace_id, subject, project_id, target_id, action, effect)
		VALUES($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET subject=EXCLUDED.subject, project_id=EXCLUDED.project_id, target_id=EXCLUDED.target_id, action=EXCLUDED.action, effect=EXCLUDED.effect`,
		r.ID, r.WorkspaceID, r.Subject, r.ProjectID, r.TargetID, r.Action, r.Effect)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListPolicyRules(ctx context.Context, workspaceID string) ([]ports.PolicyRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, subject, project_id, target_id, action, effect FROM policy_rules WHERE workspace_id=$1`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.PolicyRule{}
	for rows.Next() {
		var r ports.PolicyRule
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.Subject, &r.ProjectID, &r.TargetID, &r.Action, &r.Effect); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeletePolicyRule(ctx context.Context, workspaceID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM policy_rules WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}
