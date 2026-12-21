package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func (s *Store) UpsertIAMUser(ctx context.Context, u ports.IAMUser) error {
	if u.Status == "" {
		u.Status = "active"
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_users(id,workspace_id,username,email,display_name,status,external_source,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT(id) DO UPDATE SET username=EXCLUDED.username,email=EXCLUDED.email,display_name=EXCLUDED.display_name,status=EXCLUDED.status,external_source=EXCLUDED.external_source`,
		u.ID, u.WorkspaceID, u.Username, u.Email, u.DisplayName, u.Status, u.ExternalSource, u.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListIAMUsers(ctx context.Context, workspaceID string) ([]ports.IAMUser, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,username,email,display_name,status,external_source,created_at FROM iam_users WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMUser{}
	for rows.Next() {
		var u ports.IAMUser
		if err := rows.Scan(&u.ID, &u.WorkspaceID, &u.Username, &u.Email, &u.DisplayName, &u.Status, &u.ExternalSource, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SetIAMUserStatus(ctx context.Context, workspaceID, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE iam_users SET status=$1 WHERE workspace_id=$2 AND id=$3`, status, workspaceID, id)
	return err
}

func (s *Store) UpsertIAMGroup(ctx context.Context, g ports.IAMGroup) error {
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_groups(id,workspace_id,name,parent_group_id,description,external_id,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7)
		 ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,parent_group_id=EXCLUDED.parent_group_id,description=EXCLUDED.description,external_id=EXCLUDED.external_id`,
		g.ID, g.WorkspaceID, g.Name, g.ParentGroupID, g.Description, g.ExternalID, g.CreatedAt.UTC(),
	)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListIAMGroups(ctx context.Context, workspaceID string) ([]ports.IAMGroup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,parent_group_id,description,external_id,created_at FROM iam_groups WHERE workspace_id=$1 ORDER BY name ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMGroup{}
	for rows.Next() {
		var g ports.IAMGroup
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.ParentGroupID, &g.Description, &g.ExternalID, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) AddIAMGroupMember(ctx context.Context, m ports.IAMGroupMember) error {
	if m.AddedAt.IsZero() {
		m.AddedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_group_members(group_id,workspace_id,user_id,added_at) VALUES($1,$2,$3,$4)
		 ON CONFLICT(workspace_id,group_id,user_id) DO UPDATE SET added_at=EXCLUDED.added_at`,
		m.GroupID, m.WorkspaceID, m.UserID, m.AddedAt.UTC(),
	)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) RemoveIAMGroupMember(ctx context.Context, workspaceID, groupID, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM iam_group_members WHERE workspace_id=$1 AND group_id=$2 AND user_id=$3`, workspaceID, groupID, userID)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListIAMGroupMembers(ctx context.Context, workspaceID, groupID string) ([]ports.IAMGroupMember, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT group_id,workspace_id,user_id,added_at FROM iam_group_members WHERE workspace_id=$1 AND group_id=$2 ORDER BY user_id ASC`, workspaceID, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMGroupMember{}
	for rows.Next() {
		var m ports.IAMGroupMember
		if err := rows.Scan(&m.GroupID, &m.WorkspaceID, &m.UserID, &m.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ListUserGroups(ctx context.Context, workspaceID, userID string) ([]ports.IAMGroup, error) {
	allGroups, err := s.ListIAMGroups(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]ports.IAMGroup, len(allGroups))
	byName := make(map[string]ports.IAMGroup, len(allGroups))
	for _, g := range allGroups {
		byID[g.ID] = g
		byName[g.Name] = g
	}
	rows, err := s.db.QueryContext(ctx, `SELECT group_id FROM iam_group_members WHERE workspace_id=$1 AND user_id=$2`, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var queue []string
	for rows.Next() {
		var gid string
		if err := rows.Scan(&gid); err != nil {
			return nil, err
		}
		queue = append(queue, gid)
	}
	visited := make(map[string]struct{})
	out := []ports.IAMGroup{}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		g, ok := byID[cur]
		if !ok {
			g, ok = byName[cur]
		}
		if !ok {
			continue
		}
		if _, seen := visited[g.ID]; seen {
			continue
		}
		visited[g.ID] = struct{}{}
		out = append(out, g)
		if g.ParentGroupID != "" {
			queue = append(queue, g.ParentGroupID)
		}
	}
	return out, nil
}

func (s *Store) CreateIAMToken(ctx context.Context, tok ports.IAMToken) error {
	if tok.CreatedAt.IsZero() {
		tok.CreatedAt = time.Now().UTC()
	}
	actJSON, _ := json.Marshal(tok.AllowedActions)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_tokens(id,workspace_id,name,principal_id,token_type,token_prefix,token_hash,allowed_actions_json,target_scope,expires_at,created_by,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		tok.ID, tok.WorkspaceID, tok.Name, tok.PrincipalID, tok.TokenType, tok.TokenPrefix, tok.TokenHash, string(actJSON), tok.TargetScope, tok.ExpiresAt.UTC(), tok.CreatedBy, tok.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListIAMTokens(ctx context.Context, workspaceID string) ([]ports.IAMToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,name,principal_id,token_type,token_prefix,token_hash,allowed_actions_json,target_scope,expires_at,revoked_at,created_by,created_at
		 FROM iam_tokens WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMToken{}
	for rows.Next() {
		var tok ports.IAMToken
		var actJSON string
		var rev sql.NullTime
		if err := rows.Scan(&tok.ID, &tok.WorkspaceID, &tok.Name, &tok.PrincipalID, &tok.TokenType, &tok.TokenPrefix, &tok.TokenHash, &actJSON, &tok.TargetScope, &tok.ExpiresAt, &rev, &tok.CreatedBy, &tok.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(actJSON), &tok.AllowedActions)
		if rev.Valid {
			rt := rev.Time
			tok.RevokedAt = &rt
		}
		out = append(out, tok)
	}
	return out, rows.Err()
}

func (s *Store) GetIAMTokenByHash(ctx context.Context, tokenHash string) (ports.IAMToken, error) {
	var tok ports.IAMToken
	var actJSON string
	var rev sql.NullTime
	err := s.db.QueryRowContext(ctx,
		`SELECT id,workspace_id,name,principal_id,token_type,token_prefix,token_hash,allowed_actions_json,target_scope,expires_at,revoked_at,created_by,created_at
		 FROM iam_tokens WHERE token_hash=$1`, tokenHash).
		Scan(&tok.ID, &tok.WorkspaceID, &tok.Name, &tok.PrincipalID, &tok.TokenType, &tok.TokenPrefix, &tok.TokenHash, &actJSON, &tok.TargetScope, &tok.ExpiresAt, &rev, &tok.CreatedBy, &tok.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return tok, kernel.NewError(kernel.ErrCodeNotFound, "token not found")
	}
	if err != nil {
		return tok, err
	}
	_ = json.Unmarshal([]byte(actJSON), &tok.AllowedActions)
	if rev.Valid {
		rt := rev.Time
		tok.RevokedAt = &rt
	}
	return tok, nil
}

func (s *Store) RevokeIAMToken(ctx context.Context, workspaceID, id string, revokedAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE iam_tokens SET revoked_at=$1 WHERE workspace_id=$2 AND id=$3`, revokedAt.UTC(), workspaceID, id)
	return err
}

func (s *Store) UpsertABACRule(ctx context.Context, r ports.ABACRule) error {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_abac_rules(id,workspace_id,name,subject,effect,action,environment,is_production,tier,owner,created_by,created_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		 ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,subject=EXCLUDED.subject,effect=EXCLUDED.effect,action=EXCLUDED.action,environment=EXCLUDED.environment,is_production=EXCLUDED.is_production,tier=EXCLUDED.tier,owner=EXCLUDED.owner`,
		r.ID, r.WorkspaceID, r.Name, r.Subject, r.Effect, r.Action, r.Environment, r.IsProduction, r.Tier, r.Owner, r.CreatedBy, r.CreatedAt.UTC(),
	)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListABACRules(ctx context.Context, workspaceID string) ([]ports.ABACRule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,name,subject,effect,action,environment,is_production,tier,owner,created_by,created_at
		 FROM iam_abac_rules WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ABACRule{}
	for rows.Next() {
		var r ports.ABACRule
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.Name, &r.Subject, &r.Effect, &r.Action, &r.Environment, &r.IsProduction, &r.Tier, &r.Owner, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteABACRule(ctx context.Context, workspaceID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM iam_abac_rules WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) UpsertFieldMaskPolicy(ctx context.Context, p ports.FieldMaskPolicy) error {
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_field_mask_policies(id,workspace_id,role_name,table_pattern,column_pattern,mask_mode,reason,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(id) DO UPDATE SET role_name=EXCLUDED.role_name,table_pattern=EXCLUDED.table_pattern,column_pattern=EXCLUDED.column_pattern,mask_mode=EXCLUDED.mask_mode,reason=EXCLUDED.reason,updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`,
		p.ID, p.WorkspaceID, p.RoleName, p.TablePattern, p.ColumnPattern, p.MaskMode, p.Reason, p.UpdatedBy, p.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListFieldMaskPolicies(ctx context.Context, workspaceID string) ([]ports.FieldMaskPolicy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,role_name,table_pattern,column_pattern,mask_mode,reason,updated_by,updated_at
		 FROM iam_field_mask_policies WHERE workspace_id=$1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FieldMaskPolicy{}
	for rows.Next() {
		var p ports.FieldMaskPolicy
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.RoleName, &p.TablePattern, &p.ColumnPattern, &p.MaskMode, &p.Reason, &p.UpdatedBy, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeleteFieldMaskPolicy(ctx context.Context, workspaceID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM iam_field_mask_policies WHERE workspace_id=$1 AND id=$2`, workspaceID, id)
	return err
}

func (s *Store) UpsertWorkspaceEditionOverride(ctx context.Context, ov ports.WorkspaceEditionOverride) error {
	if ov.UpdatedAt.IsZero() {
		ov.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO workspace_edition_overrides(workspace_id,edition,max_targets,max_users,reason,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7)
		 ON CONFLICT(workspace_id) DO UPDATE SET edition=EXCLUDED.edition,max_targets=EXCLUDED.max_targets,max_users=EXCLUDED.max_users,reason=EXCLUDED.reason,updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`,
		ov.WorkspaceID, ov.Edition, ov.MaxTargets, ov.MaxUsers, ov.Reason, ov.UpdatedBy, ov.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) GetWorkspaceEditionOverride(ctx context.Context, workspaceID string) (ports.WorkspaceEditionOverride, error) {
	var ov ports.WorkspaceEditionOverride
	err := s.db.QueryRowContext(ctx,
		`SELECT workspace_id,edition,max_targets,max_users,reason,updated_by,updated_at FROM workspace_edition_overrides WHERE workspace_id=$1`, workspaceID).
		Scan(&ov.WorkspaceID, &ov.Edition, &ov.MaxTargets, &ov.MaxUsers, &ov.Reason, &ov.UpdatedBy, &ov.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ov, kernel.NewError(kernel.ErrCodeNotFound, "workspace edition override not found")
	}
	return ov, err
}

func (s *Store) ListWorkspaceEditionOverrides(ctx context.Context) ([]ports.WorkspaceEditionOverride, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT workspace_id,edition,max_targets,max_users,reason,updated_by,updated_at FROM workspace_edition_overrides ORDER BY workspace_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.WorkspaceEditionOverride{}
	for rows.Next() {
		var ov ports.WorkspaceEditionOverride
		if err := rows.Scan(&ov.WorkspaceID, &ov.Edition, &ov.MaxTargets, &ov.MaxUsers, &ov.Reason, &ov.UpdatedBy, &ov.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, ov)
	}
	return out, rows.Err()
}

func (s *Store) DeleteWorkspaceEditionOverride(ctx context.Context, workspaceID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM workspace_edition_overrides WHERE workspace_id=$1`, workspaceID)
	return err
}
