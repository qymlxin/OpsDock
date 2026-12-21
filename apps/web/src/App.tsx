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
import { OpsDockApiError, type ReleasePlan } from "@opsdock/sdk";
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
  Cpu,
  Database,
  FileCode2,
  Gauge,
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
import { LoginView } from "./components/LoginView";

const LazyDiffViewer = React.lazy(() => import("./LazyDiffViewer"));
const LazyP1Panels = React.lazy(() => import("./LazyP1Panels"));
const LazyGovernancePanels = React.lazy(() => import("./LazyGovernancePanels"));
const LazyP2InsightsPanel = React.lazy(() => import("./LazyP2InsightsPanel"));
const LazyCloudOpsPanel = React.lazy(() => import("./LazyCloudOpsPanel"));
const LazyOpsGovPanel = React.lazy(() => import("./LazyOpsGovPanel"));
const LazyP3EdgeAutoPanel = React.lazy(() => import("./LazyP3EdgeAutoPanel"));
const LazyEcosystemPanel = React.lazy(() => import("./LazyEcosystemPanel"));
const LazyEditionPanel = React.lazy(() => import("./LazyEditionPanel"));
const LazyRbacConsolePanel = React.lazy(() => import("./LazyRbacConsolePanel"));
const LazyQuotaPanel = React.lazy(() => import("./LazyQuotaPanel"));
const LazyGpuComputePanel = React.lazy(() => import("./LazyGpuComputePanel"));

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
  | "ecosystem"
  | "edition"
  | "rbacconsole"
  | "quota"
  | "gpu";

type NavGroupId = "delivery" | "infra" | "reliability" | "admin";

interface NavItem {
  id: Tab;
  group: NavGroupId;
  label: string;
  keywords: string;
  icon: React.ReactNode;
  visible: boolean;
  badge?: number;
  badgeAlert?: boolean;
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

  if (!store.token) {
    return (
      <LoginView
        locale={locale}
        defaultUrl={store.baseUrl}
        globalErr={globalErr}
        onToggleLocale={() => store.toggleLocale()}
        onAuthenticated={({ baseUrl, token, mode, instanceId, profile }) => {
          setGlobalErr("");
          store.setConnection(baseUrl, token, mode, instanceId);
          store.setMeta(instanceId, profile);
          queryClient.clear();
        }}
      />
    );
  }

  const caps = capsQuery.data;
  const targets = targetsQuery.data?.targets ?? [];
  const services = servicesQuery.data?.services ?? [];
  const materials = materialsQuery.data?.materials ?? [];
  const releases = releasesQuery.data?.releases ?? [];
  const activeTarget = targets.find((item) => item.id === store.targetId);
  const isProdTarget = Boolean(activeTarget && (activeTarget.isProduction || activeTarget.environment === "prod"));
  const pendingApprovalCount = (approvalsQuery.data?.approvals ?? []).filter((a) => a.status === "pending").length;

  const allNavItems: NavItem[] = [
    // 1. Delivery Lifecycle
    { id: "workbench", group: "delivery", label: t(locale, "nav.workbench"), keywords: "home dashboard overview cd pipeline", icon: <LayoutDashboard size={14} />, visible: true },
    { id: "services", group: "delivery", label: t(locale, "nav.services"), keywords: "apps services environments targets prod staging", icon: <Server size={14} />, visible: hasFeature(caps, "service.list"), badge: services.length > 0 ? services.length : undefined },
    { id: "materials", group: "delivery", label: t(locale, "nav.materials"), keywords: "artifacts oci image yaml config schema version digest", icon: <Boxes size={14} />, visible: hasFeature(caps, "material.edit"), badge: materials.length > 0 ? materials.length : undefined },
    { id: "ci", group: "delivery", label: t(locale, "nav.ci"), keywords: "pipeline ci build search freeze drift", icon: <Workflow size={14} />, visible: hasFeature(caps, "ci.builtin") },
    { id: "releases", group: "delivery", label: t(locale, "nav.releases"), keywords: "deploy release plan diff rollback timeline", icon: <Rocket size={14} />, visible: hasFeature(caps, "release.timeline"), badge: releases.length > 0 ? releases.length : undefined },
    { id: "approvals", group: "delivery", label: t(locale, "nav.approvals"), keywords: "approval review countersign pending", icon: <CheckSquare size={14} />, visible: hasAction(caps, "approval.read"), badge: pendingApprovalCount > 0 ? pendingApprovalCount : undefined, badgeAlert: pendingApprovalCount > 0 },
    { id: "insights", group: "delivery", label: t(locale, "nav.insights"), keywords: "dora delivery insights release train multiarch redis", icon: <Workflow size={14} />, visible: hasFeature(caps, "insights.center") },
    // 2. Infrastructure & Runtime
    { id: "ops", group: "infra", label: t(locale, "nav.ops"), keywords: "hosts ssh jobs batch", icon: <HardDrive size={14} />, visible: hasFeature(caps, "ops.hosts") },
    { id: "gpu", group: "infra", label: t(locale, "nav.gpu"), keywords: "gpu cuda vram mig dcgm nvidia lease telemetry finops", icon: <Cpu size={14} />, visible: hasFeature(caps, "gpu.inventory") || hasFeature(caps, "gpu.quota") || hasFeature(caps, "gpu.telemetry") },
    { id: "gateway", group: "infra", label: t(locale, "nav.gateway"), keywords: "traffic gateway nginx canary route domain", icon: <Globe size={14} />, visible: hasFeature(caps, "gateway.routes") },
    { id: "db", group: "infra", label: t(locale, "nav.db"), keywords: "sql database console query mask ticket", icon: <Database size={14} />, visible: hasFeature(caps, "db.workbench") },
    { id: "cloudops", group: "infra", label: t(locale, "nav.cloudops"), keywords: "cloud finops cost s3 minio feature flags runbook", icon: <Globe size={14} />, visible: hasFeature(caps, "cloudops.center") },
    { id: "edgeauto", group: "infra", label: t(locale, "nav.edgeauto"), keywords: "edge cluster offline self-heal iac terraform dr drill", icon: <Rocket size={14} />, visible: hasFeature(caps, "edgeauto.center") },
    // 3. Reliability & SRE
    { id: "governance", group: "reliability", label: t(locale, "nav.governance"), keywords: "topology impact policy alert metrics hpa", icon: <Server size={14} />, visible: hasFeature(caps, "governance.center") },
    { id: "ecosystem", group: "reliability", label: t(locale, "nav.ecosystem"), keywords: "sre slo incident trace mq kafka nacos gitops patch quota", icon: <Boxes size={14} />, visible: hasFeature(caps, "ecosystem.center") },
    { id: "opsgov", group: "reliability", label: t(locale, "nav.opsgov"), keywords: "lifecycle ephemeral pr env cron file contract", icon: <Server size={14} />, visible: hasFeature(caps, "opsgov.center") },
    // 4. Security, IAM & System
    { id: "rbacconsole", group: "admin", label: t(locale, "nav.rbacconsole"), keywords: "iam rbac abac pat role permission casbin console terminal", icon: <KeyRound size={14} />, visible: hasFeature(caps, "rbac.console") },
    { id: "access", group: "admin", label: t(locale, "nav.access"), keywords: "jit access grant breakglass emergency ttl", icon: <KeyRound size={14} />, visible: hasFeature(caps, "access.grants") },
    { id: "audit", group: "admin", label: t(locale, "nav.audit"), keywords: "audit logs security compliance trace", icon: <History size={14} />, visible: hasAction(caps, "audit.read") },
    { id: "edition", group: "admin", label: t(locale, "nav.edition"), keywords: "settings edition personal team enterprise switch manifest readiness", icon: <Sparkles size={14} />, visible: hasFeature(caps, "edition.control") && hasAction(caps, "admin.edition.read") },
    { id: "quota", group: "admin", label: t(locale, "nav.quota"), keywords: "quota limit blast radius concurrency targets users", icon: <Gauge size={14} />, visible: hasFeature(caps, "quota.control") && hasAction(caps, "quota.read") },
    { id: "plugins", group: "admin", label: t(locale, "nav.plugins"), keywords: "plugins diagnostics drain lifecycle extensions", icon: <PlugZap size={14} />, visible: hasAction(caps, "admin.plugins.read") },
  ];

  const navItems = allNavItems.filter((n) => n.visible);
  const activeNavLabel = allNavItems.find((n) => n.id === tab)?.label ?? t(locale, "nav.workbench");
  const navGroups: Array<{ id: NavGroupId; label: string; items: NavItem[] }> = (
    [
      { id: "delivery", label: t(locale, "nav.group.core") },
      { id: "infra", label: t(locale, "nav.group.ops") },
      { id: "reliability", label: t(locale, "nav.group.governance") },
      { id: "admin", label: t(locale, "nav.group.ecosystem") },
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
          background: "var(--od-surface-muted)",
          borderRight: "1px solid var(--od-border)",
          padding: 10,
          display: "flex",
          flexDirection: "column",
          gap: 8,
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "3px 4px 5px" }}>
          {!sidebarCollapsed && (
            <strong style={{ fontSize: 13.5, fontWeight: 600, letterSpacing: "-0.01em", display: "flex", alignItems: "center", gap: 8 }}>
              <span
                style={{
                  width: 20,
                  height: 20,
                  borderRadius: 5,
                  background: "var(--od-accent)",
                  color: "var(--od-accent-fg)",
                  display: "inline-grid",
                  placeItems: "center",
                  fontSize: 11,
                  fontWeight: 700,
                }}
              >
                O
              </span>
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
                  style={{ justifyContent: sidebarCollapsed ? "center" : "space-between" }}
                  onClick={() => setTab(item.id)}
                >
                  <span style={{ display: "inline-flex", alignItems: "center", gap: 8, minWidth: 0 }}>
                    {item.icon}
                    {!sidebarCollapsed && <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{item.label}</span>}
                  </span>
                  {!sidebarCollapsed && item.badge !== undefined && (
                    <span
                      className={item.badgeAlert ? "od-badge od-badge-prod" : "od-mono"}
                      style={item.badgeAlert ? { padding: "0 6px", fontSize: 10.5 } : { fontSize: 11, color: "var(--od-text-muted)" }}
                    >
                      {item.badge}
                    </span>
                  )}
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
            padding: "8px 18px",
            display: "flex",
            alignItems: "center",
            gap: 10,
            flexWrap: "wrap",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 13 }}>
            <span style={{ color: "var(--od-text-muted)" }}>OpsDock</span>
            <span style={{ color: "var(--od-border-strong)" }}>/</span>
            <strong style={{ fontWeight: 600 }}>{activeNavLabel}</strong>
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 6, marginLeft: 8 }}>
            <label style={{ fontSize: 11.5, color: "var(--od-text-muted)" }}>{t(locale, "topbar.target")}</label>
            <select
              className="od-select"
              style={{ width: 170 }}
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
          </div>
          <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
            <span className="od-badge" data-testid="header-instance">
              <span style={{ width: 6, height: 6, borderRadius: "50%", background: "var(--od-success)", display: "inline-block" }} />
              {store.instanceId || store.baseUrl} ({store.profile || "connecting"})
            </span>
            {caps?.edition && (
              <button
                type="button"
                className="od-badge"
                style={{ cursor: hasFeature(caps, "edition.control") ? "pointer" : "default", fontWeight: 600 }}
                data-testid="header-edition-pill"
                onClick={() => {
                  if (hasFeature(caps, "edition.control") && hasAction(caps, "admin.edition.read")) {
                    setTab("edition");
                  }
                }}
              >
                {caps.edition.toUpperCase()}
              </button>
            )}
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

        <main style={{ padding: "18px 22px", display: "grid", gap: 16, alignContent: "start", maxWidth: 1380, width: "100%" }}>
          {tab === "workbench" && (
            <div style={{ display: "grid", gap: 16 }}>
              {/* Page Title + Primary CD Actions */}
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-end", gap: 12, flexWrap: "wrap" }}>
                <div>
                  <h1 style={{ margin: 0, fontSize: 19, fontWeight: 600, letterSpacing: "-0.02em" }}>
                    {t(locale, "wb.overview.title")}
                  </h1>
                  <div style={{ color: "var(--od-text-muted)", fontSize: 12.5, marginTop: 3 }}>
                    {t(locale, "wb.overview.subtitle")}
                  </div>
                </div>
                <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                  {!showOnboarding && (
                    <button type="button" className="od-btn" onClick={() => setShowOnboarding(true)}>
                      <Sparkles size={13} /> {t(locale, "wb.onboarding.show")}
                    </button>
                  )}
                  {hasFeature(caps, "release.timeline") && (
                    <button
                      type="button"
                      className="od-btn od-btn-primary"
                      data-testid="overview-new-deploy-btn"
                      onClick={() => setTab("releases")}
                    >
                      {t(locale, "wb.overview.deployBtn")}
                    </button>
                  )}
                </div>
              </div>

              {/* Connected 4-Stage CD Pipeline Ribbon */}
              <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 10 }} data-testid="cd-pipeline-ribbon">
                <button
                  type="button"
                  className="od-card"
                  style={{ textAlign: "left", cursor: "pointer", display: "grid", gap: 6, alignContent: "start" }}
                  onClick={() => setTab("services")}
                >
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <span className="od-mono" style={{ fontSize: 10.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step1")}</span>
                    <span style={{ color: "var(--od-text-muted)" }}>→</span>
                  </div>
                  <div style={{ display: "flex", alignItems: "baseline", gap: 6 }}>
                    <span className="od-mono" style={{ fontSize: 22, fontWeight: 600 }} data-testid="kpi-services">{services.length}</span>
                    <span style={{ color: "var(--od-text-muted)", fontSize: 12 }}>/</span>
                    <span className="od-mono" style={{ fontSize: 16, fontWeight: 500, color: "var(--od-text-muted)" }} data-testid="kpi-targets">{targets.length}</span>
                  </div>
                  <div style={{ fontWeight: 600, fontSize: 13 }}>{t(locale, "wb.overview.step1Name")}</div>
                  <div style={{ fontSize: 11.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step1Desc")}</div>
                </button>

                <button
                  type="button"
                  className="od-card"
                  style={{ textAlign: "left", cursor: "pointer", display: "grid", gap: 6, alignContent: "start" }}
                  onClick={() => setTab("materials")}
                >
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <span className="od-mono" style={{ fontSize: 10.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step2")}</span>
                    <span style={{ color: "var(--od-text-muted)" }}>→</span>
                  </div>
                  <div style={{ display: "flex", alignItems: "baseline", gap: 8 }}>
                    <span className="od-mono" style={{ fontSize: 22, fontWeight: 600 }}>{materials.length}</span>
                    <span className="od-badge od-mono" data-testid="kpi-material-types">{caps?.materialTypes.length ?? 0}</span>
                  </div>
                  <div style={{ fontWeight: 600, fontSize: 13 }}>{t(locale, "wb.overview.step2Name")}</div>
                  <div style={{ fontSize: 11.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step2Desc")}</div>
                </button>

                <button
                  type="button"
                  className="od-card"
                  style={{
                    textAlign: "left",
                    cursor: "pointer",
                    display: "grid",
                    gap: 6,
                    alignContent: "start",
                    borderColor: pendingApprovalCount > 0 ? "var(--od-warning)" : undefined,
                  }}
                  onClick={() => setTab("approvals")}
                >
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <span className="od-mono" style={{ fontSize: 10.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step3")}</span>
                    <span style={{ color: "var(--od-text-muted)" }}>→</span>
                  </div>
                  <div className="od-mono" style={{ fontSize: 22, fontWeight: 600, color: pendingApprovalCount > 0 ? "var(--od-warning)" : undefined }}>
                    {pendingApprovalCount}
                  </div>
                  <div style={{ fontWeight: 600, fontSize: 13 }}>{t(locale, "wb.overview.step3Name")}</div>
                  <div style={{ fontSize: 11.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step3Desc")}</div>
                </button>

                <button
                  type="button"
                  className="od-card"
                  style={{ textAlign: "left", cursor: "pointer", display: "grid", gap: 6, alignContent: "start" }}
                  onClick={() => setTab("releases")}
                >
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <span className="od-mono" style={{ fontSize: 10.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step4")}</span>
                    <span style={{ color: "var(--od-success)" }}>✓</span>
                  </div>
                  <div className="od-mono" style={{ fontSize: 22, fontWeight: 600 }} data-testid="kpi-releases">
                    {releases.length}
                  </div>
                  <div style={{ fontWeight: 600, fontSize: 13 }}>{t(locale, "wb.overview.step4Name")}</div>
                  <div style={{ fontSize: 11.5, color: "var(--od-text-muted)" }}>{t(locale, "wb.overview.step4Desc")}</div>
                </button>
              </div>

              {/* Quick-Start Onboarding Guide (when visible) */}
              {showOnboarding && (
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
              )}

              {/* Live CD Workspace: Recent Deployments + Environment Status */}
              <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(380px, 1fr))", gap: 14 }}>
                <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <strong>{t(locale, "wb.overview.recentReleases")}</strong>
                    {hasFeature(caps, "release.timeline") && (
                      <button type="button" className="od-btn" onClick={() => setTab("releases")}>
                        {t(locale, "wb.overview.viewAll")}
                      </button>
                    )}
                  </div>
                  {releases.length === 0 ? (
                    <EmptyState title={t(locale, "empty.noData")} description={t(locale, "wb.overview.noReleases")} />
                  ) : (
                    <table className="od-table">
                      <thead>
                        <tr>
                          <th>{t(locale, "rel.colId")}</th>
                          <th>{t(locale, "rel.colService")}</th>
                          <th>{t(locale, "rel.colStatus")}</th>
                          <th>{t(locale, "rel.colDigest")}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {releases.slice(0, 5).map((rel) => (
                          <tr
                            key={rel.id}
                            style={{ cursor: "pointer" }}
                            onClick={() => {
                              setSelectedReleaseId(rel.id);
                              setTab("releases");
                            }}
                          >
                            <td className="od-mono">{rel.id}</td>
                            <td style={{ fontWeight: 500 }}>{rel.serviceId}</td>
                            <td><StatusBadge status={rel.status} /></td>
                            <td className="od-mono" style={{ color: "var(--od-text-muted)" }}>{(rel.planDigest || "").slice(0, 14)}…</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </div>

                <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <strong>{t(locale, "wb.overview.envHealth")} ({targets.length})</strong>
                    <button type="button" className="od-btn" onClick={() => setTab("services")}>
                      {t(locale, "wb.overview.manageEnvs")}
                    </button>
                  </div>
                  {targets.length === 0 ? (
                    <EmptyState title={t(locale, "empty.noData")} description={t(locale, "wb.overview.noEnvs")} />
                  ) : (
                    <div style={{ display: "grid", gap: 8 }}>
                      {targets.slice(0, 6).map((tgt) => {
                        const prod = tgt.isProduction || tgt.environment === "prod";
                        return (
                          <div
                            key={tgt.id}
                            style={{
                              display: "flex",
                              justifyContent: "space-between",
                              alignItems: "center",
                              gap: 8,
                              padding: "9px 11px",
                              borderRadius: 8,
                              border: `1px solid ${prod ? "var(--od-prod-border)" : "var(--od-border)"}`,
                              background: prod ? "var(--od-prod-bg)" : "var(--od-surface-muted)",
                              cursor: "pointer",
                            }}
                            onClick={() => store.setTargetId(tgt.id)}
                          >
                            <div>
                              <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                                <strong className="od-mono" style={{ color: prod ? "var(--od-prod-text)" : undefined }}>{tgt.id}</strong>
                                <EnvironmentBadge env={tgt.environment} isProduction={tgt.isProduction} locale={locale} />
                              </div>
                              <div className="od-mono" style={{ fontSize: 11, color: prod ? "var(--od-prod-text)" : "var(--od-text-muted)", marginTop: 2 }}>
                                deployer={tgt.deployer} · rev={tgt.bindingRevision}
                              </div>
                            </div>
                            <span className={`od-badge ${prod ? "od-badge-prod" : "od-badge-ok"}`}>
                              {prod ? t(locale, "topbar.prodGuard") : "READY"}
                            </span>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              </div>

              {/* Quiet Instance Diagnostics Drawer */}
              <div className="od-card">
                <details>
                  <summary style={{ cursor: "pointer", fontWeight: 500, fontSize: 12.5, color: "var(--od-text-muted)", display: "flex", alignItems: "center", gap: 6 }}>
                    <ChevronDown size={14} />
                    <span>
                      {t(locale, "wb.capsSummary")} · {(caps?.actions ?? []).length} {t(locale, "wb.capsCountSuffix")} · rev {caps?.revision || "-"}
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
          {tab === "edition" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyEditionPanel client={client} locale={locale} canWrite={hasAction(caps, "admin.edition.write")} />
            </React.Suspense>
          )}
          {tab === "rbacconsole" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyRbacConsolePanel client={client} locale={locale} canWrite={hasAction(caps, "rbac.write")} />
            </React.Suspense>
          )}
          {tab === "quota" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyQuotaPanel client={client} locale={locale} canWrite={hasAction(caps, "quota.write")} />
            </React.Suspense>
          )}
          {tab === "gpu" && (
            <React.Suspense fallback={<div className="od-card">{t(locale, "p1.loading")}</div>}>
              <LazyGpuComputePanel
                client={client}
                locale={locale}
                hasInventory={hasFeature(caps, "gpu.inventory")}
                hasQuota={hasFeature(caps, "gpu.quota")}
                hasTelemetry={hasFeature(caps, "gpu.telemetry")}
              />
            </React.Suspense>
          )}
        </main>
      </div>

      <CommandPalette open={cmdkOpen} locale={locale} entries={paletteEntries} onClose={() => setCmdkOpen(false)} />
    </div>
  );
}
