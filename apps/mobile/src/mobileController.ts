import {
  ConnectionEpochGuard,
  hasAction,
  parseSchemaForm,
  validateMobileRemoteUrl,
  type ParsedSchemaForm,
} from "@opsdock/client-core";
import {
  OpsDockApiError,
  OpsDockClient,
  type Approval,
  type CapabilitiesResponse,
  type Release,
} from "@opsdock/sdk";

export interface MobileSnapshotCache {
  releases: Release[];
  approvals: Approval[];
  lastUpdatedAt: string;
}

/**
 * Framework-independent mobile controller shared between Android & iOS React Native screens.
 * Enforces ARC-16 / ARC-36 safety invariants:
 * - Rejects accidental phone loopback URLs unless explicitly overridden for emulator tests.
 * - Offline mode exposes read-only cache with `lastUpdatedAt`, disables ALL mutations,
 *   and NEVER queues or auto-submits production actions on reconnect.
 * - Foreground resume & reconnect re-verify session and capabilities; revocation clears session.
 * - Unknown specialized schema widgets degrade to read-only and block saving.
 */
export class MobileController {
  private serverUrl = "";
  private token: string | null = null;
  private online = true;
  private caps: CapabilitiesResponse | null = null;
  private cache: MobileSnapshotCache | null = null;
  private pendingQueuedMutations = 0; // MUST remain 0
  private readonly guard = new ConnectionEpochGuard();
  private readonly fetchImpl?: typeof fetch;

  constructor(fetchImpl?: typeof fetch) {
    this.fetchImpl = fetchImpl;
  }

  private client(): OpsDockClient {
    return new OpsDockClient({
      baseUrl: this.serverUrl,
      getToken: () => this.token,
      getEpoch: () => this.guard.getEpoch(),
      fetchImpl: this.fetchImpl,
    });
  }

  configureRemote(url: string, allowEmulatorLoopback = false): { ok: boolean; reason?: string } {
    const check = validateMobileRemoteUrl(url, allowEmulatorLoopback);
    if (!check.ok) return check;
    this.serverUrl = url.trim().replace(/\/+$/, "");
    this.guard.switchTo(this.serverUrl);
    return { ok: true };
  }

  async loginWithToken(token: string): Promise<CapabilitiesResponse> {
    this.token = token;
    const caps = await this.client().getCapabilities(undefined, this.guard.getEpoch());
    this.caps = caps;
    return caps;
  }

  setOnline(online: boolean): void {
    this.online = online;
  }

  isOnline(): boolean {
    return this.online;
  }

  getCache(): MobileSnapshotCache | null {
    return this.cache;
  }

  getCapabilities(): CapabilitiesResponse | null {
    return this.caps;
  }

  getQueuedMutationsCount(): number {
    return this.pendingQueuedMutations;
  }

  async refreshReleases(): Promise<Release[]> {
    if (!this.online) {
      return this.cache?.releases ?? [];
    }
    const [relResp, apprResp] = await Promise.all([
      this.client().listReleases(this.guard.getEpoch()),
      this.client().listApprovals(this.guard.getEpoch()),
    ]);
    this.cache = {
      releases: relResp.releases,
      approvals: apprResp.approvals,
      lastUpdatedAt: new Date().toISOString(),
    };
    return relResp.releases;
  }

  /**
   * Attempts a controlled approval decision.
   * Offline -> rejected immediately, NEVER queued for auto-submit on reconnect (ARC-16 / ARC-36).
   */
  async decideApproval(
    approvalId: string,
    status: "approved" | "rejected",
    reason: string
  ): Promise<Approval> {
    if (!this.online) {
      throw new OpsDockApiError(0, {
        code: "UPSTREAM_UNAVAILABLE",
        message: "离线模式禁止发起审批或发布变更，重连后不会自动提交",
        retryable: false,
      });
    }
    if (!hasAction(this.caps, "approval.decide")) {
      throw new OpsDockApiError(403, {
        code: "FORBIDDEN",
        message: "当前无审批权限或授权已撤回",
        retryable: false,
      });
    }
    return this.client().decideApproval(approvalId, status, reason);
  }

  /**
   * Called on app foreground resume or network reconnect (ARC-16 / ARC-36).
   * Re-checks live capabilities and clears session/actions immediately on 401/403 revocation.
   */
  async onResumeOrReconnect(): Promise<{ authenticated: boolean; revoked: boolean }> {
    if (!this.online || !this.token) {
      return { authenticated: Boolean(this.token), revoked: false };
    }
    try {
      this.caps = await this.client().getCapabilities(undefined, this.guard.getEpoch());
      return { authenticated: true, revoked: false };
    } catch (err) {
      if (err instanceof OpsDockApiError && (err.status === 401 || err.status === 403)) {
        this.token = null;
        this.caps = null;
        return { authenticated: false, revoked: true };
      }
      throw err;
    }
  }

  /**
   * Inspects a material schema for mobile editing; unknown specialized controls degrade to read-only (ARC-36).
   */
  inspectSchema(schemaJson: string, uiHintsJson?: string): ParsedSchemaForm {
    return parseSchemaForm(schemaJson, uiHintsJson, ["string", "number", "boolean", "enum"]);
  }
}
