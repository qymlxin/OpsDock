package postgres

import (
	"context"
	"encoding/json"

	"example.com/opsdock/internal/ports"
)

func (s *Store) CreateReleaseTrain(ctx context.Context, rt ports.ReleaseTrain) error {
	svcs, _ := json.Marshal(rt.Services)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO release_trains(id,workspace_id,name,version,services_json,status,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		rt.ID, rt.WorkspaceID, rt.Name, rt.Version, string(svcs), rt.Status, rt.CreatedBy, rt.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListReleaseTrains(ctx context.Context, workspaceID string) ([]ports.ReleaseTrain, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,version,services_json,status,created_by,created_at FROM release_trains WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ReleaseTrain{}
	for rows.Next() {
		var rt ports.ReleaseTrain
		var svcs string
		if err := rows.Scan(&rt.ID, &rt.WorkspaceID, &rt.Name, &rt.Version, &svcs, &rt.Status, &rt.CreatedBy, &rt.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(svcs), &rt.Services)
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *Store) CreateRedisSource(ctx context.Context, rs ports.RedisSource) error {
	cmds, _ := json.Marshal(rs.AllowedCommands)
	prefs, _ := json.Marshal(rs.AllowedPrefixes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO redis_sources(id,workspace_id,project_id,name,addr_ref,allowed_commands_json,allowed_prefixes_json,environment,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		rs.ID, rs.WorkspaceID, rs.ProjectID, rs.Name, rs.AddrRef, string(cmds), string(prefs), rs.Environment, rs.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) GetRedisSource(ctx context.Context, workspaceID, id string) (ports.RedisSource, error) {
	var rs ports.RedisSource
	var cmds, prefs string
	err := s.db.QueryRowContext(ctx,
		`SELECT id,workspace_id,project_id,name,addr_ref,allowed_commands_json,allowed_prefixes_json,environment,created_at FROM redis_sources WHERE workspace_id=$1 AND id=$2`,
		workspaceID, id,
	).Scan(&rs.ID, &rs.WorkspaceID, &rs.ProjectID, &rs.Name, &rs.AddrRef, &cmds, &prefs, &rs.Environment, &rs.CreatedAt)
	if err != nil {
		return ports.RedisSource{}, err
	}
	_ = json.Unmarshal([]byte(cmds), &rs.AllowedCommands)
	_ = json.Unmarshal([]byte(prefs), &rs.AllowedPrefixes)
	return rs, nil
}

func (s *Store) ListRedisSources(ctx context.Context, workspaceID string) ([]ports.RedisSource, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,name,addr_ref,allowed_commands_json,allowed_prefixes_json,environment,created_at FROM redis_sources WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.RedisSource{}
	for rows.Next() {
		var rs ports.RedisSource
		var cmds, prefs string
		if err := rows.Scan(&rs.ID, &rs.WorkspaceID, &rs.ProjectID, &rs.Name, &rs.AddrRef, &cmds, &prefs, &rs.Environment, &rs.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(cmds), &rs.AllowedCommands)
		_ = json.Unmarshal([]byte(prefs), &rs.AllowedPrefixes)
		out = append(out, rs)
	}
	return out, rows.Err()
}

func (s *Store) CreateCloudAccount(ctx context.Context, a ports.CloudAccount) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO cloud_accounts(id,workspace_id,provider,name,region,cred_ref,read_only,status,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		a.ID, a.WorkspaceID, a.Provider, a.Name, a.Region, a.CredRef, a.ReadOnly, a.Status, a.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListCloudAccounts(ctx context.Context, workspaceID string) ([]ports.CloudAccount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,provider,name,region,cred_ref,read_only,status,created_at FROM cloud_accounts WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CloudAccount{}
	for rows.Next() {
		var a ports.CloudAccount
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.Provider, &a.Name, &a.Region, &a.CredRef, &a.ReadOnly, &a.Status, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCloudAsset(ctx context.Context, a ports.CloudAsset) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO cloud_assets(id,workspace_id,project_id,account_id,kind,name,region,monthly_cost_usd,idle_days,public_exposed,owner,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT(id) DO UPDATE SET
		  project_id=EXCLUDED.project_id, monthly_cost_usd=EXCLUDED.monthly_cost_usd,
		  idle_days=EXCLUDED.idle_days, public_exposed=EXCLUDED.public_exposed, owner=EXCLUDED.owner, updated_at=EXCLUDED.updated_at`,
		a.ID, a.WorkspaceID, a.ProjectID, a.AccountID, a.Kind, a.Name, a.Region, a.MonthlyCostUSD, a.IdleDays, a.PublicExposed, a.Owner, a.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListCloudAssets(ctx context.Context, workspaceID string) ([]ports.CloudAsset, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,account_id,kind,name,region,monthly_cost_usd,idle_days,public_exposed,owner,updated_at FROM cloud_assets WHERE workspace_id=$1 ORDER BY monthly_cost_usd DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CloudAsset{}
	for rows.Next() {
		var a ports.CloudAsset
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.ProjectID, &a.AccountID, &a.Kind, &a.Name, &a.Region, &a.MonthlyCostUSD, &a.IdleDays, &a.PublicExposed, &a.Owner, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpsertFeatureFlag(ctx context.Context, f ports.FeatureFlag) error {
	tenants, _ := json.Marshal(f.TargetTenants)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO feature_flags(id,workspace_id,project_id,flag_key,enabled,rollout_pct,target_tenants_json,owner,expires_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT(workspace_id, flag_key) DO UPDATE SET
		  enabled=EXCLUDED.enabled, rollout_pct=EXCLUDED.rollout_pct, target_tenants_json=EXCLUDED.target_tenants_json, owner=EXCLUDED.owner, expires_at=EXCLUDED.expires_at, updated_at=EXCLUDED.updated_at`,
		f.ID, f.WorkspaceID, f.ProjectID, f.Key, f.Enabled, f.RolloutPct, string(tenants), f.Owner, f.ExpiresAt.UTC(), f.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListFeatureFlags(ctx context.Context, workspaceID string) ([]ports.FeatureFlag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,flag_key,enabled,rollout_pct,target_tenants_json,owner,expires_at,updated_at FROM feature_flags WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FeatureFlag{}
	for rows.Next() {
		var f ports.FeatureFlag
		var tj string
		if err := rows.Scan(&f.ID, &f.WorkspaceID, &f.ProjectID, &f.Key, &f.Enabled, &f.RolloutPct, &tj, &f.Owner, &f.ExpiresAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tj), &f.TargetTenants)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIConsumer(ctx context.Context, c ports.APIConsumer) error {
	sc, _ := json.Marshal(c.Scopes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO api_consumers(id,workspace_id,project_id,name,key_hash,scopes_json,quota_per_min,status,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		c.ID, c.WorkspaceID, c.ProjectID, c.Name, c.KeyHash, string(sc), c.QuotaPerMin, c.Status, c.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListAPIConsumers(ctx context.Context, workspaceID string) ([]ports.APIConsumer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,project_id,name,key_hash,scopes_json,quota_per_min,status,created_at FROM api_consumers WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.APIConsumer{}
	for rows.Next() {
		var c ports.APIConsumer
		var sj string
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.ProjectID, &c.Name, &c.KeyHash, &sj, &c.QuotaPerMin, &c.Status, &c.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(sj), &c.Scopes)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIConsumer(ctx context.Context, workspaceID, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE api_consumers SET status='revoked' WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	return err
}

func (s *Store) UpsertRunbook(ctx context.Context, rb ports.Runbook) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO runbooks(id,workspace_id,service_id,title,version,steps_md,owner,review_due_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT(id) DO UPDATE SET title=EXCLUDED.title, version=EXCLUDED.version, steps_md=EXCLUDED.steps_md, owner=EXCLUDED.owner, review_due_at=EXCLUDED.review_due_at, updated_at=EXCLUDED.updated_at`,
		rb.ID, rb.WorkspaceID, rb.ServiceID, rb.Title, rb.Version, rb.StepsMD, rb.Owner, rb.ReviewDueAt.UTC(), rb.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListRunbooks(ctx context.Context, workspaceID string) ([]ports.Runbook, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,service_id,title,version,steps_md,owner,review_due_at,updated_at FROM runbooks WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Runbook{}
	for rows.Next() {
		var rb ports.Runbook
		if err := rows.Scan(&rb.ID, &rb.WorkspaceID, &rb.ServiceID, &rb.Title, &rb.Version, &rb.StepsMD, &rb.Owner, &rb.ReviewDueAt, &rb.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, rb)
	}
	return out, rows.Err()
}
