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
  EmptyState,
  EnvironmentBadge,
  GenericSchemaForm,
  StatusBadge,
} from "@opsdock/ui";
import {
  Boxes,
  CheckSquare,
  ChevronDown,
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
  Search,
  Server,
  ShieldAlert,
  Sparkles,
  Sun,
  Workflow,
} from "lucide-react";
import { useConnectionStore } from "./store";
import { OnboardingCard } from "./components/OnboardingCard";
import { CommandPalette, type PaletteEntry } from "./components/CommandPalette";

const LazyDiffViewer = React.lazy(() => import("./LazyDiffViewer"));
const LazyP1Panels = React.lazy(() => import("./LazyP1Panels"));
const LazyGovernancePanels = React.lazy(() => import("./LazyGovernancePanels"));
const LazyP2InsightsPanel = React.lazy(() => import("./LazyP2InsightsPanel"));
const LazyCloudOpsPanel = React.lazy(() => import("./LazyCloudOpsPanel"));
const LazyOpsGovPanel = React.lazy(() => import("./LazyOpsGovPanel"));
const LazyP3EdgeAutoPanel = React.lazy(() => import("./LazyP3EdgeAutoPanel"));
const LazyEcosystemPanel = React.lazy(() => import("./LazyEcosystemPanel"));

const serviceFormSchema = z.object({
  id: z.string().min(1),
  name: z.string().min(1),
  projectId: z.string().min(1),
  owner: z.string().min(1),
});

const targetFormSchema = z.object({
  id: z.string().min(1),
  environment: z.string().min(1),
  deployer: z.string().min(1),
});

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

type NavGroupId = "core" | "ops" | "governance" | "ecosystem" | "system";

interface NavItem {
  id: Tab;
  group: NavGroupId;
  label: string;
  keywords: string;
  icon: React.ReactNode;
  visible: boolean;
}

export function App() {
  const store = useConnectionStore();
  const queryClient = useQueryClient();
  const locale = store.locale;
  const [tab, setTab] = React.useState<Tab>("workbench");
  const [sidebarCollapsed, setSidebarCollapsed] = React.useState(false);
  const [cmdkOpen, setCmdkOpen] = React.useState(false);
  const [showOnboarding, setShowOnboarding] = React.useState(true);
  const [seedingDemo, setSeedingDemo] = React.useState(false);
  const [seedStatus, setSeedStatus] = React.useState<"idle" | "done" | "partial">("idle");

  // Login form state
  const [authMode, setAuthMode] = React.useState<"local" | "server">("local");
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

  // Global Cmd+K / Ctrl+K shortcut for Command Palette
  React.useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k" && store.token) {
        e.preventDefault();
        setCmdkOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [store.token]);

  // If permission revoked (401 on caps/session), clear session state
  React.useEffect(() => {
    const err = capsQuery.error || sessionQuery.error;
    if (err instanceof OpsDockApiError && err.status === 401) {
      setGlobalErr(t(locale, "login.errExpired"));
      store.setConnection(store.baseUrl, null);
      queryClient.clear();
    }
  }, [capsQuery.error, sessionQuery.error, locale]);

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
        setLoginErr(t(locale, "login.errEmpty"));
        return;
      }
      queryClient.clear();
    } catch (err) {
      if (err instanceof OpsDockApiError) {
        setLoginErr(formatErrorMessage(err.code, err.message, locale));
      } else {
        setLoginErr(t(locale, "login.errConnect"));
      }
    }
  };

  if (!store.token) {
    return (
      <div style={{ minHeight: "100vh", display: "grid", placeItems: "center", padding: 24 }}>
        <form
          onSubmit={handleLogin}
          className="od-card"
          style={{ width: 440, maxWidth: "100%", display: "grid", gap: 14, borderTop: "3px solid var(--od-accent)" }}
        >
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 10 }}>
            <div>
              <h1 style={{ margin: 0, fontSize: 18, display: "flex", alignItems: "center", gap: 8 }}>
                <span
                  style={{
                    width: 9,
                    height: 9,
                    borderRadius: "50%",
                    background: "var(--od-accent)",
                    boxShadow: "0 0 0 3px var(--od-accent-soft)",
                    display: "inline-block",
                  }}
                />
                {t(locale, "app.title")}
              </h1>
              <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 4 }}>
                {t(locale, "app.tagline")}
              </div>
            </div>
            <button type="button" className="od-btn" data-testid="lang-toggle" onClick={() => store.toggleLocale()}>
              {t(locale, "topbar.switchLang")}
            </button>
          </div>

          <div className="od-tab-pill-bar" role="tablist">
            <button
              type="button"
              role="tab"
              aria-selected={authMode === "local"}
              className={`od-tab-pill ${authMode === "local" ? "od-tab-pill-active" : ""}`}
              data-testid="login-mode-local"
              onClick={() => setAuthMode("local")}
            >
              {t(locale, "login.modeLocal")}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={authMode === "server"}
              className={`od-tab-pill ${authMode === "server" ? "od-tab-pill-active" : ""}`}
              data-testid="login-mode-server"
              onClick={() => setAuthMode("server")}
            >
              {t(locale, "login.modeServer")}
            </button>
          </div>

          {(loginErr || globalErr) && (
            <div className="od-badge od-badge-err" style={{ padding: "7px 9px" }}>
              {loginErr || globalErr}
            </div>
          )}

          <label style={{ display: "grid", gap: 4 }}>
            <span style={{ fontSize: 12, fontWeight: 500 }}>{t(locale, "login.instanceUrl")}</span>
            <input className="od-input" value={loginUrl} onChange={(e) => setLoginUrl(e.target.value)} data-testid="login-url" />
          </label>

          {authMode === "local" ? (
            <label style={{ display: "grid", gap: 4 }}>
              <span style={{ fontSize: 12, fontWeight: 500 }}>{t(locale, "login.pairingCode")}</span>
              <input
                className="od-input od-mono"
                value={pairingCode}
                onChange={(e) => setPairingCode(e.target.value)}
                placeholder="dataDir/pairing.token"
                data-testid="login-pairing"
              />
              <span style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{t(locale, "login.pairingHint")}</span>
            </label>
          ) : (
            <label style={{ display: "grid", gap: 4 }}>
              <span style={{ fontSize: 12, fontWeight: 500 }}>{t(locale, "login.token")}</span>
              <input
                className="od-input od-mono"
                type="password"
                value={bearerToken}
                onChange={(e) => setBearerToken(e.target.value)}
                placeholder="opd_..."
                data-testid="login-token"
              />
              <span style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{t(locale, "login.tokenHint")}</span>
            </label>
          )}

          <button type="submit" className="od-btn od-btn-primary" style={{ justifyContent: "center", padding: "8px 12px" }} data-testid="login-submit">
            {t(locale, "login.submit")}
          </button>
        </form>
      </div>
    );
  }

  const caps = capsQuery.data;
  const targets = targetsQuery.data?.targets ?? [];
  const services = servicesQuery.data?.services ?? [];
  const materials = materialsQuery.data?.materials ?? [];
  const releases = releasesQuery.data?.releases ?? [];
  const activeTarget = targets.find((item) => item.id === store.targetId);
  const isProdTarget = Boolean(activeTarget && (activeTarget.isProduction || activeTarget.environment === "prod"));

  const allNavItems: NavItem[] = [
    { id: "workbench", group: "core", label: t(locale, "nav.workbench"), keywords: "home dashboard overview kpi onboarding", icon: <LayoutDashboard size={14} />, visible: true },
    { id: "services", group: "core", label: t(locale, "nav.services"), keywords: "catalog targets env prod staging", icon: <Server size={14} />, visible: hasFeature(caps, "service.list") },
    { id: "materials", group: "core", label: t(locale, "nav.materials"), keywords: "oci yaml artifact schema version digest", icon: <Boxes size={14} />, visible: hasFeature(caps, "material.edit") },
    { id: "releases", group: "core", label: t(locale, "nav.releases"), keywords: "deploy plan diff rollback timeline", icon: <Rocket size={14} />, visible: hasFeature(caps, "release.timeline") },
    { id: "approvals", group: "core", label: t(locale, "nav.approvals"), keywords: "review countersign pending", icon: <CheckSquare size={14} />, visible: hasAction(caps, "approval.read") },
    { id: "ops", group: "ops", label: t(locale, "nav.ops"), keywords: "hosts ssh jobs batch", icon: <HardDrive size={14} />, visible: hasFeature(caps, "ops.hosts") },
    { id: "db", group: "ops", label: t(locale, "nav.db"), keywords: "sql database query mask ticket", icon: <Database size={14} />, visible: hasFeature(caps, "db.workbench") },
    { id: "insights", group: "ops", label: t(locale, "nav.insights"), keywords: "dora release train multiarch redis", icon: <Workflow size={14} />, visible: hasFeature(caps, "insights.center") },
    { id: "gateway", group: "ops", label: t(locale, "nav.gateway"), keywords: "nginx canary route domain", icon: <Globe size={14} />, visible: hasFeature(caps, "gateway.routes") },
    { id: "ci", group: "ops", label: t(locale, "nav.ci"), keywords: "pipeline build search freeze drift", icon: <Workflow size={14} />, visible: hasFeature(caps, "ci.builtin") },
    { id: "access", group: "governance", label: t(locale, "nav.access"), keywords: "grant breakglass emergency ttl", icon: <KeyRound size={14} />, visible: hasFeature(caps, "access.grants") },
    { id: "governance", group: "governance", label: t(locale, "nav.governance"), keywords: "topology policy alert metrics hpa", icon: <Server size={14} />, visible: hasFeature(caps, "governance.center") },
    { id: "cloudops", group: "governance", label: t(locale, "nav.cloudops"), keywords: "finops cost s3 minio feature flags runbook iam", icon: <Globe size={14} />, visible: hasFeature(caps, "cloudops.center") },
    { id: "opsgov", group: "governance", label: t(locale, "nav.opsgov"), keywords: "lifecycle ephemeral cron file db contract", icon: <Server size={14} />, visible: hasFeature(caps, "opsgov.center") },
    { id: "edgeauto", group: "ecosystem", label: t(locale, "nav.edgeauto"), keywords: "edge offline self-heal iac terraform dr drill", icon: <Rocket size={14} />, visible: hasFeature(caps, "edgeauto.center") },
    { id: "ecosystem", group: "ecosystem", label: t(locale, "nav.ecosystem"), keywords: "slo incident trace mq kafka nacos gitops patch quota rotation", icon: <Boxes size={14} />, visible: hasFeature(caps, "ecosystem.center") },
    { id: "audit", group: "system", label: t(locale, "nav.audit"), keywords: "logs security compliance trace", icon: <History size={14} />, visible: hasAction(caps, "audit.read") },
    { id: "plugins", group: "system", label: t(locale, "nav.plugins"), keywords: "diagnostics drain lifecycle extensions", icon: <PlugZap size={14} />, visible: hasAction(caps, "admin.plugins.read") },
  ];

  const navItems = allNavItems.filter((n) => n.visible);
  const navGroups: Array<{ id: NavGroupId; label: string; items: NavItem[] }> = (
    [
      { id: "core", label: t(locale, "nav.group.core") },
      { id: "ops", label: t(locale, "nav.group.ops") },
      { id: "governance", label: t(locale, "nav.group.governance") },
      { id: "ecosystem", label: t(locale, "nav.group.ecosystem") },
      { id: "system", label: t(locale, "nav.group.system") },
    ] as Array<{ id: NavGroupId; label: string }>
  )
    .map((g) => ({ ...g, items: navItems.filter((n) => n.group === g.id) }))
    .filter((g) => g.items.length > 0);

  const handleSeedDemo = async () => {
    setSeedingDemo(true);
    setSeedStatus("idle");
    let createdAny = false;
    const safeRun = async (fn: () => Promise<unknown>) => {
      try {
        await fn();
        createdAny = true;
      } catch {
        // Ignore already-exists / unsupported optional endpoints so seeding is idempotent
      }
    };
    try {
      if (hasAction(caps, "catalog.write")) {
        await safeRun(() =>
          client.createService({ id: "order-api", name: "order-api", projectId: "proj-order", owner: "team-order", tier: "P0" }, "demo-svc-order")
        );
        await safeRun(() =>
          client.createService({ id: "payment-worker", name: "payment-worker", projectId: "proj-order", owner: "team-pay", tier: "P1" }, "demo-svc-pay")
        );
        await safeRun(() =>
          client.createTarget({ id: "T-DEMO-A", name: "T-DEMO-A", projectId: "proj-order", environment: "staging", deployer: "deploy.sandbox", isProduction: false }, "demo-tgt-a")
        );
        await safeRun(() =>
          client.createTarget({ id: "T-PROD-A", name: "T-PROD-A", projectId: "proj-order", environment: "prod", deployer: "deploy.sandbox", isProduction: true }, "demo-tgt-prod")
        );
      }
      if (hasAction(caps, "material.create")) {
        await safeRun(() => client.createMaterial({ id: "order-image", name: "order-image", projectId: "proj-order", typeId: "artifact.oci" }));
        await safeRun(() => client.createMaterial({ id: "order-config", name: "order-config", projectId: "proj-order", typeId: "config.yaml" }));
      }
      if (hasAction(caps, "material.version.create")) {
        await safeRun(() =>
          client.registerMaterialVersion(
            "order-image",
            { versionId: "oci-01", metadata: { repository: "opsdock/order-api", tag: "v1.0.0" }, contentText: "image: opsdock/order-api:v1.0.0" },
            "demo-mv-oci-01"
          )
        );
        await safeRun(() =>
          client.registerMaterialVersion(
            "order-config",
            { versionId: "prod-a-v9", metadata: { filename: "application.yaml" }, contentText: "replicas: 2\nlogLevel: info\n" },
            "demo-mv-cfg-a"
          )
        );
        await safeRun(() =>
          client.registerMaterialVersion(
            "order-config",
            { versionId: "prod-b-v6", metadata: { filename: "application.yaml" }, contentText: "replicas: 3\nlogLevel: warn\n" },
            "demo-mv-cfg-b"
          )
        );
      }
      if (hasFeature(caps, "ops.hosts")) {
        await safeRun(() =>
          client.createHost({ name: "app-node-01", address: "10.0.1.21", sshPort: 22, networkZone: "default", os: "linux", arch: "amd64" })
        );
      }
      if (hasFeature(caps, "insights.center")) {
        await safeRun(() =>
          client.createReleaseTrain({ name: "2026-W51 Checkout Train", version: "train-2026.51", services: { "order-api": "oci-01" } })
        );
      }
      if (hasFeature(caps, "cloudops.center")) {
        await safeRun(() =>
          client.upsertFeatureFlag({ key: "checkout.express_pay", projectId: "proj-order", enabled: true, rolloutPct: 25, owner: "team-order" })
        );
        await safeRun(() =>
          client.createAPIConsumer({ name: "partner-gateway", projectId: "proj-order", scopes: ["orders:read"], quotaPerMin: 600 })
        );
      }
      if (hasFeature(caps, "opsgov.center")) {
        await safeRun(() => client.createEphemeralEnv({ branch: "feat/cart-v2", prNumber: 128 }));
      }
      await queryClient.invalidateQueries();
      setSeedStatus(createdAny ? "done" : "partial");
    } finally {
      setSeedingDemo(false);
    }
  };

  const paletteEntries: PaletteEntry[] = [
    ...navItems.map((n) => ({
      id: `nav-${n.id}`,
      label: n.label,
      group: t(locale, "cmdk.groupNav"),
      keywords: `${n.id} ${n.keywords}`,
      onSelect: () => setTab(n.id),
    })),
    {
      id: "action-seed-demo",
      label: t(locale, "cmdk.action.seedDemo"),
      group: t(locale, "cmdk.groupAction"),
      keywords: "demo seed sample populate 演示 数据",
      onSelect: () => {
        setTab("workbench");
        setShowOnboarding(true);
        void handleSeedDemo();
      },
    },
    {
      id: "action-toggle-theme",
      label: t(locale, "cmdk.action.toggleTheme"),
      group: t(locale, "cmdk.groupAction"),
      keywords: "dark light theme 暗色 亮色 主题",
      onSelect: () => store.toggleTheme(),
    },
    {
      id: "action-toggle-lang",
      label: t(locale, "cmdk.action.toggleLang"),
      group: t(locale, "cmdk.groupAction"),
      keywords: "english chinese locale i18n 语言 中文 英文",
      onSelect: () => store.toggleLocale(),
    },
    {
      id: "action-refresh",
      label: t(locale, "cmdk.action.refresh"),
      group: t(locale, "cmdk.groupAction"),
      keywords: "reload sync 刷新",
      onSelect: () => void queryClient.invalidateQueries(),
    },
  ];

  const handleReleaseAction = async (releaseId: string, action: string, targetId?: string) => {
    setActionMsg("");
    try {
      await client.releaseAction(releaseId, { action, targetId });
      setActionMsg(`${t(locale, "rel.actionSubmitted")}: ${action}`);
      void releasesQuery.refetch();
      void releaseDetailQuery.refetch();
      void releaseEventsQuery.refetch();
    } catch (err) {
      setActionMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "rel.actionFailed"));
    }
  };

  return (
    <div style={{ display: "grid", gridTemplateColumns: sidebarCollapsed ? "58px 1fr" : "228px 1fr", minHeight: "100vh" }}>
      <aside
        style={{
          background: "var(--od-surface)",
          borderRight: "1px solid var(--od-border)",
          padding: 10,
          display: "flex",
          flexDirection: "column",
          gap: 8,
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "2px 4px 4px" }}>
          {!sidebarCollapsed && (
            <strong style={{ fontSize: 14, display: "flex", alignItems: "center", gap: 7 }}>
              <span
                style={{
                  width: 8,
                  height: 8,
                  borderRadius: "50%",
                  background: "var(--od-accent)",
                  boxShadow: "0 0 0 3px var(--od-accent-soft)",
                  display: "inline-block",
                }}
              />
              {t(locale, "app.shortTitle")}
            </strong>
          )}
          <button
            type="button"
            className="od-btn"
            style={{ padding: "2px 6px" }}
            onClick={() => setSidebarCollapsed((c) => !c)}
            aria-label="Toggle Sidebar"
          >
            {sidebarCollapsed ? "»" : "«"}
          </button>
        </div>

        <button
          type="button"
          className="od-cmdk-trigger"
          data-testid="cmdk-trigger"
          onClick={() => setCmdkOpen(true)}
          style={{ justifyContent: sidebarCollapsed ? "center" : "space-between" }}
        >
          <span style={{ display: "inline-flex", alignItems: "center", gap: 6, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
            <Search size={13} />
            {!sidebarCollapsed && <span>{t(locale, "cmdk.trigger")}</span>}
          </span>
          {!sidebarCollapsed && <span className="od-kbd">⌘K</span>}
        </button>

        <nav style={{ display: "flex", flexDirection: "column", gap: 10, overflowY: "auto", flex: 1 }}>
          {navGroups.map((group) => (
            <div key={group.id} style={{ display: "flex", flexDirection: "column", gap: 2 }}>
              {!sidebarCollapsed && <div className="od-nav-group-label">{group.label}</div>}
              {group.items.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  data-testid={`nav-${item.id}`}
                  title={sidebarCollapsed ? item.label : undefined}
                  className={`od-nav-item ${tab === item.id ? "od-nav-item-active" : ""}`}
                  style={{ justifyContent: sidebarCollapsed ? "center" : "flex-start" }}
                  onClick={() => setTab(item.id)}
                >
                  {item.icon}
                  {!sidebarCollapsed && <span>{item.label}</span>}
                </button>
              ))}
            </div>
          ))}
        </nav>

        <div style={{ display: "grid", gap: 6, borderTop: "1px solid var(--od-border)", paddingTop: 8 }}>
          <button type="button" className="od-btn" data-testid="lang-toggle" onClick={() => store.toggleLocale()}>
            <Globe size={13} />
            {!sidebarCollapsed && <span>{t(locale, "topbar.switchLang")}</span>}
          </button>
          <button type="button" className="od-btn" data-testid="theme-toggle" onClick={() => store.toggleTheme()}>
            {store.theme === "light" ? <Moon size={13} /> : <Sun size={13} />}
            {!sidebarCollapsed && <span>{store.theme === "light" ? t(locale, "topbar.themeDark") : t(locale, "topbar.themeLight")}</span>}
          </button>
          <button
            type="button"
            className="od-btn"
            onClick={() => {
              store.setConnection(store.baseUrl, null);
              queryClient.clear();
            }}
          >
            <LogOut size={13} />
            {!sidebarCollapsed && <span>{t(locale, "topbar.logout")}</span>}
          </button>
        </div>
      </aside>

      <div style={{ display: "flex", flexDirection: "column", minWidth: 0 }}>
        <header
          style={{
            background: "var(--od-surface)",
            borderBottom: "1px solid var(--od-border)",
            padding: "8px 16px",
            display: "flex",
            alignItems: "center",
            gap: 10,
            flexWrap: "wrap",
          }}
        >
          <span className="od-badge" data-testid="header-instance">
            {t(locale, "topbar.instance")}: {store.instanceId || store.baseUrl} ({store.profile || "connecting"})
          </span>
          <span className="od-mono" style={{ color: "var(--od-text-muted)" }}>
            {t(locale, "topbar.capVersion")}: {caps?.revision || "-"}
          </span>
          <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
            <label style={{ fontSize: 12, color: "var(--od-text-muted)" }}>{t(locale, "topbar.target")}</label>
            <select
              className="od-select"
              style={{ width: 176 }}
              data-testid="target-switcher"
              value={store.targetId}
              onChange={(e) => store.setTargetId(e.target.value)}
            >
              <option value="">{t(locale, "topbar.allTargets")}</option>
              {targets.map((tgt) => (
                <option key={tgt.id} value={tgt.id}>
                  {tgt.id} ({tgt.environment})
                </option>
              ))}
            </select>
            <button type="button" className="od-btn" onClick={() => setCmdkOpen(true)} title="Command Palette">
              <Search size={12} /> <span className="od-kbd">⌘K</span>
            </button>
            <button type="button" className="od-btn" onClick={() => void queryClient.invalidateQueries()}>
              <RefreshCw size={12} /> {t(locale, "topbar.refresh")}
            </button>
          </div>
        </header>

        {isProdTarget && activeTarget && (
          <div className="od-prod-banner" data-testid="prod-context-banner">
            <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
              <ShieldAlert size={14} />
              {t(locale, "topbar.prodBanner")} ({activeTarget.id})
            </span>
            <span className="od-badge od-badge-prod">{t(locale, "topbar.prodGuard")}</span>
          </div>
        )}

        <main style={{ padding: 16, display: "grid", gap: 14, alignContent: "start" }}>
          {tab === "workbench" && (
            <div style={{ display: "grid", gap: 14 }}>
              {showOnboarding ? (
                <OnboardingCard
                  locale={locale}
                  serviceCount={services.length}
                  targetCount={targets.length}
                  materialCount={materials.length}
                  releaseCount={releases.length}
                  seeding={seedingDemo}
                  seedMessage={seedStatus === "idle" ? "" : t(locale, seedStatus === "done" ? "wb.demo.done" : "wb.demo.partial")}
                  onSeedDemo={() => void handleSeedDemo()}
                  onNavigate={(nextTab) => setTab(nextTab)}
                  onDismiss={() => setShowOnboarding(false)}
                />
              ) : (
                <div style={{ display: "flex", justifyContent: "flex-end" }}>
                  <button type="button" className="od-btn od-btn-soft" onClick={() => setShowOnboarding(true)}>
                    <Sparkles size={13} /> {t(locale, "wb.onboarding.show")}
                  </button>
                </div>
              )}

              <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(210px, 1fr))", gap: 12 }}>
                <div className="od-card">
                  <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>{t(locale, "wb.kpi.services")}</div>
                  <div style={{ fontSize: 24, fontWeight: 700, marginTop: 4 }} data-testid="kpi-services">
                    {services.length}
                  </div>
                </div>
                <div className="od-card">
                  <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>{t(locale, "wb.kpi.targets")}</div>
                  <div style={{ fontSize: 24, fontWeight: 700, marginTop: 4 }} data-testid="kpi-targets">
                    {targets.length}
                  </div>
                </div>
                <div className="od-card">
                  <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>{t(locale, "wb.kpi.releases")}</div>
                  <div style={{ fontSize: 24, fontWeight: 700, marginTop: 4 }} data-testid="kpi-releases">
                    {releases.length}
                  </div>
                </div>
                <div className="od-card">
                  <div style={{ color: "var(--od-text-muted)", fontSize: 12 }}>{t(locale, "wb.kpi.materialTypes")}</div>
                  <div style={{ fontSize: 24, fontWeight: 700, marginTop: 4 }} data-testid="kpi-material-types">
                    {caps?.materialTypes.length ?? 0}
                  </div>
                </div>
              </div>

              <div className="od-card">
                <details>
                  <summary style={{ cursor: "pointer", fontWeight: 600, display: "flex", alignItems: "center", gap: 6 }}>
                    <ChevronDown size={14} />
                    <span>
                      {t(locale, "wb.capsSummary")} · {(caps?.actions ?? []).length} {t(locale, "wb.capsCountSuffix")}
                    </span>
                  </summary>
                  <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginTop: 10 }}>
                    {(caps?.actions ?? []).map((a) => (
                      <span key={a} className="od-badge od-mono">
                        {a}
                      </span>
                    ))}
                  </div>
                </details>
              </div>
            </div>
          )}

          {tab === "services" && (
            <div style={{ display: "grid", gap: 12 }}>
              {catalogMsg && <div className="od-badge od-badge-ok">{catalogMsg}</div>}
              {hasAction(caps, "catalog.write") && (
                <div className="od-card" style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
                  <input
                    className="od-input"
                    style={{ width: 185 }}
                    placeholder={t(locale, "svc.newServicePlaceholder")}
                    value={newSvcId}
                    onChange={(e) => setNewSvcId(e.target.value)}
                    data-testid="create-service-id"
                  />
                  <button
                    type="button"
                    className="od-btn od-btn-primary"
                    data-testid="create-service-btn"
                    onClick={async () => {
                      const parsed = serviceFormSchema.safeParse({
                        id: newSvcId.trim(),
                        name: newSvcId.trim(),
                        projectId: "proj-order",
                        owner: "team-order",
                      });
                      if (!parsed.success) {
                        setCatalogMsg(t(locale, "svc.createFailed"));
                        return;
                      }
                      try {
                        await client.createService(parsed.data, `svc-${parsed.data.id}`);
                        setNewSvcId("");
                        setCatalogMsg(`${t(locale, "svc.serviceCreated")}: ${parsed.data.id}`);
                        void servicesQuery.refetch();
                      } catch (err) {
                        setCatalogMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "svc.createFailed"));
                      }
                    }}
                  >
                    {t(locale, "svc.createService")}
                  </button>
                  <input
                    className="od-input"
                    style={{ width: 175 }}
                    placeholder={t(locale, "svc.newTargetPlaceholder")}
                    value={newTgtId}
                    onChange={(e) => setNewTgtId(e.target.value)}
                    data-testid="create-target-id"
                  />
                  <select className="od-select" style={{ width: 105 }} value={newTgtEnv} onChange={(e) => setNewTgtEnv(e.target.value)}>
                    <option value="demo">demo</option>
                    <option value="staging">staging</option>
                    <option value="prod">prod</option>
                  </select>
                  <button
                    type="button"
                    className="od-btn od-btn-primary"
                    data-testid="create-target-btn"
                    onClick={async () => {
                      const parsed = targetFormSchema.safeParse({ id: newTgtId.trim(), environment: newTgtEnv, deployer: "deploy.sandbox" });
                      if (!parsed.success) {
                        setCatalogMsg(t(locale, "svc.createFailed"));
                        return;
                      }
                      try {
                        await client.createTarget({
                          ...parsed.data,
                          name: parsed.data.id,
                          projectId: "proj-order",
                          isProduction: parsed.data.environment === "prod",
                        });
                        setNewTgtId("");
                        setCatalogMsg(`${t(locale, "svc.targetCreated")}: ${parsed.data.id}`);
                        void targetsQuery.refetch();
                      } catch (err) {
                        setCatalogMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "svc.createFailed"));
                      }
                    }}
                  >
                    {t(locale, "svc.createTarget")}
                  </button>
                </div>
              )}
              <div className="od-card">
                <strong>{t(locale, "svc.catalogTitle")}</strong>
                {services.length === 0 ? (
                  <EmptyState title={t(locale, "empty.noData")} description={t(locale, "svc.emptyServices")} />
                ) : (
                  <table className="od-table" style={{ marginTop: 8 }}>
                    <thead>
                      <tr>
                        <th>ID</th>
                        <th>{t(locale, "svc.colName")}</th>
                        <th>{t(locale, "svc.colProject")}</th>
                        <th>{t(locale, "svc.colOwner")}</th>
                        <th>{t(locale, "svc.colTier")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {services.map((s) => (
                        <tr key={s.id}>
                          <td className="od-mono">{s.id}</td>
                          <td>{s.name}</td>
                          <td className="od-mono">{s.projectId}</td>
                          <td>{s.owner}</td>
                          <td>
                            <StatusBadge status={s.tier || "P1"} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
              <div className="od-card">
                <strong>{t(locale, "svc.targetsTitle")}</strong>
                {targets.length === 0 ? (
                  <EmptyState title={t(locale, "empty.noData")} description={t(locale, "svc.emptyTargets")} />
                ) : (
                  <table className="od-table" style={{ marginTop: 8 }}>
                    <thead>
                      <tr>
                        <th>{t(locale, "svc.colTargetId")}</th>
                        <th>{t(locale, "svc.colEnv")}</th>
                        <th>{t(locale, "svc.colDeployer")}</th>
                        <th>{t(locale, "svc.colRevision")}</th>
                        <th>{t(locale, "svc.colBindings")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {targets.map((tgt) => (
                        <tr key={tgt.id}>
                          <td className="od-mono">{tgt.id}</td>
                          <td>
                            <EnvironmentBadge env={tgt.environment} isProduction={tgt.isProduction} locale={locale} />
                          </td>
                          <td className="od-mono">{tgt.deployer}</td>
                          <td>rev {tgt.bindingRevision}</td>
                          <td className="od-mono">{JSON.stringify(tgt.currentBindings || {})}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            </div>
          )}

          {tab === "materials" && (
            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
              <div className="od-card">
                <strong>{t(locale, "mat.catalogTitle")}</strong>
                {hasAction(caps, "material.create") && (
                  <div style={{ display: "flex", gap: 6, margin: "8px 0" }}>
                    <input
                      className="od-input"
                      placeholder={t(locale, "mat.newPlaceholder")}
                      value={newMatId}
                      onChange={(e) => setNewMatId(e.target.value)}
                      data-testid="create-material-id"
                    />
                    <select className="od-select" style={{ width: 140 }} value={newMatType} onChange={(e) => setNewMatType(e.target.value)}>
                      {(caps?.materialTypes ?? ["artifact.oci", "config.yaml"]).map((mt) => (
                        <option key={mt} value={mt}>
                          {mt}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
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
                          setSaveMessage(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "mat.createFailed"));
                        }
                      }}
                    >
                      {t(locale, "mat.create")}
                    </button>
                  </div>
                )}
                <div style={{ display: "flex", gap: 6, flexWrap: "wrap", margin: "8px 0" }}>
                  {(matTypesQuery.data?.materialTypes ?? []).map((mt) => (
                    <button
                      type="button"
                      key={mt.id}
                      className={`od-btn ${selectedTypeId === mt.id ? "od-btn-primary" : ""}`}
                      onClick={() => setSelectedTypeId(mt.id)}
                    >
                      <FileCode2 size={12} /> {mt.id} {!mt.active && t(locale, "mat.disabledTag")}
                    </button>
                  ))}
                </div>
                {materials.length === 0 ? (
                  <EmptyState title={t(locale, "empty.noData")} description={t(locale, "mat.emptyMaterials")} />
                ) : (
                  <table className="od-table">
                    <thead>
                      <tr>
                        <th>{t(locale, "mat.colId")}</th>
                        <th>{t(locale, "mat.colType")}</th>
                        <th>{t(locale, "mat.colStatus")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {materials.map((m) => (
                        <tr key={m.id} onClick={() => setSelectedMaterialId(m.id)} style={{ cursor: "pointer" }}>
                          <td className="od-mono">{m.id}</td>
                          <td className="od-mono">{m.typeId}</td>
                          <td>
                            <StatusBadge status={m.status} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
              <div style={{ display: "grid", gap: 8, alignContent: "start" }}>
                <strong>
                  {t(locale, "mat.schemaFormTitle")} ({selectedTypeId})
                </strong>
                {schemaQuery.data ? (
                  <GenericSchemaForm
                    schemaJson={schemaQuery.data.schemaJson}
                    uiHintsJson={schemaQuery.data.uiHintsJson}
                    disabled={!hasAction(caps, "material.version.create")}
                    locale={locale}
                    onSave={async (vals) => {
                      if (!selectedMaterialId) {
                        setSaveMessage(t(locale, "mat.selectFirst"));
                        return;
                      }
                      try {
                        const mv = await client.registerMaterialVersion(selectedMaterialId, {
                          metadata: vals,
                          contentText: JSON.stringify(vals),
                        });
                        setSaveMessage(`${t(locale, "mat.registeredPrefix")}: ${mv.versionId} (${mv.digest.slice(0, 19)})`);
                      } catch (err) {
                        setSaveMessage(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "mat.saveFailed"));
                      }
                    }}
                  />
                ) : (
                  <div className="od-card">{t(locale, "mat.loadingSchema")}</div>
                )}
                {saveMessage && <div className="od-badge od-badge-ok">{saveMessage}</div>}
              </div>
            </div>
          )}

          {tab === "releases" && (
            <div style={{ display: "grid", gap: 12 }}>
              {hasAction(caps, "release.preview") && targets.length > 0 && (
                <div className="od-card" style={{ display: "grid", gap: 8 }}>
                  <strong>{t(locale, "rel.planCardTitle")}</strong>
                  <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
                    <input className="od-input" style={{ width: 130 }} value={planService} onChange={(e) => setPlanService(e.target.value)} placeholder={t(locale, "rel.planService")} data-testid="plan-service" />
                    <input className="od-input" style={{ width: 120 }} value={planAppVer} onChange={(e) => setPlanAppVer(e.target.value)} placeholder={t(locale, "rel.planAppVer")} data-testid="plan-app-ver" />
                    <input className="od-input" style={{ width: 130 }} value={planCfgA} onChange={(e) => setPlanCfgA(e.target.value)} placeholder={t(locale, "rel.planCfgA")} data-testid="plan-cfg-a" />
                    <input className="od-input" style={{ width: 130 }} value={planCfgB} onChange={(e) => setPlanCfgB(e.target.value)} placeholder={t(locale, "rel.planCfgB")} data-testid="plan-cfg-b" />
                    <button
                      type="button"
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
                          targets: sel.map((tgt, i) => ({
                            id: tgt.id,
                            bindingRevision: tgt.bindingRevision,
                            materialOverrides: { config: { versionId: i === 0 ? planCfgA : planCfgB } },
                          })),
                          release: {
                            batches: sel.map((tgt) => ({ targets: [tgt.id] })),
                            onHealthFailure: "pause",
                            onMissingMetrics: "pause",
                            rollbackScope: "affected-target",
                          },
                        };
                        try {
                          const plan = await client.createReleasePlan({ spec });
                          setActivePlan(plan);
                          setActionMsg(`${t(locale, "rel.planFrozenPrefix")}: ${plan.id} (${plan.planDigest.slice(0, 19)})`);
                        } catch (err) {
                          setActionMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "rel.planFailed"));
                        }
                      }}
                    >
                      {t(locale, "rel.generatePlan")}
                    </button>
                  </div>
                </div>
              )}

              {activePlan && (
                <div className="od-card" data-testid="plan-preview-card">
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                    <strong>
                      {t(locale, "rel.diffHeader")} <span className="od-mono">{activePlan.planDigest.slice(0, 19)}</span>
                    </strong>
                    <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
                      <label style={{ fontSize: 12 }}>
                        <input type="checkbox" checked={showUnchanged} onChange={(e) => setShowUnchanged(e.target.checked)} /> {t(locale, "rel.showUnchanged")}
                      </label>
                      <button type="button" className="od-btn" onClick={() => setShowRawDiff((v) => !v)} data-testid="toggle-raw-diff">
                        {showRawDiff ? t(locale, "rel.hideRawDiff") : t(locale, "rel.showRawDiff")}
                      </button>
                      {hasAction(caps, "release.submit") && (
                        <button
                          type="button"
                          className="od-btn od-btn-primary"
                          data-testid="submit-plan-btn"
                          onClick={async () => {
                            try {
                              const rel = await client.submitRelease({ planId: activePlan.id, planDigest: activePlan.planDigest }, `ui-${activePlan.id}`);
                              setSelectedReleaseId(rel.id);
                              setActionMsg(`${t(locale, "rel.submittedPrefix")}: ${rel.id}`);
                              void releasesQuery.refetch();
                            } catch (err) {
                              setActionMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : t(locale, "rel.submitFailed"));
                            }
                          }}
                        >
                          {t(locale, "rel.submitRelease")}
                        </button>
                      )}
                      <button type="button" className="od-btn" onClick={() => setActivePlan(null)}>
                        {t(locale, "rel.close")}
                      </button>
                    </div>
                  </div>
                  <div style={{ marginTop: 8 }}>
                    <DiffTable rows={computePlanDiffRows(activePlan)} showUnchanged={showUnchanged} locale={locale} />
                  </div>
                  {showRawDiff && (
                    <React.Suspense fallback={<div style={{ padding: 8 }}>{t(locale, "rel.loadingDiff")}</div>}>
                      <div style={{ marginTop: 8 }}>
                        <LazyDiffViewer
                          title={t(locale, "rel.rawDiffTitle")}
                          renderedDiff={Object.values(activePlan.targetPlans).map((tp) => tp.renderedDiff || tp.targetId).join("\n")}
                        />
                      </div>
                    </React.Suspense>
                  )}
                </div>
              )}

              <div className="od-card">
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                  <strong>{t(locale, "rel.listTitle")}</strong>
                  {actionMsg && <span className="od-badge">{actionMsg}</span>}
                </div>
                {releases.length === 0 ? (
                  <EmptyState title={t(locale, "empty.noData")} description={t(locale, "rel.emptyReleases")} />
                ) : (
                  <table className="od-table" style={{ marginTop: 8 }}>
                    <thead>
                      <tr>
                        <th>{t(locale, "rel.colId")}</th>
                        <th>{t(locale, "rel.colService")}</th>
                        <th>{t(locale, "rel.colStatus")}</th>
                        <th>{t(locale, "rel.colDigest")}</th>
                        <th>{t(locale, "rel.colLabel")}</th>
                        <th>{t(locale, "rel.colActions")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {releases.map((r) => (
                        <tr key={r.id} onClick={() => setSelectedReleaseId(r.id)} style={{ cursor: "pointer" }}>
                          <td className="od-mono">{r.id}</td>
                          <td>{r.serviceId}</td>
                          <td>
                            <StatusBadge status={r.status} />
                          </td>
                          <td className="od-mono">{r.planDigest.slice(0, 19)}</td>
                          <td>{r.executionLabel || "-"}</td>
                          <td style={{ display: "flex", gap: 4 }}>
                            {(r.allowedActions ?? []).includes("rollback") && hasAction(caps, "release.rollback") && (
                              <button
                                type="button"
                                className="od-btn od-btn-danger"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  void handleReleaseAction(r.id, "rollback");
                                }}
                              >
                                {t(locale, "rel.rollback")}
                              </button>
                            )}
                            {(r.allowedActions ?? []).includes("reconcile") && (
                              <button
                                type="button"
                                className="od-btn"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  void handleReleaseAction(r.id, "reconcile");
                                }}
                              >
                                {t(locale, "rel.reconcile")}
                              </button>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>

              {releaseDetailQuery.data && (
                <div className="od-card">
                  <strong>
                    {t(locale, "rel.detailTitle")}: {releaseDetailQuery.data.id}
                  </strong>
                  <div className="od-mono" style={{ color: "var(--od-text-muted)", margin: "4px 0 8px" }}>
                    {t(locale, "rel.planDigestLabel")}: {releaseDetailQuery.data.planDigest}
                  </div>
                  <table className="od-table">
                    <thead>
                      <tr>
                        <th>{t(locale, "rel.colTarget")}</th>
                        <th>{t(locale, "rel.colBatch")}</th>
                        <th>{t(locale, "rel.colStatus")}</th>
                        <th>{t(locale, "rel.colBaseline")}</th>
                        <th>{t(locale, "rel.colDesired")}</th>
                        <th>{t(locale, "rel.colActual")}</th>
                        <th>{t(locale, "rel.colHealth")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {Object.values(releaseDetailQuery.data.targets ?? {}).map((rt) => (
                        <tr key={rt.targetId}>
                          <td className="od-mono">{rt.targetId}</td>
                          <td>{rt.batchIndex + 1}</td>
                          <td>
                            <StatusBadge status={rt.status} />
                          </td>
                          <td className="od-mono">{JSON.stringify(rt.baselineVersions)}</td>
                          <td className="od-mono">{JSON.stringify(rt.desiredVersions)}</td>
                          <td className="od-mono">{JSON.stringify(rt.actualVersions)}</td>
                          <td>{rt.healthStatus || "-"}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  <div style={{ marginTop: 10 }}>
                    <strong>
                      {t(locale, "rel.timelineTitle")} ({t(locale, "rel.cursorLabel")}: {releaseEventsQuery.data?.cursor ?? 0})
                    </strong>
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
              <strong>{t(locale, "apr.title")}</strong>
              {(approvalsQuery.data?.approvals ?? []).length === 0 ? (
                <EmptyState title={t(locale, "empty.noData")} description={t(locale, "apr.empty")} />
              ) : (
                <table className="od-table" style={{ marginTop: 8 }}>
                  <thead>
                    <tr>
                      <th>ID</th>
                      <th>{t(locale, "apr.colProvider")}</th>
                      <th>{t(locale, "apr.colDigest")}</th>
                      <th>{t(locale, "apr.colApplicant")}</th>
                      <th>{t(locale, "apr.colStatus")}</th>
                      <th>{t(locale, "apr.colActions")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(approvalsQuery.data?.approvals ?? []).map((a) => (
                      <tr key={a.id}>
                        <td className="od-mono">{a.id}</td>
                        <td className="od-mono">{a.provider}</td>
                        <td className="od-mono">{a.planDigest.slice(0, 19)}</td>
                        <td>{a.applicantId}</td>
                        <td>
                          <StatusBadge status={a.status} />
                        </td>
                        <td style={{ display: "flex", gap: 4 }}>
                          {a.status === "pending" && hasAction(caps, "approval.decide") && (
                            <>
                              <button
                                type="button"
                                className="od-btn od-btn-primary"
                                onClick={() => void client.decideApproval(a.id, "approved", "web approved").then(() => approvalsQuery.refetch())}
                              >
                                {t(locale, "apr.approve")}
                              </button>
                              <button
                                type="button"
                                className="od-btn od-btn-danger"
                                onClick={() => void client.decideApproval(a.id, "rejected", "web rejected").then(() => approvalsQuery.refetch())}
                              >
                                {t(locale, "apr.reject")}
                              </button>
                            </>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          )}

          {tab === "audit" && (
            <div className="od-card">
              <strong>{t(locale, "aud.title")}</strong>
              {(auditQuery.data?.events ?? []).length === 0 ? (
                <EmptyState title={t(locale, "empty.noData")} description={t(locale, "aud.empty")} />
              ) : (
                <table className="od-table" style={{ marginTop: 8 }}>
                  <thead>
                    <tr>
                      <th>{t(locale, "aud.colTime")}</th>
                      <th>{t(locale, "aud.colActor")}</th>
                      <th>{t(locale, "aud.colAction")}</th>
                      <th>{t(locale, "aud.colResource")}</th>
                      <th>{t(locale, "aud.colTarget")}</th>
                      <th>{t(locale, "aud.colOutcome")}</th>
                      <th>{t(locale, "aud.colReason")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(auditQuery.data?.events ?? []).map((e) => (
                      <tr key={e.id}>
                        <td className="od-mono">{e.createdAt}</td>
                        <td className="od-mono">{e.actorId}</td>
                        <td className="od-mono">{e.action}</td>
                        <td className="od-mono">
                          {e.resource}/{e.resourceId}
                        </td>
                        <td className="od-mono">{e.targetId || "-"}</td>
                        <td>
                          <StatusBadge status={e.outcome} />
                        </td>
                        <td>{e.reason || "-"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          )}

          {tab === "plugins" && (
            <div className="od-card">
              <strong>{t(locale, "plg.title")}</strong>
              {(pluginsQuery.data?.plugins ?? []).length === 0 ? (
                <EmptyState title={t(locale, "empty.noData")} description={t(locale, "plg.empty")} />
              ) : (
                <table className="od-table" style={{ marginTop: 8 }}>
                  <thead>
                    <tr>
                      <th>{t(locale, "plg.colId")}</th>
                      <th>{t(locale, "plg.colVersion")}</th>
                      <th>{t(locale, "plg.colKind")}</th>
                      <th>{t(locale, "plg.colState")}</th>
                      <th>{t(locale, "plg.colFactory")}</th>
                      <th>{t(locale, "plg.colConns")}</th>
                      <th>{t(locale, "plg.colTasks")}</th>
                      <th>{t(locale, "plg.colActions")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(pluginsQuery.data?.plugins ?? []).map((p) => (
                      <tr key={p.id}>
                        <td className="od-mono">{p.id}</td>
                        <td>{p.version}</td>
                        <td>{p.kind}</td>
                        <td>
                          <StatusBadge status={p.state} />
                        </td>
                        <td>{p.factoryCalls}</td>
                        <td>{p.connections}</td>
                        <td>{p.activeTasks}</td>
                        <td>
                          {p.state === "started" && p.kind === "deployer" && (
                            <button
                              type="button"
                              className="od-btn od-btn-danger"
                              onClick={() => void client.drainPlugin(p.id).then(() => queryClient.invalidateQueries())}
                            >
                              {t(locale, "plg.drain")}
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          )}

          {(tab === "ops" || tab === "db" || tab === "access" || tab === "gateway" || tab === "ci") && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyP1Panels tab={tab} client={client} locale={locale} />
            </React.Suspense>
          )}
          {tab === "governance" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyGovernancePanels client={client} locale={locale} />
            </React.Suspense>
          )}
          {tab === "insights" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyP2InsightsPanel client={client} locale={locale} />
            </React.Suspense>
          )}
          {tab === "cloudops" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyCloudOpsPanel client={client} locale={locale} />
            </React.Suspense>
          )}
          {tab === "opsgov" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyOpsGovPanel client={client} locale={locale} />
            </React.Suspense>
          )}
          {tab === "edgeauto" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyP3EdgeAutoPanel client={client} locale={locale} />
            </React.Suspense>
          )}
          {tab === "ecosystem" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyEcosystemPanel client={client} locale={locale} />
            </React.Suspense>
          )}
        </main>
      </div>

      <CommandPalette open={cmdkOpen} locale={locale} entries={paletteEntries} onClose={() => setCmdkOpen(false)} />
    </div>
  );
}
