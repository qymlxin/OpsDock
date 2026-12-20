# Immutable Materials, Diff Preview & Safe Releases

OpsDock replaces ad-hoc deployment scripts with a deterministic, auditable release pipeline verified against all **12 official contract vectors (`D01`–`D12`)**.

## 1. Unified Material Model

Every deployable asset is modeled through one unified schema contract:

- **MaterialType & JSON Schema 2020-12**: `artifact.oci`, `config.yaml`, `template.kubernetes`, `template.docker`, `db.migration`, `ai.tensorrt` (extensible via plugins with zero kernel changes).
- **Immutable MaterialVersion**: Once registered, a version's content and `sha256:` digest cannot be overwritten (`409 VERSION_CONFLICT`). Referenced versions cannot be deleted (`material_version_refs` guard).
- **Schema Read-Only Degradation (`ARC-34`)**: If a client encounters an unknown required schema widget, the form degrades cleanly to read-only and blocks saving while preserving untouched fields.

## 2. Frozen Release Plans & `planDigest`

When generating a `ReleasePlan` from a `ReleaseBundle`:

1. OpsDock expands per-target `EffectiveBinding` (shared bindings + target-specific overrides such as `T-DEMO-A → prod-a-v9` vs `T-DEMO-B → prod-b-v6`).
2. Computes `changedRoles`, dependency DAG order, compatibility checks (e.g., ARM64/AMD64 multi-arch guard), and irreversible step disclosures (e.g., `db.migration`).
3. Freezes a deterministic SHA-256 **`planDigest`** covering versions, overrides, templates, batch ordering, target `bindingRevision`, and approval policies.

::: danger Approval Invalidation Guard
Any change to materials, overrides, batch order, or target revision changes `planDigest`. Attempting to submit with an earlier approval is strictly rejected with `APPROVAL_STALE`—and self-approval by the applicant is always blocked by the server.
:::

## 3. Phased Execution, Crash Recovery & Targeted Rollback

- **Batch Isolation**: Batch 1 (`T-DEMO-A`) runs and verifies health before Batch 2 (`T-DEMO-B`) begins. If Batch 1 fails, Batch 2 remains untouched (`pending`).
- **Targeted Rollback**: Rolling back restores **only the affected target** to its recorded baseline versions and emits complete event timeline proof.
- **Zero Auto-Replay on `RESULT_UNKNOWN`**: Non-idempotent external calls with unknown outcomes pause safely for human reconciliation—never blindly re-executed.
