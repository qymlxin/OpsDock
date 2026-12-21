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

func (s *Store) UpsertIAMUser(ctx context.Context, u ports.IAMUser) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u.Status == "" {
		u.Status = "active"
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_users(id,workspace_id,username,email,display_name,status,external_source,created_at)
		 VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET username=excluded.username,email=excluded.email,display_name=excluded.display_name,status=excluded.status,external_source=excluded.external_source`,
		u.ID, u.WorkspaceID, u.Username, u.Email, u.DisplayName, u.Status, u.ExternalSource, ts(u.CreatedAt),
	)
	return err
}

func (s *Store) ListIAMUsers(ctx context.Context, workspaceID string) ([]ports.IAMUser, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,username,email,display_name,status,external_source,created_at FROM iam_users WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMUser{}
	for rows.Next() {
		var u ports.IAMUser
		var created string
		if err := rows.Scan(&u.ID, &u.WorkspaceID, &u.Username, &u.Email, &u.DisplayName, &u.Status, &u.ExternalSource, &created); err != nil {
			return nil, err
		}
		u.CreatedAt = parseTS(created)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SetIAMUserStatus(ctx context.Context, workspaceID, id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE iam_users SET status=? WHERE workspace_id=? AND id=?`, status, workspaceID, id)
	return err
}

func (s *Store) UpsertIAMGroup(ctx context.Context, g ports.IAMGroup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_groups(id,workspace_id,name,parent_group_id,description,external_id,created_at)
		 VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name,parent_group_id=excluded.parent_group_id,description=excluded.description,external_id=excluded.external_id`,
		g.ID, g.WorkspaceID, g.Name, g.ParentGroupID, g.Description, g.ExternalID, ts(g.CreatedAt),
	)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListIAMGroups(ctx context.Context, workspaceID string) ([]ports.IAMGroup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,name,parent_group_id,description,external_id,created_at FROM iam_groups WHERE workspace_id=? ORDER BY name ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMGroup{}
	for rows.Next() {
		var g ports.IAMGroup
		var created string
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.ParentGroupID, &g.Description, &g.ExternalID, &created); err != nil {
			return nil, err
		}
		g.CreatedAt = parseTS(created)
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) AddIAMGroupMember(ctx context.Context, m ports.IAMGroupMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.AddedAt.IsZero() {
		m.AddedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO iam_group_members(group_id,workspace_id,user_id,added_at) VALUES(?,?,?,?)`,
		m.GroupID, m.WorkspaceID, m.UserID, ts(m.AddedAt),
	)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) RemoveIAMGroupMember(ctx context.Context, workspaceID, groupID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM iam_group_members WHERE workspace_id=? AND group_id=? AND user_id=?`, workspaceID, groupID, userID)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListIAMGroupMembers(ctx context.Context, workspaceID, groupID string) ([]ports.IAMGroupMember, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT group_id,workspace_id,user_id,added_at FROM iam_group_members WHERE workspace_id=? AND group_id=? ORDER BY user_id ASC`, workspaceID, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMGroupMember{}
	for rows.Next() {
		var m ports.IAMGroupMember
		var added string
		if err := rows.Scan(&m.GroupID, &m.WorkspaceID, &m.UserID, &added); err != nil {
			return nil, err
		}
		m.AddedAt = parseTS(added)
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListUserGroups resolves direct memberships and recursively walks parent_group_id ancestors (cycle-safe).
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
	rows, err := s.db.QueryContext(ctx, `SELECT group_id FROM iam_group_members WHERE workspace_id=? AND user_id=?`, workspaceID, userID)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if tok.CreatedAt.IsZero() {
		tok.CreatedAt = time.Now().UTC()
	}
	actJSON, _ := json.Marshal(tok.AllowedActions)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_tokens(id,workspace_id,name,principal_id,token_type,token_prefix,token_hash,allowed_actions_json,target_scope,expires_at,created_by,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		tok.ID, tok.WorkspaceID, tok.Name, tok.PrincipalID, tok.TokenType, tok.TokenPrefix, tok.TokenHash, string(actJSON), tok.TargetScope, ts(tok.ExpiresAt), tok.CreatedBy, ts(tok.CreatedAt),
	)
	return err
}

func (s *Store) ListIAMTokens(ctx context.Context, workspaceID string) ([]ports.IAMToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,name,principal_id,token_type,token_prefix,token_hash,allowed_actions_json,target_scope,expires_at,revoked_at,created_by,created_at
		 FROM iam_tokens WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.IAMToken{}
	for rows.Next() {
		var tok ports.IAMToken
		var actJSON, expStr, createdStr string
		var revStr sql.NullString
		if err := rows.Scan(&tok.ID, &tok.WorkspaceID, &tok.Name, &tok.PrincipalID, &tok.TokenType, &tok.TokenPrefix, &tok.TokenHash, &actJSON, &tok.TargetScope, &expStr, &revStr, &tok.CreatedBy, &createdStr); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(actJSON), &tok.AllowedActions)
		tok.ExpiresAt = parseTS(expStr)
		tok.CreatedAt = parseTS(createdStr)
		if revStr.Valid && revStr.String != "" {
			rt := parseTS(revStr.String)
			tok.RevokedAt = &rt
		}
		out = append(out, tok)
	}
	return out, rows.Err()
}

func (s *Store) GetIAMTokenByHash(ctx context.Context, tokenHash string) (ports.IAMToken, error) {
	var tok ports.IAMToken
	var actJSON, expStr, createdStr string
	var revStr sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id,workspace_id,name,principal_id,token_type,token_prefix,token_hash,allowed_actions_json,target_scope,expires_at,revoked_at,created_by,created_at
		 FROM iam_tokens WHERE token_hash=?`, tokenHash).
		Scan(&tok.ID, &tok.WorkspaceID, &tok.Name, &tok.PrincipalID, &tok.TokenType, &tok.TokenPrefix, &tok.TokenHash, &actJSON, &tok.TargetScope, &expStr, &revStr, &tok.CreatedBy, &createdStr)
	if errors.Is(err, sql.ErrNoRows) {
		return tok, kernel.NewError(kernel.ErrCodeNotFound, "token not found")
	}
	if err != nil {
		return tok, err
	}
	_ = json.Unmarshal([]byte(actJSON), &tok.AllowedActions)
	tok.ExpiresAt = parseTS(expStr)
	tok.CreatedAt = parseTS(createdStr)
	if revStr.Valid && revStr.String != "" {
		rt := parseTS(revStr.String)
		tok.RevokedAt = &rt
	}
	return tok, nil
}

func (s *Store) RevokeIAMToken(ctx context.Context, workspaceID, id string, revokedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE iam_tokens SET revoked_at=? WHERE workspace_id=? AND id=?`, ts(revokedAt), workspaceID, id)
	return err
}

func (s *Store) UpsertABACRule(ctx context.Context, r ports.ABACRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_abac_rules(id,workspace_id,name,subject,effect,action,environment,is_production,tier,owner,created_by,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name,subject=excluded.subject,effect=excluded.effect,action=excluded.action,environment=excluded.environment,is_production=excluded.is_production,tier=excluded.tier,owner=excluded.owner`,
		r.ID, r.WorkspaceID, r.Name, r.Subject, r.Effect, r.Action, r.Environment, r.IsProduction, r.Tier, r.Owner, r.CreatedBy, ts(r.CreatedAt),
	)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) ListABACRules(ctx context.Context, workspaceID string) ([]ports.ABACRule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,name,subject,effect,action,environment,is_production,tier,owner,created_by,created_at
		 FROM iam_abac_rules WHERE workspace_id=? ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ABACRule{}
	for rows.Next() {
		var r ports.ABACRule
		var created string
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.Name, &r.Subject, &r.Effect, &r.Action, &r.Environment, &r.IsProduction, &r.Tier, &r.Owner, &r.CreatedBy, &created); err != nil {
			return nil, err
		}
		r.CreatedAt = parseTS(created)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteABACRule(ctx context.Context, workspaceID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM iam_abac_rules WHERE workspace_id=? AND id=?`, workspaceID, id)
	if err == nil {
		s.policyRev.Add(1)
	}
	return err
}

func (s *Store) UpsertFieldMaskPolicy(ctx context.Context, p ports.FieldMaskPolicy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO iam_field_mask_policies(id,workspace_id,role_name,table_pattern,column_pattern,mask_mode,reason,updated_by,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET role_name=excluded.role_name,table_pattern=excluded.table_pattern,column_pattern=excluded.column_pattern,mask_mode=excluded.mask_mode,reason=excluded.reason,updated_by=excluded.updated_by,updated_at=excluded.updated_at`,
		p.ID, p.WorkspaceID, p.RoleName, p.TablePattern, p.ColumnPattern, p.MaskMode, p.Reason, p.UpdatedBy, ts(p.UpdatedAt),
	)
	return err
}

func (s *Store) ListFieldMaskPolicies(ctx context.Context, workspaceID string) ([]ports.FieldMaskPolicy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,workspace_id,role_name,table_pattern,column_pattern,mask_mode,reason,updated_by,updated_at
		 FROM iam_field_mask_policies WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FieldMaskPolicy{}
	for rows.Next() {
		var p ports.FieldMaskPolicy
		var updated string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.RoleName, &p.TablePattern, &p.ColumnPattern, &p.MaskMode, &p.Reason, &p.UpdatedBy, &updated); err != nil {
			return nil, err
		}
		p.UpdatedAt = parseTS(updated)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeleteFieldMaskPolicy(ctx context.Context, workspaceID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM iam_field_mask_policies WHERE workspace_id=? AND id=?`, workspaceID, id)
	return err
}

func (s *Store) UpsertWorkspaceEditionOverride(ctx context.Context, ov ports.WorkspaceEditionOverride) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ov.UpdatedAt.IsZero() {
		ov.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO workspace_edition_overrides(workspace_id,edition,max_targets,max_users,reason,updated_by,updated_at)
		 VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(workspace_id) DO UPDATE SET edition=excluded.edition,max_targets=excluded.max_targets,max_users=excluded.max_users,reason=excluded.reason,updated_by=excluded.updated_by,updated_at=excluded.updated_at`,
		ov.WorkspaceID, ov.Edition, ov.MaxTargets, ov.MaxUsers, ov.Reason, ov.UpdatedBy, ts(ov.UpdatedAt),
	)
	return err
}

func (s *Store) GetWorkspaceEditionOverride(ctx context.Context, workspaceID string) (ports.WorkspaceEditionOverride, error) {
	var ov ports.WorkspaceEditionOverride
	var updated string
	err := s.db.QueryRowContext(ctx,
		`SELECT workspace_id,edition,max_targets,max_users,reason,updated_by,updated_at FROM workspace_edition_overrides WHERE workspace_id=?`, workspaceID).
		Scan(&ov.WorkspaceID, &ov.Edition, &ov.MaxTargets, &ov.MaxUsers, &ov.Reason, &ov.UpdatedBy, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return ov, kernel.NewError(kernel.ErrCodeNotFound, "workspace edition override not found")
	}
	if err != nil {
		return ov, err
	}
	ov.UpdatedAt = parseTS(updated)
	return ov, nil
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
		var updated string
		if err := rows.Scan(&ov.WorkspaceID, &ov.Edition, &ov.MaxTargets, &ov.MaxUsers, &ov.Reason, &ov.UpdatedBy, &updated); err != nil {
			return nil, err
		}
		ov.UpdatedAt = parseTS(updated)
		out = append(out, ov)
	}
	return out, rows.Err()
}

func (s *Store) DeleteWorkspaceEditionOverride(ctx context.Context, workspaceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM workspace_edition_overrides WHERE workspace_id=?`, workspaceID)
	return err
}
