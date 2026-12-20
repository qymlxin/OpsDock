<script setup lang="ts">
import { computed, ref } from "vue";
import { useData, withBase } from "vitepress";

const { lang } = useData();
const isZh = computed(() => lang.value === "zh-CN");

const activeStage = ref<"diff" | "editions" | "rbac" | "replica">("diff");
const activeInstall = ref<"desktop" | "cli" | "docker" | "helm">("desktop");
const copiedKey = ref("");

async function copyText(key: string, text: string) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    // ignore clipboard restrictions in headless contexts
  }
  copiedKey.value = key;
  setTimeout(() => {
    if (copiedKey.value === key) copiedKey.value = "";
  }, 1800);
}

const copy = computed(() =>
  isZh.value
    ? {
        badge: "v1.0.0 正式版（GA） · 个人版 · 团队版 · 企业版",
        titleA: "一个内核，",
        titleB: "无限可能。",
        subtitle:
          "插件化、本地与服务端同构的企业级运维与发布控制面。个人电脑零外部依赖 SQLite 即开即用，企业集群平滑扩展 PostgreSQL 16 多副本，提供冻结发布摘要、可视化 RBAC 与受控审计护栏。",
        ctaStart: "五分钟快速开始 →",
        ctaStartHref: withBase("/zh/guide/quick-start"),
        ctaDownload: "下载 v1.0.0 正式版",
        ctaDocs: "浏览在线文档",
        ctaDocsHref: withBase("/zh/guide/introduction"),
        stageTabs: [
          { id: "diff", label: "发布差异与回退" },
          { id: "editions", label: "分级与功能开关" },
          { id: "rbac", label: "RBAC 与审计终端" },
          { id: "replica", label: "PG16 多副本" },
        ] as const,
        metrics: [
          { val: "22 MB", lbl: "精简二进制（opsdock_minimal）" },
          { val: "0", lbl: "禁用插件后台副作用与工厂调用" },
          { val: "12 / 12", lbl: "冻结 planDigest 契约向量全通过" },
          { val: "3 档分级", lbl: "个人版 · 团队版 · 企业版动态裁剪" },
          { val: "4 大终端", lbl: "Web · Tauri 2 桌面 · 移动 · CLI" },
        ],
        archTitle: "为高安全、可演进的生产运维而生",
        archSub: "不妥协的架构边界——从单机沙箱到多集群企业治理，共用同一份代码与契约。",
        bento: [
          {
            wide: true,
            tag: "ISOMORPHIC CORE",
            title: "本地零依赖与服务端多副本同构",
            desc: "同一个 Go 二进制支持本机单进程 SQLite WAL（local）与服务端 PostgreSQL 16 按 --roles api,scheduler,worker 独立扩容；通过数据库时钟租约与单调 fencing token 保证故障接管零重复副作用。",
          },
          {
            wide: false,
            tag: "PLUGIN KERNEL",
            title: "零副作用插件微内核",
            desc: "显式工厂 DAG 依赖校验、循环冲突阻断与运行期排空（Drain）；禁用插件恒保持 FactoryCalls == 0、零连接、零后台协程。",
          },
          {
            wide: false,
            tag: "SAFETY FRICTION",
            title: "高危操作防误触与全链路留痕",
            desc: "选中生产目标即亮起 PROD 警示横幅、独立审批禁自批、SQL 敏感列自动 ***MASKED***、受控审计终端实时拦截 rm -rf / 与 DROP DATABASE。",
          },
          {
            wide: true,
            tag: "EDITIONS & RBAC",
            title: "三级动态功能开关与 Casbin 实时权限矩阵",
            desc: "运行期自由切换个人 / 团队 / 企业版，按单功能设置 inherit / enabled / disabled 覆写或热导入 JSON 清单；6 套内置角色与自定义角色绑定实时同步 Casbin，服务端 503/403 权威拦截。",
          },
        ],
        edTitle: "一个二进制，覆盖个人、团队与企业全场景",
        edSub: "通过插件化清单灵活裁剪功能边界，随时按需升降级，零重新编译。",
        tiers: [
          {
            id: "personal",
            name: "个人版 · Personal",
            badge: "零依赖 SQLite",
            featured: false,
            desc: "面向个人开发者与单机运维，零外置数据库，开箱即用核心交付链路。",
            items: [
              "服务目录、目标上下文与不可变物料中心",
              "双目标 Diff 预检、分批发布与单目标回退",
              "Sandbox / Docker / Systemd / PM2 主机部署器",
              "基础主机作业、内置轻量 CI 与新手演示数据",
            ],
            cmd: "opsdock start --config configs/editions/personal.yaml",
          },
          {
            id: "team",
            name: "团队版 · Team",
            badge: "PG16 多副本 + 审批",
            featured: true,
            desc: "面向研发与 SRE 团队协作，内置完整审批流、数据脱敏与可视化权限治理。",
            items: [
              "含个人版全部能力 + 多级会签与钉钉/飞书 OA",
              "Kubernetes 部署、Prometheus/Grafana 健康门禁",
              "SQL 只读脱敏工作台、审批工单与临时授权破窗",
              "DORA 效能、Redis 治理、可视化 RBAC 与审计终端",
            ],
            cmd: "opsdock start --config configs/editions/team.yaml",
          },
          {
            id: "enterprise",
            name: "企业版 · Enterprise",
            badge: "附录 A 100% 全生态",
            featured: false,
            desc: "面向多云、边缘与强合规企业组织，提供完整平台工程与合规审计闭环。",
            items: [
              "含团队版全部能力 + 多云 FinOps 与 SigV4 S3",
              "边缘离线发布、自愈熔断转人工、IaC 与跨区容灾",
              "SLO 错误预算限流、事故复盘与 Kafka/RabbitMQ 重放",
              "Nacos/ArgoCD GitOps、OS 补丁、配额与带痕审计导出",
            ],
            cmd: "opsdock start --config configs/editions/enterprise.yaml",
          },
        ],
        installTitle: "三分钟部署上线",
        installSub: "选择桌面客户端、跨平台二进制、GHCR 多架构容器或 Kubernetes Helm Chart。",
        installTabs: [
          { id: "desktop", label: "桌面客户端 (macOS / Linux / Win)" },
          { id: "cli", label: "单文件 CLI 二进制" },
          { id: "docker", label: "Docker / GHCR" },
          { id: "helm", label: "Kubernetes Helm" },
        ] as const,
        installCmds: {
          desktop: `# 从 GitHub Releases v1.0.0 下载原生 Tauri 2 桌面安装包（内置 Go Sidecar）：
# • macOS arm64:  opsdock-desktop-v1.0.0-darwin-arm64.tar.gz
# • Linux amd64:  opsdock-desktop-v1.0.0-linux-amd64.deb
# • Windows x64:  opsdock-desktop-v1.0.0-windows-amd64-setup.exe
open https://github.com/qymlxin/OpsDock/releases/tag/v1.0.0`,
          cli: `# 验证配置并启动个人版 / 企业版控制面
./opsdock edition show --config configs/editions/enterprise.yaml
./opsdock start --config configs/editions/enterprise.yaml --listen 127.0.0.1:8080`,
          docker: `# 拉取官方多架构镜像（linux/amd64 + linux/arm64）并一键启动
docker pull ghcr.io/qymlxin/opsdock:v1.0.0
docker compose -f deploy/docker-compose.prod.yml up -d`,
          helm: `# 部署至 Kubernetes 集群（PostgreSQL 16 多副本 api / scheduler / worker）
helm upgrade --install opsdock ./deploy/helm/opsdock \\
  --namespace opsdock --create-namespace \\
  --set image.tag=v1.0.0`,
        },
        portalTitle: "企业级在线指南与开发者文档",
        portalSub: "覆盖从上手使用、生产部署、安全合规到插件二次开发与 OpenAPI 契约的全套文档。",
        portals: [
          {
            tag: "USER GUIDE",
            title: "使用指南与分级手册",
            desc: "五分钟上手、个人/团队/企业开关配置、不可变发布回退、可视化 RBAC 与审计终端。",
            href: withBase("/zh/guide/introduction"),
          },
          {
            tag: "OPERATIONS",
            title: "生产部署与灾备运维",
            desc: "PG16 多副本扩容、Docker/Helm 部署、原地升级回滚、recovery_mode 恢复与安全自检清单。",
            href: withBase("/zh/operations/deployment"),
          },
          {
            tag: "ARCHITECTURE",
            title: "系统架构与插件 SDK",
            desc: "微内核边界红线、零副作用插件工厂开发、双存储同构与新增连接器零内核改动规范。",
            href: withBase("/zh/developer/architecture"),
          },
          {
            tag: "API & STANDARDS",
            title: "OpenAPI、SDK 与版本规范",
            desc: "OpenAPI 3.1.1 契约生成、@opsdock/sdk 使用、SemVer 2.0.0 规则与 UI 原型先行流程。",
            href: withBase("/zh/developer/api-sdk"),
          },
        ],
        copyLabel: "复制",
        copiedLabel: "已复制",
      }
    : {
        badge: "v1.0.0 General Availability · Personal · Team · Enterprise",
        titleA: "One Core.",
        titleB: "Endless Possibilities.",
        subtitle:
          "A plugin-driven, local-to-cluster isomorphic operations & release control plane. Start zero-dependency on one laptop with SQLite or scale multi-replica PostgreSQL 16 across enterprises—with frozen plan digests, visual RBAC, and audited guardrails.",
        ctaStart: "Quick Start Guide →",
        ctaStartHref: withBase("/guide/quick-start"),
        ctaDownload: "Download v1.0.0",
        ctaDocs: "Explore Docs",
        ctaDocsHref: withBase("/guide/introduction"),
        stageTabs: [
          { id: "diff", label: "Release Diff" },
          { id: "editions", label: "Tiered Editions" },
          { id: "rbac", label: "RBAC Console" },
          { id: "replica", label: "PG16 Cluster" },
        ] as const,
        metrics: [
          { val: "22 MB", lbl: "Minimal Binary (opsdock_minimal)" },
          { val: "0", lbl: "Disabled Plugin Side-Effects" },
          { val: "12 / 12", lbl: "Frozen Digest Contract Vectors" },
          { val: "3 Tiers", lbl: "Personal · Team · Enterprise" },
          { val: "4 Clients", lbl: "Web · Tauri 2 · Mobile · CLI" },
        ],
        archTitle: "Engineered for Safe, Scalable Operations",
        archSub: "Zero architectural compromises—one unified codebase from a laptop sandbox to multi-cluster production.",
        bento: [
          {
            wide: true,
            tag: "ISOMORPHIC CORE",
            title: "Local-to-Cluster Isomorphism",
            desc: "One Go binary powers zero-dependency SQLite WAL (local) and independently scaled --roles api,scheduler,worker PostgreSQL 16 clusters—enforcing DB clock leases and monotonic fencing tokens for zero duplicate side-effects.",
          },
          {
            wide: false,
            tag: "PLUGIN KERNEL",
            title: "Zero-Side-Effect Plugin Kernel",
            desc: "Explicit factory DAG registration, cycle detection, and live Drain. Disabled plugins keep FactoryCalls == 0, zero network connections, and zero goroutines.",
          },
          {
            wide: false,
            tag: "SAFETY FRICTION",
            title: "Defense-in-Depth Safety Friction",
            desc: "High-contrast PROD context banners, immutable planDigest approvals blocking self-approval, automatic ***MASKED*** SQL cells, and an Audited Console blocking rm -rf / and DROP DATABASE.",
          },
          {
            wide: true,
            tag: "EDITIONS & RBAC",
            title: "Dynamic Feature Switchboard & Live Casbin RBAC",
            desc: "Switch between Personal, Team, and Enterprise editions at runtime, override any feature (inherit / enabled / disabled) or hot-apply JSON manifests, and sync 6+ RBAC roles straight into Casbin with authoritative server 503/403 gating.",
          },
        ],
        edTitle: "One Binary. Three Flexible Editions.",
        edSub: "Tailor capabilities cleanly across Personal, Team, and Enterprise—update manifests live without recompiling.",
        tiers: [
          {
            id: "personal",
            name: "Personal Edition",
            badge: "Zero-Dep SQLite",
            featured: false,
            desc: "Built for solo engineers & single-host operations with zero external database dependencies.",
            items: [
              "Service Catalog, Target Context & Immutable Materials",
              "Per-target Diff preview, phased rollout & rollback",
              "Sandbox, Docker, Systemd & PM2 host deployers",
              "Host jobs, built-in CI & 1-click Demo Seeder",
            ],
            cmd: "opsdock start --config configs/editions/personal.yaml",
          },
          {
            id: "team",
            name: "Team Edition",
            badge: "PG16 + Approvals",
            featured: true,
            desc: "Built for multi-engineer & SRE teams requiring approvals, masked data access & visual RBAC.",
            items: [
              "Everything in Personal + Multi-stage & Feishu/DingTalk OA",
              "Kubernetes deployer & Prometheus/Grafana health gates",
              "Masked SQL Workbench, DML tickets & Temp Grants",
              "DORA Insights, Redis, Visual RBAC & Audited Console",
            ],
            cmd: "opsdock start --config configs/editions/team.yaml",
          },
          {
            id: "enterprise",
            name: "Enterprise Edition",
            badge: "100% Appendix A",
            featured: false,
            desc: "Built for multi-cloud, edge & regulated enterprises needing complete compliance & resilience.",
            items: [
              "Everything in Team + Multi-Cloud FinOps & SigV4 S3",
              "Offline Edge rollouts, circuit-breaker Self-Heal, IaC & DR",
              "SLO Error Budget release guards, Incidents & MQ replay",
              "Nacos/ArgoCD GitOps, OS Patching, Quotas & Audited Export",
            ],
            cmd: "opsdock start --config configs/editions/enterprise.yaml",
          },
        ],
        installTitle: "Up and Running in Three Minutes",
        installSub: "Choose native Tauri 2 desktop installers, static binaries, multi-arch GHCR images, or Kubernetes Helm.",
        installTabs: [
          { id: "desktop", label: "Desktop App (macOS / Linux / Win)" },
          { id: "cli", label: "Single CLI Binary" },
          { id: "docker", label: "Docker / GHCR" },
          { id: "helm", label: "Kubernetes Helm" },
        ] as const,
        installCmds: {
          desktop: `# Download native Tauri 2 desktop installers (with embedded Go sidecar) from v1.0.0:
# • macOS arm64:  opsdock-desktop-v1.0.0-darwin-arm64.tar.gz
# • Linux amd64:  opsdock-desktop-v1.0.0-linux-amd64.deb
# • Windows x64:  opsdock-desktop-v1.0.0-windows-amd64-setup.exe
open https://github.com/qymlxin/OpsDock/releases/tag/v1.0.0`,
          cli: `# Inspect active tier manifest & start OpsDock locally
./opsdock edition show --config configs/editions/enterprise.yaml
./opsdock start --config configs/editions/enterprise.yaml --listen 127.0.0.1:8080`,
          docker: `# Pull multi-arch GHCR image (linux/amd64 + linux/arm64) & launch production stack
docker pull ghcr.io/qymlxin/opsdock:v1.0.0
docker compose -f deploy/docker-compose.prod.yml up -d`,
          helm: `# Deploy multi-replica control plane onto Kubernetes (PostgreSQL 16)
helm upgrade --install opsdock ./deploy/helm/opsdock \\
  --namespace opsdock --create-namespace \\
  --set image.tag=v1.0.0`,
        },
        portalTitle: "Enterprise Online Guides & Developer Documentation",
        portalSub: "Comprehensive manuals for operators, security architects, and plugin contributors.",
        portals: [
          {
            tag: "USER GUIDE",
            title: "User & Edition Guide",
            desc: "Quick start, Personal/Team/Enterprise switchboard, frozen releases, RBAC & Audited Console.",
            href: withBase("/guide/introduction"),
          },
          {
            tag: "OPERATIONS",
            title: "Production Operations",
            desc: "Multi-replica PG16 scaling, Docker/Helm, in-place upgrades, recovery_mode & security checklist.",
            href: withBase("/operations/deployment"),
          },
          {
            tag: "ARCHITECTURE",
            title: "Architecture & Plugin SDK",
            desc: "Kernel boundaries, zero-side-effect plugin factories, dual-DB parity & extension patterns.",
            href: withBase("/developer/architecture"),
          },
          {
            tag: "API & STANDARDS",
            title: "OpenAPI, SDK & SemVer",
            desc: "OpenAPI 3.1.1 zero-drift codegen, @opsdock/sdk client, SemVer 2.0.0 & Prototype-First gate.",
            href: withBase("/developer/api-sdk"),
          },
        ],
        copyLabel: "Copy",
        copiedLabel: "Copied",
      }
);
</script>

<template>
  <div class="od-home-canvas">
  <div class="od-home-inner">
    <!-- Hero Section -->
    <section class="od-hero-grid">
      <div>
        <span class="od-pill">{{ copy.badge }}</span>
        <h1 class="od-hero-title">
          {{ copy.titleA }}<br />
          <span class="od-hero-grad">{{ copy.titleB }}</span>
        </h1>
        <p class="od-hero-sub">{{ copy.subtitle }}</p>
        <div class="od-cta-row">
          <a class="od-cta-primary" :href="copy.ctaStartHref">{{ copy.ctaStart }}</a>
          <a class="od-cta-secondary" href="https://github.com/qymlxin/OpsDock/releases/tag/v1.0.0" target="_blank" rel="noreferrer">
            {{ copy.ctaDownload }}
          </a>
          <a class="od-cta-secondary" :href="copy.ctaDocsHref">{{ copy.ctaDocs }}</a>
        </div>
      </div>

      <!-- Interactive Control Plane Stage -->
      <div class="od-stage">
        <div class="od-stage-bar">
          <div class="od-stage-dots"><span /><span /><span /></div>
          <div class="od-stage-tabs">
            <button
              v-for="tab in copy.stageTabs"
              :key="tab.id"
              type="button"
              class="od-stage-tab"
              :class="{ active: activeStage === tab.id }"
              @click="activeStage = tab.id"
            >
              {{ tab.label }}
            </button>
          </div>
        </div>

        <div class="od-stage-body">
          <template v-if="activeStage === 'diff'">
            <div style="color:#38bdf8">$ opsdock start --config configs/editions/enterprise.yaml</div>
            <div style="color:#10b981">✓ Goose v8 ready · 34 plugins started · 0 disabled side-effects</div>
            <div class="od-stage-box">
              <div style="color:#f59e0b;font-weight:700">PROD GUARD · T-PROD-A (prod) · planDigest sha256:9f4c...a18b</div>
              <div>app (artifact.oci): oci-00 → <span style="color:#38bdf8">oci-01 (immutable)</span></div>
              <div>config (config.yaml): v8 → <span style="color:#10b981">prod-a-v9 (target override)</span></div>
              <div style="color:#94a3b8;margin-top:4px">approval: countersign 2/2 (self-approval blocked) · rollback: affected-target</div>
            </div>
          </template>

          <template v-else-if="activeStage === 'editions'">
            <div style="color:#38bdf8">$ opsdock edition show --config configs/editions/team.yaml</div>
            <div style="color:#10b981">{ "edition": "team", "featureCount": 21, "enabledPlugins": 29 }</div>
            <div class="od-stage-box">
              <div style="color:#38bdf8;font-weight:700">LIVE SWITCHBOARD · PUT /api/v1/edition/features/cloudops.center/override</div>
              <div>payload: { "state": "enabled", "reason": "finops pilot" }</div>
              <div style="color:#10b981">→ /api/v1/capabilities revision bumped · server 503 gate updated live</div>
              <div style="color:#94a3b8">→ immutable audit record written (actor=owner-1)</div>
            </div>
          </template>

          <template v-else-if="activeStage === 'rbac'">
            <div style="color:#38bdf8">$ POST /api/v1/rbac/check { subject: "alice", targetId: "T-PROD-A", action: "release.submit" }</div>
            <div style="color:#f59e0b">→ DENY · matched scope T-DEMO-A only (live Casbin policy)</div>
            <div class="od-stage-box">
              <div style="color:#38bdf8;font-weight:700">AUDITED CONSOLE · session cs-81a2f0 · target T-DEMO-A</div>
              <div>$ status --service order-api → <span style="color:#10b981">[OK] rev=3 healthy</span></div>
              <div>$ rm -rf / → <span style="color:#f87171">[BLOCKED_DANGEROUS_COMMAND] logged to transcript</span></div>
            </div>
          </template>

          <template v-else>
            <div style="color:#38bdf8">$ opsdock migrate --config configs/server.yaml</div>
            <div style="color:#10b981">✓ PostgreSQL 16 advisory lock acquired · Goose v8 applied</div>
            <div class="od-stage-box">
              <div style="color:#38bdf8;font-weight:700">MULTI-REPLICA TOPOLOGY · 6 OS PROCESSES · 0 DUPLICATES</div>
              <div>api-1, api-2         → stateless Chi v5 + SSE cursor resume</div>
              <div>scheduler-1, 2       → unique trigger guard (1 release emitted)</div>
              <div>worker-1 (SIGKILL)   → worker-2 fencing takeover · external calls == 1</div>
            </div>
          </template>
        </div>
      </div>
    </section>

    <!-- Metrics Strip -->
    <section class="od-metrics">
      <div v-for="m in copy.metrics" :key="m.lbl" class="od-metric-card">
        <div class="od-metric-val">{{ m.val }}</div>
        <div class="od-metric-lbl">{{ m.lbl }}</div>
      </div>
    </section>

    <!-- Bento Architecture Grid -->
    <section style="display:grid;gap:20px">
      <div class="od-sec-head">
        <div>
          <h2>{{ copy.archTitle }}</h2>
          <p>{{ copy.archSub }}</p>
        </div>
        <span class="od-pill">OpenAPI 3.1.1 · Zero Drift</span>
      </div>
      <div class="od-bento">
        <div v-for="card in copy.bento" :key="card.title" class="od-bento-card" :class="{ wide: card.wide }">
          <span class="od-bento-tag">{{ card.tag }}</span>
          <h3>{{ card.title }}</h3>
          <p>{{ card.desc }}</p>
        </div>
      </div>
    </section>

    <!-- 3-Tier Editions -->
    <section style="display:grid;gap:20px">
      <div class="od-sec-head">
        <div>
          <h2>{{ copy.edTitle }}</h2>
          <p>{{ copy.edSub }}</p>
        </div>
      </div>
      <div class="od-tiers">
        <div v-for="tier in copy.tiers" :key="tier.id" class="od-tier-card" :class="{ featured: tier.featured }">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
            <strong style="font-size:17px">{{ tier.name }}</strong>
            <span class="od-pill">{{ tier.badge }}</span>
          </div>
          <p style="margin:0;color:var(--od-site-muted);font-size:13.5px">{{ tier.desc }}</p>
          <ul class="od-tier-list">
            <li v-for="item in tier.items" :key="item">✓ {{ item }}</li>
          </ul>
          <div class="od-cmd-box">
            <span style="overflow-x:auto;white-space:nowrap">{{ tier.cmd }}</span>
            <button type="button" class="od-copy-btn" @click="copyText(tier.id, tier.cmd)">
              {{ copiedKey === tier.id ? copy.copiedLabel : copy.copyLabel }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- Tabbed Quick Install -->
    <section style="display:grid;gap:20px">
      <div class="od-sec-head">
        <div>
          <h2>{{ copy.installTitle }}</h2>
          <p>{{ copy.installSub }}</p>
        </div>
      </div>
      <div class="od-install-card">
        <div class="od-stage-bar">
          <div class="od-stage-tabs">
            <button
              v-for="tab in copy.installTabs"
              :key="tab.id"
              type="button"
              class="od-stage-tab"
              :class="{ active: activeInstall === tab.id }"
              @click="activeInstall = tab.id"
            >
              {{ tab.label }}
            </button>
          </div>
          <button type="button" class="od-copy-btn" @click="copyText('install', copy.installCmds[activeInstall])">
            {{ copiedKey === 'install' ? copy.copiedLabel : copy.copyLabel }}
          </button>
        </div>
        <pre style="margin:0;padding:18px;background:var(--od-site-code-bg);color:#e2e8f0;font-family:var(--vp-font-family-mono);font-size:12.5px;overflow-x:auto;line-height:1.65">{{ copy.installCmds[activeInstall] }}</pre>
      </div>
    </section>

    <!-- Documentation Portal Hub -->
    <section style="display:grid;gap:20px">
      <div class="od-sec-head">
        <div>
          <h2>{{ copy.portalTitle }}</h2>
          <p>{{ copy.portalSub }}</p>
        </div>
      </div>
      <div class="od-portal-grid">
        <a v-for="p in copy.portals" :key="p.title" :href="p.href" class="od-portal-card">
          <span class="od-bento-tag">{{ p.tag }}</span>
          <strong style="font-size:15.5px">{{ p.title }}</strong>
          <p>{{ p.desc }}</p>
        </a>
      </div>
    </section>
  </div>
</div>
</template>
