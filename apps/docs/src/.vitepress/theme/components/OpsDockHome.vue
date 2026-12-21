<script setup lang="ts">
import { computed, ref } from "vue";
import { useData, withBase } from "vitepress";

const props = defineProps<{ lang?: "en" | "zh" }>();
const { lang } = useData();
const isZh = computed(() => props.lang === "zh" || lang.value.toLowerCase().startsWith("zh"));

type DemoTab = "diff" | "iam" | "console" | "yaml" | "pat" | "editions";
const activeDemo = ref<DemoTab>("diff");
const installTab = ref<"desktop" | "binary" | "docker" | "helm">("desktop");
const copiedKey = ref("");

async function copyText(key: string, text: string) {
  try {
    await navigator.clipboard.writeText(text);
    copiedKey.value = key;
    setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = "";
    }, 1800);
  } catch {
    copiedKey.value = "";
  }
}

const copy = computed(() =>
  isZh.value
    ? {
        releaseTag: "v1.1.0",
        releaseText: "企业级 IAM、Epoch 缓存 Casbin、真 ABAC 与 10 行声明式配置",
        title: "一个内核，掌控每次生产发布",
        sub: "本机零依赖 SQLite，生产多副本 PostgreSQL 16。将不可变 Diff 发布、细粒度 RBAC/ABAC 与受控审计运维凝聚在同一个二进制中。",
        ctaDownload: "下载 v1.1.0",
        ctaDocs: "阅读在线文档",
        ctaMeta: "支持 macOS · Linux · Windows · Docker · Kubernetes Helm",
        formula: ["不可变 Diff", "RBAC / ABAC", "受控审计终端", "10 行 YAML"],
        demoTabs: [
          { id: "diff" as DemoTab, label: "发布 Diff 与回退", group: "core" },
          { id: "iam" as DemoTab, label: "复选框 RBAC 与 ABAC", group: "iam" },
          { id: "console" as DemoTab, label: "受控审计终端", group: "iam" },
          { id: "yaml" as DemoTab, label: "10 行声明式配置", group: "sys" },
          { id: "pat" as DemoTab, label: "作用域 PAT 与同步", group: "iam" },
          { id: "editions" as DemoTab, label: "分级版本与覆写", group: "sys" },
        ],
        sidebarGroups: { core: "核心交付", iam: "安全与权限", sys: "配置与分级" },
        workflowKicker: "OPERATIONAL WORKFLOW",
        workflowTitle: "围绕真实运维动作设计的控制面",
        workflowSub: "拒绝花哨装饰，每一屏都直击关键操作：冻结摘要、双目标 Diff、独立审批、单目标回退与全链路留痕。",
        workflows: [
          { num: "01", title: "不可变物料与双目标 Diff", desc: "固定 OCI 镜像 sha256 与 YAML 版本，发布前逐目标对比差异并冻结 planDigest，防止审批后被静默篡改。" },
          { num: "02", title: "禁自批与单目标精准回退", desc: "强制审批人与申请人分离；多目标灰度失败时仅回退受损目标（如 T-PROD-A），绝不误伤健康节点。" },
          { num: "03", title: "Epoch 缓存 Casbin 与真 ABAC", desc: "按工作区缓存策略引擎消除查库瓶颈；支持嵌套用户组继承与按环境属性拦截（env=prod 显式拒绝永远优先）。" },
          { num: "04", title: "高危命令阻断与留痕终端", desc: "受控运维终端内置安全护栏，实时拦截 rm -rf /、mkfs、DROP DATABASE 等破坏指令并写入不可篡改录屏。" },
          { num: "05", title: "最小权限 PAT 与企业目录同步", desc: "签发限定动作与目标前缀的 opd_pat_ 令牌（明文仅显示一次，落库 SHA-256），支持 LDAP/SAML/飞书/钉钉映射预演。" },
          { num: "06", title: "10 行声明式配置与双库同构", desc: "仅需声明 edition 即可自动展开插件并按 extra/disable 增量微调；本机 SQLite 与集群 PG16 共享同一内核。" },
        ],
        tiersKicker: "EDITIONS",
        tiersTitle: "同一个二进制，三种清晰边界",
        tiersSub: "按需在个人版、团队版与企业版间热切换，支持按工作区独立覆写版本配额与单功能三态开关。",
        tiers: [
          {
            id: "personal",
            name: "个人版 Personal",
            meta: "SQLite WAL · local 模式",
            desc: "零外部依赖，开箱即用核心目录、物料、沙箱/Docker/Systemd/PM2 部署与轻量 CI。",
            items: ["15 个核心内置插件（声明式自动展开）", "本机一次性配对与 127.0.0.1 安全边界", "双目标 Diff 预览与单目标安全回退", "随时一键热切换至团队/企业版"],
            cmd: "./opsdock start --config configs/editions/personal.yaml",
          },
          {
            id: "team",
            name: "团队版 Team",
            meta: "PostgreSQL 16 · server 模式",
            featured: true,
            desc: "面向多成员协作与多副本高可用：审批会签、脱敏 SQL、可视化 RBAC/ABAC 与审计终端。",
            items: ["包含个人版全部能力 + 多级审批与钉钉/飞书 OA", "分组复选框 RBAC、嵌套组、ABAC 与作用域 PAT", "只读脱敏 SQL 工作台与双人审批变更工单", "DORA 效能、发布列车、金丝雀路由与审计终端"],
            cmd: "./opsdock start --config configs/editions/team.yaml",
          },
          {
            id: "enterprise",
            name: "企业版 Enterprise",
            meta: "PostgreSQL 16 HA · 多租户",
            desc: "面向中大型组织：工作区级版本覆写、多云 FinOps、边缘弱网自愈、IaC/容灾与带痕导出。",
            items: ["包含团队版全部能力 + 多租户工作区版本覆写", "默认只读多云 FinOps、SigV4 S3 与策略预演", "边缘离线同步、自愈熔断、IaC 备份门禁与容灾演练", "SLO 错误预算、MQ 重放、GitOps 与 SHA-256 审计归档"],
            cmd: "./opsdock start --config configs/editions/enterprise.yaml",
          },
        ],
        proof: [
          { val: "100%", lbl: "附录 A 运维场景闭环" },
          { val: "34", lbl: "零副作用标准契约插件" },
          { val: "SQLite + PG16", lbl: "Goose v9 双库增量迁移" },
          { val: "Web · Desktop · Mobile", lbl: "统一 OpenAPI SDK 跨端同构" },
        ],
        installKicker: "QUICK START",
        installTitle: "几秒内在本机或集群启动",
        installSub: "下载原生 Tauri 2 桌面应用、单文件二进制，或直接使用 GHCR 多架构镜像与 Helm Chart 部署。",
        installTabs: [
          { id: "desktop" as const, label: "桌面端 (Tauri 2)" },
          { id: "binary" as const, label: "单二进制" },
          { id: "docker" as const, label: "Docker" },
          { id: "helm" as const, label: "Kubernetes Helm" },
        ],
        installSnippets: {
          desktop: `# 前往 GitHub Releases v1.1.0 下载对应平台安装包（内置 Go Sidecar）：
# • macOS (Apple Silicon): opsdock-desktop-v1.1.0-darwin-arm64.tar.gz
# • Linux (amd64):         opsdock-desktop-v1.1.0-linux-amd64.deb
# • Windows (x64):         opsdock-desktop-v1.1.0-windows-amd64-setup.exe
open https://github.com/qymlxin/OpsDock/releases/tag/v1.1.0`,
          binary: `# 启动企业版（15 行声明式配置自动展开全部插件，零外部数据库依赖）
./opsdock start --config configs/editions/enterprise.yaml

# 查看生效功能清单与配对码
./opsdock edition show --config configs/editions/enterprise.yaml`,
          docker: `docker pull ghcr.io/qymlxin/opsdock:v1.1.0
docker run -d --name opsdock -p 8080:8080 \\
  -v opsdock-data:/data \\
  ghcr.io/qymlxin/opsdock:v1.1.0`,
          helm: `helm upgrade --install opsdock ./deploy/helm/opsdock \\
  --namespace opsdock --create-namespace \\
  --set image.tag=v1.1.0 \\
  --set replicaCount=2`,
        },
        portals: [
          { title: "五分钟快速上手", desc: "安装二进制、配对登录、一键加载演示数据并完成首次双目标发布。", link: "/zh/guide/quick-start" },
          { title: "企业级 IAM 与审计终端", desc: "复选框角色矩阵、嵌套用户组、ABAC 属性策略、作用域 PAT 与目录同步。", link: "/zh/guide/rbac-console" },
          { title: "生产部署与安全自检", desc: "PostgreSQL 16 多副本、OIDC 鉴权、原地升级回滚与安全基线清单。", link: "/zh/operations/deployment" },
          { title: "系统架构与插件 SDK", desc: "了解微内核边界守卫、零副作用插件契约与 OpenAPI SDK 代码生成。", link: "/zh/developer/architecture" },
        ],
        copyLabel: "复制",
        copiedLabel: "已复制",
      }
    : {
        releaseTag: "v1.1.0",
        releaseText: "Enterprise IAM, Epoch-Cached Casbin, True ABAC & 10-Line YAML",
        title: "One control plane for every release",
        sub: "Zero-dependency SQLite locally, multi-replica PostgreSQL 16 in production. Immutable release diffs, fine-grained RBAC/ABAC, and guarded operations in a single binary.",
        ctaDownload: "Download v1.1.0",
        ctaDocs: "Read the Docs",
        ctaMeta: "Available for macOS · Linux · Windows · Docker · Kubernetes Helm",
        formula: ["Immutable Diff", "RBAC / ABAC", "Audited Console", "10-Line YAML"],
        demoTabs: [
          { id: "diff" as DemoTab, label: "Release Diff & Rollback", group: "core" },
          { id: "iam" as DemoTab, label: "Checkbox RBAC & ABAC", group: "iam" },
          { id: "console" as DemoTab, label: "Guarded Console", group: "iam" },
          { id: "yaml" as DemoTab, label: "10-Line YAML", group: "sys" },
          { id: "pat" as DemoTab, label: "Scoped PAT & Sync", group: "iam" },
          { id: "editions" as DemoTab, label: "Editions & Overrides", group: "sys" },
        ],
        sidebarGroups: { core: "Delivery", iam: "Security & IAM", sys: "Config & Tiers" },
        workflowKicker: "OPERATIONAL WORKFLOW",
        workflowTitle: "Designed around real operational workflows",
        workflowSub: "No decorative fluff. Every screen focuses on high-signal actions: frozen digests, per-target diffs, independent approvals, surgical rollback, and immutable audit trails.",
        workflows: [
          { num: "01", title: "Immutable Materials & Per-Target Diff", desc: "Pin OCI sha256 digests and YAML configs, inspect exact per-target diffs, and freeze planDigest before approval so nothing mutates mid-flight." },
          { num: "02", title: "No Self-Approval & Surgical Rollback", desc: "Enforce distinct approvers on production targets. Roll back only the failed target (e.g. T-PROD-A) without touching healthy clusters." },
          { num: "03", title: "Epoch-Cached Casbin & True ABAC", desc: "Per-workspace cached Casbin enforcers eliminate per-request DB reloads. Inherit nested groups and enforce attribute rules where explicit deny always wins." },
          { num: "04", title: "Guarded Audited Console", desc: "Built-in command guardrails block rm -rf /, mkfs, dd if=, and DROP DATABASE while persisting every input and output to an immutable transcript." },
          { num: "05", title: "Scoped PATs & Enterprise Directory Sync", desc: "Mint show-once opd_pat_ tokens (SHA-256 stored) bound to explicit actions and target scopes, plus dry-run LDAP/SAML/Feishu/DingTalk group sync." },
          { num: "06", title: "10-Line Declarative Config & Dual-DB Core", desc: "Declare edition: personal | team | enterprise to auto-expand canonical plugins with extra/disable overrides across SQLite and PostgreSQL 16." },
        ],
        tiersKicker: "EDITIONS",
        tiersTitle: "One unified binary, three clean tiers",
        tiersSub: "Switch between Personal, Team, and Enterprise live without recompiling, with per-workspace edition overrides and 3-state feature switches.",
        tiers: [
          {
            id: "personal",
            name: "Personal",
            meta: "SQLite WAL · local profile",
            desc: "Zero external dependencies. Core catalog, immutable materials, Sandbox/Docker/Systemd/PM2 deployers, and lightweight CI.",
            items: ["15 core plugins (auto-expanded declaratively)", "One-time local pairing & 127.0.0.1 boundary", "Per-target diff preview & surgical rollback", "Upgrade to Team or Enterprise live anytime"],
            cmd: "./opsdock start --config configs/editions/personal.yaml",
          },
          {
            id: "team",
            name: "Team",
            meta: "PostgreSQL 16 · server profile",
            featured: true,
            desc: "Multi-replica collaboration: multi-stage approvals, masked SQL workbench, visual RBAC/ABAC, and guarded audited console.",
            items: ["Everything in Personal + Feishu/DingTalk OA approvals", "Checkbox RBAC, nested groups, ABAC & scoped PATs", "Read-only masked SQL workbench & dual-approval tickets", "DORA metrics, release trains, canary routes & audited console"],
            cmd: "./opsdock start --config configs/editions/team.yaml",
          },
          {
            id: "enterprise",
            name: "Enterprise",
            meta: "PostgreSQL 16 HA · multi-tenant",
            desc: "Full organizational governance: workspace edition overrides, read-only cloud FinOps, edge self-healing, IaC/DR, and audited exports.",
            items: ["Everything in Team + workspace-scoped edition overrides", "Read-only cloud FinOps, SigV4 S3 & IAM dry-run", "Offline edge sync, circuit-breaker self-heal, IaC & DR drills", "SLO error budgets, MQ DLQ replay, GitOps & SHA-256 export"],
            cmd: "./opsdock start --config configs/editions/enterprise.yaml",
          },
        ],
        proof: [
          { val: "100%", lbl: "Appendix A operational coverage" },
          { val: "34", lbl: "Zero-side-effect contract plugins" },
          { val: "SQLite + PG16", lbl: "Goose v9 dual-DB migrations" },
          { val: "Web · Desktop · Mobile", lbl: "Unified OpenAPI SDK clients" },
        ],
        installKicker: "QUICK START",
        installTitle: "Up and running in seconds",
        installSub: "Download native Tauri 2 desktop installers, single-file binaries, or deploy with multi-arch GHCR container images and Helm.",
        installTabs: [
          { id: "desktop" as const, label: "Desktop (Tauri 2)" },
          { id: "binary" as const, label: "Binary" },
          { id: "docker" as const, label: "Docker" },
          { id: "helm" as const, label: "Kubernetes Helm" },
        ],
        installSnippets: {
          desktop: `# Download native Tauri 2 installers (embedded Go sidecar) from v1.1.0:
# • macOS (Apple Silicon): opsdock-desktop-v1.1.0-darwin-arm64.tar.gz
# • Linux (amd64):         opsdock-desktop-v1.1.0-linux-amd64.deb
# • Windows (x64):         opsdock-desktop-v1.1.0-windows-amd64-setup.exe
open https://github.com/qymlxin/OpsDock/releases/tag/v1.1.0`,
          binary: `# Start Enterprise with 15-line declarative YAML (auto-expands all 34 plugins)
./opsdock start --config configs/editions/enterprise.yaml

# Inspect effective feature manifest
./opsdock edition show --config configs/editions/enterprise.yaml`,
          docker: `docker pull ghcr.io/qymlxin/opsdock:v1.1.0
docker run -d --name opsdock -p 8080:8080 \\
  -v opsdock-data:/data \\
  ghcr.io/qymlxin/opsdock:v1.1.0`,
          helm: `helm upgrade --install opsdock ./deploy/helm/opsdock \\
  --namespace opsdock --create-namespace \\
  --set image.tag=v1.1.0 \\
  --set replicaCount=2`,
        },
        portals: [
          { title: "5-Minute Quick Start", desc: "Install, pair your instance, seed interactive demo data, and execute your first diffed release.", link: "/guide/quick-start" },
          { title: "Enterprise IAM & Console", desc: "Checkbox role matrix, nested groups, explicit-deny ABAC, scoped PATs, and directory sync.", link: "/guide/rbac-console" },
          { title: "Production Operations", desc: "PostgreSQL 16 HA clusters, OIDC auth, in-place upgrades, rollback, and security checklist.", link: "/operations/deployment" },
          { title: "Architecture & Plugin SDK", desc: "Kernel dependency boundaries, zero-init plugin contracts, and OpenAPI 3.1.1 codegen.", link: "/developer/architecture" },
        ],
        copyLabel: "Copy",
        copiedLabel: "Copied",
      }
);
</script>

<template>
  <div class="od-home-root">
    <!-- 1. Centered Editorial Hero + Interactive Realistic OpsDock Window -->
    <section class="od-hero">
      <div class="od-container">
        <a
          class="od-release-pill"
          :href="withBase(isZh ? '/zh/changelog' : '/changelog')"
        >
          <span class="od-release-tag">{{ copy.releaseTag }}</span>
          <span>{{ copy.releaseText }} →</span>
        </a>

        <h1 class="od-hero-title">{{ copy.title }}</h1>
        <p class="od-hero-sub">{{ copy.sub }}</p>

        <div class="od-cta-row">
          <a
            class="od-btn-primary"
            href="https://github.com/qymlxin/OpsDock/releases/tag/v1.1.0"
            target="_blank"
            rel="noreferrer"
          >
            {{ copy.ctaDownload }}
          </a>
          <a
            class="od-btn-secondary"
            :href="withBase(isZh ? '/zh/guide/quick-start' : '/guide/quick-start')"
          >
            {{ copy.ctaDocs }}
          </a>
        </div>
        <div class="od-cta-meta">{{ copy.ctaMeta }}</div>

        <div class="od-formula">
          <strong>OpsDock</strong>
          <span>=</span>
          <template v-for="(item, idx) in copy.formula" :key="item">
            <span class="od-formula-item">{{ item }}</span>
            <span v-if="idx < copy.formula.length - 1">+</span>
          </template>
        </div>

        <!-- Centered Pill Switcher (Orca / Dimo signature) -->
        <div>
          <div class="od-pill-tabs" role="tablist">
            <button
              v-for="tab in copy.demoTabs"
              :key="tab.id"
              type="button"
              role="tab"
              :aria-selected="activeDemo === tab.id"
              class="od-pill-tab"
              :class="{ active: activeDemo === tab.id }"
              @click="activeDemo = tab.id"
            >
              {{ tab.label }}
            </button>
          </div>
        </div>

        <!-- Realistic Full-Width OpsDock Application Window -->
        <div class="od-app-win">
          <div class="od-win-bar">
            <div class="od-win-dots"><span></span><span></span><span></span></div>
            <div style="font-family: var(--vp-font-family-mono); color: var(--od-muted); font-size: 11.5px;">
              opsdock-enterprise · workspace: prod-fin · Goose v9
            </div>
            <span class="od-tag"><span class="od-dot od-dot-ok"></span>Healthy · 34 plugins</span>
          </div>

          <div class="od-win-body">
            <aside class="od-win-side">
              <div>
                <div class="od-win-side-lbl">{{ copy.sidebarGroups.core }}</div>
                <button
                  v-for="t in copy.demoTabs.filter((x) => x.group === 'core')"
                  :key="t.id"
                  type="button"
                  class="od-win-nav-item"
                  :class="{ active: activeDemo === t.id }"
                  @click="activeDemo = t.id"
                >
                  <span>{{ t.label }}</span>
                </button>
              </div>
              <div>
                <div class="od-win-side-lbl">{{ copy.sidebarGroups.iam }}</div>
                <button
                  v-for="t in copy.demoTabs.filter((x) => x.group === 'iam')"
                  :key="t.id"
                  type="button"
                  class="od-win-nav-item"
                  :class="{ active: activeDemo === t.id }"
                  @click="activeDemo = t.id"
                >
                  <span>{{ t.label }}</span>
                </button>
              </div>
              <div>
                <div class="od-win-side-lbl">{{ copy.sidebarGroups.sys }}</div>
                <button
                  v-for="t in copy.demoTabs.filter((x) => x.group === 'sys')"
                  :key="t.id"
                  type="button"
                  class="od-win-nav-item"
                  :class="{ active: activeDemo === t.id }"
                  @click="activeDemo = t.id"
                >
                  <span>{{ t.label }}</span>
                </button>
              </div>
            </aside>

            <!-- Pane 1: Release Diff & Surgical Rollback -->
            <div v-if="activeDemo === 'diff'" class="od-win-main">
              <div class="od-win-prod">
                <span>{{ isZh ? "生产目标已激活：T-PROD-A (Kubernetes · cn-east)" : "Production Target Active: T-PROD-A (Kubernetes · cn-east)" }}</span>
                <span style="font-family: var(--vp-font-family-mono);">planDigest: sha256:9f3a…4c21 (frozen)</span>
              </div>
              <div class="od-win-card">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
                  <strong style="font-size:13.5px;">{{ isZh ? "双目标发布计划 · order-api" : "Dual-Target Release Plan · order-api" }}</strong>
                  <div style="display:flex;gap:6px;align-items:center;">
                    <span class="od-tag">{{ isZh ? "单目标精准回退就绪" : "Single-Target Rollback Ready" }}</span>
                    <span class="od-tag" style="background:var(--od-cta-bg);color:var(--od-cta-fg);border-color:var(--od-cta-bg);">{{ isZh ? "提交独立审批" : "Submit Approval" }}</span>
                  </div>
                </div>
                <pre class="od-code-panel"><span class="od-dot od-dot-ok"></span>T-STG-A  (staging · canary 10% → 100%)
  - image: ghcr.io/acme/order-api@sha256:41a0...991b
  + image: ghcr.io/acme/order-api@sha256:88f2...c301
  + config: replicas=3, timeoutMs=1500

<span class="od-dot od-dot-warn"></span>T-PROD-A (production · requires 2 distinct approvers · no self-approval)
  changedRoles: [app-image, config-yaml] · irreversible: none</pre>
              </div>
            </div>

            <!-- Pane 2: Checkbox RBAC & ABAC -->
            <div v-else-if="activeDemo === 'iam'" class="od-win-main">
              <div class="od-win-card">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
                  <strong style="font-size:13.5px;">{{ isZh ? "分组复选框角色矩阵 · 嵌套组 + ABAC 属性验算" : "Checkbox Role Matrix · Nested Groups + ABAC Evaluation" }}</strong>
                  <span class="od-tag"><span class="od-dot od-dot-ok"></span>Casbin Cache: 99.4% HIT · epoch 42</span>
                </div>
                <pre class="od-code-panel">Role: staging_sre   [✓ catalog.read  ✓ target.read  ✓ release.preview  ✓ release.submit]
Hierarchy:          alice → pay-team → eng-dept (recursive inheritance)

<span class="od-dot od-dot-ok"></span>ALLOW  alice · release.submit · T-STG-A  (env=staging, via group:eng-dept)
<span class="od-dot od-dot-err"></span>DENY   alice · release.submit · T-PROD-A (ABAC explicit deny: env=prod &amp;&amp; isProduction=true)</pre>
              </div>
            </div>

            <!-- Pane 3: Guarded Audited Console -->
            <div v-else-if="activeDemo === 'console'" class="od-win-main">
              <div class="od-win-prod">
                <span>{{ isZh ? "安全护栏已启用：实时阻断 rm -rf /、mkfs、dd if=、DROP DATABASE 并永久写入审计录屏" : "Guardrail Active: Blocks rm -rf /, mkfs, dd if=, DROP DATABASE & logs to immutable transcript" }}</span>
              </div>
              <div class="od-win-card">
                <strong style="font-size:13.5px;">{{ isZh ? "受控审计会话 · cs-94ab12 (T-PROD-A)" : "Audited Console Session · cs-94ab12 (T-PROD-A)" }}</strong>
                <pre class="od-code-panel">$ status --service order-api
<span class="od-dot od-dot-ok"></span>[OK] target=T-PROD-A env=prod deployer=k8s rev=14 · audited_seq=1

$ rm -rf /
<span class="od-dot od-dot-err"></span>[BLOCKED_DANGEROUS_COMMAND] matched safety guardrail: recursive root deletion — recorded in audit log</pre>
              </div>
            </div>

            <!-- Pane 4: 10-Line Declarative YAML -->
            <div v-else-if="activeDemo === 'yaml'" class="od-win-main">
              <div class="od-win-card">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
                  <strong style="font-size:13.5px;">{{ isZh ? "10 行声明式配置（告别 34 行插件清单）" : "10-Line Declarative YAML (Zero 34-Plugin Boilerplate)" }}</strong>
                  <span class="od-tag"><span class="od-dot od-dot-ok"></span>Auto-expanded 33/34 plugins</span>
                </div>
                <pre class="od-code-panel">schemaVersion: 1
profile: server
edition: enterprise      # Auto-expands canonical plugins (omits approval.sandbox in server)
storage:
  driver: postgres
  dsnRef: "env:OPSDOCK_PG_DSN"
identity:
  provider: oidc
plugins:
  disable: ["deploy.pm2"] # Concise incremental opt-out</pre>
              </div>
            </div>

            <!-- Pane 5: Scoped PAT & Directory Sync -->
            <div v-else-if="activeDemo === 'pat'" class="od-win-main">
              <div class="od-win-card">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
                  <strong style="font-size:13.5px;">{{ isZh ? "作用域 PAT 令牌与企业目录同步" : "Scoped PAT Tokens & Directory Sync" }}</strong>
                  <span class="od-tag">SHA-256 Only · Instant 401 Revoke</span>
                </div>
                <pre class="od-code-panel">Minted PAT (shown once): opd_pat_9f8a2b1c4e7d...
  actions: [catalog.read, release.submit]   targetScope: T-STG-*   ttl: 30d

LDAP Dry-Run Diff (POST /api/v1/iam/directory-sync/preview):
  + group:sre-team (cn=sre-team,ou=eng) → role:operator (target=*)
  + member:charlie, diana → join group:sre-team</pre>
              </div>
            </div>

            <!-- Pane 6: Tiered Editions & Workspace Overrides -->
            <div v-else class="od-win-main">
              <div class="od-win-card">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
                  <strong style="font-size:13.5px;">{{ isZh ? "运行期分级切换与多租户工作区覆写" : "Runtime Edition Switchboard & Workspace Overrides" }}</strong>
                  <span class="od-tag"><span class="od-dot od-dot-ok"></span>100 / 100 READY</span>
                </div>
                <pre class="od-code-panel">Global Edition:        enterprise (rev 3) · 24/24 features active
Workspace Overrides:
  • prod-fin     → enterprise  (maxTargets=500, maxUsers=200)
  • sandbox-dev  → team        (maxTargets=50,  maxUsers=25)
Feature Override:
  • db.workbench → enabled     (live synced to /api/v1/capabilities &amp; 503 guard)</pre>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 2. Quiet Proof Strip -->
    <section style="padding: 0 0 72px;">
      <div class="od-container">
        <div class="od-proof-strip">
          <div v-for="m in copy.proof" :key="m.lbl" class="od-proof-cell">
            <div class="od-proof-val">{{ m.val }}</div>
            <div class="od-proof-lbl">{{ m.lbl }}</div>
          </div>
        </div>
      </div>
    </section>

    <!-- 3. Operational Workflow Chapter -->
    <section class="od-chapter">
      <div class="od-container">
        <div class="od-chapter-head">
          <div class="od-chapter-kicker">{{ copy.workflowKicker }}</div>
          <h2>{{ copy.workflowTitle }}</h2>
          <p>{{ copy.workflowSub }}</p>
        </div>
        <div class="od-grid-3">
          <div v-for="w in copy.workflows" :key="w.num" class="od-feature-box">
            <span class="od-feature-num">{{ w.num }}</span>
            <h3>{{ w.title }}</h3>
            <p>{{ w.desc }}</p>
          </div>
        </div>
      </div>
    </section>

    <!-- 4. Tiered Editions Chapter -->
    <section class="od-chapter">
      <div class="od-container">
        <div class="od-chapter-head">
          <div class="od-chapter-kicker">{{ copy.tiersKicker }}</div>
          <h2>{{ copy.tiersTitle }}</h2>
          <p>{{ copy.tiersSub }}</p>
        </div>
        <div class="od-grid-3">
          <div
            v-for="tier in copy.tiers"
            :key="tier.id"
            class="od-tier-card"
            :class="{ featured: tier.featured }"
          >
            <div>
              <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">
                <strong style="font-size:17px;font-weight:600;letter-spacing:-0.015em;">{{ tier.name }}</strong>
                <span class="od-tag">{{ tier.meta }}</span>
              </div>
              <p style="margin:10px 0 0;font-size:13.5px;line-height:1.6;color:var(--od-muted);">{{ tier.desc }}</p>
            </div>
            <ul class="od-tier-list">
              <li v-for="item in tier.items" :key="item">· {{ item }}</li>
            </ul>
            <div class="od-cmd-line">
              <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">{{ tier.cmd }}</span>
              <button type="button" class="od-copy-btn" @click="copyText(tier.id, tier.cmd)">
                {{ copiedKey === tier.id ? copy.copiedLabel : copy.copyLabel }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 5. Quick Start Installer + Docs Portal -->
    <section class="od-chapter">
      <div class="od-container" style="display:grid;gap:48px;">
        <div>
          <div class="od-chapter-head" style="margin-bottom:28px;">
            <div class="od-chapter-kicker">{{ copy.installKicker }}</div>
            <h2>{{ copy.installTitle }}</h2>
            <p>{{ copy.installSub }}</p>
          </div>
          <div style="text-align:center;">
            <div class="od-pill-tabs">
              <button
                v-for="tab in copy.installTabs"
                :key="tab.id"
                type="button"
                class="od-pill-tab"
                :class="{ active: installTab === tab.id }"
                @click="installTab = tab.id"
              >
                {{ tab.label }}
              </button>
            </div>
          </div>
          <div class="od-win-card" style="max-width:820px;margin:0 auto;">
            <div style="display:flex;justify-content:space-between;align-items:center;">
              <span class="od-tag">{{ installTab }}</span>
              <button
                type="button"
                class="od-copy-btn"
                @click="copyText('install-' + installTab, copy.installSnippets[installTab])"
              >
                {{ copiedKey === 'install-' + installTab ? copy.copiedLabel : copy.copyLabel }}
              </button>
            </div>
            <pre class="od-code-panel">{{ copy.installSnippets[installTab] }}</pre>
          </div>
        </div>

        <div class="od-grid-4">
          <a
            v-for="p in copy.portals"
            :key="p.link"
            class="od-portal-link"
            :href="withBase(p.link)"
          >
            <strong style="font-size:14.5px;font-weight:600;">{{ p.title }} →</strong>
            <p>{{ p.desc }}</p>
          </a>
        </div>
      </div>
    </section>
  </div>
</template>
