import type { components } from "./schema.d.ts";

export type ErrorResponse = components["schemas"]["ErrorResponse"];
export type Principal = components["schemas"]["Principal"];
export type CapabilitiesResponse = components["schemas"]["CapabilitiesResponse"];
export type UIContribution = components["schemas"]["UIContribution"];
export type Service = components["schemas"]["Service"];
export type Target = components["schemas"]["Target"];
export type MaterialType = components["schemas"]["MaterialType"];
export type MaterialSchema = components["schemas"]["MaterialSchema"];
export type Material = components["schemas"]["Material"];
export type MaterialVersion = components["schemas"]["MaterialVersion"];
export type EffectiveBinding = components["schemas"]["EffectiveBinding"];
export type TargetPlan = components["schemas"]["TargetPlan"];
export type ReleasePlan = components["schemas"]["ReleasePlan"];
export type ReleaseTargetState = components["schemas"]["ReleaseTargetState"];
export type Release = components["schemas"]["Release"];
export type Approval = components["schemas"]["Approval"];
export type AuditEvent = components["schemas"]["AuditEvent"];
export type PluginStatus = components["schemas"]["PluginStatus"];

export class OpsDockApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly retryable: boolean;
  readonly requestId?: string;
  readonly field?: string;
  readonly binding?: string;
  readonly targetId?: string;

  constructor(status: number, body: Partial<ErrorResponse>) {
    super(body.message || `HTTP ${status}`);
    this.name = "OpsDockApiError";
    this.status = status;
    this.code = body.code || "INTERNAL_ERROR";
    this.retryable = Boolean(body.retryable);
    this.requestId = body.requestId;
    this.field = body.field;
    this.binding = body.binding;
    this.targetId = body.targetId;
  }
}

export interface OpsDockClientOptions {
  baseUrl: string;
  getToken: () => string | null;
  getEpoch?: () => number;
  fetchImpl?: typeof fetch;
}

export interface ReleaseEventMessage {
  seq: number;
  eventType: string;
  payload: string;
}

export class OpsDockClient {
  private readonly baseUrl: string;
  private readonly getToken: () => string | null;
  private readonly getEpoch?: () => number;
  private readonly fetchImpl: typeof fetch;

  constructor(opts: OpsDockClientOptions) {
    this.baseUrl = opts.baseUrl.replace(/\/+$/, "");
    this.getToken = opts.getToken;
    this.getEpoch = opts.getEpoch;
    this.fetchImpl = opts.fetchImpl ?? ((input, init) => globalThis.fetch(input, init));
  }

  private async request<T>(
    path: string,
    init: RequestInit = {},
    expectedEpoch?: number
  ): Promise<T> {
    const headers = new Headers(init.headers);
    if (!headers.has("Content-Type") && init.body) {
      headers.set("Content-Type", "application/json");
    }
    const tok = this.getToken();
    if (tok && !headers.has("Authorization")) {
      headers.set("Authorization", `Bearer ${tok}`);
    }
    if (!headers.has("X-Request-Id")) {
      headers.set("X-Request-Id", `cli-${Math.random().toString(16).slice(2, 10)}`);
    }

    const resp = await this.fetchImpl(`${this.baseUrl}${path}`, {
      ...init,
      headers,
    });

    // Drop late responses from a previous instance connection epoch (ARC-15 / ARC-35)
    if (expectedEpoch !== undefined && this.getEpoch && this.getEpoch() !== expectedEpoch) {
      throw new OpsDockApiError(499, {
        code: "CONFLICT",
        message: "response dropped due to instance switch",
        retryable: false,
      });
    }

    const text = await resp.text();
    const json = text ? JSON.parse(text) : undefined;
    if (!resp.ok) {
      throw new OpsDockApiError(resp.status, json || {});
    }
    return json as T;
  }

  ready() {
    return this.request<{ status: string; instanceId: string; roles: string[]; recoveryMode?: boolean }>("/health/ready");
  }

  exchangePairing(pairingCode: string, workspaceId = "personal") {
    return this.request<{ token: string; expiresAt: string; principal: Principal; instanceId: string }>(
      "/api/v1/pairing/exchange",
      { method: "POST", body: JSON.stringify({ pairingCode, workspaceId }) }
    );
  }

  getSession(epoch?: number) {
    return this.request<{ instanceId: string; profile: string; roles: string[]; principal: Principal }>(
      "/api/v1/session", {}, epoch
    );
  }

  getCapabilities(targetId?: string, epoch?: number) {
    const q = targetId ? `?targetId=${encodeURIComponent(targetId)}` : "";
    return this.request<CapabilitiesResponse>(`/api/v1/capabilities${q}`, {}, epoch);
  }

  listServices(epoch?: number) {
    return this.request<{ services: Service[] }>("/api/v1/services", {}, epoch);
  }

  createService(body: Partial<Service>, idempotencyKey?: string) {
    return this.request<Service>("/api/v1/services", {
      method: "POST",
      headers: idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      body: JSON.stringify(body),
    });
  }

  listTargets(epoch?: number) {
    return this.request<{ targets: Target[] }>("/api/v1/targets", {}, epoch);
  }

  createTarget(body: Partial<Target>, idempotencyKey?: string) {
    return this.request<Target>("/api/v1/targets", {
      method: "POST",
      headers: idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      body: JSON.stringify(body),
    });
  }

  listMaterialTypes(epoch?: number) {
    return this.request<{ materialTypes: MaterialType[] }>("/api/v1/material-types", {}, epoch);
  }

  getMaterialSchema(typeId: string, version: number) {
    return this.request<MaterialSchema>(`/api/v1/material-types/${encodeURIComponent(typeId)}/schemas/${version}`);
  }

  listMaterials(epoch?: number) {
    return this.request<{ materials: Material[] }>("/api/v1/materials", {}, epoch);
  }

  createMaterial(body: Partial<Material>) {
    return this.request<Material>("/api/v1/materials", {
      method: "POST",
      body: JSON.stringify(body),
    });
  }

  listMaterialVersions(materialId: string) {
    return this.request<{ versions: MaterialVersion[] }>(`/api/v1/materials/${encodeURIComponent(materialId)}/versions`);
  }

  registerMaterialVersion(materialId: string, body: Record<string, unknown>, idempotencyKey?: string) {
    return this.request<MaterialVersion>(`/api/v1/materials/${encodeURIComponent(materialId)}/versions`, {
      method: "POST",
      headers: idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      body: JSON.stringify(body),
    });
  }

  createReleasePlan(body: Record<string, unknown>) {
    return this.request<ReleasePlan>("/api/v1/release-plans", {
      method: "POST",
      body: JSON.stringify(body),
    });
  }

  listReleases(epoch?: number) {
    return this.request<{ releases: Release[] }>("/api/v1/releases", {}, epoch);
  }

  getRelease(id: string, epoch?: number) {
    return this.request<Release>(`/api/v1/releases/${encodeURIComponent(id)}`, {}, epoch);
  }

  submitRelease(body: { planId: string; planDigest: string; approvalId?: string; injectFailure?: string }, idempotencyKey?: string) {
    return this.request<Release>("/api/v1/releases", {
      method: "POST",
      headers: idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      body: JSON.stringify(body),
    });
  }

  releaseAction(id: string, body: { action: string; targetId?: string; expectedVersion?: number; approvalId?: string }) {
    return this.request<Release>(`/api/v1/releases/${encodeURIComponent(id)}/actions`, {
      method: "POST",
      body: JSON.stringify(body),
    });
  }

  listReleaseEvents(id: string, afterSeq = 0) {
    return this.request<{ events: Array<{ releaseId: string; seq: number; eventType: string; targetId?: string; payload: string; createdAt: string }>; cursor: number }>(
      `/api/v1/releases/${encodeURIComponent(id)}/events?afterSeq=${afterSeq}`
    );
  }

  listApprovals(epoch?: number) {
    return this.request<{ approvals: Approval[] }>("/api/v1/approvals", {}, epoch);
  }

  decideApproval(id: string, status: "approved" | "rejected" | "withdrawn", reason: string) {
    return this.request<Approval>(`/api/v1/approvals/${encodeURIComponent(id)}/decide`, {
      method: "POST",
      body: JSON.stringify({ status, reason }),
    });
  }

  listAuditEvents(changeId?: string, epoch?: number) {
    const q = changeId ? `?changeId=${encodeURIComponent(changeId)}` : "";
    return this.request<{ events: AuditEvent[] }>(`/api/v1/audit-events${q}`, {}, epoch);
  }

  listAdminPlugins(epoch?: number) {
    return this.request<{ instanceId: string; plugins: PluginStatus[] }>("/api/v1/admin/plugins", {}, epoch);
  }

  drainPlugin(id: string) {
    return this.request<{ id: string; state: string; dependents?: string[] }>(
      `/api/v1/admin/plugins/${encodeURIComponent(id)}/drain`,
      { method: "POST" }
    );
  }
}
