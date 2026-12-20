import React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import {
  formatErrorMessage,
  hasAction,
  hasFeature,
  computePlanDiffRows,
  t,
} from "@opsdock/client-core";
import { OpsDockApiError, OpsDockClient, type ReleasePlan } from "@opsdock/sdk";
import {
  DiffTable,
  EnvironmentBadge,
  GenericSchemaForm,
  StatusBadge,
} from "@opsdock/ui";

const LazyDiffViewer = React.lazy(() => import("./LazyDiffViewer"));
const LazyP1Panels = React.lazy(() => import("./LazyP1Panels"));
const LazyGovernancePanels = React.lazy(() => import("./LazyGovernancePanels"));
const LazyP2InsightsPanel = React.lazy(() => import("./LazyP2InsightsPanel"));
const LazyCloudOpsPanel = React.lazy(() => import("./LazyCloudOpsPanel"));
const LazyOpsGovPanel = React.lazy(() => import("./LazyOpsGovPanel"));
const LazyP3EdgeAutoPanel = React.lazy(() => import("./LazyP3EdgeAutoPanel"));
const LazyEcosystemPanel = React.lazy(() => import("./LazyEcosystemPanel"));

const serviceFormSchema = z.object({
  id: z.string().min(1, "服务 ID 不能为空"),
  name: z.string().min(1, "服务名称不能为空"),
  projectId: z.string().min(1),
  owner: z.string().min(1),
});

const targetFormSchema = z.object({
  id: z.string().min(1, "目标 ID 不能为空"),
  environment: z.string().min(1),
  deployer: z.string().min(1),
});
import {
  Boxes,
  CheckSquare,
  Database,
  FileCode2,
  Globe,
  HardDrive,
  History,
  KeyRound,
  LayoutDashboard,
  LogOut,
  Moon,
  PlugZap,
  RefreshCw,
  Rocket,
  Server,
  Sun,
  Workflow,
} from "lucide-react";
import { useConnectionStore } from "./store";

type Tab =
  | "workbench"
  | "services"
  | "materials"
  | "releases"
  | "approvals"
  | "audit"
  | "plugins"
  | "ops"
  | "db"
  | "access"
  | "gateway"
  | "ci"
  | "governance"
  | "insights"
  | "cloudops"
  | "opsgov"
  | "edgeauto"
  | "ecosystem";

export function App() {
  const store = useConnectionStore();
  const queryClient = useQueryClient();
  const [tab, setTab] = React.useState<Tab>("workbench");
  const [sidebarCollapsed, setSidebarCollapsed] = React.useState(false);

  // Login form state
  const [loginUrl, setLoginUrl] = React.useState(store.baseUrl);
  const [pairingCode, setPairingCode] = React.useState("");
  const [bearerToken, setBearerToken] = React.useState("");
  const [loginErr, setLoginErr] = React.useState("");
  const [globalErr, setGlobalErr] = React.useState("");

  // Materials schema editor state
  const [selectedTypeId, setSelectedTypeId] = React.useState("artifact.oci");
  const [selectedMaterialId, setSelectedMaterialId] = React.useState("");
  const [saveMessage, setSaveMessage] = React.useState("");

  // Interactive creation states
  const [newSvcId, setNewSvcId] = React.useState("");
  const [newTgtId, setNewTgtId] = React.useState("");
  const [newTgtEnv, setNewTgtEnv] = React.useState("demo");
  const [newMatId, setNewMatId] = React.useState("");
  const [newMatType, setNewMatType] = React.useState("artifact.oci");
  const [catalogMsg, setCatalogMsg] = React.useState("");

  // Release planner state
  const [activePlan, setActivePlan] = React.useState<ReleasePlan | null>(null);
  const [showUnchanged, setShowUnchanged] = React.useState(false);
  const [selectedReleaseId, setSelectedReleaseId] = React.useState("");
  const [actionMsg, setActionMsg] = React.useState("");
  const [planService, setPlanService] = React.useState("order-api");
  const [planAppVer, setPlanAppVer] = React.useState("oci-01");
  const [planCfgA, setPlanCfgA] = React.useState("prod-a-v9");
  const [planCfgB, setPlanCfgB] = React.useState("prod-b-v6");
  const [showRawDiff, setShowRawDiff] = React.useState(false);

  const epoch = store.guard.getEpoch();
  const client = store.client();

  const capsQuery = useQuery({
    queryKey: ["caps", store.activeKey, epoch, store.targetId],
    queryFn: () => client.getCapabilities(store.targetId || undefined, epoch),
    enabled: Boolean(store.token),
  });

  const sessionQuery = useQuery({
    queryKey: ["session", store.activeKey, epoch],
    queryFn: () => client.getSession(epoch),
    enabled: Boolean(store.token),
  });

  const servicesQuery = useQuery({
    queryKey: ["services", store.activeKey, epoch],
    queryFn: () => client.listServices(epoch),
    enabled: Boolean(store.token) && hasFeature(capsQuery.data, "service.list"),
  });

  const targetsQuery = useQuery({
    queryKey: ["targets", store.activeKey, epoch],
    queryFn: () => client.listTargets(epoch),
    enabled: Boolean(store.token) && hasAction(capsQuery.data, "target.read"),
  });

  const matTypesQuery = useQuery({
    queryKey: ["material-types", store.activeKey, epoch],
    queryFn: () => client.listMaterialTypes(epoch),
    enabled: Boolean(store.token) && hasFeature(capsQuery.data, "material.edit"),
  });

  const materialsQuery = useQuery({
    queryKey: ["materials", store.activeKey, epoch],
    queryFn: () => client.listMaterials(epoch),
    enabled: Boolean(store.token) && hasFeature(capsQuery.data, "material.edit"),
  });

  const schemaQuery = useQuery({
    queryKey: ["schema", store.activeKey, selectedTypeId],
    queryFn: () => client.getMaterialSchema(selectedTypeId, 1),
    enabled: Boolean(store.token) && Boolean(selectedTypeId),
  });

  const releasesQuery = useQuery({
    queryKey: ["releases", store.activeKey, epoch],
    queryFn: () => client.listReleases(epoch),
    enabled: Boolean(store.token) && hasFeature(capsQuery.data, "release.timeline"),
    refetchInterval: 2000,
  });

  const releaseDetailQuery = useQuery({
    queryKey: ["release", store.activeKey, selectedReleaseId],
    queryFn: () => client.getRelease(selectedReleaseId, epoch),
    enabled: Boolean(store.token) && Boolean(selectedReleaseId),
    refetchInterval: 1500,
  });

  const releaseEventsQuery = useQuery({
    queryKey: ["release-events", store.activeKey, selectedReleaseId],
    queryFn: () => client.listReleaseEvents(selectedReleaseId, 0),
    enabled: Boolean(store.token) && Boolean(selectedReleaseId),
    refetchInterval: 1500,
  });

  const approvalsQuery = useQuery({
    queryKey: ["approvals", store.activeKey, epoch],
    queryFn: () => client.listApprovals(epoch),
    enabled: Boolean(store.token) && hasAction(capsQuery.data, "approval.read"),
  });

  const auditQuery = useQuery({
    queryKey: ["audit", store.activeKey, epoch],
    queryFn: () => client.listAuditEvents(undefined, epoch),
    enabled: Boolean(store.token) && hasAction(capsQuery.data, "audit.read"),
  });

  const pluginsQuery = useQuery({
    queryKey: ["plugins", store.activeKey, epoch],
    queryFn: () => client.listAdminPlugins(epoch),
    enabled: Boolean(store.token) && hasAction(capsQuery.data, "admin.plugins.read"),
  });

  React.useEffect(() => {
    if (sessionQuery.data) {
      store.setMeta(sessionQuery.data.instanceId, sessionQuery.data.profile);
    }
  }, [sessionQuery.data]);

  // If permission revoked (401/403 on caps/session), clear session state
  React.useEffect(() => {
    const err = capsQuery.error || sessionQuery.error;
    if (err instanceof OpsDockApiError && err.status === 401) {
      setGlobalErr("会话已失效或已被撤销，请重新登录");
      store.setConnection(store.baseUrl, null);
      queryClient.clear();
    }
  }, [capsQuery.error, sessionQuery.error]);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoginErr("");
    setGlobalErr("");
    const targetUrl = loginUrl.trim().replace(/\/+$/, "");
    try {
      const tmp = new OpsDockClient({
        baseUrl: targetUrl,
        getToken: () => bearerToken.trim() || null,
      });
      if (bearerToken.trim()) {
        const sess = await tmp.getSession();
        store.setConnection(targetUrl, bearerToken.trim(), "remote", sess.instanceId);
        store.setMeta(sess.instanceId, sess.profile);
      } else if (pairingCode.trim()) {
        const res = await tmp.exchangePairing(pairingCode.trim(), "personal");
        store.setConnection(targetUrl, res.token, "local", res.instanceId);
        store.setMeta(res.instanceId, "local");
        setPairingCode("");
      } else {
        setLoginErr("请输入本机配对码或服务端访问令牌");
        return;
      }
      queryClient.clear();
    } catch (err) {
      if (err instanceof OpsDockApiError) {
        setLoginErr(formatErrorMessage(err.code, err.message));
      } else {
        setLoginErr("无法连接 OpsDock 后端实例");
      }
    }
  };

  if (!store.token) {
    return (
      <div style={{ minHeight: "100vh", display: "grid", placeItems: "center", padding: 24 }}>
        <form onSubmit={handleLogin} className="od-card" style={{ width: 400, display: "grid", gap: 12 }}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 8 }}>
            <div>
              <h1 style={{ margin: 0, fontSize: 18 }}>{t(store.locale, "app.title")}</h1>
              <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 4 }}>
                {t(store.locale, "app.tagline")}
              </div>
            </div>
            <button type="button" className="od-btn" data-testid="lang-toggle" onClick={() => store.toggleLocale()}>
              {t(store.locale, "topbar.switchLang")}
            </button>
          </div>
          {(loginErr || globalErr) && (
            <div className="od-badge od-badge-err" style={{ padding: "6px 8px" }}>
              {loginErr || globalErr}
            </div>
          )}
          <label style={{ display: "grid", gap: 4 }}>
            <span style={{ fontSize: 12 }}>{t(store.locale, "login.instanceUrl")}</span>
            <input className="od-input" value={loginUrl} onChange={(e) => setLoginUrl(e.target.value)} data-testid="login-url" />
          </label>
          <label style={{ display: "grid", gap: 4 }}>
            <span style={{ fontSize: 12 }}>{t(store.locale, "login.pairingCode")}</span>
            <input className="od-input od-mono" value={pairingCode} onChange={(e) => setPairingCode(e.target.value)} placeholder="dataDir/pairing.token" data-testid="login-pairing" />
          </label>
          <label style={{ display: "grid", gap: 4 }}>
            <span style={{ fontSize: 12 }}>{t(store.locale, "login.token")}</span>
            <input className="od-input od-mono" type="password" value={bearerToken} onChange={(e) => setBearerToken(e.target.value)} placeholder="opd_..." data-testid="login-token" />
          </label>
          <button type="submit" className="od-btn od-btn-primary" style={{ justifyContent: "center" }} data-testid="login-submit">
            {t(store.locale, "login.submit")}
          </button>
        </form>
      </div>
    );
  }

  const caps = capsQuery.data;
  const targets = targetsQuery.data?.targets ?? [];
  const navItems = ([
    { id: "workbench", label: t(store.locale, "nav.workbench"), icon: <LayoutDashboard size={14} />, visible: true },
    { id: "services", label: t(store.locale, "nav.services"), icon: <Server size={14} />, visible: hasFeature(caps, "service.list") },
    { id: "materials", label: t(store.locale, "nav.materials"), icon: <Boxes size={14} />, visible: hasFeature(caps, "material.edit") },
    { id: "releases", label: t(store.locale, "nav.releases"), icon: <Rocket size={14} />, visible: hasFeature(caps, "release.timeline") },
    { id: "approvals", label: t(store.locale, "nav.approvals"), icon: <CheckSquare size={14} />, visible: hasAction(caps, "approval.read") },
    { id: "ops", label: t(store.locale, "nav.ops"), icon: <HardDrive size={14} />, visible: hasFeature(caps, "ops.hosts") },
    { id: "db", label: t(store.locale, "nav.db"), icon: <Database size={14} />, visible: hasFeature(caps, "db.workbench") },
    { id: "access", label: t(store.locale, "nav.access"), icon: <KeyRound size={14} />, visible: hasFeature(caps, "access.grants") },
    { id: "gateway", label: t(store.locale, "nav.gateway"), icon: <Globe size={14} />, visible: hasFeature(caps, "gateway.routes") },
    { id: "ci", label: t(store.locale, "nav.ci"), icon: <Workflow size={14} />, visible: hasFeature(caps, "ci.builtin") },
    { id: "governance", label: t(store.locale, "nav.governance"), icon: <Server size={14} />, visible: hasFeature(caps, "governance.center") },
    { id: "insights", label: t(store.locale, "nav.insights"), icon: <Workflow size={14} />, visible: hasFeature(caps, "insights.center") },
    { id: "cloudops", label: t(store.locale, "nav.cloudops"), icon: <Globe size={14} />, visible: hasFeature(caps, "cloudops.center") },
    { id: "opsgov", label: t(store.locale, "nav.opsgov"), icon: <Server size={14} />, visible: hasFeature(caps, "opsgov.center") },
    { id: "edgeauto", label: t(store.locale, "nav.edgeauto"), icon: <Rocket size={14} />, visible: hasFeature(caps, "edgeauto.center") },
    { id: "ecosystem", label: t(store.locale, "nav.ecosystem"), icon: <Boxes size={14} />, visible: hasFeature(caps, "ecosystem.center") },
    { id: "audit", label: t(store.locale, "nav.audit"), icon: <History size={14} />, visible: hasAction(caps, "audit.read") },
    { id: "plugins", label: t(store.locale, "nav.plugins"), icon: <PlugZap size={14} />, visible: hasAction(caps, "admin.plugins.read") },
  ] as Array<{ id: Tab; label: string; icon: React.ReactNode; visible: boolean }>).filter((n) => n.visible);

  const handleReleaseAction = async (releaseId: string, action: string, targetId?: string) => {
    setActionMsg("");
    try {
      await client.releaseAction(releaseId, { action, targetId });
      setActionMsg(`动作 ${action} 已提交`);
      void releasesQuery.refetch();
      void releaseDetailQuery.refetch();
      void releaseEventsQuery.refetch();
    } catch (err) {
      setActionMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "操作失败");
    }
  };

  return (
    <div style={{ display: "grid", gridTemplateColumns: sidebarCollapsed ? "52px 1fr" : "200px 1fr", minHeight: "100vh" }}>
      <aside style={{ background: "var(--od-surface)", borderRight: "1px solid var(--od-border)", padding: 10, display: "flex", flexDirection: "column", gap: 6 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "4px 4px 10px" }}>
          {!sidebarCollapsed && <strong style={{ fontSize: 14 }}>{t(store.locale, "app.shortTitle")}</strong>}
          <button className="od-btn" style={{ padding: "2px 6px" }} onClick={() => setSidebarCollapsed((c) => !c)}>
            {sidebarCollapsed ? "»" : "«"}
          </button>
        </div>
        {navItems.map((item) => (
          <button
            key={item.id}
            data-testid={`nav-${item.id}`}
            className={`od-btn ${tab === item.id ? "od-btn-primary" : ""}`}
            style={{ justifyContent: sidebarCollapsed ? "center" : "flex-start", borderColor: tab === item.id ? undefined : "transparent" }}
            onClick={() => setTab(item.id)}
          >
            {item.icon}
            {!sidebarCollapsed && <span>{item.label}</span>}
          </button>
        ))}
        <div style={{ marginTop: "auto", display: "grid", gap: 6 }}>
          <button className="od-btn" data-testid="lang-toggle" onClick={() => store.toggleLocale()}>
            <Globe size={13} />
            {!sidebarCollapsed && <span>{t(store.locale, "topbar.switchLang")}</span>}
          </button>
          <button className="od-btn" onClick={() => store.toggleTheme()}>
            {store.theme === "light" ? <Moon size={13} /> : <Sun size={13} />}
            {!sidebarCollapsed && <span>{store.theme === "light" ? t(store.locale, "topbar.themeDark") : t(store.locale, "topbar.themeLight")}</span>}
          </button>
          <button className="od-btn" onClick={() => { store.setConnection(store.baseUrl, null); queryClient.clear(); }}>
            <LogOut size={13} />
            {!sidebarCollapsed && <span>{t(store.locale, "topbar.logout")}</span>}
          </button>
        </div>
      </aside>

      <div style={{ display: "flex", flexDirection: "column" }}>
        <header style={{ background: "var(--od-surface)", borderBottom: "1px solid var(--od-border)", padding: "8px 16px", display: "flex", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
          <span className="od-badge" data-testid="header-instance">实例: {store.instanceId || store.baseUrl} ({store.profile || "connecting"})</span>
          <span className="od-mono" style={{ color: "var(--od-text-muted)" }}>能力版本: {caps?.revision || "-"}</span>
          <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 8 }}>
            <label style={{ fontSize: 12, color: "var(--od-text-muted)" }}>目标上下文:</label>
            <select
              className="od-select"
              style={{ width: 170 }}
              data-testid="target-switcher"
              value={store.targetId}
              onChange={(e) => store.setTargetId(e.target.value)}
            >
              <option value="">全部目标</option>
              {targets.map((t) => (
                <option key={t.id} value={t.id}>{t.id} ({t.environment})</option>
              ))}
            </select>
            <button className="od-btn" onClick={() => void queryClient.invalidateQueries()}>
              <RefreshCw size={12} /> 刷新
            </button>
          </div>
        </header>

        <main style={{ padding: 16, display: "grid", gap: 14 }}>
          {tab === "workbench" && (
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 12 }}>
              <div className="od-card">
                <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>服务数量</div>
                <div style={{ fontSize: 22, fontWeight: 600 }}>{servicesQuery.data?.services.length ?? 0}</div>
              </div>
              <div className="od-card">
                <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>部署目标</div>
                <div style={{ fontSize: 22, fontWeight: 600 }}>{targets.length}</div>
              </div>
              <div className="od-card">
                <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>发布单</div>
                <div style={{ fontSize: 22, fontWeight: 600 }}>{releasesQuery.data?.releases.length ?? 0}</div>
              </div>
              <div className="od-card">
                <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>已启用物料类型</div>
                <div style={{ fontSize: 22, fontWeight: 600 }}>{caps?.materialTypes.length ?? 0}</div>
              </div>
              <div className="od-card" style={{ gridColumn: "1 / -1" }}>
                <strong>当前实例授权能力</strong>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginTop: 8 }}>
                  {(caps?.actions ?? []).map((a) => (
                    <span key={a} className="od-badge od-mono">{a}</span>
                  ))}
                </div>
              </div>
            </div>
          )}

          {tab === "services" && (
            <div style={{ display: "grid", gap: 12 }}>
              {catalogMsg && <div className="od-badge od-badge-ok">{catalogMsg}</div>}
              {hasAction(caps, "catalog.write") && (
                <div className="od-card" style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
                  <input className="od-input" style={{ width: 160 }} placeholder="新服务 ID (如 order-api)" value={newSvcId} onChange={(e) => setNewSvcId(e.target.value)} data-testid="create-service-id" />
                  <button
                    className="od-btn od-btn-primary"
                    data-testid="create-service-btn"
                    onClick={async () => {
                      const parsed = serviceFormSchema.safeParse({ id: newSvcId.trim(), name: newSvcId.trim(), projectId: "proj-order", owner: "team-order" });
                      if (!parsed.success) { setCatalogMsg(parsed.error.issues[0].message); return; }
                      try {
                        await client.createService(parsed.data, `svc-${parsed.data.id}`);
                        setNewSvcId("");
                        setCatalogMsg(`服务 ${parsed.data.id} 已创建`);
                        void servicesQuery.refetch();
                      } catch (err) {
                        setCatalogMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "创建失败");
                      }
                    }}
                  >
                    创建服务
                  </button>
                  <input className="od-input" style={{ width: 150 }} placeholder="新目标 ID (如 T-DEMO-A)" value={newTgtId} onChange={(e) => setNewTgtId(e.target.value)} data-testid="create-target-id" />
                  <select className="od-select" style={{ width: 100 }} value={newTgtEnv} onChange={(e) => setNewTgtEnv(e.target.value)}>
                    <option value="demo">demo</option>
                    <option value="staging">staging</option>
                    <option value="prod">prod</option>
                  </select>
                  <button
                    className="od-btn od-btn-primary"
                    data-testid="create-target-btn"
                    onClick={async () => {
                      const parsed = targetFormSchema.safeParse({ id: newTgtId.trim(), environment: newTgtEnv, deployer: "deploy.sandbox" });
                      if (!parsed.success) { setCatalogMsg(parsed.error.issues[0].message); return; }
                      try {
                        await client.createTarget({ ...parsed.data, name: parsed.data.id, projectId: "proj-order", isProduction: parsed.data.environment === "prod" });
                        setNewTgtId("");
                        setCatalogMsg(`目标 ${parsed.data.id} 已创建`);
                        void targetsQuery.refetch();
                      } catch (err) {
                        setCatalogMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "创建失败");
                      }
                    }}
                  >
                    创建目标
                  </button>
                </div>
              )}
              <div className="od-card">
                <strong>服务目录</strong>
                <table className="od-table" style={{ marginTop: 8 }}>
                  <thead><tr><th>ID</th><th>名称</th><th>项目</th><th>负责人</th><th>等级</th></tr></thead>
                  <tbody>
                    {(servicesQuery.data?.services ?? []).map((s) => (
                      <tr key={s.id}>
                        <td className="od-mono">{s.id}</td>
                        <td>{s.name}</td>
                        <td className="od-mono">{s.projectId}</td>
                        <td>{s.owner}</td>
                        <td><StatusBadge status={s.tier || "P1"} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div className="od-card">
                <strong>部署目标</strong>
                <table className="od-table" style={{ marginTop: 8 }}>
                  <thead><tr><th>目标 ID</th><th>环境</th><th>部署器</th><th>绑定修订</th><th>当前绑定</th></tr></thead>
                  <tbody>
                    {targets.map((t) => (
                      <tr key={t.id}>
                        <td className="od-mono">{t.id}</td>
                        <td><EnvironmentBadge env={t.environment} isProduction={t.isProduction} /></td>
                        <td className="od-mono">{t.deployer}</td>
                        <td>rev {t.bindingRevision}</td>
                        <td className="od-mono">{JSON.stringify(t.currentBindings || {})}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {tab === "materials" && (
            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
              <div className="od-card">
                <strong>物料目录与类型</strong>
                {hasAction(caps, "material.create") && (
                  <div style={{ display: "flex", gap: 6, margin: "8px 0" }}>
                    <input className="od-input" placeholder="新物料 ID" value={newMatId} onChange={(e) => setNewMatId(e.target.value)} data-testid="create-material-id" />
                    <select className="od-select" style={{ width: 140 }} value={newMatType} onChange={(e) => setNewMatType(e.target.value)}>
                      {(caps?.materialTypes ?? ["artifact.oci", "config.yaml"]).map((t) => (
                        <option key={t} value={t}>{t}</option>
                      ))}
                    </select>
                    <button
                      className="od-btn od-btn-primary"
                      data-testid="create-material-btn"
                      onClick={async () => {
                        if (!newMatId.trim()) return;
                        try {
                          await client.createMaterial({ id: newMatId.trim(), name: newMatId.trim(), projectId: "proj-order", typeId: newMatType });
                          setSelectedMaterialId(newMatId.trim());
                          setNewMatId("");
                          void materialsQuery.refetch();
                        } catch (err) {
                          setSaveMessage(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "创建物料失败");
                        }
                      }}
                    >
                      新增物料
                    </button>
                  </div>
                )}
                <div style={{ display: "flex", gap: 6, flexWrap: "wrap", margin: "8px 0" }}>
                  {(matTypesQuery.data?.materialTypes ?? []).map((mt) => (
                    <button
                      key={mt.id}
                      className={`od-btn ${selectedTypeId === mt.id ? "od-btn-primary" : ""}`}
                      onClick={() => setSelectedTypeId(mt.id)}
                    >
                      <FileCode2 size={12} /> {mt.id} {!mt.active && "(已停用)"}
                    </button>
                  ))}
                </div>
                <table className="od-table">
                  <thead><tr><th>物料 ID</th><th>类型</th><th>状态</th></tr></thead>
                  <tbody>
                    {(materialsQuery.data?.materials ?? []).map((m) => (
                      <tr key={m.id} onClick={() => setSelectedMaterialId(m.id)} style={{ cursor: "pointer" }}>
                        <td className="od-mono">{m.id}</td>
                        <td className="od-mono">{m.typeId}</td>
                        <td><StatusBadge status={m.status} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div style={{ display: "grid", gap: 8, alignContent: "start" }}>
                <strong>通用模式表单（{selectedTypeId}）</strong>
                {schemaQuery.data ? (
                  <GenericSchemaForm
                    schemaJson={schemaQuery.data.schemaJson}
                    uiHintsJson={schemaQuery.data.uiHintsJson}
                    disabled={!hasAction(caps, "material.version.create")}
                    onSave={async (vals) => {
                      if (!selectedMaterialId) {
                        setSaveMessage("请先在左侧选择目标物料");
                        return;
                      }
                      try {
                        const mv = await client.registerMaterialVersion(selectedMaterialId, {
                          metadata: vals,
                          contentText: JSON.stringify(vals),
                        });
                        setSaveMessage(`已登记不可变版本 ${mv.versionId} (${mv.digest.slice(0, 19)})`);
                      } catch (err) {
                        setSaveMessage(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "保存失败");
                      }
                    }}
                  />
                ) : (
                  <div className="od-card">正在加载模式…</div>
                )}
                {saveMessage && <div className="od-badge od-badge-ok">{saveMessage}</div>}
              </div>
            </div>
          )}

          {tab === "releases" && (
            <div style={{ display: "grid", gap: 12 }}>
              {hasAction(caps, "release.preview") && targets.length > 0 && (
                <div className="od-card" style={{ display: "grid", gap: 8 }}>
                  <strong>生成双目标发布计划与差异预览</strong>
                  <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
                    <input className="od-input" style={{ width: 130 }} value={planService} onChange={(e) => setPlanService(e.target.value)} placeholder="服务 ID" data-testid="plan-service" />
                    <input className="od-input" style={{ width: 120 }} value={planAppVer} onChange={(e) => setPlanAppVer(e.target.value)} placeholder="镜像版本" data-testid="plan-app-ver" />
                    <input className="od-input" style={{ width: 130 }} value={planCfgA} onChange={(e) => setPlanCfgA(e.target.value)} placeholder="目标1配置版本" data-testid="plan-cfg-a" />
                    <input className="od-input" style={{ width: 130 }} value={planCfgB} onChange={(e) => setPlanCfgB(e.target.value)} placeholder="目标2配置版本" data-testid="plan-cfg-b" />
                    <button
                      className="od-btn od-btn-primary"
                      data-testid="generate-plan-btn"
                      onClick={async () => {
                        setActionMsg("");
                        const sel = targets.slice(0, 2);
                        const spec = {
                          apiVersion: "opsdock/v1",
                          kind: "ReleaseBundle",
                          service: planService,
                          unit: planService,
                          materials: [
                            { name: "app", type: "artifact.oci", materialId: "order-image", versionId: planAppVer },
                            { name: "config", type: "config.yaml", materialId: "order-config", versionId: planCfgA },
                          ],
                          targets: sel.map((t, i) => ({
                            id: t.id,
                            bindingRevision: t.bindingRevision,
                            materialOverrides: { config: { versionId: i === 0 ? planCfgA : planCfgB } },
                          })),
                          release: {
                            batches: sel.map((t) => ({ targets: [t.id] })),
                            onHealthFailure: "pause",
                            onMissingMetrics: "pause",
                            rollbackScope: "affected-target",
                          },
                        };
                        try {
                          const plan = await client.createReleasePlan({ spec });
                          setActivePlan(plan);
                          setActionMsg(`计划 ${plan.id} 已冻结 (${plan.planDigest.slice(0, 19)})`);
                        } catch (err) {
                          setActionMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "生成计划失败");
                        }
                      }}
                    >
                      生成发布计划
                    </button>
                  </div>
                </div>
              )}

              {activePlan && (
                <div className="od-card" data-testid="plan-preview-card">
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                    <strong>逐目标绑定差异 · 摘要 <span className="od-mono">{activePlan.planDigest.slice(0, 19)}</span></strong>
                    <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
                      <label style={{ fontSize: 12 }}>
                        <input type="checkbox" checked={showUnchanged} onChange={(e) => setShowUnchanged(e.target.checked)} /> 显示未变化绑定
                      </label>
                      <button className="od-btn" onClick={() => setShowRawDiff((v) => !v)} data-testid="toggle-raw-diff">
                        {showRawDiff ? "隐藏源码差异" : "查看源码差异"}
                      </button>
                      {hasAction(caps, "release.submit") && (
                        <button
                          className="od-btn od-btn-primary"
                          data-testid="submit-plan-btn"
                          onClick={async () => {
                            try {
                              const rel = await client.submitRelease({ planId: activePlan.id, planDigest: activePlan.planDigest }, `ui-${activePlan.id}`);
                              setSelectedReleaseId(rel.id);
                              setActionMsg(`发布单 ${rel.id} 已提交`);
                              void releasesQuery.refetch();
                            } catch (err) {
                              setActionMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "提交失败");
                            }
                          }}
                        >
                          提交发布
                        </button>
                      )}
                      <button className="od-btn" onClick={() => setActivePlan(null)}>关闭</button>
                    </div>
                  </div>
                  <div style={{ marginTop: 8 }}>
                    <DiffTable rows={computePlanDiffRows(activePlan)} showUnchanged={showUnchanged} />
                  </div>
                  {showRawDiff && (
                    <React.Suspense fallback={<div style={{ padding: 8 }}>加载差异视图…</div>}>
                      <div style={{ marginTop: 8 }}>
                        <LazyDiffViewer
                          title="按需加载目标渲染差异"
                          renderedDiff={Object.values(activePlan.targetPlans).map((tp) => tp.renderedDiff || tp.targetId).join("\n")}
                        />
                      </div>
                    </React.Suspense>
                  )}
                </div>
              )}

              <div className="od-card">
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                  <strong>发布单与时间线</strong>
                  {actionMsg && <span className="od-badge">{actionMsg}</span>}
                </div>
                <table className="od-table" style={{ marginTop: 8 }}>
                  <thead><tr><th>发布单 ID</th><th>服务</th><th>状态</th><th>摘要</th><th>执行标签</th><th>操作</th></tr></thead>
                  <tbody>
                    {(releasesQuery.data?.releases ?? []).map((r) => (
                      <tr key={r.id} onClick={() => setSelectedReleaseId(r.id)} style={{ cursor: "pointer" }}>
                        <td className="od-mono">{r.id}</td>
                        <td>{r.serviceId}</td>
                        <td><StatusBadge status={r.status} /></td>
                        <td className="od-mono">{r.planDigest.slice(0, 19)}</td>
                        <td>{r.executionLabel || "-"}</td>
                        <td style={{ display: "flex", gap: 4 }}>
                          {(r.allowedActions ?? []).includes("rollback") && hasAction(caps, "release.rollback") && (
                            <button className="od-btn od-btn-danger" onClick={(e) => { e.stopPropagation(); void handleReleaseAction(r.id, "rollback"); }}>
                              回退
                            </button>
                          )}
                          {(r.allowedActions ?? []).includes("reconcile") && (
                            <button className="od-btn" onClick={(e) => { e.stopPropagation(); void handleReleaseAction(r.id, "reconcile"); }}>
                              对账
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {releaseDetailQuery.data && (
                <div className="od-card">
                  <strong>发布详情：{releaseDetailQuery.data.id}</strong>
                  <div className="od-mono" style={{ color: "var(--od-text-muted)", margin: "4px 0 8px" }}>
                    计划摘要：{releaseDetailQuery.data.planDigest}
                  </div>
                  <table className="od-table">
                    <thead><tr><th>目标</th><th>批次</th><th>状态</th><th>基线版本</th><th>期望版本</th><th>实际版本</th><th>健康</th></tr></thead>
                    <tbody>
                      {Object.values(releaseDetailQuery.data.targets ?? {}).map((rt) => (
                        <tr key={rt.targetId}>
                          <td className="od-mono">{rt.targetId}</td>
                          <td>{rt.batchIndex + 1}</td>
                          <td><StatusBadge status={rt.status} /></td>
                          <td className="od-mono">{JSON.stringify(rt.baselineVersions)}</td>
                          <td className="od-mono">{JSON.stringify(rt.desiredVersions)}</td>
                          <td className="od-mono">{JSON.stringify(rt.actualVersions)}</td>
                          <td>{rt.healthStatus || "-"}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  <div style={{ marginTop: 10 }}>
                    <strong>事件时间线（游标: {releaseEventsQuery.data?.cursor ?? 0}）</strong>
                    <ul style={{ margin: "6px 0 0", paddingLeft: 18 }}>
                      {(releaseEventsQuery.data?.events ?? []).map((ev) => (
                        <li key={ev.seq} className="od-mono">
                          #{ev.seq} [{ev.eventType}] {ev.targetId} {ev.payload}
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>
              )}
            </div>
          )}

          {tab === "approvals" && (
            <div className="od-card">
              <strong>审批中心</strong>
              <table className="od-table" style={{ marginTop: 8 }}>
                <thead><tr><th>ID</th><th>来源</th><th>计划摘要</th><th>申请人</th><th>状态</th><th>操作</th></tr></thead>
                <tbody>
                  {(approvalsQuery.data?.approvals ?? []).map((a) => (
                    <tr key={a.id}>
                      <td className="od-mono">{a.id}</td>
                      <td className="od-mono">{a.provider}</td>
                      <td className="od-mono">{a.planDigest.slice(0, 19)}</td>
                      <td>{a.applicantId}</td>
                      <td><StatusBadge status={a.status} /></td>
                      <td style={{ display: "flex", gap: 4 }}>
                        {a.status === "pending" && hasAction(caps, "approval.decide") && (
                          <>
                            <button className="od-btn od-btn-primary" onClick={() => void client.decideApproval(a.id, "approved", "web approved").then(() => approvalsQuery.refetch())}>通过</button>
                            <button className="od-btn od-btn-danger" onClick={() => void client.decideApproval(a.id, "rejected", "web rejected").then(() => approvalsQuery.refetch())}>驳回</button>
                          </>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {tab === "audit" && (
            <div className="od-card">
              <strong>审计时间线（脱敏）</strong>
              <table className="od-table" style={{ marginTop: 8 }}>
                <thead><tr><th>时间</th><th>主体</th><th>动作</th><th>资源</th><th>目标</th><th>结果</th><th>原因</th></tr></thead>
                <tbody>
                  {(auditQuery.data?.events ?? []).map((e) => (
                    <tr key={e.id}>
                      <td className="od-mono">{e.createdAt}</td>
                      <td className="od-mono">{e.actorId}</td>
                      <td className="od-mono">{e.action}</td>
                      <td className="od-mono">{e.resource}/{e.resourceId}</td>
                      <td className="od-mono">{e.targetId || "-"}</td>
                      <td><StatusBadge status={e.outcome} /></td>
                      <td>{e.reason || "-"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {tab === "plugins" && (
            <div className="od-card">
              <strong>插件诊断与启停状态</strong>
              <table className="od-table" style={{ marginTop: 8 }}>
                <thead><tr><th>插件 ID</th><th>版本</th><th>类型</th><th>状态</th><th>工厂调用</th><th>连接</th><th>任务</th><th>操作</th></tr></thead>
                <tbody>
                  {(pluginsQuery.data?.plugins ?? []).map((p) => (
                    <tr key={p.id}>
                      <td className="od-mono">{p.id}</td>
                      <td>{p.version}</td>
                      <td>{p.kind}</td>
                      <td><StatusBadge status={p.state} /></td>
                      <td>{p.factoryCalls}</td>
                      <td>{p.connections}</td>
                      <td>{p.activeTasks}</td>
                      <td>
                        {p.state === "started" && p.kind === "deployer" && (
                          <button className="od-btn od-btn-danger" onClick={() => void client.drainPlugin(p.id).then(() => queryClient.invalidateQueries())}>
                            排空停用
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {(tab === "ops" || tab === "db" || tab === "access" || tab === "gateway" || tab === "ci") && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyP1Panels tab={tab} client={client} locale={store.locale} />
            </React.Suspense>
          )}
          {tab === "governance" && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyGovernancePanels client={client} locale={store.locale} />
            </React.Suspense>
          )}
          {tab === "insights" && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyP2InsightsPanel client={client} locale={store.locale} />
            </React.Suspense>
          )}
          {tab === "cloudops" && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyCloudOpsPanel client={client} locale={store.locale} />
            </React.Suspense>
          )}
          {tab === "opsgov" && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyOpsGovPanel client={client} locale={store.locale} />
            </React.Suspense>
          )}
          {tab === "edgeauto" && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyP3EdgeAutoPanel client={client} locale={store.locale} />
            </React.Suspense>
          )}
          {tab === "ecosystem" && (
            <React.Suspense fallback={<div className="od-card">{t(store.locale, "p1.loading")}</div>}>
              <LazyEcosystemPanel client={client} locale={store.locale} />
            </React.Suspense>
          )}
        </main>
      </div>
    </div>
  );
}
