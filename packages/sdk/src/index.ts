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
export type Host = components["schemas"]["Host"];
export type JobTemplate = components["schemas"]["JobTemplate"];
export type JobRun = components["schemas"]["JobRun"];
export type DataSource = components["schemas"]["DataSource"];
export type SQLQueryResult = components["schemas"]["SQLQueryResult"];
export type SQLTicket = components["schemas"]["SQLTicket"];
export type TempGrant = components["schemas"]["TempGrant"];
export type GatewayDomain = components["schemas"]["GatewayDomain"];
export type GatewayRoute = components["schemas"]["GatewayRoute"];
export type CIPipeline = components["schemas"]["CIPipeline"];
export type CIRun = components["schemas"]["CIRun"];
export type SearchResult = components["schemas"]["SearchResult"];
export type ResourceRelation = components["schemas"]["ResourceRelation"];
export type ImpactReport = components["schemas"]["ImpactReport"];
export type ApprovalPolicy = components["schemas"]["ApprovalPolicy"];
export type AlertIncident = components["schemas"]["AlertIncident"];
export type PlatformMetrics = components["schemas"]["PlatformMetrics"];
export type DORAEnvStat = components["schemas"]["DORAEnvStat"];
export type DORAReport = components["schemas"]["DORAReport"];
export type ReleaseTrain = components["schemas"]["ReleaseTrain"];
export type MultiArchCheck = components["schemas"]["MultiArchCheck"];
export type RedisSource = components["schemas"]["RedisSource"];
export type RedisExecResult = components["schemas"]["RedisExecResult"];
export type CloudAccount = components["schemas"]["CloudAccount"];
export type CloudAsset = components["schemas"]["CloudAsset"];
export type CostAllocationReport = components["schemas"]["CostAllocationReport"];
export type FeatureFlag = components["schemas"]["FeatureFlag"];
export type APIConsumer = components["schemas"]["APIConsumer"];
export type CreateAPIConsumerResult = components["schemas"]["CreateAPIConsumerResult"];
export type Runbook = components["schemas"]["Runbook"];
export type PolicySimulationResult = components["schemas"]["PolicySimulationResult"];
export type ServiceLifecycle = components["schemas"]["ServiceLifecycle"];
export type EphemeralEnv = components["schemas"]["EphemeralEnv"];
export type ScheduledJob = components["schemas"]["ScheduledJob"];
export type FileDistribution = components["schemas"]["FileDistribution"];
export type APIContract = components["schemas"]["APIContract"];
export type ThirdPartyAPI = components["schemas"]["ThirdPartyAPI"];
export type DBDiagnosticReport = components["schemas"]["DBDiagnosticReport"];
export type DBSessionKillResult = components["schemas"]["DBSessionKillResult"];
export type HelmDiffResult = components["schemas"]["HelmDiffResult"];
export type NodeMaintenanceCheck = components["schemas"]["NodeMaintenanceCheck"];
export type EdgeNode = components["schemas"]["EdgeNode"];
export type EdgeRollout = components["schemas"]["EdgeRollout"];
export type EdgeSyncDecision = components["schemas"]["EdgeSyncDecision"];
export type RemediationRule = components["schemas"]["RemediationRule"];
export type RemediationTriggerResult = components["schemas"]["RemediationTriggerResult"];
export type IaCPlan = components["schemas"]["IaCPlan"];
export type DRDrill = components["schemas"]["DRDrill"];
export type GatewayMigrationCheck = components["schemas"]["GatewayMigrationCheck"];
export type Incident = components["schemas"]["Incident"];
export type SLODefinition = components["schemas"]["SLODefinition"];
export type MQTopic = components["schemas"]["MQTopic"];
export type MQReplayResult = components["schemas"]["MQReplayResult"];
export type DBRestoreDrill = components["schemas"]["DBRestoreDrill"];
export type DialectCapability = components["schemas"]["DialectCapability"];
export type ExternalConfigSync = components["schemas"]["ExternalConfigSync"];
export type GitOpsSyncState = components["schemas"]["GitOpsSyncState"];
export type OSPatchBatch = components["schemas"]["OSPatchBatch"];
export type RunnerQuotaPool = components["schemas"]["RunnerQuotaPool"];
export type CredentialRotation = components["schemas"]["CredentialRotation"];
export type AuditExportArchive = components["schemas"]["AuditExportArchive"];
export type EditionTierInfo = components["schemas"]["EditionTierInfo"];
export type EditionFeatureStatus = components["schemas"]["EditionFeatureStatus"];
export type EditionSummary = components["schemas"]["EditionSummary"];
export type EditionState = components["schemas"]["EditionState"];
export type ReadinessCheck = components["schemas"]["ReadinessCheck"];
export type ReadinessReport = components["schemas"]["ReadinessReport"];
export type RBACRole = components["schemas"]["RBACRole"];
export type RBACBinding = components["schemas"]["RBACBinding"];
export type PermissionCheckResult = components["schemas"]["PermissionCheckResult"];
export type ConsoleSession = components["schemas"]["ConsoleSession"];
export type ConsoleTranscriptEntry = components["schemas"]["ConsoleTranscriptEntry"];
export type ResourceQuota = components["schemas"]["ResourceQuota"];
export type QuotaStatus = components["schemas"]["QuotaStatus"];
export type GPUDevice = components["schemas"]["GPUDevice"];
export type GPUQuota = components["schemas"]["GPUQuota"];
export type GPULease = components["schemas"]["GPULease"];
export type GPUTelemetrySample = components["schemas"]["GPUTelemetrySample"];
export type GPUFinOpsRecommendation = components["schemas"]["GPUFinOpsRecommendation"];
export type ActionGroup = components["schemas"]["ActionGroup"];
export type IAMUser = components["schemas"]["IAMUser"];
export type IAMGroup = components["schemas"]["IAMGroup"];
export type IAMGroupMember = components["schemas"]["IAMGroupMember"];
export type IAMToken = components["schemas"]["IAMToken"];
export type MintedToken = components["schemas"]["MintedToken"];
export type ABACRule = components["schemas"]["ABACRule"];
export type DirectorySyncDiff = components["schemas"]["DirectorySyncDiff"];
export type FieldMaskPolicy = components["schemas"]["FieldMaskPolicy"];
export type WorkspaceEditionOverride = components["schemas"]["WorkspaceEditionOverride"];
export type AuthzCacheStats = components["schemas"]["AuthzCacheStats"];
export type SystemSettingsCheck = components["schemas"]["SystemSettingsCheck"];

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

  // --- P1 Optional Business Module APIs ---
  listHosts() {
    return this.request<{ items: Host[] }>("/api/v1/hosts");
  }
  createHost(body: Partial<Host>) {
    return this.request<Host>("/api/v1/hosts", { method: "POST", body: JSON.stringify(body) });
  }
  listJobTemplates() {
    return this.request<{ items: JobTemplate[] }>("/api/v1/job-templates");
  }
  createJobTemplate(body: Partial<JobTemplate>) {
    return this.request<JobTemplate>("/api/v1/job-templates", { method: "POST", body: JSON.stringify(body) });
  }
  listJobRuns() {
    return this.request<{ items: JobRun[] }>("/api/v1/job-runs");
  }
  runBatchJob(body: { templateId: string; version?: number; targetHosts: string[]; args?: Record<string, string> }) {
    return this.request<JobRun>("/api/v1/job-runs", { method: "POST", body: JSON.stringify(body) });
  }
  listDataSources() {
    return this.request<{ items: DataSource[] }>("/api/v1/datasources");
  }
  queryDataSource(id: string, sql: string, maxRows = 100) {
    return this.request<SQLQueryResult>(`/api/v1/datasources/${encodeURIComponent(id)}/query`, {
      method: "POST",
      body: JSON.stringify({ sql, maxRows }),
    });
  }
  listSQLTickets() {
    return this.request<{ items: SQLTicket[] }>("/api/v1/sql-tickets");
  }
  submitSQLTicket(dataSourceId: string, sqlText: string) {
    return this.request<SQLTicket>("/api/v1/sql-tickets", {
      method: "POST",
      body: JSON.stringify({ dataSourceId, sqlText }),
    });
  }
  listTempGrants() {
    return this.request<{ items: TempGrant[] }>("/api/v1/temp-grants");
  }
  createTempGrant(body: { principalId: string; targetId: string; action: string; reason: string; ttlSeconds?: number; isEmergency?: boolean }) {
    return this.request<TempGrant>("/api/v1/temp-grants", { method: "POST", body: JSON.stringify(body) });
  }
  listGatewayDomains() {
    return this.request<{ items: GatewayDomain[] }>("/api/v1/gateway/domains");
  }
  listGatewayRoutes() {
    return this.request<{ items: GatewayRoute[] }>("/api/v1/gateway/routes");
  }
  previewNginxConfig() {
    return this.request<{ nginxConf: string }>("/api/v1/gateway/nginx-preview");
  }
  listPipelines() {
    return this.request<{ items: CIPipeline[] }>("/api/v1/pipelines");
  }
  triggerPipelineRun(pipelineId: string, commitSha: string) {
    return this.request<CIRun>(`/api/v1/pipelines/${encodeURIComponent(pipelineId)}/runs`, {
      method: "POST",
      body: JSON.stringify({ commitSha }),
    });
  }
  globalSearch(q: string) {
    return this.request<{ items: SearchResult[] }>(`/api/v1/search?q=${encodeURIComponent(q)}`);
  }

  // --- P1-Depth Governance & Observability APIs ---
  listRelations() {
    return this.request<{ items: ResourceRelation[] }>("/api/v1/topology/relations");
  }
  analyzeImpact(kind: string, id: string) {
    return this.request<ImpactReport>(`/api/v1/topology/impact?kind=${encodeURIComponent(kind)}&id=${encodeURIComponent(id)}`);
  }
  listApprovalPolicies() {
    return this.request<{ items: ApprovalPolicy[] }>("/api/v1/approval-policies");
  }
  listAlerts() {
    return this.request<{ items: AlertIncident[] }>("/api/v1/alerts");
  }
  ackAlert(id: string) {
    return this.request<{ status: string }>(`/api/v1/alerts/${encodeURIComponent(id)}/ack`, { method: "POST" });
  }
  getPlatformMetrics() {
    return this.request<PlatformMetrics>("/api/v1/admin/platform-metrics");
  }

  // --- P2-A Delivery Insights, Release Trains, Multi-Arch & Redis Governance ---
  getDORAReport(environment?: string) {
    const q = environment ? `?environment=${encodeURIComponent(environment)}` : "";
    return this.request<DORAReport>(`/api/v1/insights/dora${q}`);
  }
  listReleaseTrains() {
    return this.request<{ items: ReleaseTrain[] }>("/api/v1/release-trains");
  }
  createReleaseTrain(body: { name: string; version: string; services: Record<string, string>; status?: string }) {
    return this.request<ReleaseTrain>("/api/v1/release-trains", { method: "POST", body: JSON.stringify(body) });
  }
  checkMultiArch(targetId: string, artifactArchs: string[]) {
    return this.request<MultiArchCheck>("/api/v1/multiarch/check", {
      method: "POST",
      body: JSON.stringify({ targetId, artifactArchs }),
    });
  }
  listRedisSources() {
    return this.request<{ items: RedisSource[] }>("/api/v1/redis-sources");
  }
  createRedisSource(body: {
    id?: string;
    name: string;
    projectId?: string;
    addrRef: string;
    allowedCommands: string[];
    allowedPrefixes: string[];
    environment?: string;
  }) {
    return this.request<RedisSource>("/api/v1/redis-sources", { method: "POST", body: JSON.stringify(body) });
  }
  execRedisReadOnly(id: string, command: string, args: string[]) {
    return this.request<RedisExecResult>(`/api/v1/redis-sources/${encodeURIComponent(id)}/exec`, {
      method: "POST",
      body: JSON.stringify({ command, args }),
    });
  }

  // --- P2-B Multi-Cloud FinOps, S3/MinIO, Feature Flags, API Consumers, Runbooks & Policy Dry-Run ---
  listCloudAccounts() {
    return this.request<{ items: CloudAccount[] }>("/api/v1/cloud/accounts");
  }
  listCloudAssets() {
    return this.request<{ items: CloudAsset[] }>("/api/v1/cloud/assets");
  }
  getCostAllocationReport() {
    return this.request<CostAllocationReport>("/api/v1/cloud/cost-report");
  }
  listS3Buckets(accountId: string) {
    return this.request<{ buckets: string[] }>(`/api/v1/cloud/s3/buckets?accountId=${encodeURIComponent(accountId)}`);
  }
  createS3Bucket(accountId: string, bucket: string) {
    return this.request<{ bucket: string; status: string }>("/api/v1/cloud/s3/buckets", {
      method: "POST",
      body: JSON.stringify({ accountId, bucket }),
    });
  }
  putS3Object(accountId: string, bucket: string, key: string, content: string) {
    return this.request<{ bucket: string; key: string; bytes: number }>("/api/v1/cloud/s3/objects", {
      method: "POST",
      body: JSON.stringify({ accountId, bucket, key, content }),
    });
  }
  getS3Object(accountId: string, bucket: string, key: string) {
    return this.request<{ bucket: string; key: string; content: string }>(
      `/api/v1/cloud/s3/objects?accountId=${encodeURIComponent(accountId)}&bucket=${encodeURIComponent(bucket)}&key=${encodeURIComponent(key)}`,
    );
  }
  listFeatureFlags() {
    return this.request<{ items: FeatureFlag[] }>("/api/v1/feature-flags");
  }
  upsertFeatureFlag(body: { key: string; projectId?: string; enabled: boolean; rolloutPct: number; owner?: string }) {
    return this.request<FeatureFlag>("/api/v1/feature-flags", { method: "POST", body: JSON.stringify(body) });
  }
  listAPIConsumers() {
    return this.request<{ items: APIConsumer[] }>("/api/v1/api-consumers");
  }
  createAPIConsumer(body: { name: string; projectId?: string; scopes: string[]; quotaPerMin?: number }) {
    return this.request<CreateAPIConsumerResult>("/api/v1/api-consumers", { method: "POST", body: JSON.stringify(body) });
  }
  revokeAPIConsumer(id: string) {
    return this.request<{ status: string }>(`/api/v1/api-consumers/${encodeURIComponent(id)}/revoke`, { method: "POST" });
  }
  listRunbooks() {
    return this.request<{ items: Runbook[] }>("/api/v1/runbooks");
  }
  simulatePolicyChange(body: {
    action: string;
    environment?: string;
    targetRoles: string[];
    effect: "allow" | "deny";
    candidates: Array<{ principalId: string; roles: string[] }>;
  }) {
    return this.request<PolicySimulationResult>("/api/v1/policies/simulate", {
      method: "POST",
      body: JSON.stringify(body),
    });
  }

  // --- v0.4.0 P2-OpsGov Extended Operations & Governance ---
  listServiceLifecycles() {
    return this.request<{ items: ServiceLifecycle[] }>("/api/v1/opsgov/lifecycles");
  }
  decommissionService(serviceId: string) {
    return this.request<ServiceLifecycle>(`/api/v1/opsgov/lifecycles/${encodeURIComponent(serviceId)}/decommission`, { method: "POST" });
  }
  listEphemeralEnvs() {
    return this.request<{ items: EphemeralEnv[] }>("/api/v1/opsgov/ephemeral-envs");
  }
  createEphemeralEnv(body: { branch: string; prNumber: number }) {
    return this.request<EphemeralEnv>("/api/v1/opsgov/ephemeral-envs", { method: "POST", body: JSON.stringify(body) });
  }
  reclaimEphemeralEnv(id: string) {
    return this.request<{ status: string }>(`/api/v1/opsgov/ephemeral-envs/${encodeURIComponent(id)}/reclaim`, { method: "POST" });
  }
  listScheduledJobs() {
    return this.request<{ items: ScheduledJob[] }>("/api/v1/opsgov/scheduled-jobs");
  }
  listFileDistributions() {
    return this.request<{ items: FileDistribution[] }>("/api/v1/opsgov/file-distributions");
  }
  inspectDBSessions(dataSourceId: string) {
    return this.request<DBDiagnosticReport>(`/api/v1/opsgov/db-diagnostics/${encodeURIComponent(dataSourceId)}`);
  }
  listAPIContracts() {
    return this.request<{ items: APIContract[] }>("/api/v1/opsgov/api-contracts");
  }
  listThirdPartyAPIs() {
    return this.request<{ items: ThirdPartyAPI[] }>("/api/v1/opsgov/third-party-apis");
  }
  checkNodeMaintenance(nodeName: string, workloads: Array<{ serviceId: string; replicas: number; minAvailable: number }>) {
    return this.request<NodeMaintenanceCheck>("/api/v1/opsgov/k8s/node-maintenance", {
      method: "POST",
      body: JSON.stringify({ nodeName, workloads }),
    });
  }

  // --- v0.5.0 P3 Edge, Self-Healing & Enterprise Resilience ---
  listEdgeNodes() {
    return this.request<{ items: EdgeNode[] }>("/api/v1/p3/edge/nodes");
  }
  reconcileEdgeNode(id: string) {
    return this.request<EdgeSyncDecision>(`/api/v1/p3/edge/nodes/${encodeURIComponent(id)}/reconcile`, { method: "POST" });
  }
  listEdgeRollouts() {
    return this.request<{ items: EdgeRollout[] }>("/api/v1/p3/edge/rollouts");
  }
  listRemediationRules() {
    return this.request<{ items: RemediationRule[] }>("/api/v1/p3/remediations");
  }
  triggerRemediation(id: string) {
    return this.request<RemediationTriggerResult>(`/api/v1/p3/remediations/${encodeURIComponent(id)}/trigger`, { method: "POST" });
  }
  listIaCPlans() {
    return this.request<{ items: IaCPlan[] }>("/api/v1/p3/iac/plans");
  }
  listDRDrills() {
    return this.request<{ items: DRDrill[] }>("/api/v1/p3/dr-drills");
  }
  checkGatewayMigration(sourceGateway: string, targetGateway: string, policies: string[]) {
    return this.request<GatewayMigrationCheck>("/api/v1/p3/gateway/migration-check", {
      method: "POST",
      body: JSON.stringify({ sourceGateway, targetGateway, policies }),
    });
  }

  // --- v0.7.0 Full Appendix A Ecosystem Completion ---
  listIncidents() {
    return this.request<{ items: Incident[] }>("/api/v1/ecosystem/incidents");
  }
  listSLOs() {
    return this.request<{ items: SLODefinition[] }>("/api/v1/ecosystem/slos");
  }
  listMQTopics() {
    return this.request<{ items: MQTopic[] }>("/api/v1/ecosystem/mq/topics");
  }
  listDialectCapabilities() {
    return this.request<{ items: DialectCapability[] }>("/api/v1/ecosystem/db/dialects");
  }
  listExternalConfigs() {
    return this.request<{ items: ExternalConfigSync[] }>("/api/v1/ecosystem/external-configs");
  }
  listGitOpsSyncStates() {
    return this.request<{ items: GitOpsSyncState[] }>("/api/v1/ecosystem/gitops");
  }
  listOSPatchBatches() {
    return this.request<{ items: OSPatchBatch[] }>("/api/v1/ecosystem/os-patches");
  }
  listRunnerQuotaPools() {
    return this.request<{ items: RunnerQuotaPool[] }>("/api/v1/ecosystem/runner-quotas");
  }
  listCredentialRotations() {
    return this.request<{ items: CredentialRotation[] }>("/api/v1/ecosystem/rotations");
  }
  exportAuditArchive(retentionDays = 90) {
    return this.request<AuditExportArchive>("/api/v1/ecosystem/audit/export", {
      method: "POST",
      body: JSON.stringify({ retentionDays }),
    });
  }

  // --- v0.9.0 Tiered Edition Control Plane & Pre-GA Readiness ---
  getEditionSummary() {
    return this.request<EditionSummary>("/api/v1/edition");
  }
  switchEdition(edition: "personal" | "team" | "enterprise", reason = "ui switch") {
    return this.request<EditionState>("/api/v1/edition/active", {
      method: "PUT",
      body: JSON.stringify({ edition, reason }),
    });
  }
  setFeatureOverride(key: string, state: "inherit" | "enabled" | "disabled", reason = "ui switch") {
    return this.request<EditionState>(`/api/v1/edition/features/${encodeURIComponent(key)}/override`, {
      method: "PUT",
      body: JSON.stringify({ state, reason }),
    });
  }
  applyEditionManifest(items: Array<Record<string, unknown>>) {
    return this.request<EditionState>("/api/v1/edition/manifest", {
      method: "PUT",
      body: JSON.stringify({ items }),
    });
  }
  getReadinessReport() {
    return this.request<ReadinessReport>("/api/v1/system/readiness-report");
  }

  // --- v0.10.0 Visual RBAC Matrix & Controlled Audited Console ---
  listRBACRoles() {
    return this.request<{ items: RBACRole[] }>("/api/v1/rbac/roles");
  }
  upsertRBACRole(body: { name: string; description: string; actions: string[] }) {
    return this.request<RBACRole>("/api/v1/rbac/roles", { method: "POST", body: JSON.stringify(body) });
  }
  listRBACBindings() {
    return this.request<{ items: RBACBinding[] }>("/api/v1/rbac/bindings");
  }
  createRBACBinding(body: { subject: string; roleId: string; projectId?: string; targetId?: string; effect?: string }) {
    return this.request<RBACBinding>("/api/v1/rbac/bindings", { method: "POST", body: JSON.stringify(body) });
  }
  deleteRBACBinding(id: string) {
    return this.request<{ deleted: boolean }>(`/api/v1/rbac/bindings/${encodeURIComponent(id)}`, { method: "DELETE" });
  }
  checkRBACPermission(body: { subject: string; projectId?: string; targetId?: string; action: string; attributes?: Record<string, string> }) {
    return this.request<PermissionCheckResult>("/api/v1/rbac/check", { method: "POST", body: JSON.stringify(body) });
  }
  getRBACActionCatalog() {
    return this.request<{ groups: ActionGroup[] }>("/api/v1/rbac/action-catalog");
  }
  // --- v1.1.0 Enterprise IAM, Nested Groups, Scoped PATs, ABAC, Directory Sync & Workspace Editions ---
  listIAMUsers() {
    return this.request<{ items: IAMUser[] }>("/api/v1/iam/users");
  }
  upsertIAMUser(body: { username: string; email?: string; displayName?: string; externalSource?: string }) {
    return this.request<IAMUser>("/api/v1/iam/users", { method: "POST", body: JSON.stringify(body) });
  }
  setIAMUserStatus(id: string, status: "active" | "disabled") {
    return this.request<{ updated: boolean }>(`/api/v1/iam/users/${encodeURIComponent(id)}/status`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    });
  }
  listIAMGroups() {
    return this.request<{ items: IAMGroup[] }>("/api/v1/iam/groups");
  }
  upsertIAMGroup(body: { name: string; parentGroupId?: string; description?: string; externalId?: string }) {
    return this.request<IAMGroup>("/api/v1/iam/groups", { method: "POST", body: JSON.stringify(body) });
  }
  addIAMGroupMember(groupId: string, userId: string) {
    return this.request<IAMGroupMember>(`/api/v1/iam/groups/${encodeURIComponent(groupId)}/members`, {
      method: "POST",
      body: JSON.stringify({ userId }),
    });
  }
  listIAMTokens() {
    return this.request<{ items: IAMToken[] }>("/api/v1/iam/tokens");
  }
  mintIAMToken(body: { name: string; principalId?: string; tokenType?: "pat" | "service_account"; allowedActions: string[]; targetScope?: string; ttlHours?: number }) {
    return this.request<MintedToken>("/api/v1/iam/tokens", { method: "POST", body: JSON.stringify(body) });
  }
  revokeIAMToken(id: string) {
    return this.request<{ revoked: boolean }>(`/api/v1/iam/tokens/${encodeURIComponent(id)}/revoke`, { method: "POST" });
  }
  listABACRules() {
    return this.request<{ items: ABACRule[] }>("/api/v1/iam/abac-rules");
  }
  upsertABACRule(body: { name: string; subject: string; effect: "allow" | "deny"; action: string; environment?: string; isProduction?: string; tier?: string; owner?: string }) {
    return this.request<ABACRule>("/api/v1/iam/abac-rules", { method: "POST", body: JSON.stringify(body) });
  }
  deleteABACRule(id: string) {
    return this.request<{ deleted: boolean }>(`/api/v1/iam/abac-rules/${encodeURIComponent(id)}`, { method: "DELETE" });
  }
  previewDirectorySync(body: { provider: string; mappings: Array<{ externalGroup: string; opsdockGroup: string; parentGroup?: string; roleName: string; targetScope?: string; members?: string[] }> }) {
    return this.request<DirectorySyncDiff>("/api/v1/iam/directory-sync/preview", { method: "POST", body: JSON.stringify(body) });
  }
  applyDirectorySync(body: { provider: string; mappings: Array<{ externalGroup: string; opsdockGroup: string; parentGroup?: string; roleName: string; targetScope?: string; members?: string[] }> }) {
    return this.request<DirectorySyncDiff>("/api/v1/iam/directory-sync/apply", { method: "POST", body: JSON.stringify(body) });
  }
  listFieldMaskPolicies() {
    return this.request<{ items: FieldMaskPolicy[] }>("/api/v1/iam/mask-policies");
  }
  upsertFieldMaskPolicy(body: { roleName: string; tablePattern?: string; columnPattern: string; maskMode: "mask" | "unmask"; reason?: string }) {
    return this.request<FieldMaskPolicy>("/api/v1/iam/mask-policies", { method: "POST", body: JSON.stringify(body) });
  }
  deleteFieldMaskPolicy(id: string) {
    return this.request<{ deleted: boolean }>(`/api/v1/iam/mask-policies/${encodeURIComponent(id)}`, { method: "DELETE" });
  }
  listWorkspaceEditionOverrides() {
    return this.request<{ items: WorkspaceEditionOverride[] }>("/api/v1/edition/workspaces");
  }
  upsertWorkspaceEditionOverride(ws: string, body: { edition: "personal" | "team" | "enterprise"; maxTargets?: number; maxUsers?: number; reason?: string }) {
    return this.request<WorkspaceEditionOverride>(`/api/v1/edition/workspaces/${encodeURIComponent(ws)}`, {
      method: "PUT",
      body: JSON.stringify(body),
    });
  }
  deleteWorkspaceEditionOverride(ws: string) {
    return this.request<{ deleted: boolean }>(`/api/v1/edition/workspaces/${encodeURIComponent(ws)}`, { method: "DELETE" });
  }
  getSystemSettingsCheck() {
    return this.request<SystemSettingsCheck>("/api/v1/system/settings/check");
  }
  listConsoleSessions() {
    return this.request<{ items: ConsoleSession[] }>("/api/v1/console/sessions");
  }
  createConsoleSession(body: { targetId: string; reason: string }) {
    return this.request<ConsoleSession>("/api/v1/console/sessions", { method: "POST", body: JSON.stringify(body) });
  }
  execConsoleCommand(sessionId: string, command: string) {
    return this.request<ConsoleTranscriptEntry>(`/api/v1/console/sessions/${encodeURIComponent(sessionId)}/exec`, {
      method: "POST",
      body: JSON.stringify({ command }),
    });
  }
  listConsoleTranscript(sessionId: string) {
    return this.request<{ items: ConsoleTranscriptEntry[] }>(`/api/v1/console/sessions/${encodeURIComponent(sessionId)}/transcript`);
  }
  listQuotas() {
    return this.request<{ items: ResourceQuota[] }>("/api/v1/quotas");
  }
  upsertQuota(body: { scopeType: "workspace" | "project" | "principal"; scopeId: string; resource: "targets" | "users" | "concurrent_jobs" | "concurrent_releases" | "release_blast_radius"; limitValue: number; reason?: string }) {
    return this.request<ResourceQuota>("/api/v1/quotas", { method: "PUT", body: JSON.stringify(body) });
  }
  deleteQuota(id: string) {
    return this.request<{ deleted: boolean }>(`/api/v1/quotas/${encodeURIComponent(id)}`, { method: "DELETE" });
  }
  getQuotaUsage() {
    return this.request<{ items: QuotaStatus[] }>("/api/v1/quotas/usage");
  }
  listGPUDevices() {
    return this.request<{ items: GPUDevice[] }>("/api/v1/gpu/devices");
  }
  syncGPUDevices(body: { source: "sandbox" | "ssh-nvidia-smi" | "dcgm-http" | "k8s-labels"; nodeName?: string; targetId?: string; endpointUrl?: string; sshAddr?: string; rawOutput?: string }) {
    return this.request<{ items: GPUDevice[] }>("/api/v1/gpu/devices/sync", { method: "POST", body: JSON.stringify(body) });
  }
  cordonGPUDevice(uuid: string, cordoned: boolean, reason?: string) {
    return this.request<{ cordoned: boolean }>(`/api/v1/gpu/devices/${encodeURIComponent(uuid)}/cordon`, {
      method: "POST",
      body: JSON.stringify({ cordoned, reason }),
    });
  }
  listGPUQuotas() {
    return this.request<{ items: GPUQuota[] }>("/api/v1/gpu/quotas");
  }
  upsertGPUQuota(body: { scopeType: "workspace" | "project"; scopeId: string; maxCards: number; maxVramMiB: number; maxMigSlices: number }) {
    return this.request<GPUQuota>("/api/v1/gpu/quotas", { method: "PUT", body: JSON.stringify(body) });
  }
  listGPULeases() {
    return this.request<{ items: GPULease[] }>("/api/v1/gpu/leases");
  }
  requestGPULease(body: { projectId: string; deviceIds?: string[]; cards: number; vramMiB: number; migProfile?: string; migSlices?: number; ttlSeconds?: number; priority?: number; preemptionProtected?: boolean; reason?: string }) {
    return this.request<GPULease>("/api/v1/gpu/leases", { method: "POST", body: JSON.stringify(body) });
  }
  renewGPULease(id: string, extendSeconds = 3600) {
    return this.request<GPULease>(`/api/v1/gpu/leases/${encodeURIComponent(id)}/renew`, {
      method: "POST",
      body: JSON.stringify({ extendSeconds }),
    });
  }
  releaseGPULease(id: string, preempt = false, reason = "") {
    return this.request<GPULease>(`/api/v1/gpu/leases/${encodeURIComponent(id)}/release`, {
      method: "POST",
      body: JSON.stringify({ preempt, reason }),
    });
  }
  reclaimGPULeases() {
    return this.request<{ reclaimed: number }>("/api/v1/gpu/leases/reclaim", { method: "POST" });
  }
  listGPUTelemetry(deviceUuid?: string) {
    const q = deviceUuid ? `?deviceUuid=${encodeURIComponent(deviceUuid)}` : "";
    return this.request<{ items: GPUTelemetrySample[] }>(`/api/v1/gpu/telemetry${q}`);
  }
  ingestGPUTelemetry(body: { deviceUuid: string; nodeName: string; utilizationPct: number; memoryUsedMiB: number; memoryTotalMiB: number; temperatureC: number; eccSbe?: number; eccDbe?: number; xidCode?: number }) {
    return this.request<GPUTelemetrySample>("/api/v1/gpu/telemetry/ingest", { method: "POST", body: JSON.stringify(body) });
  }
  listGPURecommendations() {
    return this.request<{ items: GPUFinOpsRecommendation[] }>("/api/v1/gpu/telemetry/recommendations");
  }
}
