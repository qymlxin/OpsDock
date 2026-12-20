-- +goose Up
CREATE TABLE IF NOT EXISTS service_lifecycles (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  purpose TEXT NOT NULL DEFAULT '',
  cost_center TEXT NOT NULL DEFAULT '',
  retention_days INTEGER NOT NULL DEFAULT 30,
  status TEXT NOT NULL DEFAULT 'active',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ephemeral_envs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  branch TEXT NOT NULL,
  pr_number INTEGER NOT NULL DEFAULT 0,
  namespace TEXT NOT NULL,
  domain TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'running',
  created_at TEXT NOT NULL,
  reclaimed_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS scheduled_jobs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  name TEXT NOT NULL,
  cron_expr TEXT NOT NULL,
  timezone TEXT NOT NULL DEFAULT 'UTC',
  template_id TEXT NOT NULL,
  dangerous INTEGER NOT NULL DEFAULT 0,
  missed_policy TEXT NOT NULL DEFAULT 'skip',
  status TEXT NOT NULL DEFAULT 'scheduled',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS file_distributions (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  target_host TEXT NOT NULL,
  dest_path TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  backup_path TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  verified INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS api_contracts (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  version TEXT NOT NULL,
  required_fields_json TEXT NOT NULL DEFAULT '[]',
  consumers_json TEXT NOT NULL DEFAULT '[]',
  breaking_changes_json TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS third_party_apis (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  vendor TEXT NOT NULL,
  cred_ref TEXT NOT NULL,
  daily_quota INTEGER NOT NULL DEFAULT 1000,
  used_quota INTEGER NOT NULL DEFAULT 0,
  key_expires_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'healthy',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS edge_nodes (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  region TEXT NOT NULL,
  site TEXT NOT NULL,
  device_group TEXT NOT NULL,
  arch TEXT NOT NULL,
  current_version TEXT NOT NULL DEFAULT '',
  online INTEGER NOT NULL DEFAULT 1,
  busy_window INTEGER NOT NULL DEFAULT 0,
  last_seen_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS edge_rollouts (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  target_group TEXT NOT NULL,
  version TEXT NOT NULL,
  arch TEXT NOT NULL,
  max_concurrency INTEGER NOT NULL DEFAULT 1,
  expires_at TEXT NOT NULL,
  force_reboot INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'active',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS remediation_rules (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  alert_fingerprint TEXT NOT NULL,
  runbook_id TEXT NOT NULL,
  cooldown_sec INTEGER NOT NULL DEFAULT 300,
  max_retries INTEGER NOT NULL DEFAULT 2,
  trigger_count INTEGER NOT NULL DEFAULT 0,
  circuit_open INTEGER NOT NULL DEFAULT 0,
  last_action_at TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'armed'
);

CREATE TABLE IF NOT EXISTS iac_plans (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  plan_digest TEXT NOT NULL,
  estimated_delta_usd REAL NOT NULL DEFAULT 0,
  destroy_count INTEGER NOT NULL DEFAULT 0,
  backup_verified INTEGER NOT NULL DEFAULT 0,
  approval_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending_approval',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS dr_drills (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  source_region TEXT NOT NULL,
  target_region TEXT NOT NULL,
  rpo_seconds INTEGER NOT NULL DEFAULT 0,
  rto_seconds INTEGER NOT NULL DEFAULT 0,
  replication_lag_sec INTEGER NOT NULL DEFAULT 0,
  consistency_ok INTEGER NOT NULL DEFAULT 1,
  status TEXT NOT NULL DEFAULT 'passed',
  executed_at TEXT NOT NULL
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
