-- name: GetWorkspace :one
SELECT id, name, created_at FROM workspaces WHERE id = $1;

-- name: ListServices :many
SELECT id, workspace_id, project_id, name, description, owner, on_call_group, repo_url, ci_source, tier, revision, created_at, updated_at
FROM services WHERE workspace_id = $1 ORDER BY created_at;

-- name: GetTarget :one
SELECT id, workspace_id, project_id, service_id, unit_id, name, environment, cluster, namespace, deployer, network_zone, is_production, binding_revision, facts_json, current_bindings_json, created_at, updated_at
FROM targets WHERE workspace_id = $1 AND id = $2;

-- name: CountMaterialVersionRefs :one
SELECT COUNT(1) FROM material_version_refs WHERE workspace_id = $1 AND version_id = $2;

-- name: GetRelease :one
SELECT workspace_id, id, project_id, plan_id, plan_digest, service_id, unit_id, status, version, current_batch, approval_id, is_rollback, parent_release_id, rollback_scope, execution_label, last_event_seq, created_by, created_at, updated_at
FROM releases WHERE workspace_id = $1 AND id = $2;

-- name: ListPendingJobs :many
SELECT id, workspace_id, kind, plugin_id, plugin_version, network_zone, resource_key, operation_id, payload_json, status, owner_node, claim_generation, attempts, max_attempts, lease_until, last_error, created_at, updated_at
FROM jobs WHERE status = 'pending' ORDER BY created_at ASC;

-- name: ListResourceQuotasByWorkspace :many
SELECT id, workspace_id, scope_type, scope_id, resource, limit_value, reason, updated_by, updated_at
FROM resource_quotas WHERE workspace_id = $1 ORDER BY scope_type, scope_id, resource;

-- name: ListGPUDevicesByWorkspace :many
SELECT id, workspace_id, node_name, uuid, model, vram_mib, cuda_version, mig_profile, collector_source, health_status, cordoned, cordon_reason, labels_json, updated_at
FROM gpu_devices WHERE workspace_id = $1 ORDER BY node_name, uuid;

-- name: GetJobIdempotencyRecord :one
SELECT idempotency_key, executor_id, target_id, status, exit_code, evidence, error_message, created_at, updated_at
FROM job_idempotency_records WHERE idempotency_key = $1;
