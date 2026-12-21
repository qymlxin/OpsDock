package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"example.com/opsdock/internal/adapters/storage/sqlite/sqlcgen"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store implements ports.Store on top of pure-Go SQLite with WAL and exclusive directory lock.
type Store struct {
	mu        sync.Mutex // serializes short write transactions on single-writer SQLite
	db        *sql.DB
	dataDir   string
	lockFile  *os.File
	policyRev atomic.Uint64
}

func (s *Store) PolicyRevision() uint64 { return s.policyRev.Load() }

// Open initializes the SQLite database with exclusive flock on dataDir/.opsdock.lock.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create dataDir: %w", err)
	}
	lockPath := filepath.Join(dataDir, ".opsdock.lock")
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := lockFileExclusive(lf); err != nil {
		_ = lf.Close()
		return nil, kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("dataDir %s is already locked by another opsdock instance", dataDir))
	}

	dbPath := filepath.Join(dataDir, "opsdock.db")
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = unlockFile(lf)
		_ = lf.Close()
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	return &Store{db: db, dataDir: dataDir, lockFile: lf}, nil
}

// DBPath returns the underlying SQLite file path (used by backup/restore).
func (s *Store) DBPath() string {
	return filepath.Join(s.dataDir, "opsdock.db")
}

// RawDB returns the underlying *sql.DB handle (used by backup/restore).
func (s *Store) RawDB() *sql.DB { return s.db }

func (s *Store) Driver() string { return "sqlite" }

func (s *Store) Close() error {
	var err error
	if s.db != nil {
		err = s.db.Close()
	}
	if s.lockFile != nil {
		_ = unlockFile(s.lockFile)
		_ = s.lockFile.Close()
	}
	return err
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) Migrate(ctx context.Context) error {
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	return goose.UpContext(ctx, s.db, "migrations")
}

func (s *Store) CheckSchemaCompatibility(ctx context.Context) error {
	var v int
	err := s.db.QueryRowContext(ctx, `SELECT version_id FROM goose_db_version WHERE is_applied = 1 ORDER BY id DESC LIMIT 1`).Scan(&v)
	if err != nil {
		return kernel.WrapError(kernel.ErrCodeUnavailable, "schema version unreadable; run migrate", err)
	}
	if v < 1 {
		return kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("schema version %d incompatible", v))
	}
	return nil
}

func ts(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTS(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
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
	if strings.Contains(err.Error(), "UNIQUE constraint") || strings.Contains(err.Error(), "PRIMARY KEY") {
		return kernel.WrapError(kernel.ErrCodeConflict, msg, err)
	}
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- Workspaces / Projects / Catalog ---

func (s *Store) EnsureWorkspace(ctx context.Context, ws ports.Workspace) error {
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO workspaces(id, name, created_at) VALUES(?,?,?)`, ws.ID, ws.Name, ts(ws.CreatedAt))
	return err
}

func (s *Store) GetWorkspace(ctx context.Context, id string) (ports.Workspace, error) {
	row, err := sqlcgen.New(s.db).GetWorkspace(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.Workspace{}, kernel.NewError(kernel.ErrCodeNotFound, "workspace not found")
	}
	return ports.Workspace{ID: row.ID, Name: row.Name, CreatedAt: parseTS(row.CreatedAt)}, err
}

func (s *Store) CreateProject(ctx context.Context, p ports.Project) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO projects(id, workspace_id, name, owner, created_at) VALUES(?,?,?,?,?)`,
		p.ID, p.WorkspaceID, p.Name, p.Owner, ts(p.CreatedAt))
	return mapConflict(err, "project already exists")
}

func (s *Store) ListProjects(ctx context.Context, workspaceID string) ([]ports.Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, name, owner, created_at FROM projects WHERE workspace_id=? ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Project{}
	for rows.Next() {
		var p ports.Project
		var ca string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Owner, &ca); err != nil {
			return nil, err
		}
		p.CreatedAt = parseTS(ca)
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
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		svc.ID, svc.WorkspaceID, svc.ProjectID, svc.Name, svc.Description, svc.Owner, svc.OnCallGroup, svc.RepoURL, svc.CISource, svc.Tier, svc.Revision, ts(svc.CreatedAt), ts(svc.UpdatedAt))
	return mapConflict(err, "service already exists")
}

func (s *Store) GetService(ctx context.Context, workspaceID, id string) (ports.Service, error) {
	var svc ports.Service
	var ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, name, description, owner, on_call_group, repo_url, ci_source, tier, revision, created_at, updated_at
		FROM services WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(
		&svc.ID, &svc.WorkspaceID, &svc.ProjectID, &svc.Name, &svc.Description, &svc.Owner, &svc.OnCallGroup, &svc.RepoURL, &svc.CISource, &svc.Tier, &svc.Revision, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return svc, kernel.NewError(kernel.ErrCodeNotFound, "service not found")
	}
	svc.CreatedAt = parseTS(ca)
	svc.UpdatedAt = parseTS(ua)
	return svc, err
}

func (s *Store) ListServices(ctx context.Context, workspaceID string) ([]ports.Service, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, name, description, owner, on_call_group, repo_url, ci_source, tier, revision, created_at, updated_at
		FROM services WHERE workspace_id=? ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Service{}
	for rows.Next() {
		var svc ports.Service
		var ca, ua string
		if err := rows.Scan(&svc.ID, &svc.WorkspaceID, &svc.ProjectID, &svc.Name, &svc.Description, &svc.Owner, &svc.OnCallGroup, &svc.RepoURL, &svc.CISource, &svc.Tier, &svc.Revision, &ca, &ua); err != nil {
			return nil, err
		}
		svc.CreatedAt = parseTS(ca)
		svc.UpdatedAt = parseTS(ua)
		out = append(out, svc)
	}
	return out, rows.Err()
}

func (s *Store) CreateUnit(ctx context.Context, u ports.DeploymentUnit) error {
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO deployment_units(id, workspace_id, service_id, name, kind, deployer, created_at) VALUES(?,?,?,?,?,?,?)`,
		u.ID, u.WorkspaceID, u.ServiceID, u.Name, u.Kind, u.Deployer, ts(u.CreatedAt))
	return mapConflict(err, "deployment unit already exists")
}

func (s *Store) ListUnits(ctx context.Context, workspaceID, serviceID string) ([]ports.DeploymentUnit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, service_id, name, kind, deployer, created_at FROM deployment_units WHERE workspace_id=? AND service_id=? ORDER BY created_at`, workspaceID, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.DeploymentUnit{}
	for rows.Next() {
		var u ports.DeploymentUnit
		var ca string
		if err := rows.Scan(&u.ID, &u.WorkspaceID, &u.ServiceID, &u.Name, &u.Kind, &u.Deployer, &ca); err != nil {
			return nil, err
		}
		u.CreatedAt = parseTS(ca)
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
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.WorkspaceID, t.ProjectID, t.ServiceID, t.UnitID, t.Name, t.Environment, t.Cluster, t.Namespace, t.Deployer, t.NetworkZone, boolToInt(t.IsProduction), t.BindingRevision, mustJSON(t.Facts), mustJSON(t.CurrentBindings), ts(t.CreatedAt), ts(t.UpdatedAt))
	return mapConflict(err, "target already exists")
}

func (s *Store) GetTarget(ctx context.Context, workspaceID, id string) (ports.Target, error) {
	var t ports.Target
	var isProd int
	var factsJSON, curJSON, ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, service_id, unit_id, name, environment, cluster, namespace, deployer, network_zone, is_production, binding_revision, facts_json, current_bindings_json, created_at, updated_at
		FROM targets WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(
		&t.ID, &t.WorkspaceID, &t.ProjectID, &t.ServiceID, &t.UnitID, &t.Name, &t.Environment, &t.Cluster, &t.Namespace, &t.Deployer, &t.NetworkZone, &isProd, &t.BindingRevision, &factsJSON, &curJSON, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return t, kernel.NewError(kernel.ErrCodeNotFound, "target not found")
	}
	t.IsProduction = isProd != 0
	t.Facts = map[string]any{}
	_ = json.Unmarshal([]byte(factsJSON), &t.Facts)
	t.CurrentBindings = map[string]any{}
	_ = json.Unmarshal([]byte(curJSON), &t.CurrentBindings)
	t.CreatedAt = parseTS(ca)
	t.UpdatedAt = parseTS(ua)
	return t, err
}

func (s *Store) ListTargets(ctx context.Context, workspaceID string) ([]ports.Target, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, service_id, unit_id, name, environment, cluster, namespace, deployer, network_zone, is_production, binding_revision, facts_json, current_bindings_json, created_at, updated_at
		FROM targets WHERE workspace_id=? ORDER BY id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Target{}
	for rows.Next() {
		var t ports.Target
		var isProd int
		var factsJSON, curJSON, ca, ua string
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.ProjectID, &t.ServiceID, &t.UnitID, &t.Name, &t.Environment, &t.Cluster, &t.Namespace, &t.Deployer, &t.NetworkZone, &isProd, &t.BindingRevision, &factsJSON, &curJSON, &ca, &ua); err != nil {
			return nil, err
		}
		t.IsProduction = isProd != 0
		t.Facts = map[string]any{}
		_ = json.Unmarshal([]byte(factsJSON), &t.Facts)
		t.CurrentBindings = map[string]any{}
		_ = json.Unmarshal([]byte(curJSON), &t.CurrentBindings)
		t.CreatedAt = parseTS(ca)
		t.UpdatedAt = parseTS(ua)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTarget(ctx context.Context, t ports.Target, expectedRevision int) error {
	t.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE targets SET name=?, environment=?, cluster=?, namespace=?, deployer=?, network_zone=?, is_production=?, binding_revision=?, facts_json=?, current_bindings_json=?, updated_at=?
		WHERE workspace_id=? AND id=? AND binding_revision=?`,
		t.Name, t.Environment, t.Cluster, t.Namespace, t.Deployer, t.NetworkZone, boolToInt(t.IsProduction), t.BindingRevision, mustJSON(t.Facts), mustJSON(t.CurrentBindings), ts(t.UpdatedAt),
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
		VALUES(?,?,?,?,?,?,?,?,?)`,
		sess.TokenHash, sess.PrincipalID, sess.WorkspaceID, string(rolesJSON), boolToInt(sess.IsAdmin), sess.Source, ts(sess.ExpiresAt), boolToInt(sess.Revoked), ts(sess.CreatedAt))
	return err
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (ports.Session, error) {
	var sess ports.Session
	var rolesJSON, ea, ca string
	var isAdmin, revoked int
	err := s.db.QueryRowContext(ctx, `SELECT token_hash, principal_id, workspace_id, roles_json, is_admin, source, expires_at, revoked, created_at
		FROM sessions WHERE token_hash=?`, tokenHash).Scan(
		&sess.TokenHash, &sess.PrincipalID, &sess.WorkspaceID, &rolesJSON, &isAdmin, &sess.Source, &ea, &revoked, &ca)
	if errors.Is(err, sql.ErrNoRows) {
		return sess, kernel.NewError(kernel.ErrCodeUnauthorized, "session not found")
	}
	_ = json.Unmarshal([]byte(rolesJSON), &sess.Roles)
	sess.IsAdmin = isAdmin != 0
	sess.Revoked = revoked != 0
	sess.ExpiresAt = parseTS(ea)
	sess.CreatedAt = parseTS(ca)
	return sess, err
}

func (s *Store) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked=1 WHERE token_hash=?`, tokenHash)
	return err
}

func (s *Store) RevokePrincipalSessions(ctx context.Context, workspaceID, principalID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked=1 WHERE workspace_id=? AND principal_id=?`, workspaceID, principalID)
	return err
}

func (s *Store) AddPolicyRule(ctx context.Context, r ports.PolicyRule) error {
	if r.Effect == "" {
		r.Effect = "allow"
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO policy_rules(id, workspace_id, subject, project_id, target_id, action, effect) VALUES(?,?,?,?,?,?,?)`,
		r.ID, r.WorkspaceID, r.Subject, r.ProjectID, r.TargetID, r.Action, r.Effect)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListPolicyRules(ctx context.Context, workspaceID string) ([]ports.PolicyRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, subject, project_id, target_id, action, effect FROM policy_rules WHERE workspace_id=?`, workspaceID)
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
	_, err := s.db.ExecContext(ctx, `DELETE FROM policy_rules WHERE workspace_id=? AND id=?`, workspaceID, id)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}
