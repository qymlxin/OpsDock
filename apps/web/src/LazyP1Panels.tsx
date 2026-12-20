import React from "react";
import { useQuery } from "@tanstack/react-query";
import { OpsDockApiError, type OpsDockClient } from "@opsdock/sdk";
import { formatErrorMessage } from "@opsdock/client-core";
import { StatusBadge } from "@opsdock/ui";

export type P1Tab = "ops" | "db" | "access" | "gateway" | "ci";

export default function LazyP1Panels(props: { tab: P1Tab; client: OpsDockClient }) {
  const { tab, client } = props;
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
    return (
      <div style={{ display: "grid", gap: 12 }}>
        <div className="od-card">
          <strong>主机资产清单与受控作业（OPS-01..06）</strong>
          {msg && <div style={{ fontSize: 12, marginTop: 6 }}>{msg}</div>}
          <div style={{ display: "flex", gap: 8, marginTop: 8 }}>
            <input className="od-input" value={hostName} onChange={(e) => setHostName(e.target.value)} placeholder="主机名称" />
            <input className="od-input" value={hostAddr} onChange={(e) => setHostAddr(e.target.value)} placeholder="主机地址" />
            <button
              className="od-btn od-btn-primary"
              onClick={() =>
                void client
                  .createHost({ name: hostName, address: hostAddr, sshPort: 22, networkZone: "default", os: "linux", arch: "amd64" })
                  .then(() => {
                    setMsg("主机已登记");
                    void hostsQ.refetch();
                  })
                  .catch((e) => setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message) : "登记失败"))
              }
            >
              登记主机
            </button>
          </div>
          <table className="od-table" style={{ marginTop: 10 }}>
            <thead><tr><th>ID</th><th>名称</th><th>地址</th><th>网络域</th><th>状态</th></tr></thead>
            <tbody>
              {(hostsQ.data?.items ?? []).map((h) => (
                <tr key={h.id}>
                  <td className="od-mono">{h.id}</td><td>{h.name}</td><td className="od-mono">{h.address}:{h.sshPort}</td><td>{h.networkZone}</td><td><StatusBadge status={h.status} /></td>
                </tr>
              ))}
            </tbody>
          </table>
          <div style={{ marginTop: 12, fontSize: 12, color: "var(--od-text-muted)" }}>
            已注册作业模板：{(jtQ.data?.items ?? []).length} 个 · 历史作业执行：{(jrunsQ.data?.items ?? []).length} 次
          </div>
        </div>
      </div>
    );
  }

  if (tab === "db") {
    const firstDs = selectedDS || dsQ.data?.items?.[0]?.id || "";
    return (
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <strong>数据库只读脱敏工作台与变更工单（DB-01..08）</strong>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <select className="od-input" value={firstDs} onChange={(e) => setSelectedDS(e.target.value)}>
            {(dsQ.data?.items ?? []).map((d) => (
              <option key={d.id} value={d.id}>{d.name} ({d.engine})</option>
            ))}
          </select>
          <button
            className="od-btn od-btn-primary"
            disabled={!firstDs}
            onClick={() =>
              void client
                .queryDataSource(firstDs, sqlText, 50)
                .then((res) => setQueryOut(JSON.stringify(res, null, 2)))
                .catch((e) => setQueryOut(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message) : "查询失败"))
            }
          >
            执行只读查询
          </button>
        </div>
        <textarea className="od-input od-mono" rows={3} value={sqlText} onChange={(e) => setSqlText(e.target.value)} />
        {queryOut && <pre className="od-mono" style={{ fontSize: 12, maxHeight: 240, overflow: "auto" }}>{queryOut}</pre>}
        <div style={{ fontSize: 12, color: "var(--od-text-muted)" }}>
          SQL 变更工单：{(ticketsQ.data?.items ?? []).length} 条
        </div>
      </div>
    );
  }

  if (tab === "access") {
    return (
      <div className="od-card">
        <strong>临时授权与应急破窗（IAM-07 / IAM-10）</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>ID</th><th>主体</th><th>目标</th><th>动作</th><th>应急破窗</th><th>状态</th><th>过期时间</th></tr></thead>
          <tbody>
            {(grantsQ.data?.items ?? []).map((g) => (
              <tr key={g.id}>
                <td className="od-mono">{g.id}</td><td className="od-mono">{g.principalId}</td><td className="od-mono">{g.targetId}</td>
                <td className="od-mono">{g.action}</td><td>{g.isEmergency ? "是（需复盘）" : "否"}</td><td><StatusBadge status={g.status} /></td>
                <td className="od-mono">{g.expiresAt}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }

  if (tab === "gateway") {
    return (
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <strong>网关域名、金丝雀路由与 NGINX 配置预览（GW-01..03 / REL-08）</strong>
        <div style={{ fontSize: 12 }}>域名数：{(domsQ.data?.items ?? []).length} · 路由数：{(routesQ.data?.items ?? []).length}</div>
        <pre className="od-mono" style={{ fontSize: 12, background: "var(--od-bg)", padding: 10, borderRadius: 6 }}>
          {nginxQ.data?.nginxConf || "# 暂无网关配置"}
        </pre>
      </div>
    );
  }

  return (
    <div className="od-card" style={{ display: "grid", gap: 10 }}>
      <strong>内置轻量 CI 与全局权限过滤检索（CI-04..07 / CAT-06）</strong>
      <div style={{ display: "flex", gap: 8 }}>
        <input className="od-input" value={searchQ} onChange={(e) => setSearchQ(e.target.value)} placeholder="按服务/目标/主机/数据源/路由检索..." />
      </div>
      <div style={{ fontSize: 12 }}>内置流水线：{(pipesQ.data?.items ?? []).length} 条 · 检索命中：{(searchRes.data?.items ?? []).length} 条</div>
      <table className="od-table">
        <thead><tr><th>类型</th><th>ID</th><th>名称</th><th>项目</th><th>环境</th></tr></thead>
        <tbody>
          {(searchRes.data?.items ?? []).map((r) => (
            <tr key={`${r.kind}-${r.id}`}>
              <td>{r.kind}</td><td className="od-mono">{r.id}</td><td>{r.name}</td><td>{r.projectId}</td><td>{r.environment || "-"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
