import React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { OpsDockApiError, type OpsDockClient } from "@opsdock/sdk";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { StatusBadge } from "@opsdock/ui";

export default function LazyEditionPanel({
  client,
  locale,
  canWrite,
}: {
  client: OpsDockClient;
  locale: Locale;
  canWrite: boolean;
}) {
  const isEn = locale === "en-US";
  const queryClient = useQueryClient();
  const [search, setSearch] = React.useState("");
  const [tierFilter, setTierFilter] = React.useState("");
  const [msg, setMsg] = React.useState("");
  const [manifestJson, setManifestJson] = React.useState("");
  const [showManifest, setShowManifest] = React.useState(false);

  // Workspace edition override form
  const [ovWorkspace, setOvWorkspace] = React.useState("sandbox-dev");
  const [ovEdition, setOvEdition] = React.useState<"personal" | "team" | "enterprise">("team");
  const [ovTargets, setOvTargets] = React.useState(50);
  const [ovUsers, setOvUsers] = React.useState(25);

  const editionQ = useQuery({
    queryKey: ["edition-summary"],
    queryFn: () => client.getEditionSummary(),
  });
  const readinessQ = useQuery({
    queryKey: ["system-readiness"],
    queryFn: () => client.getReadinessReport(),
  });
  const wsOverridesQ = useQuery({
    queryKey: ["edition-ws-overrides"],
    queryFn: () => client.listWorkspaceEditionOverrides(),
  });
  const settingsCheckQ = useQuery({
    queryKey: ["system-settings-check"],
    queryFn: () => client.getSystemSettingsCheck(),
  });

  const summary = editionQ.data;
  const readiness = readinessQ.data;
  const settingsCheck = settingsCheckQ.data;

  const refreshAll = async () => {
    await queryClient.invalidateQueries();
  };

  const handleSwitchTier = async (tierId: "personal" | "team" | "enterprise") => {
    setMsg("");
    try {
      await client.switchEdition(tierId, "workbench switch");
      await refreshAll();
      setMsg(`${t(locale, "ed.activeBadge")}: ${tierId.toUpperCase()}`);
    } catch (e) {
      setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : "Error");
    }
  };

  const handleOverride = async (key: string, state: "inherit" | "enabled" | "disabled") => {
    setMsg("");
    try {
      await client.setFeatureOverride(key, state, "switchboard toggle");
      await refreshAll();
      setMsg(`${key} → ${state}`);
    } catch (e) {
      setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : "Error");
    }
  };

  const filteredFeatures = React.useMemo(() => {
    const list = summary?.features ?? [];
    const q = search.trim().toLowerCase();
    return list.filter((f) => {
      if (tierFilter && f.minEdition !== tierFilter) return false;
      if (!q) return true;
      return `${f.key} ${f.titleZh} ${f.titleEn} ${f.pluginId} ${f.category}`.toLowerCase().includes(q);
    });
  }, [summary?.features, search, tierFilter]);

  return (
    <div style={{ display: "grid", gap: 14 }} data-testid="edition-panel">
      <div className="od-card" style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
        <div>
          <strong style={{ fontSize: 15 }}>{t(locale, "ed.title")}</strong>
          <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 3 }}>{t(locale, "ed.subtitle")}</div>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {summary && (
            <span className="od-badge od-badge-ok" data-testid="edition-active-badge">
              {t(locale, "ed.activeBadge")}: {summary.activeEdition.toUpperCase()} (rev {summary.revision})
            </span>
          )}
          {msg && <span className="od-badge">{msg}</span>}
        </div>
      </div>

      {/* 3-Tier Edition Cards */}
      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 12 }}>
        {(summary?.tiers ?? []).map((tier) => {
          const active = summary?.activeEdition === tier.id;
          return (
            <div
              key={tier.id}
              data-testid={`edition-card-${tier.id}`}
              className="od-card"
              style={{
                display: "grid",
                gap: 8,
                border: active ? "2px solid var(--od-accent)" : undefined,
                background: active ? "linear-gradient(180deg, var(--od-accent-soft) 0%, var(--od-surface) 45%)" : undefined,
              }}
            >
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6 }}>
                <strong style={{ fontSize: 14 }}>{isEn ? tier.nameEn : tier.nameZh}</strong>
                <span className={`od-badge ${active ? "od-badge-ok" : ""}`}>{tier.recommendedDb}</span>
              </div>
              <div style={{ color: "var(--od-text-muted)", fontSize: 12, minHeight: 34 }}>
                {isEn ? tier.taglineEn : tier.taglineZh}
              </div>
              <div className="od-mono" style={{ fontSize: 11.5 }}>
                {t(locale, "ed.defaultFeatures")}: {tier.defaultCount} · mode={tier.recommendedMode}
              </div>
              <button
                type="button"
                data-testid={`edition-switch-${tier.id}`}
                className={`od-btn ${active ? "od-btn-primary" : ""}`}
                style={{ justifyContent: "center" }}
                disabled={active || !canWrite}
                onClick={() => void handleSwitchTier(tier.id as "personal" | "team" | "enterprise")}
              >
                {active ? t(locale, "ed.currentBtn") : t(locale, "ed.switchBtn")}
              </button>
            </div>
          );
        })}
      </div>

      {/* v1.1.0 Workspace-Scoped Edition Overrides & Unified System Self-Check */}
      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(380px, 1fr))", gap: 12 }}>
        <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }} data-testid="workspace-edition-overrides">
          <strong>{t(locale, "ed.wsOverridesTitle")}</strong>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <input className="od-input od-mono" style={{ width: 125 }} value={ovWorkspace} onChange={(e) => setOvWorkspace(e.target.value)} placeholder="workspaceId" />
            <select className="od-select" style={{ width: 115 }} value={ovEdition} onChange={(e) => setOvEdition(e.target.value as "personal" | "team" | "enterprise")}>
              <option value="personal">personal</option>
              <option value="team">team</option>
              <option value="enterprise">enterprise</option>
            </select>
            <input className="od-input" type="number" style={{ width: 78 }} value={ovTargets} onChange={(e) => setOvTargets(Number(e.target.value))} title="Max targets" />
            <input className="od-input" type="number" style={{ width: 72 }} value={ovUsers} onChange={(e) => setOvUsers(Number(e.target.value))} title="Max users" />
            <button
              type="button"
              className="od-btn od-btn-primary"
              disabled={!canWrite}
              data-testid="ws-override-save-btn"
              onClick={async () => {
                await client.upsertWorkspaceEditionOverride(ovWorkspace, { edition: ovEdition, maxTargets: ovTargets, maxUsers: ovUsers, reason: "ui override" });
                void wsOverridesQ.refetch();
                setMsg(`${ovWorkspace} → ${ovEdition}`);
              }}
            >
              {isEn ? "Save" : "保存覆写"}
            </button>
          </div>
          <table className="od-table">
            <thead>
              <tr>
                <th>{isEn ? "Workspace" : "工作区"}</th>
                <th>{isEn ? "Edition" : "版本"}</th>
                <th>{isEn ? "Quotas (Tgt/Usr)" : "配额 (目标/用户)"}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {(wsOverridesQ.data?.items ?? []).map((ov) => (
                <tr key={ov.workspaceId}>
                  <td className="od-mono">{ov.workspaceId}</td>
                  <td><span className="od-badge od-badge-ok od-mono">{ov.edition}</span></td>
                  <td className="od-mono">{ov.maxTargets} / {ov.maxUsers}</td>
                  <td>
                    <button type="button" className="od-btn od-btn-danger" disabled={!canWrite} onClick={() => void client.deleteWorkspaceEditionOverride(ov.workspaceId).then(() => wsOverridesQ.refetch())}>
                      {t(locale, "rc.revokeBtn")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {settingsCheck && (
          <div className="od-card" style={{ display: "grid", gap: 8, alignContent: "start" }} data-testid="system-settings-selfcheck">
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
              <strong>{t(locale, "ed.settingsCheckTitle")}</strong>
              <StatusBadge status={settingsCheck.dbHealthy ? "ok" : "failed"} label={settingsCheck.dbHealthy ? "HEALTHY" : "DEGRADED"} />
            </div>
            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8, fontSize: 12 }}>
              <div className="od-card" style={{ padding: "8px 10px" }}>
                <div style={{ color: "var(--od-text-muted)", fontSize: 11 }}>{isEn ? "Runtime & Storage" : "运行模式与存储"}</div>
                <div className="od-mono" style={{ fontWeight: 600, marginTop: 3 }}>
                  v{settingsCheck.version} · {settingsCheck.profile} · {settingsCheck.storageDriver}
                </div>
              </div>
              <div className="od-card" style={{ padding: "8px 10px" }}>
                <div style={{ color: "var(--od-text-muted)", fontSize: 11 }}>{isEn ? "Declarative Plugins" : "声明式插件展开"}</div>
                <div className="od-mono" style={{ fontWeight: 600, marginTop: 3 }}>
                  {settingsCheck.enabledPlugins} {isEn ? "active" : "已启用"} · id={settingsCheck.identityProvider}
                </div>
              </div>
              <div className="od-card" style={{ padding: "8px 10px", gridColumn: "1 / -1" }}>
                <div style={{ color: "var(--od-text-muted)", fontSize: 11 }}>{isEn ? "Epoch-Cached Casbin AuthZ Telemetry" : "Casbin Epoch 权限缓存实时指标"}</div>
                <div className="od-mono" style={{ fontWeight: 600, marginTop: 3 }}>
                  hits={settingsCheck.authzCache.hits} · misses={settingsCheck.authzCache.misses} · epoch={settingsCheck.authzCache.epoch} · ttl={settingsCheck.authzCache.ttlSeconds}s
                </div>
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Feature Switchboard */}
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
          <strong>{t(locale, "ed.switchboard")} ({filteredFeatures.length})</strong>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
            <input
              className="od-input"
              style={{ width: 220 }}
              placeholder={t(locale, "ed.searchPlaceholder")}
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              data-testid="edition-feature-search"
            />
            <select
              className="od-select"
              style={{ width: 130 }}
              value={tierFilter}
              onChange={(e) => setTierFilter(e.target.value)}
            >
              <option value="">{t(locale, "ed.filterAll")}</option>
              <option value="personal">personal</option>
              <option value="team">team</option>
              <option value="enterprise">enterprise</option>
            </select>
            <button
              type="button"
              className="od-btn"
              data-testid="edition-manifest-toggle"
              onClick={() => {
                if (!showManifest && summary) {
                  const exportItems = summary.features.map((f) => ({
                    key: f.key,
                    pluginId: f.pluginId,
                    category: f.category,
                    minEdition: f.minEdition,
                    defaultEnabled: f.defaultEnabled,
                    titleZh: f.titleZh,
                    titleEn: f.titleEn,
                    descriptionZh: f.descriptionZh ?? "",
                    descriptionEn: f.descriptionEn ?? "",
                  }));
                  setManifestJson(JSON.stringify(exportItems, null, 2));
                }
                setShowManifest((v) => !v);
              }}
            >
              {t(locale, "ed.manifestToggle")}
            </button>
          </div>
        </div>

        {showManifest && (
          <div style={{ display: "grid", gap: 8, padding: 10, borderRadius: 6, background: "var(--od-surface-muted)", border: "1px solid var(--od-border)" }}>
            <textarea
              className="od-textarea od-mono"
              rows={9}
              value={manifestJson}
              onChange={(e) => setManifestJson(e.target.value)}
              data-testid="edition-manifest-editor"
            />
            <div style={{ display: "flex", gap: 8, justifyContent: "flex-end" }}>
              <button
                type="button"
                className="od-btn od-btn-primary"
                disabled={!canWrite}
                data-testid="edition-manifest-apply"
                onClick={async () => {
                  try {
                    const parsed = JSON.parse(manifestJson) as Array<Record<string, unknown>>;
                    await client.applyEditionManifest(parsed);
                    await refreshAll();
                    setMsg(t(locale, "ed.manifestApplied"));
                  } catch (e) {
                    setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : String(e));
                  }
                }}
              >
                {t(locale, "ed.manifestApply")}
              </button>
            </div>
          </div>
        )}

        <table className="od-table">
          <thead>
            <tr>
              <th>{t(locale, "ed.colKey")}</th>
              <th>{t(locale, "ed.colName")}</th>
              <th>{t(locale, "ed.colMinTier")}</th>
              <th>{t(locale, "ed.colPlugin")}</th>
              <th>{t(locale, "ed.colEffective")}</th>
              <th>{t(locale, "ed.colOverride")}</th>
            </tr>
          </thead>
          <tbody>
            {filteredFeatures.map((f) => (
              <tr key={f.key}>
                <td className="od-mono">{f.key}</td>
                <td>
                  <div style={{ fontWeight: 500 }}>{isEn ? f.titleEn : f.titleZh}</div>
                  <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{isEn ? f.descriptionEn : f.descriptionZh}</div>
                </td>
                <td><span className="od-badge od-mono">{f.minEdition}</span></td>
                <td className="od-mono">{f.pluginId || "-"}</td>
                <td>
                  <StatusBadge status={f.effectiveEnabled ? "ok" : "disabled"} label={f.effectiveEnabled ? "ON" : "OFF"} />
                </td>
                <td>
                  <select
                    className="od-select"
                    style={{ width: 170 }}
                    disabled={!canWrite || f.key === "edition.control"}
                    data-testid={`override-${f.key}`}
                    value={f.overrideState}
                    onChange={(e) => void handleOverride(f.key, e.target.value as "inherit" | "enabled" | "disabled")}
                  >
                    <option value="inherit">{t(locale, "ed.ovInherit")}</option>
                    <option value="enabled">{t(locale, "ed.ovEnabled")}</option>
                    <option value="disabled">{t(locale, "ed.ovDisabled")}</option>
                  </select>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* Pre-GA Production Readiness Scorecard */}
      {readiness && (
        <div className="od-card" data-testid="readiness-scorecard">
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
            <strong>{t(locale, "ed.readinessTitle")}</strong>
            <span className={`od-badge ${readiness.status === "ready" ? "od-badge-ok" : "od-badge-warn"}`} data-testid="readiness-score">
              {t(locale, "ed.readinessScore")}: {readiness.score} / 100 · {readiness.status.toUpperCase()}
            </span>
          </div>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 10, marginTop: 10 }}>
            {readiness.checks.map((c) => (
              <div key={c.id} className="od-card" style={{ padding: "10px 12px", display: "grid", gap: 5 }}>
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                  <strong style={{ fontSize: 12 }}>{isEn ? c.titleEn : c.titleZh}</strong>
                  <StatusBadge status={c.status === "pass" ? "ok" : c.status === "warn" ? "pending" : "failed"} label={c.status.toUpperCase()} />
                </div>
                <div style={{ fontSize: 11.5, color: "var(--od-text-muted)" }}>{isEn ? c.detailEn : c.detailZh}</div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
