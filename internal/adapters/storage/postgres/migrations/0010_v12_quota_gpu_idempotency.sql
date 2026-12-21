-- +goose Up
CREATE TABLE IF NOT EXISTS resource_quotas (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    scope_type TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    resource TEXT NOT NULL,
    limit_value BIGINT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(workspace_id, scope_type, scope_id, resource)
);
CREATE INDEX IF NOT EXISTS idx_resource_quotas_ws ON resource_quotas(workspace_id);

CREATE TABLE IF NOT EXISTS gpu_devices (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    node_name TEXT NOT NULL,
    uuid TEXT NOT NULL,
    model TEXT NOT NULL,
    vram_mib BIGINT NOT NULL DEFAULT 0,
    cuda_version TEXT NOT NULL DEFAULT '',
    mig_profile TEXT NOT NULL DEFAULT '',
    collector_source TEXT NOT NULL DEFAULT 'sandbox',
    health_status TEXT NOT NULL DEFAULT 'healthy',
    cordoned BOOLEAN NOT NULL DEFAULT FALSE,
    cordon_reason TEXT NOT NULL DEFAULT '',
    labels_json TEXT NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(workspace_id, uuid)
);
CREATE INDEX IF NOT EXISTS idx_gpu_devices_ws ON gpu_devices(workspace_id);

CREATE TABLE IF NOT EXISTS gpu_quotas (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    scope_type TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    max_cards INTEGER NOT NULL DEFAULT 0,
    max_vram_mib BIGINT NOT NULL DEFAULT 0,
    max_mig_slices INTEGER NOT NULL DEFAULT 0,
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(workspace_id, scope_type, scope_id)
);
CREATE INDEX IF NOT EXISTS idx_gpu_quotas_ws ON gpu_quotas(workspace_id);

CREATE TABLE IF NOT EXISTS gpu_leases (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    principal_id TEXT NOT NULL,
    device_ids_json TEXT NOT NULL DEFAULT '[]',
    cards INTEGER NOT NULL DEFAULT 1,
    vram_mib BIGINT NOT NULL DEFAULT 0,
    mig_profile TEXT NOT NULL DEFAULT '',
    mig_slices INTEGER NOT NULL DEFAULT 0,
    priority INTEGER NOT NULL DEFAULT 0,
    preemption_protected BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL DEFAULT 'active',
    reason TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_gpu_leases_ws_status ON gpu_leases(workspace_id, status);

CREATE TABLE IF NOT EXISTS gpu_telemetry_samples (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    device_uuid TEXT NOT NULL,
    node_name TEXT NOT NULL,
    utilization_pct DOUBLE PRECISION NOT NULL DEFAULT 0,
    memory_used_mib BIGINT NOT NULL DEFAULT 0,
    memory_total_mib BIGINT NOT NULL DEFAULT 0,
    temperature_c DOUBLE PRECISION NOT NULL DEFAULT 0,
    ecc_sbe BIGINT NOT NULL DEFAULT 0,
    ecc_dbe BIGINT NOT NULL DEFAULT 0,
    xid_code INTEGER NOT NULL DEFAULT 0,
    sampled_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_gpu_telemetry_ws_dev ON gpu_telemetry_samples(workspace_id, device_uuid);

CREATE TABLE IF NOT EXISTS job_idempotency_records (
    idempotency_key TEXT PRIMARY KEY,
    executor_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    status TEXT NOT NULL,
    exit_code INTEGER NOT NULL DEFAULT 0,
    evidence TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS job_idempotency_records;
DROP TABLE IF EXISTS gpu_telemetry_samples;
DROP TABLE IF EXISTS gpu_leases;
DROP TABLE IF EXISTS gpu_quotas;
DROP TABLE IF EXISTS gpu_devices;
DROP TABLE IF EXISTS resource_quotas;
