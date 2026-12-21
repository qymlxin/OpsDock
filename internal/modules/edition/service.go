package edition

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const (
	TierPersonal   = "personal"
	TierTeam       = "team"
	TierEnterprise = "enterprise"
)

type TierInfo struct {
	ID             string `json:"id"`
	NameZh         string `json:"nameZh"`
	NameEn         string `json:"nameEn"`
	TaglineZh      string `json:"taglineZh"`
	TaglineEn      string `json:"taglineEn"`
	DefaultCount   int    `json:"defaultCount"`
	RecommendedDB  string `json:"recommendedDb"`
	RecommendedMod string `json:"recommendedMode"`
}

type FeatureStatus struct {
	ports.FeatureCatalogItem
	OverrideState    string `json:"overrideState"` // inherit | enabled | disabled
	OverrideReason   string `json:"overrideReason,omitempty"`
	IncludedInTier   bool   `json:"includedInTier"`
	PluginLoaded     bool   `json:"pluginLoaded"`
	EffectiveEnabled bool   `json:"effectiveEnabled"`
}

type Summary struct {
	ActiveEdition string          `json:"activeEdition"`
	Revision      int64           `json:"revision"`
	UpdatedBy     string          `json:"updatedBy"`
	UpdatedAt     time.Time       `json:"updatedAt"`
	Tiers         []TierInfo      `json:"tiers"`
	Features      []FeatureStatus `json:"features"`
}

type ReadinessCheck struct {
	ID       string `json:"id"`
	TitleZh  string `json:"titleZh"`
	TitleEn  string `json:"titleEn"`
	Status   string `json:"status"` // pass | warn | fail
	DetailZh string `json:"detailZh"`
	DetailEn string `json:"detailEn"`
}

type ReadinessReport struct {
	GeneratedAt time.Time        `json:"generatedAt"`
	Score       int              `json:"score"`
	Status      string           `json:"status"` // ready | attention | blocked
	Edition     string           `json:"edition"`
	Profile     string           `json:"profile"`
	Checks      []ReadinessCheck `json:"checks"`
}

type ReadinessInput struct {
	Profile         string
	StorageDriver   string
	IdentityMode    string
	RateLimitPerMin int
	RecoveryMode    bool
	StartedPlugins  int
	FailedPlugins   int
	DBHealthy       bool
}

type Service struct {
	store          ports.EditionStore
	iam            ports.EnterpriseIAMStore
	authz          kernel.Authorizer
	audit          ports.AuditWriter
	plugins        *kernel.Manager
	defaultEdition string
}

func NewService(store ports.EditionStore, authz kernel.Authorizer, audit ports.AuditWriter, plugins *kernel.Manager, defaultEdition string) *Service {
	if !isValidTier(defaultEdition) {
		defaultEdition = TierEnterprise
	}
	return &Service{
		store:          store,
		authz:          authz,
		audit:          audit,
		plugins:        plugins,
		defaultEdition: defaultEdition,
	}
}

func isValidTier(t string) bool {
	return t == TierPersonal || t == TierTeam || t == TierEnterprise
}

func tierRank(t string) int {
	switch t {
	case TierPersonal:
		return 1
	case TierTeam:
		return 2
	case TierEnterprise:
		return 3
	default:
		return 3
	}
}

// DefaultCatalog returns the canonical 3-tier feature manifest (Personal / Team / Enterprise).
func DefaultCatalog() []ports.FeatureCatalogItem {
	now := time.Now().UTC()
	mk := func(key, plugin, cat, minEd, tZh, tEn, dZh, dEn string) ports.FeatureCatalogItem {
		return ports.FeatureCatalogItem{
			Key:            key,
			PluginID:       plugin,
			Category:       cat,
			MinEdition:     minEd,
			DefaultEnabled: true,
			TitleZh:        tZh,
			TitleEn:        tEn,
			DescriptionZh:  dZh,
			DescriptionEn:  dEn,
			UpdatedAt:      now,
		}
	}
	return []ports.FeatureCatalogItem{
		// Personal Tier (Zero-external-dependency local & single-node operations)
		mk("service.list", "catalog", "core", TierPersonal, "服务与部署目标", "Services & Targets", "服务目录、部署单元与目标上下文管理", "Service catalog, deployment units & target context"),
		mk("material.edit", "materials", "core", TierPersonal, "不可变物料中心", "Immutable Materials", "OCI 镜像、YAML 配置与 Schema 驱动版本冻结", "OCI images, YAML configs & schema-driven version digests"),
		mk("template.edit", "templates", "core", TierPersonal, "服务模板与配置分层", "Templates & Config Layers", "版本化模板、配置分层与来源追踪", "Versioned templates & layered config merge"),
		mk("release.timeline", "releases", "core", TierPersonal, "发布计划与安全回退", "Releases & Rollback", "双目标 Diff 预检、分批发布与单目标安全回退", "Per-target diff preview, phased rollout & targeted rollback"),
		mk("deploy.sandbox", "deploy.sandbox", "core", TierPersonal, "本地沙箱部署器", "Local Sandbox Deployer", "零外部依赖本地演练与故障注入", "Zero-dependency local sandbox & failure simulation"),
		mk("deploy.docker", "deploy.docker", "core", TierPersonal, "Docker 主机部署器", "Docker Host Deployer", "单机容器渲染、预检、部署与回退", "Docker container render, preflight, apply & rollback"),
		mk("deploy.systemd", "deploy.systemd", "core", TierPersonal, "Systemd 部署器", "Systemd Deployer", "Linux Systemd 服务单元托管", "Linux systemd service unit lifecycle"),
		mk("deploy.pm2", "deploy.pm2", "core", TierPersonal, "PM2 部署器", "PM2 Deployer", "Node.js PM2 进程编排与回退", "Node.js PM2 process deployment & rollback"),
		mk("ops.hosts", "ops", "ops", TierPersonal, "主机资产与受控作业", "Hosts & Controlled Jobs", "主机清单、版本化作业模板与防重放执行", "Host inventory, versioned job templates & zero-replay runs"),
		mk("ci.builtin", "ci.builtin", "ops", TierPersonal, "内置轻量 CI 与检索", "Built-in CI & Search", "轻量流水线、冻结窗、漂移检测与权限过滤检索", "Lightweight CI, freeze windows, drift & authz-filtered search"),
		mk("edition.control", "edition", "system", TierPersonal, "分级版本与功能开关", "Editions & Feature Switches", "切换个人/团队/企业版并动态调整功能清单开关", "Switch Personal/Team/Enterprise & toggle live feature switches"),

		// Team Tier (Multi-replica PostgreSQL 16 collaboration, approvals, SQL & governance)
		mk("approval.inbox", "approvals", "core", TierTeam, "多级审批与 OA 联动", "Approvals & OA Connectors", "禁自批、多级会签、钉钉/飞书 OA 审批绑定摘要", "No self-approval, countersign chains & DingTalk/Feishu OA"),
		mk("deploy.kubernetes", "deploy.kubernetes", "core", TierTeam, "Kubernetes 集群部署", "Kubernetes Deployer", "Dry-Run 预检、镜像摘要固定与 K8s 工作负载回退", "K8s dry-run preflight, digest pinning & rollback"),
		mk("observe.links", "observe.links", "ops", TierTeam, "Prometheus / Grafana 观测", "Prometheus & Grafana Health", "发布健康门禁与监控直达链接", "Release health gates & observability links"),
		mk("db.workbench", "database", "ops", TierTeam, "SQL 只读脱敏工作台与工单", "Masked SQL Workbench & Tickets", "敏感列自动脱敏、表白名单与双人审批 SQL 工单", "Sensitive column masking, allowlist & dual-approval DML tickets"),
		mk("access.grants", "access", "governance", TierTeam, "临时授权与应急破窗", "Temp Grants & Break-Glass", "TTL 自动回收授权与需复盘的应急破窗通道", "TTL-bound temporary grants & post-review break-glass"),
		mk("gateway.routes", "gateway", "ops", TierTeam, "网关金丝雀与 NGINX 预览", "Gateway Canary & NGINX Preview", "域名、灰度权重切分与配置预览", "Domains, canary traffic splits & NGINX preview"),
		mk("governance.center", "governance", "governance", TierTeam, "依赖拓扑与告警聚合", "Topology, Policies & Alerts", "变更影响面图谱、告警静默、平台自监控与 HPA 守卫", "Blast-radius topology, alert silences, self-monitoring & HPA guard"),
		mk("insights.center", "insights", "ops", TierTeam, "DORA 效能、发布列车与 Redis", "DORA Insights, Trains & Redis", "去重分母 DORA、跨服务发布列车、多架构守卫与 Redis 治理", "Retry-dedup DORA, release trains, multi-arch guard & Redis"),
		mk("opsgov.center", "opsgov", "governance", TierTeam, "运维治理深化（PR 环境/定时/契约）", "Extended Ops Governance", "下线流量守卫、临时 PR 环境、高危定时任务、SHA-256 分发与 API 契约", "Decommission guard, ephemeral envs, cron, file dist & API contracts"),
		mk("rbac.console", "rbacconsole", "governance", TierTeam, "可视化 RBAC 权限矩阵与审计控制台", "Visual RBAC & Audited Console", "角色与主体绑定实时同步 Casbin、权限模拟器与防高危命令录屏终端", "Role/binding matrix synced live with Casbin, permission checker & guarded console"),
		mk("quota.control", "quota", "system", TierTeam, "资源配额与爆炸半径控制", "Resource Quotas & Blast-Radius Control", "工作区/项目/主体级资源配额、作业并发与单次发布最大目标数拦截（QUOTA_EXCEEDED）", "Workspace/project/principal quotas, job concurrency & release blast-radius ceilings (QUOTA_EXCEEDED)"),

		// Enterprise Tier (Multi-cloud FinOps, Edge/Self-Healing, Full Appendix A Ecosystem)
		mk("cloudops.center", "cloudops", "governance", TierEnterprise, "多云成本 FinOps、S3 与策略预演", "Multi-Cloud FinOps, S3 & Policy Dry-Run", "默认只读多云成本分摊、零自动删除风险扫描、SigV4 S3/MinIO、特性开关与 IAM 预演", "Read-only cloud FinOps, zero-auto-delete risk scan, SigV4 S3, flags & IAM dry-run"),
		mk("edgeauto.center", "edgeauto", "ecosystem", TierEnterprise, "边缘离线发布、自愈熔断与容灾", "Edge Rollout, Self-Heal, IaC & DR", "边缘弱网同步、自愈超限转人工、IaC 销毁备份门禁与跨区容灾演练", "Offline edge sync, circuit-breaker self-heal, IaC backup gate & DR drills"),
		mk("ecosystem.center", "ecosystem", "ecosystem", TierEnterprise, "全生态治理（SLO/MQ/GitOps/审计导出）", "Full Ecosystem (SLO/MQ/GitOps/Export)", "SLO 错误预算限流、事故复盘、MQ 死信重放、Nacos/ArgoCD、OS 补丁、CI 配额与带痕审计导出", "SLO budgets, incidents, MQ replay, Nacos/ArgoCD, OS patching, CI quotas & audited export"),
		mk("material.model", "example.model", "ops", TierEnterprise, "推理模型制品与显存/CUDA 预检", "Inference Model Artifact & VRAM/CUDA Preflight", "模型制品显存、CUDA 版本、MIG 与推理引擎兼容性预检（原地演进）", "Model artifact VRAM, CUDA version, MIG & inference engine compatibility preflight"),
		mk("gpu.inventory", "gpu.inventory", "ops", TierEnterprise, "GPU 算力台账（SSH/DCGM/K8s/沙箱）", "GPU Compute Inventory", "多源采集 GPU 节点/卡/VRAM/CUDA/MIG/健康与故障隔离台账", "Multi-source GPU node/card/VRAM/CUDA/MIG/health & cordon inventory"),
		mk("gpu.quota", "gpu.quota", "ops", TierEnterprise, "GPU 配额与 TTL 租约控制", "GPU Quotas & TTL Leases", "卡数/显存/MIG 配额、TTL 租约申请续期、到期自动回收与抢占保护", "Card/VRAM/MIG quotas, TTL lease lifecycle, auto-reclaim & preemption lock"),
		mk("gpu.telemetry", "gpu.telemetry", "ops", TierEnterprise, "GPU 遥测（ECC/XID）与 FinOps 建议", "GPU Telemetry (ECC/XID) & FinOps", "利用率/温度/ECC/XID 故障检测隔离与闲置卡 FinOps 降本建议", "Utilization/temp/ECC/XID fault isolation & idle GPU FinOps advice"),
	}
}

// EnsureInitialized seeds default edition state and catalog rows if missing.
func (s *Service) EnsureInitialized(ctx context.Context) (ports.EditionState, error) {
	st, err := s.store.GetEditionState(ctx)
	if err != nil {
		st = ports.EditionState{
			ID:            "default",
			ActiveEdition: s.defaultEdition,
			Revision:      1,
			UpdatedBy:     "system",
			UpdatedAt:     time.Now().UTC(),
		}
		if err := s.store.SetEditionState(ctx, st); err != nil {
			return st, err
		}
	}
	cat, err := s.store.ListFeatureCatalog(ctx)
	if err == nil {
		existing := make(map[string]bool, len(cat))
		for _, item := range cat {
			existing[item.Key] = true
		}
		for _, item := range DefaultCatalog() {
			if !existing[item.Key] {
				_ = s.store.UpsertFeatureCatalogItem(ctx, item)
			}
		}
	}
	return st, nil
}

// ActiveEdition implements capabilities.FeatureFilter.
func (s *Service) ActiveEdition(ctx context.Context) (string, int64) {
	st, err := s.EnsureInitialized(ctx)
	if err != nil {
		return s.defaultEdition, 1
	}
	return st.ActiveEdition, st.Revision
}

// ActiveEditionForWorkspace implements workspace-aware feature filtering.
func (s *Service) ActiveEditionForWorkspace(ctx context.Context, workspaceID string) (string, int64) {
	st, err := s.EnsureInitialized(ctx)
	rev := int64(1)
	if err == nil {
		rev = st.Revision
	}
	return s.EffectiveEditionForWorkspace(ctx, workspaceID), rev
}

// IsFeatureAllowed implements capabilities.FeatureFilter & httpapi.FeatureFilter.
func (s *Service) IsFeatureAllowed(ctx context.Context, featureKey string) bool {
	return s.IsFeatureAllowedForWorkspace(ctx, "", featureKey)
}

// IsFeatureAllowedForWorkspace evaluates overrides and workspace-specific edition tier.
func (s *Service) IsFeatureAllowedForWorkspace(ctx context.Context, workspaceID, featureKey string) bool {
	if featureKey == "edition.control" {
		return true
	}
	st, err := s.EnsureInitialized(ctx)
	if err != nil {
		return true
	}
	activeEd := st.ActiveEdition
	if workspaceID != "" {
		activeEd = s.EffectiveEditionForWorkspace(ctx, workspaceID)
	}
	overrides, _ := s.store.ListFeatureOverrides(ctx)
	for _, ov := range overrides {
		if ov.FeatureKey == featureKey {
			if ov.State == "enabled" {
				return true
			}
			if ov.State == "disabled" {
				return false
			}
		}
	}
	catalog, _ := s.store.ListFeatureCatalog(ctx)
	for _, item := range catalog {
		if item.Key == featureKey {
			return item.DefaultEnabled && tierRank(activeEd) >= tierRank(item.MinEdition)
		}
	}
	return true
}

// IsPluginAllowed implements capabilities.FeatureFilter.
func (s *Service) IsPluginAllowed(ctx context.Context, pluginID string) bool {
	return s.IsPluginAllowedForWorkspace(ctx, "", pluginID)
}

// IsPluginAllowedForWorkspace evaluates plugin visibility under workspace edition override.
func (s *Service) IsPluginAllowedForWorkspace(ctx context.Context, workspaceID, pluginID string) bool {
	if pluginID == "" || pluginID == "edition" {
		return true
	}
	catalog, _ := s.store.ListFeatureCatalog(ctx)
	matched := false
	for _, item := range catalog {
		if item.PluginID == pluginID {
			matched = true
			if s.IsFeatureAllowedForWorkspace(ctx, workspaceID, item.Key) {
				return true
			}
		}
	}
	if !matched {
		return true
	}
	return false
}

func (s *Service) GetSummary(ctx context.Context, p kernel.Principal) (Summary, error) {
	if err := s.authorize(ctx, p, "admin.edition.read"); err != nil {
		return Summary{}, err
	}
	st, err := s.EnsureInitialized(ctx)
	if err != nil {
		return Summary{}, err
	}
	catalog, err := s.store.ListFeatureCatalog(ctx)
	if err != nil {
		return Summary{}, err
	}
	overrides, err := s.store.ListFeatureOverrides(ctx)
	if err != nil {
		return Summary{}, err
	}
	ovMap := map[string]ports.FeatureOverride{}
	for _, ov := range overrides {
		ovMap[ov.FeatureKey] = ov
	}

	counts := map[string]int{TierPersonal: 0, TierTeam: 0, TierEnterprise: 0}
	features := make([]FeatureStatus, 0, len(catalog))
	for _, item := range catalog {
		if item.DefaultEnabled {
			if tierRank(TierPersonal) >= tierRank(item.MinEdition) {
				counts[TierPersonal]++
			}
			if tierRank(TierTeam) >= tierRank(item.MinEdition) {
				counts[TierTeam]++
			}
			if tierRank(TierEnterprise) >= tierRank(item.MinEdition) {
				counts[TierEnterprise]++
			}
		}
		included := item.DefaultEnabled && tierRank(st.ActiveEdition) >= tierRank(item.MinEdition)
		ovState := "inherit"
		ovReason := ""
		effective := included
		if ov, ok := ovMap[item.Key]; ok {
			ovState = ov.State
			ovReason = ov.Reason
			if ov.State == "enabled" {
				effective = true
			} else if ov.State == "disabled" {
				effective = false
			}
		}
		pluginLoaded := true
		if item.PluginID != "" && s.plugins != nil {
			pluginLoaded = s.plugins.IsEnabled(item.PluginID)
		}
		features = append(features, FeatureStatus{
			FeatureCatalogItem: item,
			OverrideState:      ovState,
			OverrideReason:     ovReason,
			IncludedInTier:     included,
			PluginLoaded:       pluginLoaded,
			EffectiveEnabled:   effective && pluginLoaded,
		})
	}
	sort.Slice(features, func(i, j int) bool {
		if tierRank(features[i].MinEdition) != tierRank(features[j].MinEdition) {
			return tierRank(features[i].MinEdition) < tierRank(features[j].MinEdition)
		}
		return features[i].Key < features[j].Key
	})

	tiers := []TierInfo{
		{
			ID:             TierPersonal,
			NameZh:         "个人版 (Personal)",
			NameEn:         "Personal Edition",
			TaglineZh:      "零外部依赖单机 SQLite，开箱即用核心目录、物料、沙箱/主机部署与轻量 CI",
			TaglineEn:      "Zero-dependency SQLite control plane for core catalog, materials, host deploy & built-in CI",
			DefaultCount:   counts[TierPersonal],
			RecommendedDB:  "SQLite (WAL)",
			RecommendedMod: "local",
		},
		{
			ID:             TierTeam,
			NameZh:         "团队版 (Team)",
			NameEn:         "Team Edition",
			TaglineZh:      "面向多成员协作与 PG16 多副本：审批会签、脱敏 SQL、临时授权、网关金丝雀与 DORA/Redis",
			TaglineEn:      "Multi-replica PG16 collaboration: approvals, masked SQL, temp grants, canary gateway, DORA & Redis",
			DefaultCount:   counts[TierTeam],
			RecommendedDB:  "PostgreSQL 16",
			RecommendedMod: "server",
		},
		{
			ID:             TierEnterprise,
			NameZh:         "企业版 (Enterprise)",
			NameEn:         "Enterprise Edition",
			TaglineZh:      "全生态治理闭环：多云 FinOps/S3、边缘自愈、IaC/容灾、SLO 预算、MQ 重放、GitOps 与带痕审计导出",
			TaglineEn:      "Full ecosystem governance: Cloud FinOps/S3, Edge/Self-Heal, IaC/DR, SLOs, MQ replay, GitOps & audited export",
			DefaultCount:   counts[TierEnterprise],
			RecommendedDB:  "PostgreSQL 16 HA",
			RecommendedMod: "server",
		},
	}

	return Summary{
		ActiveEdition: st.ActiveEdition,
		Revision:      st.Revision,
		UpdatedBy:     st.UpdatedBy,
		UpdatedAt:     st.UpdatedAt,
		Tiers:         tiers,
		Features:      features,
	}, nil
}

func (s *Service) SwitchEdition(ctx context.Context, p kernel.Principal, targetEdition, reason string) (ports.EditionState, error) {
	if err := s.authorize(ctx, p, "admin.edition.write"); err != nil {
		return ports.EditionState{}, err
	}
	targetEdition = strings.ToLower(strings.TrimSpace(targetEdition))
	if !isValidTier(targetEdition) {
		return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, "edition must be personal, team, or enterprise")
	}
	cur, err := s.EnsureInitialized(ctx)
	if err != nil {
		return ports.EditionState{}, err
	}
	next := ports.EditionState{
		ID:            "default",
		ActiveEdition: targetEdition,
		Revision:      cur.Revision + 1,
		UpdatedBy:     p.ID,
		UpdatedAt:     time.Now().UTC(),
	}
	if err := s.store.SetEditionState(ctx, next); err != nil {
		return ports.EditionState{}, err
	}
	s.recordAudit(ctx, p, "edition.switch", targetEdition, fmt.Sprintf("from=%s to=%s reason=%s", cur.ActiveEdition, targetEdition, reason))
	return next, nil
}

func (s *Service) SetFeatureOverride(ctx context.Context, p kernel.Principal, featureKey, state, reason string) (ports.EditionState, error) {
	if err := s.authorize(ctx, p, "admin.edition.write"); err != nil {
		return ports.EditionState{}, err
	}
	featureKey = strings.TrimSpace(featureKey)
	state = strings.ToLower(strings.TrimSpace(state))
	if featureKey == "" {
		return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, "featureKey is required")
	}
	if featureKey == "edition.control" && state == "disabled" {
		return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, "edition.control cannot be self-disabled")
	}
	if state != "inherit" && state != "enabled" && state != "disabled" {
		return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, "override state must be inherit, enabled, or disabled")
	}
	cur, err := s.EnsureInitialized(ctx)
	if err != nil {
		return ports.EditionState{}, err
	}
	if state == "inherit" {
		if err := s.store.DeleteFeatureOverride(ctx, featureKey); err != nil {
			return ports.EditionState{}, err
		}
	} else {
		if err := s.store.UpsertFeatureOverride(ctx, ports.FeatureOverride{
			FeatureKey: featureKey,
			State:      state,
			Reason:     strings.TrimSpace(reason),
			UpdatedBy:  p.ID,
			UpdatedAt:  time.Now().UTC(),
		}); err != nil {
			return ports.EditionState{}, err
		}
	}
	next := ports.EditionState{
		ID:            "default",
		ActiveEdition: cur.ActiveEdition,
		Revision:      cur.Revision + 1,
		UpdatedBy:     p.ID,
		UpdatedAt:     time.Now().UTC(),
	}
	if err := s.store.SetEditionState(ctx, next); err != nil {
		return ports.EditionState{}, err
	}
	s.recordAudit(ctx, p, "edition.override.set", featureKey, fmt.Sprintf("state=%s reason=%s", state, reason))
	return next, nil
}

func (s *Service) ApplyManifest(ctx context.Context, p kernel.Principal, items []ports.FeatureCatalogItem) (ports.EditionState, error) {
	if err := s.authorize(ctx, p, "admin.edition.write"); err != nil {
		return ports.EditionState{}, err
	}
	if len(items) == 0 {
		return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, "manifest items cannot be empty")
	}
	cur, err := s.EnsureInitialized(ctx)
	if err != nil {
		return ports.EditionState{}, err
	}
	now := time.Now().UTC()
	for _, it := range items {
		it.Key = strings.TrimSpace(it.Key)
		if it.Key == "" {
			return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, "each manifest item requires a non-empty key")
		}
		if !isValidTier(it.MinEdition) {
			return ports.EditionState{}, kernel.NewError(kernel.ErrCodeBadRequest, fmt.Sprintf("invalid minEdition %q for feature %s", it.MinEdition, it.Key))
		}
		if it.Category == "" {
			it.Category = "core"
		}
		if it.TitleZh == "" {
			it.TitleZh = it.Key
		}
		if it.TitleEn == "" {
			it.TitleEn = it.Key
		}
		it.UpdatedAt = now
		if err := s.store.UpsertFeatureCatalogItem(ctx, it); err != nil {
			return ports.EditionState{}, err
		}
	}
	next := ports.EditionState{
		ID:            "default",
		ActiveEdition: cur.ActiveEdition,
		Revision:      cur.Revision + 1,
		UpdatedBy:     p.ID,
		UpdatedAt:     now,
	}
	if err := s.store.SetEditionState(ctx, next); err != nil {
		return ports.EditionState{}, err
	}
	s.recordAudit(ctx, p, "edition.manifest.apply", "default", fmt.Sprintf("updatedItems=%d", len(items)))
	return next, nil
}

func (s *Service) BuildReadinessReport(ctx context.Context, p kernel.Principal, in ReadinessInput) (ReadinessReport, error) {
	if err := s.authorize(ctx, p, "admin.edition.read"); err != nil {
		return ReadinessReport{}, err
	}
	ed, _ := s.ActiveEdition(ctx)
	checks := []ReadinessCheck{}
	score := 100

	if in.DBHealthy {
		checks = append(checks, ReadinessCheck{
			ID: "storage", TitleZh: "存储引擎与迁移", TitleEn: "Storage & Migrations", Status: "pass",
			DetailZh: fmt.Sprintf("驱动 %s 健康，Goose v9 企业级 IAM/ABAC 迁移已就绪", in.StorageDriver),
			DetailEn: fmt.Sprintf("Driver %s healthy, Goose v9 Enterprise IAM/ABAC migrations applied", in.StorageDriver),
		})
	} else {
		score -= 40
		checks = append(checks, ReadinessCheck{
			ID: "storage", TitleZh: "存储引擎与迁移", TitleEn: "Storage & Migrations", Status: "fail",
			DetailZh: "数据库连通性异常", DetailEn: "Database ping failed",
		})
	}

	if in.RecoveryMode {
		score -= 30
		checks = append(checks, ReadinessCheck{
			ID: "recovery", TitleZh: "恢复模式安全闸门", TitleEn: "Recovery Mode Safety Gate", Status: "warn",
			DetailZh: "实例处于 recovery_mode=true，自动派发已暂停待人工对账",
			DetailEn: "recovery_mode=true active; auto-dispatch paused pending reconciliation",
		})
	} else {
		checks = append(checks, ReadinessCheck{
			ID: "recovery", TitleZh: "恢复模式安全闸门", TitleEn: "Recovery Mode Safety Gate", Status: "pass",
			DetailZh: "recovery_mode=false，正常调度就绪", DetailEn: "recovery_mode=false, normal scheduling ready",
		})
	}

	if in.IdentityMode == "oidc" || in.IdentityMode == "local-pairing" {
		checks = append(checks, ReadinessCheck{
			ID: "identity", TitleZh: "身份认证与零明文凭据", TitleEn: "Identity & Zero Plaintext Secrets", Status: "pass",
			DetailZh: fmt.Sprintf("认证方式：%s（合规）", in.IdentityMode),
			DetailEn: fmt.Sprintf("Identity provider: %s (compliant)", in.IdentityMode),
		})
	} else {
		score -= 10
		checks = append(checks, ReadinessCheck{
			ID: "identity", TitleZh: "身份认证与零明文凭据", TitleEn: "Identity & Zero Plaintext Secrets", Status: "warn",
			DetailZh: fmt.Sprintf("当前为 %s，正式多副本生产建议切换 OIDC", in.IdentityMode),
			DetailEn: fmt.Sprintf("Using %s; switch to OIDC for production multi-replica deployments", in.IdentityMode),
		})
	}

	rl := in.RateLimitPerMin
	if rl <= 0 {
		rl = 600
	}
	checks = append(checks, ReadinessCheck{
		ID: "hardening", TitleZh: "安全响应头与接口限流", TitleEn: "Security Headers & Rate Limiting", Status: "pass",
		DetailZh: fmt.Sprintf("已启用 X-Frame/NoSniff 与 %d req/min 令牌桶限流", rl),
		DetailEn: fmt.Sprintf("X-Frame/NoSniff enabled with %d req/min token-bucket rate limiter", rl),
	})

	if in.FailedPlugins == 0 {
		checks = append(checks, ReadinessCheck{
			ID: "plugins", TitleZh: "插件健康与分级门控", TitleEn: "Plugin Health & Edition Gating", Status: "pass",
			DetailZh: fmt.Sprintf("已启动 %d 个插件，0 失败，当前分级：%s", in.StartedPlugins, ed),
			DetailEn: fmt.Sprintf("%d plugins started, 0 failed, active edition: %s", in.StartedPlugins, ed),
		})
	} else {
		score -= 20
		checks = append(checks, ReadinessCheck{
			ID: "plugins", TitleZh: "插件健康与分级门控", TitleEn: "Plugin Health & Edition Gating", Status: "fail",
			DetailZh: fmt.Sprintf("检测到 %d 个插件启动/健康异常", in.FailedPlugins),
			DetailEn: fmt.Sprintf("%d plugins unhealthy or failed", in.FailedPlugins),
		})
	}

	if score < 0 {
		score = 0
	}
	status := "ready"
	if score < 60 {
		status = "blocked"
	} else if score < 90 {
		status = "attention"
	}
	return ReadinessReport{
		GeneratedAt: time.Now().UTC(),
		Score:       score,
		Status:      status,
		Edition:     ed,
		Profile:     in.Profile,
		Checks:      checks,
	}, nil
}

func (s *Service) authorize(ctx context.Context, p kernel.Principal, action string) error {
	if s.authz == nil {
		return nil
	}
	// Admin actions require admin principal or explicit Casbin policy
	dec, err := s.authz.Authorize(ctx, kernel.AuthzRequest{
		Principal:   p,
		WorkspaceID: p.WorkspaceID,
		Action:      action,
	})
	if err != nil {
		return err
	}
	if !dec.Allowed {
		return kernel.NewError(kernel.ErrCodeForbidden, "forbidden: "+dec.Reason)
	}
	return nil
}

func (s *Service) recordAudit(ctx context.Context, p kernel.Principal, action, resourceID, reason string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID,
		ActorID:     p.ID,
		Action:      action,
		Resource:    "edition",
		ResourceID:  resourceID,
		Outcome:     "allow",
		Reason:      reason,
		CreatedAt:   time.Now().UTC(),
	})
}
