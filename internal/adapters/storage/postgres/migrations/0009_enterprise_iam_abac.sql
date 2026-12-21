-- +goose Up
CREATE TABLE IF NOT EXISTS iam_users (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    username TEXT NOT NULL,
    email TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    external_source TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_iam_users_ws ON iam_users(workspace_id);

CREATE TABLE IF NOT EXISTS iam_groups (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    parent_group_id TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    external_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_iam_groups_ws ON iam_groups(workspace_id);

CREATE TABLE IF NOT EXISTS iam_group_members (
    group_id TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, group_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_iam_group_members_user ON iam_group_members(workspace_id, user_id);

CREATE TABLE IF NOT EXISTS iam_tokens (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    principal_id TEXT NOT NULL,
    token_type TEXT NOT NULL DEFAULT 'pat',
    token_prefix TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    allowed_actions_json TEXT NOT NULL DEFAULT '[]',
    target_scope TEXT NOT NULL DEFAULT '*',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_by TEXT NOT NULL DEFAULT 'system',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_iam_tokens_ws ON iam_tokens(workspace_id);

CREATE TABLE IF NOT EXISTS iam_abac_rules (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    subject TEXT NOT NULL,
    effect TEXT NOT NULL DEFAULT 'allow',
    action TEXT NOT NULL,
    environment TEXT NOT NULL DEFAULT '*',
    is_production TEXT NOT NULL DEFAULT 'any',
    tier TEXT NOT NULL DEFAULT '*',
    owner TEXT NOT NULL DEFAULT '*',
    created_by TEXT NOT NULL DEFAULT 'system',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_iam_abac_rules_ws ON iam_abac_rules(workspace_id);

CREATE TABLE IF NOT EXISTS iam_field_mask_policies (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    role_name TEXT NOT NULL,
    table_pattern TEXT NOT NULL DEFAULT '*',
    column_pattern TEXT NOT NULL,
    mask_mode TEXT NOT NULL DEFAULT 'mask',
    reason TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_iam_field_mask_ws ON iam_field_mask_policies(workspace_id);

CREATE TABLE IF NOT EXISTS workspace_edition_overrides (
    workspace_id TEXT PRIMARY KEY,
    edition TEXT NOT NULL,
    max_targets INTEGER NOT NULL DEFAULT 0,
    max_users INTEGER NOT NULL DEFAULT 0,
    reason TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS workspace_edition_overrides;
DROP TABLE IF EXISTS iam_field_mask_policies;
DROP TABLE IF EXISTS iam_abac_rules;
DROP TABLE IF EXISTS iam_tokens;
DROP TABLE IF EXISTS iam_group_members;
DROP TABLE IF EXISTS iam_groups;
DROP TABLE IF EXISTS iam_users;
