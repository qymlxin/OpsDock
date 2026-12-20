-- +goose Up
CREATE TABLE IF NOT EXISTS system_state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS workspaces (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    owner TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE(workspace_id, name)
);

CREATE TABLE IF NOT EXISTS services (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    owner TEXT NOT NULL,
    on_call_group TEXT NOT NULL DEFAULT '',
    repo_url TEXT NOT NULL DEFAULT '',
    ci_source TEXT NOT NULL DEFAULT '',
    tier TEXT NOT NULL DEFAULT 'P1',
    revision INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE(workspace_id, project_id, name)
);

CREATE TABLE IF NOT EXISTS deployment_units (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    service_id TEXT NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'api',
    deployer TEXT NOT NULL DEFAULT 'deploy.sandbox',
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE(workspace_id, service_id, name)
);

CREATE TABLE IF NOT EXISTS targets (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    service_id TEXT NOT NULL DEFAULT '',
    unit_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    environment TEXT NOT NULL,
    cluster TEXT NOT NULL DEFAULT '',
    namespace TEXT NOT NULL DEFAULT '',
    deployer TEXT NOT NULL DEFAULT 'deploy.sandbox',
    network_zone TEXT NOT NULL DEFAULT '',
    is_production BOOLEAN NOT NULL DEFAULT FALSE,
    binding_revision INTEGER NOT NULL DEFAULT 1,
    facts_json TEXT NOT NULL DEFAULT '{}',
    current_bindings_json TEXT NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_targets_workspace ON targets(workspace_id);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    principal_id TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    roles_json TEXT NOT NULL,
    is_admin BOOLEAN NOT NULL DEFAULT FALSE,
    source TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_principal ON sessions(workspace_id, principal_id);

CREATE TABLE IF NOT EXISTS policy_rules (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    subject TEXT NOT NULL,
    project_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    action TEXT NOT NULL,
    effect TEXT NOT NULL DEFAULT 'allow'
);
CREATE INDEX IF NOT EXISTS idx_policy_workspace ON policy_rules(workspace_id);

CREATE TABLE IF NOT EXISTS material_types (
    id TEXT PRIMARY KEY,
    contract_version INTEGER NOT NULL,
    owner_plugin TEXT NOT NULL,
    display_name TEXT NOT NULL,
    family TEXT NOT NULL,
    actions_json TEXT NOT NULL,
    schema_version INTEGER NOT NULL,
    ui_component TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS material_schemas (
    type_id TEXT NOT NULL,
    schema_version INTEGER NOT NULL,
    schema_json TEXT NOT NULL,
    ui_hints_json TEXT NOT NULL DEFAULT '{}',
    digest TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(type_id, schema_version)
);

CREATE TABLE IF NOT EXISTS materials (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    type_id TEXT NOT NULL,
    name TEXT NOT NULL,
    owner TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE(workspace_id, project_id, type_id, name)
);
CREATE INDEX IF NOT EXISTS idx_materials_workspace ON materials(workspace_id);

CREATE TABLE IF NOT EXISTS material_versions (
    workspace_id TEXT NOT NULL,
    material_id TEXT NOT NULL,
    version_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    type_id TEXT NOT NULL,
    tag TEXT NOT NULL DEFAULT '',
    schema_version INTEGER NOT NULL,
    source TEXT NOT NULL,
    content_ref TEXT NOT NULL,
    digest TEXT NOT NULL,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    requires_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'active',
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, version_id)
);
CREATE INDEX IF NOT EXISTS idx_mv_material ON material_versions(workspace_id, material_id);

CREATE TABLE IF NOT EXISTS service_templates (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    version INTEGER NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    deployer_type TEXT NOT NULL,
    parameters_json TEXT NOT NULL,
    defaults_json TEXT NOT NULL DEFAULT '{}',
    protected_fields_json TEXT NOT NULL DEFAULT '[]',
    template_body TEXT NOT NULL,
    digest TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, id, version)
);

CREATE TABLE IF NOT EXISTS material_bundles (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    project_id TEXT NOT NULL,
    service_id TEXT NOT NULL,
    unit_id TEXT NOT NULL,
    spec_json TEXT NOT NULL,
    digest TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, id, revision)
);

CREATE TABLE IF NOT EXISTS material_version_refs (
    workspace_id TEXT NOT NULL,
    version_id TEXT NOT NULL,
    ref_kind TEXT NOT NULL,
    ref_id TEXT NOT NULL,
    PRIMARY KEY(workspace_id, version_id, ref_kind, ref_id)
);

CREATE TABLE IF NOT EXISTS release_plans (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    bundle_id TEXT NOT NULL,
    bundle_revision INTEGER NOT NULL,
    service_id TEXT NOT NULL,
    unit_id TEXT NOT NULL,
    plan_digest TEXT NOT NULL,
    policy_version TEXT NOT NULL,
    approval_required BOOLEAN NOT NULL DEFAULT FALSE,
    approval_provider TEXT NOT NULL DEFAULT '',
    plan_json TEXT NOT NULL,
    status TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, id)
);

CREATE TABLE IF NOT EXISTS releases (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    plan_id TEXT NOT NULL,
    plan_digest TEXT NOT NULL,
    service_id TEXT NOT NULL,
    unit_id TEXT NOT NULL,
    status TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    current_batch INTEGER NOT NULL DEFAULT 0,
    approval_id TEXT NOT NULL DEFAULT '',
    is_rollback BOOLEAN NOT NULL DEFAULT FALSE,
    parent_release_id TEXT NOT NULL DEFAULT '',
    rollback_scope TEXT NOT NULL DEFAULT '',
    execution_label TEXT NOT NULL DEFAULT '',
    last_event_seq BIGINT NOT NULL DEFAULT 0,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, id)
);

CREATE TABLE IF NOT EXISTS release_targets (
    release_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    batch_index INTEGER NOT NULL,
    status TEXT NOT NULL,
    baseline_versions_json TEXT NOT NULL DEFAULT '{}',
    desired_versions_json TEXT NOT NULL DEFAULT '{}',
    actual_versions_json TEXT NOT NULL DEFAULT '{}',
    operation_id TEXT NOT NULL DEFAULT '',
    external_run_id TEXT NOT NULL DEFAULT '',
    health_status TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    evidence TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(release_id, target_id)
);

CREATE TABLE IF NOT EXISTS release_events (
    release_id TEXT NOT NULL,
    seq BIGINT NOT NULL,
    event_type TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    payload_json TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(release_id, seq)
);

CREATE TABLE IF NOT EXISTS approvals (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    release_id TEXT NOT NULL DEFAULT '',
    plan_id TEXT NOT NULL,
    plan_digest TEXT NOT NULL,
    policy_version TEXT NOT NULL,
    provider TEXT NOT NULL,
    external_id TEXT NOT NULL DEFAULT '',
    deep_link TEXT NOT NULL DEFAULT '',
    applicant_id TEXT NOT NULL,
    approver_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, id)
);
CREATE INDEX IF NOT EXISTS idx_approvals_external ON approvals(provider, external_id);

CREATE TABLE IF NOT EXISTS jobs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    plugin_id TEXT NOT NULL,
    plugin_version TEXT NOT NULL DEFAULT '',
    network_zone TEXT NOT NULL DEFAULT '',
    resource_key TEXT NOT NULL,
    operation_id TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    status TEXT NOT NULL,
    owner_node TEXT NOT NULL DEFAULT '',
    claim_generation BIGINT NOT NULL DEFAULT 0,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    lease_until TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_jobs_claim ON jobs(status, lease_until, created_at);

CREATE TABLE IF NOT EXISTS resource_locks (
    resource_key TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS outbox_events (
    id TEXT PRIMARY KEY,
    topic TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    workspace_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    operation TEXT NOT NULL,
    idem_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    status_code INTEGER NOT NULL,
    response_body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, actor_id, operation, idem_key)
);

CREATE TABLE IF NOT EXISTS external_events (
    provider TEXT NOT NULL,
    org TEXT NOT NULL,
    event_id TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(provider, org, event_id)
);

CREATE TABLE IF NOT EXISTS schedules (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    plan_id TEXT NOT NULL,
    plan_digest TEXT NOT NULL,
    generation INTEGER NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    timezone TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    release_id TEXT NOT NULL DEFAULT '',
    UNIQUE(workspace_id, plan_id, generation, scheduled_at)
);

CREATE TABLE IF NOT EXISTS node_capabilities (
    node_id TEXT PRIMARY KEY,
    roles_json TEXT NOT NULL,
    network_zone TEXT NOT NULL DEFAULT '',
    config_epoch INTEGER NOT NULL,
    plugins_json TEXT NOT NULL,
    versions_json TEXT NOT NULL,
    healthy BOOLEAN NOT NULL DEFAULT TRUE,
    heartbeat_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL DEFAULT '',
    target_id TEXT NOT NULL DEFAULT '',
    change_id TEXT NOT NULL DEFAULT '',
    actor_id TEXT NOT NULL,
    actor_name TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    resource TEXT NOT NULL,
    resource_id TEXT NOT NULL DEFAULT '',
    outcome TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    request_id TEXT NOT NULL DEFAULT '',
    details_json TEXT NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_workspace_time ON audit_events(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_change ON audit_events(workspace_id, change_id);

-- +goose Down
DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS node_capabilities;
DROP TABLE IF EXISTS schedules;
DROP TABLE IF EXISTS external_events;
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS resource_locks;
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS approvals;
DROP TABLE IF EXISTS release_events;
DROP TABLE IF EXISTS release_targets;
DROP TABLE IF EXISTS releases;
DROP TABLE IF EXISTS release_plans;
DROP TABLE IF EXISTS material_version_refs;
DROP TABLE IF EXISTS material_bundles;
DROP TABLE IF EXISTS service_templates;
DROP TABLE IF EXISTS material_versions;
DROP TABLE IF EXISTS materials;
DROP TABLE IF EXISTS material_schemas;
DROP TABLE IF EXISTS material_types;
DROP TABLE IF EXISTS policy_rules;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS targets;
DROP TABLE IF EXISTS deployment_units;
DROP TABLE IF EXISTS services;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS workspaces;
DROP TABLE IF EXISTS system_state;
