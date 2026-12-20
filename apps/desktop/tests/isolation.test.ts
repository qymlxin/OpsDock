import { describe, expect, it } from "vitest";
import { ConnectionEpochGuard } from "@opsdock/client-core";
import { OpsDockClient, OpsDockApiError } from "@opsdock/sdk";

describe("Desktop ARC-15 / ARC-35 instance isolation", () => {
  it("drops delayed response from instance 1 after switching to instance 2 with identical target ID T-DEMO-A", async () => {
    const guard = new ConnectionEpochGuard();
    const state = { activeTarget: "", instanceId: "" };

    const slowFetch = (async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("inst1.local")) {
        await new Promise((r) => setTimeout(r, 80));
        return new Response(
          JSON.stringify({ targets: [{ id: "T-DEMO-A", bindingRevision: 1, environment: "demo" }] }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      }
      return new Response(
        JSON.stringify({ targets: [{ id: "T-DEMO-A", bindingRevision: 9, environment: "prod" }] }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }) as typeof fetch;

    const c1 = new OpsDockClient({ baseUrl: "http://inst1.local", getToken: () => "tok1", getEpoch: () => guard.getEpoch(), fetchImpl: slowFetch });
    const c2 = new OpsDockClient({ baseUrl: "http://inst2.local", getToken: () => "tok2", getEpoch: () => guard.getEpoch(), fetchImpl: slowFetch });

    const epoch1 = guard.getEpoch();
    const latePromise = c1.listTargets(epoch1);

    // Switch immediately to instance 2 before instance 1 responds
    const epoch2 = guard.switchTo("remote:inst2");
    const r2 = await c2.listTargets(epoch2);
    state.instanceId = "inst2";
    state.activeTarget = `${r2.targets[0].id}@rev${r2.targets[0].bindingRevision}`;

    await expect(latePromise).rejects.toBeInstanceOf(OpsDockApiError);
    expect(state.instanceId).toBe("inst2");
    expect(state.activeTarget).toBe("T-DEMO-A@rev9");
  });
});
