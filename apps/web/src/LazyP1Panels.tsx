import React from "react";
import { useQuery } from "@tanstack/react-query";
import { OpsDockApiError, type OpsDockClient } from "@opsdock/sdk";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { EmptyState, StatusBadge } from "@opsdock/ui";

export type P1Tab = "ops" | "db" | "access" | "gateway" | "ci";

export default function LazyP1Panels(props: { tab: P1Tab; client: OpsDockClient; locale: Locale }) {
  const { tab, client, locale } = props;
  const isEn = locale === "en-US";
  const [msg, setMsg] = React.useState("");

  // OPS states
  const [hostName, setHostName] = React.useState("node-01");
  const [hostAddr, setHostAddr] = React.useState("10.0.1.11");
  const hostsQ = useQuery({ queryKey: ["p1-hosts"], queryFn: () => client.listHosts(), enabled: tab === "ops" });
  const jtQ = useQuery({ queryKey: ["p1-jts"], queryFn: () => client.listJobTemplates(), enabled: tab === "ops" });
  const jrunsQ = useQuery({ queryKey: ["p1-jruns"], queryFn: () => client.listJobRuns(), enabled: tab === "ops" });

  // DB states
  const [selectedDS, setSelectedDS] = React.useState("");
  const [sqlText, setSqlText] = React.useState("SELECT * FROM users LIMIT 10");
  const [queryOut, setQueryOut] = React.useState<string>("");
  const dsQ = useQuery({ queryKey: ["p1-ds"], queryFn: () => client.listDataSources(), enabled: tab === "db" });
  const ticketsQ = useQuery({ queryKey: ["p1-tickets"], queryFn: () => client.listSQLTickets(), enabled: tab === "db" });

  // Access states
  const grantsQ = useQuery({ queryKey: ["p1-grants"], queryFn: () => client.listTempGrants(), enabled: tab === "access" });

  // Gateway states
  const domsQ = useQuery({ queryKey: ["p1-doms"], queryFn: () => client.listGatewayDomains(), enabled: tab === "gateway" });
  const routesQ = useQuery({ queryKey: ["p1-routes"], queryFn: () => client.listGatewayRoutes(), enabled: tab === "gateway" });
  const nginxQ = useQuery({ queryKey: ["p1-nginx"], queryFn: () => client.previewNginxConfig(), enabled: tab === "gateway" });

  // CI & Search states
  const [searchQ, setSearchQ] = React.useState("");
  const pipesQ = useQuery({ queryKey: ["p1-pipes"], queryFn: () => client.listPipelines(), enabled: tab === "ci" });
  const searchRes = useQuery({
    queryKey: ["p1-search", searchQ],
    queryFn: () => client.globalSearch(searchQ),
    enabled: tab === "ci",
  });

  if (tab === "ops") {
    const hosts = hostsQ.data?.items ?? [];
    return (
      <div style={{ display: "grid", gap: 12 }}>
        <div className="od-card">
          <strong>{t(locale, "p1.ops.title")}</strong>
          {msg && <div style={{ fontSize: 12, marginTop: 6 }}>{msg}</div>}
          <div style={{ display: "flex", gap: 8, marginTop: 8 }}>
            <input className="od-input" value={hostName} onChange={(e) => setHostName(e.target.value)} placeholder={t(locale, "p1.ops.hostName")} />
            <input className="od-input" value={hostAddr} onChange={(e) => setHostAddr(e.target.value)} placeholder={t(locale, "p1.ops.hostAddr")} />
            <button
              type="button"
              className="od-btn od-btn-primary"
              onClick={() =>
                void client
                  .createHost({ name: hostName, address: hostAddr, sshPort: 22, networkZone: "default", os: "linux", arch: "amd64" })
                  .then(() => {
                    setMsg(t(locale, "p1.ops.created"));
                    void hostsQ.refetch();
                  })
                  .catch((e) => setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : "Error"))
              }
            >
              {t(locale, "p1.ops.register")}
            </button>
          </div>
          {hosts.length === 0 ? (
            <EmptyState
              title={t(locale, "empty.noData")}
              description={isEn ? "Register a host above or load demo data from the Workbench." : "请在上方登记主机，或返回工作台一键填充演示数据。"}
            />
          ) : (
            <table className="od-table" style={{ marginTop: 10 }}>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>{isEn ? "Name" : "名称"}</th>
                  <th>{isEn ? "Address" : "地址"}</th>
                  <th>{isEn ? "Network Zone" : "网络域"}</th>
                  <th>{isEn ? "Status" : "状态"}</th>
                </tr>
              </thead>
              <tbody>
                {hosts.map((h) => (
                  <tr key={h.id}>
                    <td className="od-mono">{h.id}</td>
                    <td>{h.name}</td>
                    <td className="od-mono">{h.address}:{h.sshPort}</td>
                    <td>{h.networkZone}</td>
                    <td><StatusBadge status={h.status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <div style={{ marginTop: 12, fontSize: 12, color: "var(--od-text-muted)" }}>
            {isEn
              ? `Registered Job Templates: ${(jtQ.data?.items ?? []).length} · Historical Runs: ${(jrunsQ.data?.items ?? []).length}`
              : `已注册作业模板：${(jtQ.data?.items ?? []).length} 个 · 历史作业执行：${(jrunsQ.data?.items ?? []).length} 次`}
          </div>
        </div>
      </div>
    );
  }

  if (tab === "db") {
    const firstDs = selectedDS || dsQ.data?.items?.[0]?.id || "";
    return (
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <strong>{t(locale, "p1.db.title")}</strong>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <select className="od-input" value={firstDs} onChange={(e) => setSelectedDS(e.target.value)}>
            {(dsQ.data?.items ?? []).length === 0 && <option value="">{isEn ? "No datasources registered" : "暂无已登记数据源"}</option>}
            {(dsQ.data?.items ?? []).map((d) => (
              <option key={d.id} value={d.id}>{d.name} ({d.engine})</option>
            ))}
          </select>
          <button
            type="button"
            className="od-btn od-btn-primary"
            disabled={!firstDs}
            onClick={() =>
              void client
                .queryDataSource(firstDs, sqlText, 50)
                .then((res) => setQueryOut(JSON.stringify(res, null, 2)))
                .catch((e) => setQueryOut(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : isEn ? "Query failed" : "查询失败"))
            }
          >
            {t(locale, "p1.db.runQuery")}
          </button>
        </div>
        <textarea className="od-input od-mono" rows={3} value={sqlText} onChange={(e) => setSqlText(e.target.value)} />
        {queryOut && <pre className="od-mono" style={{ fontSize: 12, maxHeight: 240, overflow: "auto" }}>{queryOut}</pre>}
        <div style={{ fontSize: 12, color: "var(--od-text-muted)" }}>
          {isEn ? `SQL Change Tickets: ${(ticketsQ.data?.items ?? []).length}` : `SQL 变更工单：${(ticketsQ.data?.items ?? []).length} 条`}
        </div>
      </div>
    );
  }

  if (tab === "access") {
    const grants = grantsQ.data?.items ?? [];
    return (
      <div className="od-card">
        <strong>{t(locale, "p1.access.title")}</strong>
        {grants.length === 0 ? (
          <EmptyState
            title={t(locale, "empty.noData")}
            description={isEn ? "No temporary grants or break-glass sessions active." : "当前无生效中的临时授权或应急破窗记录。"}
          />
        ) : (
          <table className="od-table" style={{ marginTop: 8 }}>
            <thead>
              <tr>
                <th>ID</th>
                <th>{isEn ? "Principal" : "主体"}</th>
                <th>{isEn ? "Target" : "目标"}</th>
                <th>{isEn ? "Action" : "动作"}</th>
                <th>{isEn ? "Break-Glass" : "应急破窗"}</th>
                <th>{isEn ? "Status" : "状态"}</th>
                <th>{isEn ? "Expires At" : "过期时间"}</th>
              </tr>
            </thead>
            <tbody>
              {grants.map((g) => (
                <tr key={g.id}>
                  <td className="od-mono">{g.id}</td>
                  <td className="od-mono">{g.principalId}</td>
                  <td className="od-mono">{g.targetId}</td>
                  <td className="od-mono">{g.action}</td>
                  <td>{g.isEmergency ? (isEn ? "Yes (review required)" : "是（需复盘）") : (isEn ? "No" : "否")}</td>
                  <td><StatusBadge status={g.status} /></td>
                  <td className="od-mono">{g.expiresAt}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    );
  }

  if (tab === "gateway") {
    return (
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <strong>{t(locale, "p1.gateway.title")}</strong>
        <div style={{ fontSize: 12 }}>
          {isEn
            ? `Domains: ${(domsQ.data?.items ?? []).length} · Routes: ${(routesQ.data?.items ?? []).length}`
            : `域名数：${(domsQ.data?.items ?? []).length} · 路由数：${(routesQ.data?.items ?? []).length}`}
        </div>
        <pre className="od-mono" style={{ fontSize: 12, background: "var(--od-bg)", padding: 10, borderRadius: 6 }}>
          {nginxQ.data?.nginxConf || (isEn ? "# No gateway configuration yet" : "# 暂无网关配置")}
        </pre>
      </div>
    );
  }

  const hits = searchRes.data?.items ?? [];
  return (
    <div className="od-card" style={{ display: "grid", gap: 10 }}>
      <strong>{t(locale, "p1.ci.title")}</strong>
      <div style={{ display: "flex", gap: 8 }}>
        <input className="od-input" value={searchQ} onChange={(e) => setSearchQ(e.target.value)} placeholder={t(locale, "p1.ci.searchPlaceholder")} />
      </div>
      <div style={{ fontSize: 12 }}>
        {isEn
          ? `Built-in Pipelines: ${(pipesQ.data?.items ?? []).length} · Search Matches: ${hits.length}`
          : `内置流水线：${(pipesQ.data?.items ?? []).length} 条 · 检索命中：${hits.length} 条`}
      </div>
      {hits.length === 0 ? (
        <EmptyState
          title={t(locale, "empty.noData")}
          description={isEn ? "Try searching by service, target, host, or load demo data first." : "请输入关键词检索，或先在工作台一键填充演示数据。"}
        />
      ) : (
        <table className="od-table">
          <thead>
            <tr>
              <th>{isEn ? "Kind" : "类型"}</th>
              <th>ID</th>
              <th>{isEn ? "Name" : "名称"}</th>
              <th>{isEn ? "Project" : "项目"}</th>
              <th>{isEn ? "Environment" : "环境"}</th>
            </tr>
          </thead>
          <tbody>
            {hits.map((r) => (
              <tr key={`${r.kind}-${r.id}`}>
                <td>{r.kind}</td>
                <td className="od-mono">{r.id}</td>
                <td>{r.name}</td>
                <td>{r.projectId}</td>
                <td>{r.environment || "-"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}
