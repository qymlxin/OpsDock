-- +goose Up
CREATE TABLE IF NOT EXISTS service_lifecycles (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  purpose TEXT NOT NULL DEFAULT '',
  cost_center TEXT NOT NULL DEFAULT '',
  retention_days INT NOT NULL DEFAULT 30,
  status TEXT NOT NULL DEFAULT 'active',
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS ephemeral_envs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  branch TEXT NOT NULL,
  pr_number INT NOT NULL DEFAULT 0,
  namespace TEXT NOT NULL,
  domain TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'running',
  created_at TIMESTAMPTZ NOT NULL,
  reclaimed_at TIMESTAMPTZ NULL
);

CREATE TABLE IF NOT EXISTS scheduled_jobs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  name TEXT NOT NULL,
  cron_expr TEXT NOT NULL,
  timezone TEXT NOT NULL DEFAULT 'UTC',
  template_id TEXT NOT NULL,
  dangerous BOOLEAN NOT NULL DEFAULT FALSE,
  missed_policy TEXT NOT NULL DEFAULT 'skip',
  status TEXT NOT NULL DEFAULT 'scheduled',
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS file_distributions (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  target_host TEXT NOT NULL,
  dest_path TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  backup_path TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  verified BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS api_contracts (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  version TEXT NOT NULL,
  required_fields_json TEXT NOT NULL DEFAULT '[]',
  consumers_json TEXT NOT NULL DEFAULT '[]',
  breaking_changes_json TEXT NOT NULL DEFAULT '[]',
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS third_party_apis (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  vendor TEXT NOT NULL,
  cred_ref TEXT NOT NULL,
  daily_quota INT NOT NULL DEFAULT 1000,
  used_quota INT NOT NULL DEFAULT 0,
  key_expires_at TIMESTAMPTZ NOT NULL,
  status TEXT NOT NULL DEFAULT 'healthy',
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS edge_nodes (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  region TEXT NOT NULL,
  site TEXT NOT NULL,
  device_group TEXT NOT NULL,
  arch TEXT NOT NULL,
  current_version TEXT NOT NULL DEFAULT '',
  online BOOLEAN NOT NULL DEFAULT TRUE,
  busy_window BOOLEAN NOT NULL DEFAULT FALSE,
  last_seen_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS edge_rollouts (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  target_group TEXT NOT NULL,
  version TEXT NOT NULL,
  arch TEXT NOT NULL,
  max_concurrency INT NOT NULL DEFAULT 1,
  expires_at TIMESTAMPTZ NOT NULL,
  force_reboot BOOLEAN NOT NULL DEFAULT FALSE,
  status TEXT NOT NULL DEFAULT 'active',
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS remediation_rules (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  alert_fingerprint TEXT NOT NULL,
  runbook_id TEXT NOT NULL,
  cooldown_sec INT NOT NULL DEFAULT 300,
  max_retries INT NOT NULL DEFAULT 2,
  trigger_count INT NOT NULL DEFAULT 0,
  circuit_open BOOLEAN NOT NULL DEFAULT FALSE,
  last_action_at TIMESTAMPTZ NULL,
  status TEXT NOT NULL DEFAULT 'armed'
);

CREATE TABLE IF NOT EXISTS iac_plans (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  plan_digest TEXT NOT NULL,
  estimated_delta_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
  destroy_count INT NOT NULL DEFAULT 0,
  backup_verified BOOLEAN NOT NULL DEFAULT FALSE,
  approval_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending_approval',
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS dr_drills (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  source_region TEXT NOT NULL,
  target_region TEXT NOT NULL,
  rpo_seconds INT NOT NULL DEFAULT 0,
  rto_seconds INT NOT NULL DEFAULT 0,
  replication_lag_sec INT NOT NULL DEFAULT 0,
  consistency_ok BOOLEAN NOT NULL DEFAULT TRUE,
  status TEXT NOT NULL DEFAULT 'passed',
  executed_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS dr_drills;
DROP TABLE IF EXISTS iac_plans;
DROP TABLE IF EXISTS remediation_rules;
DROP TABLE IF EXISTS edge_rollouts;
DROP TABLE IF EXISTS edge_nodes;
DROP TABLE IF EXISTS third_party_apis;
DROP TABLE IF EXISTS api_contracts;
DROP TABLE IF EXISTS file_distributions;
DROP TABLE IF EXISTS scheduled_jobs;
DROP TABLE IF EXISTS ephemeral_envs;
DROP TABLE IF EXISTS service_lifecycles;
