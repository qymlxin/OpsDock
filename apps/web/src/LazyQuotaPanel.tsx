import React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { OpsDockApiError, type OpsDockClient } from "@opsdock/sdk";
import { formatErrorMessage, type Locale } from "@opsdock/client-core";

function fmtErr(e: unknown, locale: Locale): string {
  if (e instanceof OpsDockApiError) {
    return formatErrorMessage(e.code, e.message, locale);
  }
  return e instanceof Error ? e.message : String(e);
}

interface Props {
  client: OpsDockClient;
  locale: Locale;
  canWrite: boolean;
}

const RESOURCES = [
  { id: "targets", zh: "部署目标上限 (targets)", en: "Targets Limit (targets)" },
  { id: "users", zh: "活跃用户上限 (users)", en: "Active Users Limit (users)" },
  { id: "concurrent_jobs", zh: "并发作业上限 (concurrent_jobs)", en: "Concurrent Jobs (concurrent_jobs)" },
  { id: "concurrent_releases", zh: "并发发布上限 (concurrent_releases)", en: "Concurrent Releases (concurrent_releases)" },
  { id: "release_blast_radius", zh: "单次发布爆炸半径上限 (release_blast_radius)", en: "Release Blast Radius (release_blast_radius)" },
] as const;

export default function LazyQuotaPanel({ client, locale, canWrite }: Props) {
  const isZh = locale === "zh-CN";
  const queryClient = useQueryClient();
  const [scopeType, setScopeType] = React.useState<"workspace" | "project" | "principal">("workspace");
  const [scopeId, setScopeId] = React.useState("default");
  const [resource, setResource] = React.useState<(typeof RESOURCES)[number]["id"]>("release_blast_radius");
  const [limitValue, setLimitValue] = React.useState("4");
  const [reason, setReason] = React.useState("");
  const [msg, setMsg] = React.useState("");
  const [err, setErr] = React.useState("");

  const quotasQ = useQuery({ queryKey: ["v12-quotas"], queryFn: () => client.listQuotas() });
  const usageQ = useQuery({ queryKey: ["v12-quota-usage"], queryFn: () => client.getQuotaUsage() });

  const quotas = quotasQ.data?.items ?? [];
  const usage = usageQ.data?.items ?? [];

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      await client.upsertQuota({
        scopeType,
        scopeId: scopeId.trim() || "default",
        resource,
        limitValue: Math.max(0, parseInt(limitValue, 10) || 0),
        reason: reason.trim(),
      });
      setMsg(isZh ? "配额策略已保存并实时生效（超限将返回 HTTP 422 QUOTA_EXCEEDED）。" : "Quota rule saved and enforced live (breaches return HTTP 422 QUOTA_EXCEEDED).");
      setReason("");
      await queryClient.invalidateQueries({ queryKey: ["v12-quotas"] });
      await queryClient.invalidateQueries({ queryKey: ["v12-quota-usage"] });
    } catch (e2) {
      setErr(fmtErr(e2, locale));
    }
  };

  const handleDelete = async (id: string) => {
    setErr("");
    try {
      await client.deleteQuota(id);
      await queryClient.invalidateQueries({ queryKey: ["v12-quotas"] });
      await queryClient.invalidateQueries({ queryKey: ["v12-quota-usage"] });
    } catch (e2) {
      setErr(fmtErr(e2, locale));
    }
  };

  return (
    <div style={{ display: "grid", gap: 16 }}>
      <div className="od-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 16 }}>
              {isZh ? "资源配额与爆炸半径控制（安全与系统）" : "Resource Quotas & Blast-Radius Control (Admin)"}
            </h2>
            <p style={{ margin: "4px 0 0", fontSize: 12.5, color: "var(--od-text-muted)" }}>
              {isZh
                ? "按工作区 / 项目 / 主体维度限制目标数、用户数、并发作业与单次发布爆炸半径；超限返回独立错误码 QUOTA_EXCEEDED（422，区分 429 RATE_LIMITED）。"
                : "Enforce workspace, project, and principal ceilings for targets, users, concurrent jobs, and single-release blast radius; breaches return QUOTA_EXCEEDED (422, distinct from 429 RATE_LIMITED)."}
            </p>
          </div>
          <span className="od-badge">QUOTA_EXCEEDED · HTTP 422</span>
        </div>
        {err && <div className="od-badge od-badge-err" style={{ marginTop: 10 }}>{err}</div>}
        {msg && <div className="od-badge od-badge-ok" style={{ marginTop: 10 }}>{msg}</div>}
      </div>

      <div className="od-card">
        <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? "实时配额水位" : "Live Quota Utilization"}</h3>
        {usage.length === 0 ? (
          <div style={{ color: "var(--od-text-muted)", fontSize: 12.5 }}>
            {isZh ? "当前工作区尚未配置配额上限。" : "No quota limits configured for this workspace yet."}
          </div>
        ) : (
          <table className="od-table">
            <thead>
              <tr>
                <th>{isZh ? "作用域" : "Scope"}</th>
                <th>{isZh ? "资源指标" : "Resource"}</th>
                <th>{isZh ? "已用 / 上限" : "Used / Limit"}</th>
                <th>{isZh ? "状态" : "Status"}</th>
              </tr>
            </thead>
            <tbody>
              {usage.map((u, idx) => {
                const pct = u.limit > 0 ? Math.min(100, Math.round((u.used / u.limit) * 100)) : 0;
                return (
                  <tr key={`${u.scopeType}-${u.scopeId}-${u.resource}-${idx}`}>
                    <td className="od-mono">{u.scopeType}:{u.scopeId}</td>
                    <td className="od-mono">{u.resource}</td>
                    <td className="od-mono">{u.used} / {u.limit}</td>
                    <td>
                      <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                        <div className="od-progress" style={{ width: 96 }}>
                          <div className="od-progress-fill" style={{ width: `${pct}%` }} />
                        </div>
                        <span className={`od-badge ${u.exceeded ? "od-badge-err" : "od-badge-ok"}`}>
                          {u.exceeded ? (isZh ? "已触顶" : "EXCEEDED") : `${pct}%`}
                        </span>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>

      {canWrite && (
        <form className="od-card" onSubmit={(e) => void handleSave(e)}>
          <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? "新增或更新配额规则" : "Configure Quota Rule"}</h3>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 10 }}>
            <select className="od-select" value={scopeType} onChange={(e) => setScopeType(e.target.value as "workspace" | "project" | "principal")}>
              <option value="workspace">workspace</option>
              <option value="project">project</option>
              <option value="principal">principal</option>
            </select>
            <input className="od-input" value={scopeId} onChange={(e) => setScopeId(e.target.value)} placeholder={isZh ? "作用域 ID（如 default / proj-1）" : "Scope ID (e.g. default / proj-1)"} />
            <select className="od-select" value={resource} onChange={(e) => setResource(e.target.value as (typeof RESOURCES)[number]["id"])}>
              {RESOURCES.map((r) => (
                <option key={r.id} value={r.id}>{isZh ? r.zh : r.en}</option>
              ))}
            </select>
            <input className="od-input" type="number" min={0} value={limitValue} onChange={(e) => setLimitValue(e.target.value)} placeholder={isZh ? "上限值" : "Limit"} />
            <input className="od-input" value={reason} onChange={(e) => setReason(e.target.value)} placeholder={isZh ? "原因备注" : "Reason"} />
          </div>
          <div style={{ marginTop: 10 }}>
            <button type="submit" className="od-btn od-btn-primary">{isZh ? "保存配额规则" : "Save Quota Rule"}</button>
          </div>
        </form>
      )}

      <div className="od-card">
        <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? "已生效配额规则" : "Configured Quota Rules"}</h3>
        <table className="od-table">
          <thead>
            <tr>
              <th>ID</th>
              <th>{isZh ? "作用域" : "Scope"}</th>
              <th>{isZh ? "资源" : "Resource"}</th>
              <th>{isZh ? "上限" : "Limit"}</th>
              <th>{isZh ? "备注" : "Reason"}</th>
              {canWrite && <th>{isZh ? "操作" : "Actions"}</th>}
            </tr>
          </thead>
          <tbody>
            {quotas.map((q) => (
              <tr key={q.id}>
                <td className="od-mono">{q.id}</td>
                <td className="od-mono">{q.scopeType}:{q.scopeId}</td>
                <td className="od-mono">{q.resource}</td>
                <td className="od-mono">{q.limitValue}</td>
                <td>{q.reason || "-"}</td>
                {canWrite && (
                  <td>
                    <button type="button" className="od-btn od-btn-danger" onClick={() => void handleDelete(q.id)}>
                      {isZh ? "删除" : "Delete"}
                    </button>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
