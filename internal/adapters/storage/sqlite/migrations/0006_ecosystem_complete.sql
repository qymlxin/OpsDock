-- +goose Up
CREATE TABLE IF NOT EXISTS incidents (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  severity TEXT NOT NULL,
  commander TEXT NOT NULL,
  on_call TEXT NOT NULL DEFAULT '',
  linked_release_id TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '',
  action_items_json TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'open',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS slo_definitions (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  service_id TEXT NOT NULL,
  target_availability REAL NOT NULL DEFAULT 99.9,
  budget_remaining_pct REAL NOT NULL DEFAULT 100,
  traffic_state TEXT NOT NULL DEFAULT 'normal',
  release_restricted INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS mq_topics (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  broker TEXT NOT NULL,
  topic TEXT NOT NULL,
  consumer_group TEXT NOT NULL,
  lag INTEGER NOT NULL DEFAULT 0,
  dlq_count INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS db_restore_drills (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  datasource_id TEXT NOT NULL,
  backup_success INTEGER NOT NULL DEFAULT 0,
  isolated_restore_ok INTEGER NOT NULL DEFAULT 0,
  recovery_seconds INTEGER NOT NULL DEFAULT 0,
  prod_switch_approval_id TEXT NOT NULL DEFAULT '',
  executed_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS external_config_syncs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  config_key TEXT NOT NULL,
  single_writer TEXT NOT NULL DEFAULT 'opsdock',
  expected_digest TEXT NOT NULL,
  actual_digest TEXT NOT NULL,
  drift_detected INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'in_sync',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS gitops_sync_states (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  tool TEXT NOT NULL,
  application TEXT NOT NULL,
  git_merged INTEGER NOT NULL DEFAULT 0,
  workload_ready INTEGER NOT NULL DEFAULT 0,
  release_status TEXT NOT NULL DEFAULT 'waiting_workload',
  checked_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS os_patch_batches (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  batch_name TEXT NOT NULL,
  baseline_version TEXT NOT NULL,
  target_nodes_json TEXT NOT NULL DEFAULT '[]',
  failed_nodes_json TEXT NOT NULL DEFAULT '[]',
  incomplete_nodes_json TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'completed',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS runner_quota_pools (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  project_id TEXT NOT NULL,
  labels_json TEXT NOT NULL DEFAULT '[]',
  priority INTEGER NOT NULL DEFAULT 10,
  max_concurrent INTEGER NOT NULL DEFAULT 4,
  active_jobs INTEGER NOT NULL DEFAULT 0,
  protected_pool INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS credential_rotations (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  target_id TEXT NOT NULL,
  new_cred_verified INTEGER NOT NULL DEFAULT 0,
  old_cred_retired INTEGER NOT NULL DEFAULT 0,
  remaining_targets_json TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'in_progress',
  updated_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS credential_rotations;
DROP TABLE IF EXISTS runner_quota_pools;
DROP TABLE IF EXISTS os_patch_batches;
DROP TABLE IF EXISTS gitops_sync_states;
DROP TABLE IF EXISTS external_config_syncs;
DROP TABLE IF EXISTS db_restore_drills;
DROP TABLE IF EXISTS mq_topics;
DROP TABLE IF EXISTS slo_definitions;
DROP TABLE IF EXISTS incidents;
