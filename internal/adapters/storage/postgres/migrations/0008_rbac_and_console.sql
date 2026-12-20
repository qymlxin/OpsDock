-- +goose Up
CREATE TABLE IF NOT EXISTS rbac_roles (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    actions_json TEXT NOT NULL DEFAULT '[]',
    builtin BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS rbac_bindings (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    subject TEXT NOT NULL,
    role_id TEXT NOT NULL,
    project_id TEXT NOT NULL DEFAULT '*',
    target_id TEXT NOT NULL DEFAULT '*',
    effect TEXT NOT NULL DEFAULT 'allow',
    created_by TEXT NOT NULL DEFAULT 'system',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_rbac_bindings_ws ON rbac_bindings(workspace_id);

CREATE TABLE IF NOT EXISTS console_sessions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_console_sessions_ws ON console_sessions(workspace_id);

CREATE TABLE IF NOT EXISTS console_transcripts (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    seq INTEGER NOT NULL,
    actor_id TEXT NOT NULL,
    command TEXT NOT NULL,
    outcome TEXT NOT NULL,
    output TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_console_transcripts_sess ON console_transcripts(session_id, seq);

-- +goose Down
DROP TABLE IF EXISTS console_transcripts;
DROP TABLE IF EXISTS console_sessions;
DROP TABLE IF EXISTS rbac_bindings;
DROP TABLE IF EXISTS rbac_roles;
