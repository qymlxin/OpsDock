import { describe, expect, it } from "vitest";
import { computePlanDiffRows, hasAction, parseSchemaForm } from "@opsdock/client-core";
import type { CapabilitiesResponse, ReleasePlan } from "@opsdock/sdk";

describe("Web ARC-13 / ARC-34 capability & diff logic", () => {
  it("hides disabled actions and computes changed bindings for diff view", () => {
    const caps: CapabilitiesResponse = {
      apiVersion: "v1",
      instanceId: "local-01",
      workspaceId: "personal",
      revision: "cfg-1",
      actions: ["catalog.read", "material.read"],
      features: ["service.list"],
      materialTypes: ["artifact.oci"],
      events: { sse: true, polling: true },
    };
    expect(hasAction(caps, "catalog.read")).toBe(true);
    expect(hasAction(caps, "release.sandbox.execute")).toBe(false);

    const plan: ReleasePlan = {
      id: "pln-1",
      workspaceId: "personal",
      serviceId: "order-api",
      unitId: "api",
      planDigest: "sha256:abc",
      policyVersion: "pol-v1",
      approvalRequired: false,
      batches: [{ targets: ["T-03", "T-04"] }],
      topoOrder: ["app", "config"],
      rollbackScope: "affected-target",
      hasIrreversible: false,
      status: "valid",
      targetPlans: {
        "T-03": {
          targetId: "T-03",
          isProduction: false,
          bindingRevision: 1,
          baselineBindings: { app: "oci-01", config: "v8" },
          changedRoles: ["config"],
          rollbackScope: "affected-target",
          reversible: true,
          bindings: {
            app: { roleName: "app", type: "artifact.oci", materialId: "img", versionId: "oci-01", digest: "sha256:1", schemaVersion: 1, source: "common", reversible: true },
            config: { roleName: "config", type: "config.yaml", materialId: "cfg", versionId: "v9", digest: "sha256:2", schemaVersion: 1, source: "override", reversible: true },
          },
        },
      },
    };
    const rows = computePlanDiffRows(plan);
    expect(rows.filter((r) => r.changed)).toHaveLength(1);
    expect(rows.filter((r) => r.changed)[0].candidateVersion).toBe("v9");
    expect(parseSchemaForm(`{"type":"object","required":["x"],"properties":{"x":{"type":"array"}}}`).canSave).toBe(false);
  });
});
