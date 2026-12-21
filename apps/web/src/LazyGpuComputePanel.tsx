import React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { OpsDockApiError, type OpsDockClient } from "@opsdock/sdk";
import { formatErrorMessage, type Locale } from "@opsdock/client-core";

interface Props {
  client: OpsDockClient;
  locale: Locale;
  hasInventory: boolean;
  hasQuota: boolean;
  hasTelemetry: boolean;
}

function fmtErr(e: unknown, locale: Locale): string {
  if (e instanceof OpsDockApiError) {
    return formatErrorMessage(e.code, e.message, locale);
  }
  return e instanceof Error ? e.message : String(e);
}

export default function LazyGpuComputePanel({ client, locale, hasInventory, hasQuota, hasTelemetry }: Props) {
  const isZh = locale === "zh-CN";
  const queryClient = useQueryClient();
  const initialTab = hasInventory ? "inventory" : hasQuota ? "quota" : "telemetry";
  const [subTab, setSubTab] = React.useState<"inventory" | "quota" | "telemetry">(initialTab);
  const [source, setSource] = React.useState<"sandbox" | "ssh-nvidia-smi" | "dcgm-http" | "k8s-labels">("sandbox");
  const [nodeName, setNodeName] = React.useState("gpu-node-01");
  const [leaseProject, setLeaseProject] = React.useState("default");
  const [leaseCards, setLeaseCards] = React.useState("1");
  const [leaseVRAM, setLeaseVRAM] = React.useState("40960");
  const [leaseTTL, setLeaseTTL] = React.useState("3600");
  const [leaseProtected, setLeaseProtected] = React.useState(true);
  const [msg, setMsg] = React.useState("");
  const [err, setErr] = React.useState("");

  const devicesQ = useQuery({ queryKey: ["v12-gpu-devices"], queryFn: () => client.listGPUDevices(), enabled: hasInventory });
  const quotasQ = useQuery({ queryKey: ["v12-gpu-quotas"], queryFn: () => client.listGPUQuotas(), enabled: hasQuota });
  const leasesQ = useQuery({ queryKey: ["v12-gpu-leases"], queryFn: () => client.listGPULeases(), enabled: hasQuota });
  const telQ = useQuery({ queryKey: ["v12-gpu-tel"], queryFn: () => client.listGPUTelemetry(), enabled: hasTelemetry });
  const recQ = useQuery({ queryKey: ["v12-gpu-rec"], queryFn: () => client.listGPURecommendations(), enabled: hasTelemetry });

  const devices = devicesQ.data?.items ?? [];
  const quotas = quotasQ.data?.items ?? [];
  const leases = leasesQ.data?.items ?? [];
  const samples = telQ.data?.items ?? [];
  const recs = recQ.data?.items ?? [];

  const handleSync = async () => {
    setErr("");
    setMsg("");
    try {
      await client.syncGPUDevices({ source, nodeName: nodeName.trim() || "gpu-node-01" });
      setMsg(isZh ? `已通过 ${source} 同步 GPU 算力台账。` : `Synced GPU inventory via ${source}.`);
      await queryClient.invalidateQueries({ queryKey: ["v12-gpu-devices"] });
    } catch (e) {
      setErr(fmtErr(e, locale));
    }
  };

  const handleToggleCordon = async (uuid: string, current: boolean) => {
    setErr("");
    try {
      await client.cordonGPUDevice(uuid, !current, !current ? "manual fault isolation" : "restored healthy");
      await queryClient.invalidateQueries({ queryKey: ["v12-gpu-devices"] });
    } catch (e) {
      setErr(fmtErr(e, locale));
    }
  };

  const handleRequestLease = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      await client.requestGPULease({
        projectId: leaseProject.trim() || "default",
        cards: Math.max(1, parseInt(leaseCards, 10) || 1),
        vramMiB: Math.max(0, parseInt(leaseVRAM, 10) || 0),
        ttlSeconds: Math.max(60, parseInt(leaseTTL, 10) || 3600),
        preemptionProtected: leaseProtected,
        reason: "console lease request",
      });
      setMsg(isZh ? "GPU TTL 租约申请成功。" : "GPU TTL lease granted.");
      await queryClient.invalidateQueries({ queryKey: ["v12-gpu-leases"] });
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
              {isZh ? "GPU 算力运维中心（基础设施）" : "GPU Compute Operations (Infrastructure)"}
            </h2>
            <p style={{ margin: "4px 0 0", fontSize: 12.5, color: "var(--od-text-muted)" }}>
              {isZh
                ? "插件族 gpu.inventory · gpu.quota · gpu.telemetry；支持 SSH nvidia-smi / DCGM HTTP / K8s 节点标签 / 离线沙箱。"
                : "Plugin family gpu.inventory · gpu.quota · gpu.telemetry; supports SSH nvidia-smi, DCGM HTTP, K8s node labels via ports & offline sandbox."}
            </p>
          </div>
          <div className="od-tab-pill-bar">
            {hasInventory && (
              <button type="button" className={`od-tab-pill ${subTab === "inventory" ? "active" : ""}`} onClick={() => setSubTab("inventory")}>
                {isZh ? "算力台账" : "Inventory"}
              </button>
            )}
            {hasQuota && (
              <button type="button" className={`od-tab-pill ${subTab === "quota" ? "active" : ""}`} onClick={() => setSubTab("quota")}>
                {isZh ? "配额与 TTL 租约" : "Quotas & TTL Leases"}
              </button>
            )}
            {hasTelemetry && (
              <button type="button" className={`od-tab-pill ${subTab === "telemetry" ? "active" : ""}`} onClick={() => setSubTab("telemetry")}>
                {isZh ? "遥测 / XID / FinOps" : "Telemetry & FinOps"}
              </button>
            )}
          </div>
        </div>
        {err && <div className="od-badge od-badge-err" style={{ marginTop: 10 }}>{err}</div>}
        {msg && <div className="od-badge od-badge-ok" style={{ marginTop: 10 }}>{msg}</div>}
      </div>

      {subTab === "inventory" && hasInventory && (
        <div className="od-card">
          <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap", marginBottom: 12 }}>
            <select className="od-select" value={source} onChange={(e) => setSource(e.target.value as typeof source)}>
              <option value="sandbox">sandbox</option>
              <option value="ssh-nvidia-smi">ssh-nvidia-smi</option>
              <option value="dcgm-http">dcgm-http</option>
              <option value="k8s-labels">k8s-labels (via ports)</option>
            </select>
            <input className="od-input" style={{ maxWidth: 200 }} value={nodeName} onChange={(e) => setNodeName(e.target.value)} placeholder="gpu-node-01" />
            <button type="button" className="od-btn od-btn-primary" onClick={() => void handleSync()}>
              {isZh ? "同步 GPU 台账" : "Sync GPU Inventory"}
            </button>
          </div>
          <table className="od-table">
            <thead>
              <tr>
                <th>{isZh ? "节点 / UUID" : "Node / UUID"}</th>
                <th>{isZh ? "型号" : "Model"}</th>
                <th>VRAM (MiB)</th>
                <th>CUDA</th>
                <th>MIG</th>
                <th>{isZh ? "采集源" : "Source"}</th>
                <th>{isZh ? "状态 / 隔离" : "Health / Cordon"}</th>
              </tr>
            </thead>
            <tbody>
              {devices.map((d) => (
                <tr key={d.uuid}>
                  <td className="od-mono">{d.nodeName} / {d.uuid}</td>
                  <td>{d.model}</td>
                  <td className="od-mono">{d.vramMiB}</td>
                  <td className="od-mono">{d.cudaVersion || "-"}</td>
                  <td className="od-mono">{d.migProfile || "-"}</td>
                  <td><span className="od-badge">{d.collectorSource}</span></td>
                  <td>
                    <span className={`od-badge ${d.cordoned || d.healthStatus === "faulty" ? "od-badge-err" : "od-badge-ok"}`}>
                      {d.cordoned ? "cordoned" : d.healthStatus}
                    </span>{" "}
                    <button type="button" className="od-btn" onClick={() => void handleToggleCordon(d.uuid, d.cordoned)}>
                      {d.cordoned ? (isZh ? "解除隔离" : "Uncordon") : (isZh ? "故障隔离" : "Cordon")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "quota" && hasQuota && (
        <>
          <form className="od-card" onSubmit={(e) => void handleRequestLease(e)}>
            <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? "申请 GPU TTL 租约" : "Request GPU TTL Lease"}</h3>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(150px, 1fr))", gap: 8 }}>
              <input className="od-input" value={leaseProject} onChange={(e) => setLeaseProject(e.target.value)} placeholder="projectId" />
              <input className="od-input" type="number" min={1} value={leaseCards} onChange={(e) => setLeaseCards(e.target.value)} placeholder="cards" />
              <input className="od-input" type="number" min={0} value={leaseVRAM} onChange={(e) => setLeaseVRAM(e.target.value)} placeholder="vramMiB" />
              <input className="od-input" type="number" min={60} value={leaseTTL} onChange={(e) => setLeaseTTL(e.target.value)} placeholder="ttlSeconds" />
              <label style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12 }}>
                <input type="checkbox" checked={leaseProtected} onChange={(e) => setLeaseProtected(e.target.checked)} />
                {isZh ? "抢占保护" : "Preemption Protected"}
              </label>
            </div>
            <div style={{ marginTop: 10, display: "flex", gap: 8 }}>
              <button type="submit" className="od-btn od-btn-primary">{isZh ? "申请租约" : "Request Lease"}</button>
              <button type="button" className="od-btn" onClick={() => void client.reclaimGPULeases().then(() => queryClient.invalidateQueries({ queryKey: ["v12-gpu-leases"] }))}>
                {isZh ? "回收超期租约" : "Reclaim Expired"}
              </button>
            </div>
          </form>

          <div className="od-card">
            <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? `活跃与历史 GPU 租约（配额规则 ${quotas.length} 条）` : `GPU TTL Leases (${quotas.length} quota rules)`}</h3>
            <table className="od-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>{isZh ? "项目 / 主体" : "Project / Principal"}</th>
                  <th>{isZh ? "卡数 / 显存" : "Cards / VRAM"}</th>
                  <th>{isZh ? "抢占保护" : "Protection"}</th>
                  <th>{isZh ? "状态 / 到期" : "Status / Expires"}</th>
                  <th>{isZh ? "操作" : "Actions"}</th>
                </tr>
              </thead>
              <tbody>
                {leases.map((l) => (
                  <tr key={l.id}>
                    <td className="od-mono">{l.id}</td>
                    <td className="od-mono">{l.projectId} / {l.principalId}</td>
                    <td className="od-mono">{l.cards} cards · {l.vramMiB} MiB</td>
                    <td><span className={`od-badge ${l.preemptionProtected ? "od-badge-ok" : ""}`}>{l.preemptionProtected ? "protected" : "preemptible"}</span></td>
                    <td className="od-mono">{l.status} · {l.expiresAt.slice(0, 19)}</td>
                    <td style={{ display: "flex", gap: 6 }}>
                      {l.status === "active" && (
                        <>
                          <button type="button" className="od-btn" onClick={() => void client.renewGPULease(l.id, 3600).then(() => queryClient.invalidateQueries({ queryKey: ["v12-gpu-leases"] }))}>
                            {isZh ? "续期 +1h" : "Renew +1h"}
                          </button>
                          <button type="button" className="od-btn od-btn-danger" onClick={() => void client.releaseGPULease(l.id, false, "manual release").then(() => queryClient.invalidateQueries({ queryKey: ["v12-gpu-leases"] }))}>
                            {isZh ? "释放" : "Release"}
                          </button>
                        </>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}

      {subTab === "telemetry" && hasTelemetry && (
        <>
          <div className="od-card">
            <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? "闲置卡 FinOps 建议与故障隔离（只读建议，零自动释放）" : "Idle GPU FinOps & Fault Recommendations (Read-Only Advice)"}</h3>
            {recs.length === 0 ? (
              <div style={{ color: "var(--od-text-muted)", fontSize: 12.5 }}>{isZh ? "暂无闲置或故障告警建议。" : "No idle or fault recommendations."}</div>
            ) : (
              <div style={{ display: "grid", gap: 8 }}>
                {recs.map((r) => (
                  <div key={r.deviceUuid} className={`od-badge ${r.suggestionCode === "fault_cordon" ? "od-badge-err" : "od-badge-warn"}`} style={{ justifyContent: "space-between", padding: "8px 10px" }}>
                    <span>{isZh ? r.messageZh : r.messageEn}</span>
                    <span className="od-mono">{r.deviceUuid}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
          <div className="od-card">
            <h3 style={{ margin: "0 0 10px", fontSize: 14 }}>{isZh ? "GPU 遥测采样（利用率 / 温度 / ECC / XID）" : "GPU Telemetry Samples (Util / Temp / ECC / XID)"}</h3>
            <table className="od-table">
              <thead>
                <tr>
                  <th>Device</th>
                  <th>Util %</th>
                  <th>VRAM (Used/Total)</th>
                  <th>Temp °C</th>
                  <th>ECC (SBE/DBE)</th>
                  <th>XID</th>
                </tr>
              </thead>
              <tbody>
                {samples.map((s) => (
                  <tr key={s.id}>
                    <td className="od-mono">{s.deviceUuid}</td>
                    <td className="od-mono">{s.utilizationPct.toFixed(1)}%</td>
                    <td className="od-mono">{s.memoryUsedMiB} / {s.memoryTotalMiB} MiB</td>
                    <td className="od-mono">{s.temperatureC.toFixed(1)}°C</td>
                    <td className="od-mono">{s.eccSbe} / {s.eccDbe}</td>
                    <td><span className={`od-badge ${s.xidCode > 0 ? "od-badge-err" : "od-badge-ok"}`}>{s.xidCode > 0 ? `XID ${s.xidCode}` : "OK"}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
}
