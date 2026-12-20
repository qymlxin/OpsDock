package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"example.com/opsdock/internal/ports"
)

func (s *Store) CreateReleaseTrain(ctx context.Context, rt ports.ReleaseTrain) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	svcs, _ := json.Marshal(rt.Services)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO release_trains(id,workspace_id,name,version,services_json,status,created_by,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		rt.ID, rt.WorkspaceID, rt.Name, rt.Version, string(svcs), rt.Status, rt.CreatedBy, rt.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListReleaseTrains(ctx context.Context, workspaceID string) ([]ports.ReleaseTrain, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,version,services_json,status,created_by,created_at FROM release_trains WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ReleaseTrain{}
	for rows.Next() {
		var rt ports.ReleaseTrain
		var svcs, ts string
		if err := rows.Scan(&rt.ID, &rt.WorkspaceID, &rt.Name, &rt.Version, &svcs, &rt.Status, &rt.CreatedBy, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(svcs), &rt.Services)
		rt.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *Store) CreateRedisSource(ctx context.Context, rs ports.RedisSource) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cmds, _ := json.Marshal(rs.AllowedCommands)
	prefs, _ := json.Marshal(rs.AllowedPrefixes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO redis_sources(id,workspace_id,project_id,name,addr_ref,allowed_commands_json,allowed_prefixes_json,environment,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		rs.ID, rs.WorkspaceID, rs.ProjectID, rs.Name, rs.AddrRef, string(cmds), string(prefs), rs.Environment, rs.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) GetRedisSource(ctx context.Context, workspaceID, id string) (ports.RedisSource, error) {
	var rs ports.RedisSource
	var cmds, prefs, ts string
	err := s.db.QueryRowContext(ctx,
		`SELECT id,workspace_id,project_id,name,addr_ref,allowed_commands_json,allowed_prefixes_json,environment,created_at FROM redis_sources WHERE workspace_id=? AND id=?`,
		workspaceID, id,
	).Scan(&rs.ID, &rs.WorkspaceID, &rs.ProjectID, &rs.Name, &rs.AddrRef, &cmds, &prefs, &rs.Environment, &ts)
	if err != nil {
		return ports.RedisSource{}, err
	}
	_ = json.Unmarshal([]byte(cmds), &rs.AllowedCommands)
	_ = json.Unmarshal([]byte(prefs), &rs.AllowedPrefixes)
	rs.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
	return rs, nil
}

func (s *Store) ListRedisSources(ctx context.Context, workspaceID string) ([]ports.RedisSource, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,name,addr_ref,allowed_commands_json,allowed_prefixes_json,environment,created_at FROM redis_sources WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RedisSource{}
	for rows.Next() {
		var rs ports.RedisSource
		var cmds, prefs, ts string
		if err := rows.Scan(&rs.ID, &rs.WorkspaceID, &rs.ProjectID, &rs.Name, &rs.AddrRef, &cmds, &prefs, &rs.Environment, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(cmds), &rs.AllowedCommands)
		_ = json.Unmarshal([]byte(prefs), &rs.AllowedPrefixes)
		rs.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, rs)
	}
	return out, rows.Err()
}

func (s *Store) CreateCloudAccount(ctx context.Context, a ports.CloudAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ro := 0
	if a.ReadOnly {
		ro = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO cloud_accounts(id,workspace_id,provider,name,region,cred_ref,read_only,status,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		a.ID, a.WorkspaceID, a.Provider, a.Name, a.Region, a.CredRef, ro, a.Status, a.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListCloudAccounts(ctx context.Context, workspaceID string) ([]ports.CloudAccount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,provider,name,region,cred_ref,read_only,status,created_at FROM cloud_accounts WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CloudAccount{}
	for rows.Next() {
		var a ports.CloudAccount
		var ro int
		var ts string
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.Provider, &a.Name, &a.Region, &a.CredRef, &ro, &a.Status, &ts); err != nil {
			return nil, err
		}
		a.ReadOnly = ro == 1
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCloudAsset(ctx context.Context, a ports.CloudAsset) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pub := 0
	if a.PublicExposed {
		pub = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO cloud_assets(id,workspace_id,project_id,account_id,kind,name,region,monthly_cost_usd,idle_days,public_exposed,owner,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		  project_id=excluded.project_id, monthly_cost_usd=excluded.monthly_cost_usd,
		  idle_days=excluded.idle_days, public_exposed=excluded.public_exposed, owner=excluded.owner, updated_at=excluded.updated_at`,
		a.ID, a.WorkspaceID, a.ProjectID, a.AccountID, a.Kind, a.Name, a.Region, a.MonthlyCostUSD, a.IdleDays, pub, a.Owner, a.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListCloudAssets(ctx context.Context, workspaceID string) ([]ports.CloudAsset, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,account_id,kind,name,region,monthly_cost_usd,idle_days,public_exposed,owner,updated_at FROM cloud_assets WHERE workspace_id=? ORDER BY monthly_cost_usd DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CloudAsset{}
	for rows.Next() {
		var a ports.CloudAsset
		var pub int
		var ts string
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.ProjectID, &a.AccountID, &a.Kind, &a.Name, &a.Region, &a.MonthlyCostUSD, &a.IdleDays, &pub, &a.Owner, &ts); err != nil {
			return nil, err
		}
		a.PublicExposed = pub == 1
		a.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpsertFeatureFlag(ctx context.Context, f ports.FeatureFlag) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	en := 0
	if f.Enabled {
		en = 1
	}
	tenants, _ := json.Marshal(f.TargetTenants)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO feature_flags(id,workspace_id,project_id,flag_key,enabled,rollout_pct,target_tenants_json,owner,expires_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(workspace_id, flag_key) DO UPDATE SET
		  enabled=excluded.enabled, rollout_pct=excluded.rollout_pct, target_tenants_json=excluded.target_tenants_json, owner=excluded.owner, expires_at=excluded.expires_at, updated_at=excluded.updated_at`,
		f.ID, f.WorkspaceID, f.ProjectID, f.Key, en, f.RolloutPct, string(tenants), f.Owner, f.ExpiresAt.UTC().Format(time.RFC3339Nano), f.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListFeatureFlags(ctx context.Context, workspaceID string) ([]ports.FeatureFlag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,flag_key,enabled,rollout_pct,target_tenants_json,owner,expires_at,updated_at FROM feature_flags WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FeatureFlag{}
	for rows.Next() {
		var f ports.FeatureFlag
		var en int
		var tj, e1, u1 string
		if err := rows.Scan(&f.ID, &f.WorkspaceID, &f.ProjectID, &f.Key, &en, &f.RolloutPct, &tj, &f.Owner, &e1, &u1); err != nil {
			return nil, err
		}
		f.Enabled = en == 1
		_ = json.Unmarshal([]byte(tj), &f.TargetTenants)
		f.ExpiresAt, _ = time.Parse(time.RFC3339Nano, e1)
		f.UpdatedAt, _ = time.Parse(time.RFC3339Nano, u1)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIConsumer(ctx context.Context, c ports.APIConsumer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, _ := json.Marshal(c.Scopes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO api_consumers(id,workspace_id,project_id,name,key_hash,scopes_json,quota_per_min,status,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		c.ID, c.WorkspaceID, c.ProjectID, c.Name, c.KeyHash, string(sc), c.QuotaPerMin, c.Status, c.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListAPIConsumers(ctx context.Context, workspaceID string) ([]ports.APIConsumer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,name,key_hash,scopes_json,quota_per_min,status,created_at FROM api_consumers WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.APIConsumer{}
	for rows.Next() {
		var c ports.APIConsumer
		var sj, ts string
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.ProjectID, &c.Name, &c.KeyHash, &sj, &c.QuotaPerMin, &c.Status, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(sj), &c.Scopes)
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIConsumer(ctx context.Context, workspaceID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE api_consumers SET status='revoked' WHERE workspace_id=? AND id=?`, workspaceID, id)
	return err
}

func (s *Store) UpsertRunbook(ctx context.Context, rb ports.Runbook) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO runbooks(id,workspace_id,service_id,title,version,steps_md,owner,review_due_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET title=excluded.title, version=excluded.version, steps_md=excluded.steps_md, owner=excluded.owner, review_due_at=excluded.review_due_at, updated_at=excluded.updated_at`,
		rb.ID, rb.WorkspaceID, rb.ServiceID, rb.Title, rb.Version, rb.StepsMD, rb.Owner, rb.ReviewDueAt.UTC().Format(time.RFC3339Nano), rb.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListRunbooks(ctx context.Context, workspaceID string) ([]ports.Runbook, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,title,version,steps_md,owner,review_due_at,updated_at FROM runbooks WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Runbook{}
	for rows.Next() {
		var rb ports.Runbook
		var d1, u1 string
		if err := rows.Scan(&rb.ID, &rb.WorkspaceID, &rb.ServiceID, &rb.Title, &rb.Version, &rb.StepsMD, &rb.Owner, &d1, &u1); err != nil {
			return nil, err
		}
		rb.ReviewDueAt, _ = time.Parse(time.RFC3339Nano, d1)
		rb.UpdatedAt, _ = time.Parse(time.RFC3339Nano, u1)
		out = append(out, rb)
	}
	return out, rows.Err()
}
