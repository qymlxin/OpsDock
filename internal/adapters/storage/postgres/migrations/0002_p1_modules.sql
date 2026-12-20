-- +goose Up
CREATE TABLE IF NOT EXISTS hosts (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    address TEXT NOT NULL,
    ssh_port INTEGER NOT NULL DEFAULT 22,
    network_zone TEXT NOT NULL DEFAULT '',
    os TEXT NOT NULL DEFAULT 'linux',
    arch TEXT NOT NULL DEFAULT 'amd64',
    labels_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'online',
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS job_templates (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    version INTEGER NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    executor TEXT NOT NULL,
    script_body TEXT NOT NULL,
    timeout_sec INTEGER NOT NULL DEFAULT 60,
    idempotent BOOLEAN NOT NULL DEFAULT FALSE,
    digest TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id, id, version)
);

CREATE TABLE IF NOT EXISTS job_runs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    template_id TEXT NOT NULL,
    template_version INTEGER NOT NULL,
    operation_id TEXT NOT NULL,
    target_hosts_json TEXT NOT NULL,
    params_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL,
    output_summary TEXT NOT NULL DEFAULT '',
    actor_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS datasources (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    engine TEXT NOT NULL,
    dsn_ref TEXT NOT NULL,
    read_only_allowed BOOLEAN NOT NULL DEFAULT TRUE,
    allowed_tables_json TEXT NOT NULL DEFAULT '[]',
    sensitive_cols_json TEXT NOT NULL DEFAULT '[]',
    environment TEXT NOT NULL DEFAULT 'dev',
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS sql_tickets (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    datasource_id TEXT NOT NULL,
    sql_text TEXT NOT NULL,
    risk_level TEXT NOT NULL,
    reversible BOOLEAN NOT NULL DEFAULT FALSE,
    approval_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    affected_rows BIGINT NOT NULL DEFAULT 0,
    execution_note TEXT NOT NULL DEFAULT '',
    applicant_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS temp_grants (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    principal_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    action TEXT NOT NULL,
    reason TEXT NOT NULL,
    is_emergency BOOLEAN NOT NULL DEFAULT FALSE,
    review_needed BOOLEAN NOT NULL DEFAULT FALSE,
    policy_rule_id TEXT NOT NULL,
    status TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    granted_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS gateway_domains (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    domain TEXT NOT NULL,
    tls_mode TEXT NOT NULL DEFAULT 'managed',
    cert_expires_at TIMESTAMPTZ NOT NULL,
    dns_provider TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS gateway_routes (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    domain_id TEXT NOT NULL,
    path_prefix TEXT NOT NULL,
    upstream_svc TEXT NOT NULL,
    canary_weight INTEGER NOT NULL DEFAULT 0,
    canary_svc TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS ci_pipelines (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL,
    repo_url TEXT NOT NULL,
    build_command TEXT NOT NULL,
    output_type TEXT NOT NULL DEFAULT 'artifact.oci',
    retention_max INTEGER NOT NULL DEFAULT 20,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS ci_runs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    pipeline_id TEXT NOT NULL,
    commit_sha TEXT NOT NULL,
    status TEXT NOT NULL,
    artifact_digest TEXT NOT NULL DEFAULT '',
    sbom_verified BOOLEAN NOT NULL DEFAULT FALSE,
    log_summary TEXT NOT NULL DEFAULT '',
    triggered_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS change_windows (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL,
    environment TEXT NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    reason TEXT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS change_windows;
DROP TABLE IF EXISTS ci_runs;
DROP TABLE IF EXISTS ci_pipelines;
DROP TABLE IF EXISTS gateway_routes;
DROP TABLE IF EXISTS gateway_domains;
DROP TABLE IF EXISTS temp_grants;
DROP TABLE IF EXISTS sql_tickets;
DROP TABLE IF EXISTS datasources;
DROP TABLE IF EXISTS job_runs;
DROP TABLE IF EXISTS job_templates;
DROP TABLE IF EXISTS hosts;
