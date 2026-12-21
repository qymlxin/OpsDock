package ports

// ActionGroup organizes canonical RBAC permission keys for the visual role checkbox matrix.
type ActionGroup struct {
	ID      string   `json:"id"`
	TitleZh string   `json:"titleZh"`
	TitleEn string   `json:"titleEn"`
	Actions []string `json:"actions"`
}

// CanonicalAction is the single source of truth shared between capabilities resolution and RBAC ActionCatalog.
type CanonicalAction struct {
	Action    string
	PluginID  string
	GroupID   string
	AdminOnly bool
}

var canonicalActions = []CanonicalAction{
	// Catalog, Targets & Materials
	{Action: "catalog.read", PluginID: "catalog", GroupID: "catalog"},
	{Action: "catalog.write", PluginID: "catalog", GroupID: "catalog"},
	{Action: "target.read", PluginID: "catalog", GroupID: "catalog"},
	{Action: "target.write", PluginID: "catalog", GroupID: "catalog"},
	{Action: "material.read", PluginID: "materials", GroupID: "catalog"},
	{Action: "material.create", PluginID: "materials", GroupID: "catalog"},
	{Action: "material.version.create", PluginID: "materials", GroupID: "catalog"},
	{Action: "bundle.create", PluginID: "materials", GroupID: "catalog"},
	{Action: "template.read", PluginID: "templates", GroupID: "catalog"},
	{Action: "template.write", PluginID: "templates", GroupID: "catalog"},

	// Releases & Approvals
	{Action: "release.read", PluginID: "releases", GroupID: "releases"},
	{Action: "release.preview", PluginID: "releases", GroupID: "releases"},
	{Action: "release.submit", PluginID: "releases", GroupID: "releases"},
	{Action: "release.execute", PluginID: "releases", GroupID: "releases"},
	{Action: "release.sandbox.execute", PluginID: "deploy.sandbox", GroupID: "releases"},
	{Action: "release.kubernetes.execute", PluginID: "deploy.kubernetes", GroupID: "releases"},
	{Action: "release.rollback", PluginID: "releases", GroupID: "releases"},
	{Action: "approval.read", PluginID: "approvals", GroupID: "releases"},
	{Action: "approval.decide", PluginID: "approvals", GroupID: "releases"},

	// Hosts, Database, Gateway & CI
	{Action: "ops.host.read", PluginID: "ops", GroupID: "ops"},
	{Action: "ops.host.write", PluginID: "ops", GroupID: "ops"},
	{Action: "ops.job.write", PluginID: "ops", GroupID: "ops"},
	{Action: "ops.job.execute", PluginID: "ops", GroupID: "ops"},
	{Action: "db.query", PluginID: "database", GroupID: "ops"},
	{Action: "db.datasource.write", PluginID: "database", GroupID: "ops"},
	{Action: "db.ticket.submit", PluginID: "database", GroupID: "ops"},
	{Action: "db.ticket.approve", PluginID: "database", GroupID: "ops"},
	{Action: "gateway.read", PluginID: "gateway", GroupID: "ops"},
	{Action: "gateway.write", PluginID: "gateway", GroupID: "ops"},
	{Action: "ci.builtin.run", PluginID: "ci.builtin", GroupID: "ops"},
	{Action: "console.exec", PluginID: "rbacconsole", GroupID: "ops"},

	// GPU Compute Ops (Infrastructure)
	{Action: "gpu.inventory.read", PluginID: "gpu.inventory", GroupID: "gpu"},
	{Action: "gpu.inventory.write", PluginID: "gpu.inventory", GroupID: "gpu"},
	{Action: "gpu.quota.read", PluginID: "gpu.quota", GroupID: "gpu"},
	{Action: "gpu.quota.write", PluginID: "gpu.quota", GroupID: "gpu"},
	{Action: "gpu.lease.request", PluginID: "gpu.quota", GroupID: "gpu"},
	{Action: "gpu.lease.manage", PluginID: "gpu.quota", GroupID: "gpu"},
	{Action: "gpu.telemetry.read", PluginID: "gpu.telemetry", GroupID: "gpu"},
	{Action: "gpu.telemetry.write", PluginID: "gpu.telemetry", GroupID: "gpu"},

	// Governance, Insights, Cloud & Ecosystem
	{Action: "governance.topology", PluginID: "governance", GroupID: "governance"},
	{Action: "insights.dora", PluginID: "insights", GroupID: "governance"},
	{Action: "cloud.read", PluginID: "cloudops", GroupID: "governance"},
	{Action: "cloud.write", PluginID: "cloudops", GroupID: "governance"},
	{Action: "opsgov.read", PluginID: "opsgov", GroupID: "governance"},
	{Action: "opsgov.write", PluginID: "opsgov", GroupID: "governance"},
	{Action: "edgeauto.read", PluginID: "edgeauto", GroupID: "governance"},
	{Action: "edgeauto.write", PluginID: "edgeauto", GroupID: "governance"},
	{Action: "ecosystem.read", PluginID: "ecosystem", GroupID: "governance"},
	{Action: "ecosystem.write", PluginID: "ecosystem", GroupID: "governance"},
	{Action: "audit.read", PluginID: "", GroupID: "governance"},

	// Enterprise IAM, Quotas, Editions & System Admin
	{Action: "access.temp_grant", PluginID: "access", GroupID: "iam"},
	{Action: "rbac.read", PluginID: "rbacconsole", GroupID: "iam"},
	{Action: "rbac.write", PluginID: "rbacconsole", GroupID: "iam"},
	{Action: "quota.read", PluginID: "quota", GroupID: "iam"},
	{Action: "quota.write", PluginID: "quota", GroupID: "iam"},
	{Action: "admin.edition.read", PluginID: "edition", GroupID: "iam", AdminOnly: true},
	{Action: "admin.edition.write", PluginID: "edition", GroupID: "iam", AdminOnly: true},
	{Action: "admin.plugins.read", PluginID: "", GroupID: "iam", AdminOnly: true},
}

// CanonicalActions returns a copy of the single authoritative action catalog.
func CanonicalActions() []CanonicalAction {
	out := make([]CanonicalAction, len(canonicalActions))
	copy(out, canonicalActions)
	return out
}

// CanonicalActionGroups builds the grouped action list for visual RBAC role editing.
func CanonicalActionGroups() []ActionGroup {
	defs := []ActionGroup{
		{ID: "catalog", TitleZh: "应用、目标与制品配置", TitleEn: "Catalog, Targets & Artifacts"},
		{ID: "releases", TitleZh: "发布部署与变更审批", TitleEn: "Deployments & Approvals"},
		{ID: "ops", TitleZh: "主机、数据库、网关与终端", TitleEn: "Hosts, Database, Gateway & Console"},
		{ID: "gpu", TitleZh: "GPU 算力台账、配额与遥测", TitleEn: "GPU Inventory, Quotas & Telemetry"},
		{ID: "governance", TitleZh: "稳定性治理、多云与全生态", TitleEn: "Governance, Cloud & Ecosystem"},
		{ID: "iam", TitleZh: "权限、配额与系统管理", TitleEn: "IAM, Quotas & System Admin"},
	}
	idx := make(map[string]int, len(defs))
	for i, d := range defs {
		idx[d.ID] = i
	}
	for _, ca := range canonicalActions {
		if i, ok := idx[ca.GroupID]; ok {
			defs[i].Actions = append(defs[i].Actions, ca.Action)
		}
	}
	return defs
}
