import React from "react";
import { useQuery } from "@tanstack/react-query";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { OpsDockApiError, type OpsDockClient, type MultiArchCheck } from "@opsdock/sdk";
import { StatusBadge } from "@opsdock/ui";

export default function LazyP2InsightsPanel(props: { client: OpsDockClient; locale: Locale }) {
  const { client, locale } = props;
  const [envFilter, setEnvFilter] = React.useState("");
  const doraQ = useQuery({ queryKey: ["p2-dora", envFilter], queryFn: () => client.getDORAReport(envFilter || undefined) });
  const trainsQ = useQuery({ queryKey: ["p2-trains"], queryFn: () => client.listReleaseTrains() });
  const redisQ = useQuery({ queryKey: ["p2-redis"], queryFn: () => client.listRedisSources() });

  const [trainName, setTrainName] = React.useState("2026-W51");
  const [trainVer, setTrainVer] = React.useState("v2.1.0");
  const [trainMsg, setTrainMsg] = React.useState("");

  const [archTarget, setArchTarget] = React.useState("prod-a");
  const [archList, setArchList] = React.useState("linux/amd64,linux/arm64");
  const [archRes, setArchRes] = React.useState<MultiArchCheck | null>(null);
  const [archErr, setArchErr] = React.useState("");

  const [selectedRedis, setSelectedRedis] = React.useState("");
  const [redisCmd, setRedisCmd] = React.useState("GET");
  const [redisKey, setRedisKey] = React.useState("session:demo");
  const [redisOut, setRedisOut] = React.useState("");
  const [redisErr, setRedisErr] = React.useState("");

  const dora = doraQ.data;
  const sources = redisQ.data?.items ?? [];
  const activeRedisId = selectedRedis || sources[0]?.id || "";

  return (
    <div style={{ display: "grid", gap: 12 }}>
      <div className="od-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
          <strong>{t(locale, "p2.insights.title")}</strong>
          <select className="od-select" style={{ width: 150 }} value={envFilter} onChange={(e) => setEnvFilter(e.target.value)}>
            <option value="">{locale === "zh-CN" ? "全部环境" : "All Environments"}</option>
            <option value="prod">prod</option>
            <option value="staging">staging</option>
            <option value="dev">dev</option>
          </select>
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(4, 1fr)", gap: 10, marginTop: 10 }}>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{t(locale, "p2.insights.dora")}</div>
            <div style={{ fontSize: 20, fontWeight: 700, marginTop: 4 }}>{dora?.totalReleases ?? 0}</div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Change Failure Rate</div>
            <div style={{ fontSize: 20, fontWeight: 700, marginTop: 4 }}>
              {dora ? `${(dora.changeFailureRate * 100).toFixed(1)}%` : "-"}
            </div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Avg MTTR (s)</div>
            <div style={{ fontSize: 20, fontWeight: 700, marginTop: 4 }}>
              {dora ? dora.avgMttrSeconds.toFixed(1) : "-"}
            </div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Avg Approval Wait (s)</div>
            <div style={{ fontSize: 20, fontWeight: 700, marginTop: 4 }}>
              {dora ? dora.avgApprovalWaitSec.toFixed(1) : "-"}
            </div>
          </div>
        </div>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.insights.trains")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <input className="od-input" style={{ width: 160 }} value={trainName} onChange={(e) => setTrainName(e.target.value)} placeholder="Train Name" />
          <input className="od-input" style={{ width: 120 }} value={trainVer} onChange={(e) => setTrainVer(e.target.value)} placeholder="Version" />
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              setTrainMsg("");
              try {
                await client.createReleaseTrain({ name: trainName, version: trainVer, services: { "order-api": "oci-01" }, status: "frozen" });
                setTrainMsg(locale === "zh-CN" ? "发布列车已冻结创建" : "Release train created");
                void trainsQ.refetch();
              } catch (err) {
                setTrainMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            {t(locale, "p2.insights.createTrain")}
          </button>
          {trainMsg && <span className="od-badge">{trainMsg}</span>}
        </div>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>ID</th><th>Name</th><th>Version</th><th>Services</th><th>Status</th></tr></thead>
          <tbody>
            {(trainsQ.data?.items ?? []).map((tr) => (
              <tr key={tr.id}>
                <td className="od-mono">{tr.id}</td>
                <td>{tr.name}</td>
                <td className="od-mono">{tr.version}</td>
                <td className="od-mono">{Object.entries(tr.services).map(([k, v]) => `${k}@${v}`).join(", ")}</td>
                <td><StatusBadge status={tr.status} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.insights.multiarch")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <input className="od-input" style={{ width: 140 }} value={archTarget} onChange={(e) => setArchTarget(e.target.value)} placeholder="Target ID" />
          <input className="od-input" style={{ width: 260 }} value={archList} onChange={(e) => setArchList(e.target.value)} placeholder="linux/amd64,linux/arm64" />
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              setArchErr("");
              try {
                const res = await client.checkMultiArch(archTarget.trim(), archList.split(",").map((s) => s.trim()).filter(Boolean));
                setArchRes(res);
              } catch (err) {
                setArchRes(null);
                setArchErr(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            {t(locale, "p2.insights.runCheck")}
          </button>
        </div>
        {archErr && <div className="od-badge od-badge-danger" style={{ marginTop: 8 }}>{archErr}</div>}
        {archRes && (
          <div className="od-mono" style={{ marginTop: 8, fontSize: 12 }}>
            {archRes.targetId} ({archRes.targetOs}/{archRes.targetArch}) →{" "}
            <StatusBadge status={archRes.compatible ? "succeeded" : "failed"} /> {archRes.reason}
          </div>
        )}
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.insights.redis")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <select className="od-select" style={{ width: 180 }} value={activeRedisId} onChange={(e) => setSelectedRedis(e.target.value)}>
            {sources.map((s) => <option key={s.id} value={s.id}>{s.name} ({s.environment})</option>)}
          </select>
          <select className="od-select" style={{ width: 110 }} value={redisCmd} onChange={(e) => setRedisCmd(e.target.value)}>
            <option value="GET">GET</option>
            <option value="TTL">TTL</option>
            <option value="TYPE">TYPE</option>
            <option value="EXISTS">EXISTS</option>
            <option value="HGETALL">HGETALL</option>
          </select>
          <input className="od-input" style={{ width: 220 }} value={redisKey} onChange={(e) => setRedisKey(e.target.value)} placeholder="Key (allowed prefix)" />
          <button
            className="od-btn od-btn-primary"
            disabled={!activeRedisId}
            onClick={async () => {
              setRedisErr("");
              setRedisOut("");
              try {
                const res = await client.execRedisReadOnly(activeRedisId, redisCmd, redisKey ? [redisKey] : []);
                setRedisOut(`${res.command} ${res.key || ""} => ${res.result}`);
              } catch (err) {
                setRedisErr(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            {t(locale, "p2.insights.execRedis")}
          </button>
        </div>
        {redisErr && <div className="od-badge od-badge-danger" style={{ marginTop: 8 }}>{redisErr}</div>}
        {redisOut && <pre className="od-mono" style={{ marginTop: 8, padding: 8, background: "var(--od-bg)", borderRadius: 6 }}>{redisOut}</pre>}
      </div>
    </div>
  );
}
