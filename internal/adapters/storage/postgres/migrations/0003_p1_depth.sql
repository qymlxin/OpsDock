-- +goose Up
CREATE TABLE IF NOT EXISTS resource_relations (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  project_id TEXT NOT NULL,
  from_kind TEXT NOT NULL,
  from_id TEXT NOT NULL,
  to_kind TEXT NOT NULL,
  to_id TEXT NOT NULL,
  relation_type TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'manual',
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS approval_policies (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  name TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  environment TEXT NOT NULL DEFAULT '*',
  service_tier TEXT NOT NULL DEFAULT '*',
  action TEXT NOT NULL DEFAULT '*',
  mode TEXT NOT NULL,
  required_approvals INTEGER NOT NULL DEFAULT 1,
  approver_roles_json TEXT NOT NULL DEFAULT '[]',
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS approval_votes (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  approval_id TEXT NOT NULL,
  voter_id TEXT NOT NULL,
  decision TEXT NOT NULL,
  comment TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL,
  UNIQUE(workspace_id, approval_id, voter_id)
);

CREATE TABLE IF NOT EXISTS alert_incidents (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  project_id TEXT NOT NULL,
  target_id TEXT NOT NULL DEFAULT '',
  fingerprint TEXT NOT NULL,
  severity TEXT NOT NULL,
  summary TEXT NOT NULL,
  status TEXT NOT NULL,
  repeat_count INTEGER NOT NULL DEFAULT 1,
  ack_by TEXT NOT NULL DEFAULT '',
  silence_id TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL,
  UNIQUE(workspace_id, fingerprint)
);

CREATE TABLE IF NOT EXISTS alert_silences (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  project_id TEXT NOT NULL,
  target_id TEXT NOT NULL DEFAULT '*',
  reason TEXT NOT NULL,
  created_by TEXT NOT NULL,
  starts_at TIMESTAMPTZ NOT NULL,
  ends_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS alert_silences;
DROP TABLE IF EXISTS alert_incidents;
DROP TABLE IF EXISTS approval_votes;
DROP TABLE IF EXISTS approval_policies;
DROP TABLE IF EXISTS resource_relations;
