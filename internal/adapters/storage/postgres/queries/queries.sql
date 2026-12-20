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
