import React from "react";
import { useQuery } from "@tanstack/react-query";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { OpsDockApiError, type OpsDockClient } from "@opsdock/sdk";
import { StatusBadge } from "@opsdock/ui";

export default function LazyOpsGovPanel(props: { client: OpsDockClient; locale: Locale }) {
  const { client, locale } = props;
  const lcQ = useQuery({ queryKey: ["og-lc"], queryFn: () => client.listServiceLifecycles() });
  const ephQ = useQuery({ queryKey: ["og-eph"], queryFn: () => client.listEphemeralEnvs() });
  const cronQ = useQuery({ queryKey: ["og-cron"], queryFn: () => client.listScheduledJobs() });
  const filesQ = useQuery({ queryKey: ["og-files"], queryFn: () => client.listFileDistributions() });
  const contractsQ = useQuery({ queryKey: ["og-contracts"], queryFn: () => client.listAPIContracts() });
  const apisQ = useQuery({ queryKey: ["og-apis"], queryFn: () => client.listThirdPartyAPIs() });

  const [branch, setBranch] = React.useState("feat/checkout-v3");
  const [prNum, setPrNum] = React.useState(418);
  const [msg, setMsg] = React.useState("");

  return (
    <div style={{ display: "grid", gap: 12 }}>
      <div className="od-card">
        <strong>{t(locale, "p2.opsgov.title")}</strong>
        {msg && <div className="od-badge" style={{ marginTop: 8 }}>{msg}</div>}
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.opsgov.lifecycles")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Service</th><th>Cost Center</th><th>Retention</th><th>Status</th><th>Action</th></tr></thead>
          <tbody>
            {(lcQ.data?.items ?? []).map((x) => (
              <tr key={x.id}>
                <td className="od-mono">{x.serviceId}</td>
                <td>{x.costCenter || "-"}</td>
                <td>{x.retentionDays}d</td>
                <td><StatusBadge status={x.status === "active" ? "succeeded" : "paused"} /></td>
                <td>
                  {x.status === "active" && (
                    <button
                      className="od-btn od-btn-danger"
                      onClick={async () => {
                        setMsg("");
                        try {
                          await client.decommissionService(x.serviceId);
                          setMsg(`Decommissioned ${x.serviceId}`);
                          void lcQ.refetch();
                        } catch (err) {
                          setMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "blocked");
                        }
                      }}
                    >
                      Decommission
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.opsgov.ephemeral")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <input className="od-input" style={{ width: 180 }} value={branch} onChange={(e) => setBranch(e.target.value)} />
          <input className="od-input" type="number" style={{ width: 90 }} value={prNum} onChange={(e) => setPrNum(Number(e.target.value))} />
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              setMsg("");
              try {
                await client.createEphemeralEnv({ branch, prNumber: prNum });
                void ephQ.refetch();
              } catch (err) {
                setMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            Create Preview Env
          </button>
        </div>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Branch / PR</th><th>Namespace</th><th>Domain</th><th>Status</th><th>Action</th></tr></thead>
          <tbody>
            {(ephQ.data?.items ?? []).map((e) => (
              <tr key={e.id}>
                <td className="od-mono">{e.branch} (#{e.prNumber})</td>
                <td className="od-mono">{e.namespace}</td>
                <td className="od-mono">{e.domain}</td>
                <td><StatusBadge status={e.status === "running" ? "succeeded" : "paused"} /></td>
                <td>
                  {e.status === "running" && (
                    <button className="od-btn" onClick={() => void client.reclaimEphemeralEnv(e.id).then(() => ephQ.refetch())}>
                      Reclaim
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.opsgov.cronFiles")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Cron Job</th><th>Expr</th><th>Dangerous</th><th>Missed Policy</th><th>Status</th></tr></thead>
          <tbody>
            {(cronQ.data?.items ?? []).map((j) => (
              <tr key={j.id}>
                <td className="od-mono">{j.name}</td>
                <td className="od-mono">{j.cronExpr}</td>
                <td>{j.dangerous ? "YES" : "no"}</td>
                <td className="od-mono">{j.missedPolicy}</td>
                <td><StatusBadge status={j.status === "pending_confirmation" ? "failed" : "succeeded"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
        <table className="od-table" style={{ marginTop: 10 }}>
          <thead><tr><th>Host</th><th>Path</th><th>SHA-256</th><th>Verified</th></tr></thead>
          <tbody>
            {(filesQ.data?.items ?? []).map((f) => (
              <tr key={f.id}>
                <td className="od-mono">{f.targetHost}</td>
                <td className="od-mono">{f.destPath}</td>
                <td className="od-mono">{f.sha256.slice(0, 16)}…</td>
                <td><StatusBadge status={f.verified ? "succeeded" : "failed"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.opsgov.apiVendor")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Service</th><th>Version</th><th>Breaking Changes</th><th>Consumers</th></tr></thead>
          <tbody>
            {(contractsQ.data?.items ?? []).map((c) => (
              <tr key={c.id}>
                <td className="od-mono">{c.serviceId}</td>
                <td className="od-mono">{c.version}</td>
                <td className="od-mono">{c.breakingChanges.join("; ") || "none"}</td>
                <td>{c.consumers.join(", ") || "-"}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <table className="od-table" style={{ marginTop: 10 }}>
          <thead><tr><th>Vendor</th><th>Service</th><th>Quota</th><th>CredRef</th><th>Status</th></tr></thead>
          <tbody>
            {(apisQ.data?.items ?? []).map((a) => (
              <tr key={a.id}>
                <td>{a.vendor}</td>
                <td className="od-mono">{a.serviceId}</td>
                <td>{a.usedQuota}/{a.dailyQuota}</td>
                <td className="od-mono">{a.credRef}</td>
                <td><StatusBadge status={a.status === "healthy" ? "succeeded" : "failed"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
