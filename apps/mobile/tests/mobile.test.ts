import { describe, expect, it } from "vitest";
import { OpsDockApiError } from "@opsdock/sdk";
import { MobileController } from "../src/mobileController.js";

describe("Mobile ARC-16 / ARC-36 contract & safety", () => {
  it("rejects phone loopback URL by default", () => {
    const mc = new MobileController();
    expect(mc.configureRemote("http://127.0.0.1:8080").ok).toBe(false);
    expect(mc.configureRemote("https://opsdock.team.local").ok).toBe(true);
  });

  it("reads identical releaseId & planDigest, blocks offline writes with zero auto-submit, and handles revocation on resume", async () => {
    let revoked = false;
    const mockFetch = (async (input: RequestInfo | URL) => {
      const url = String(input);
      if (revoked) {
        return new Response(JSON.stringify({ code: "UNAUTHORIZED", message: "revoked" }), { status: 401 });
      }
      if (url.includes("/capabilities")) {
        return new Response(
          JSON.stringify({
            apiVersion: "v1",
            instanceId: "team-01",
            workspaceId: "team",
            revision: "cfg-1",
            actions: ["release.read", "approval.read", "approval.decide"],
            features: ["release.timeline"],
            materialTypes: ["artifact.oci", "config.yaml"],
            events: { sse: true, polling: true },
          }),
          { status: 200 }
        );
      }
      if (url.includes("/releases")) {
        return new Response(
          JSON.stringify({
            releases: [
              {
                id: "rel-shared-42",
                workspaceId: "team",
                planId: "pln-42",
                planDigest: "sha256:deadbeef",
                serviceId: "order-api",
                unitId: "api",
                status: "pending_approval",
                version: 1,
                currentBatch: 0,
                lastEventSeq: 1,
              },
            ],
          }),
          { status: 200 }
        );
      }
      return new Response(JSON.stringify({ approvals: [] }), { status: 200 });
    }) as typeof fetch;

    const mc = new MobileController(mockFetch);
    mc.configureRemote("https://opsdock.team.local");
    await mc.loginWithToken("opd_mobile_test");

    const rels = await mc.refreshReleases();
    expect(rels[0].id).toBe("rel-shared-42");
    expect(rels[0].planDigest).toBe("sha256:deadbeef");

    // Go offline: read cache works, mutation rejected & NEVER queued
    mc.setOnline(false);
    expect((await mc.refreshReleases())[0].id).toBe("rel-shared-42");
    expect(mc.getCache()?.lastUpdatedAt).toBeTruthy();
    await expect(mc.decideApproval("apr-1", "approved", "offline")).rejects.toBeInstanceOf(OpsDockApiError);
    expect(mc.getQueuedMutationsCount()).toBe(0);

    // Reconnect after revocation: session & caps cleared immediately
    revoked = true;
    mc.setOnline(true);
    const resume = await mc.onResumeOrReconnect();
    expect(resume.authenticated).toBe(false);
    expect(resume.revoked).toBe(true);
    expect(mc.getCapabilities()).toBeNull();
  });

  it("degrades unknown specialized schema widget to read-only and blocks save (ARC-36)", () => {
    const mc = new MobileController();
    const res = mc.inspectSchema(
      JSON.stringify({
        type: "object",
        required: ["modelFile", "tensorGraph"],
        properties: {
          modelFile: { type: "string" },
          tensorGraph: { type: "object" },
        },
      })
    );
    expect(res.canSave).toBe(false);
    expect(res.unknownRequiredFields).toContain("tensorGraph");
  });
});
