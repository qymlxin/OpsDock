# OpenAPI 3.1.1, TypeScript SDK & Codegen Workflow

OpsDock follows a **Contract-First Zero-Drift** architecture: `api/openapi.yaml` (OpenAPI 3.1.1) is the single source of truth for Web, Desktop, and Mobile clients.

## Regenerating the TypeScript SDK (`@opsdock/sdk`)

Whenever you add or update an HTTP endpoint or response schema:

```bash
# 1. Update api/openapi.yaml first
# 2. Regenerate packages/sdk/src/schema.d.ts
pnpm sdk:generate

# 3. Verify zero drift across sqlc, OpenAPI SDK, Go, Web, Mobile & Rust
./scripts/check-codegen.sh
```

## Using `@opsdock/sdk`

```ts
import { OpsDockClient } from "@opsdock/sdk";

const client = new OpsDockClient({
  baseUrl: "https://opsdock.example.com",
  getToken: () => myToken,
});

// Resolve dynamic capabilities for active edition + Casbin permissions
const caps = await client.getCapabilities();
console.log(caps.edition, caps.features, caps.actions);

// Switch tier or toggle an individual feature switch (requires admin.edition.write)
await client.switchEdition("team", "enable approvals");
await client.setFeatureOverride("cloudops.center", "enabled", "finops pilot");

// Visual RBAC binding + live permission simulation
await client.createRBACBinding({
  subject: "alice",
  roleId: "release_manager",
  targetId: "T-DEMO-A",
});
const decision = await client.checkRBACPermission({
  subject: "alice",
  targetId: "T-DEMO-A",
  action: "release.submit",
});
```

## Shared Client Core (`@opsdock/client-core`)

`packages/client-core` provides cross-client primitives shared across Web, Desktop, and Mobile:

- `ConnectionEpochGuard`: drops stale HTTP responses when switching between instances sharing identical target IDs (`ARC-15`).
- `parseSchemaForm` & `mergePreservingUnknown`: JSON Schema 2020-12 form parsing with automatic read-only degradation on unknown required widgets (`ARC-34`).
- `t(locale, key)` & `MESSAGES`: bilingual `zh-CN` / `en-US` dictionary with automated 100% key-parity verification.
