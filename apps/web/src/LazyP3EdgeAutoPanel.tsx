import React from "react";
import { useQuery } from "@tanstack/react-query";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { OpsDockApiError, type OpsDockClient, type GatewayMigrationCheck } from "@opsdock/sdk";
import { StatusBadge } from "@opsdock/ui";

export default function LazyP3EdgeAutoPanel(props: { client: OpsDockClient; locale: Locale }) {
  const { client, locale } = props;
  const nodesQ = useQuery({ queryKey: ["p3-nodes"], queryFn: () => client.listEdgeNodes() });
  const rulesQ = useQuery({ queryKey: ["p3-rules"], queryFn: () => client.listRemediationRules() });
  const iacQ = useQuery({ queryKey: ["p3-iac"], queryFn: () => client.listIaCPlans() });
  const drQ = useQuery({ queryKey: ["p3-dr"], queryFn: () => client.listDRDrills() });

  const [targetGW, setTargetGW] = React.useState("kubernetes-gateway-api");
  const [gwCheck, setGwCheck] = React.useState<GatewayMigrationCheck | null>(null);
  const [msg, setMsg] = React.useState("");

  return (
    <div style={{ display: "grid", gap: 12 }}>
      <div className="od-card">
        <strong>{t(locale, "p3.edgeauto.title")}</strong>
        {msg && <div className="od-badge" style={{ marginTop: 8 }}>{msg}</div>}
      </div>

      <div className="od-card">
        <strong>{t(locale, "p3.edgeauto.nodes")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Node</th><th>Site / Group</th><th>Arch</th><th>Version</th><th>Busy</th><th>Action</th></tr></thead>
          <tbody>
            {(nodesQ.data?.items ?? []).map((n) => (
              <tr key={n.id}>
                <td className="od-mono">{n.id}</td>
                <td>{n.site} / {n.deviceGroup}</td>
                <td className="od-mono">{n.arch}</td>
                <td className="od-mono">{n.currentVersion || "-"}</td>
                <td><StatusBadge status={n.busyWindow ? "paused" : "succeeded"} /></td>
                <td>
                  <button
                    className="od-btn od-btn-primary"
                    onClick={async () => {
                      setMsg("");
                      try {
                        const dec = await client.reconcileEdgeNode(n.id);
                        setMsg(`Synced ${n.id}: applied=[${dec.appliedVersions.join(",")}] skippedExpired=[${dec.skippedExpired.join(",")}] deferredBusy=[${dec.deferredBusy.join(",")}]`);
                        void nodesQ.refetch();
                      } catch (err) {
                        setMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
                      }
                    }}
                  >
                    Reconcile
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p3.edgeauto.heal")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Alert</th><th>Runbook</th><th>Triggers / Max</th><th>Circuit</th><th>Status</th><th>Action</th></tr></thead>
          <tbody>
            {(rulesQ.data?.items ?? []).map((r) => (
              <tr key={r.id}>
                <td className="od-mono">{r.alertFingerprint}</td>
                <td className="od-mono">{r.runbookId}</td>
                <td>{r.triggerCount} / {r.maxRetries}</td>
                <td><StatusBadge status={r.circuitOpen ? "failed" : "succeeded"} /></td>
                <td>{r.status}</td>
                <td>
                  <button
                    className="od-btn"
                    onClick={async () => {
                      const res = await client.triggerRemediation(r.id);
                      setMsg(`${res.ruleId}: executed=${res.executed} circuitOpen=${res.circuitOpen} (${res.reason})`);
                      void rulesQ.refetch();
                    }}
                  >
                    Trigger
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p3.edgeauto.iacDr")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>IaC Plan</th><th>Provider</th><th>Destroy</th><th>Backup Verified</th><th>Status</th></tr></thead>
          <tbody>
            {(iacQ.data?.items ?? []).map((p) => (
              <tr key={p.id}>
                <td className="od-mono">{p.id}</td>
                <td>{p.provider}</td>
                <td>{p.destroyCount}</td>
                <td><StatusBadge status={p.backupVerified ? "succeeded" : "failed"} /></td>
                <td><StatusBadge status={p.status} /></td>
              </tr>
            ))}
          </tbody>
        </table>
        <table className="od-table" style={{ marginTop: 10 }}>
          <thead><tr><th>DR Drill</th><th>Regions</th><th>Lag / RPO</th><th>Consistency</th><th>Status</th></tr></thead>
          <tbody>
            {(drQ.data?.items ?? []).map((d) => (
              <tr key={d.id}>
                <td className="od-mono">{d.id}</td>
                <td>{d.sourceRegion} → {d.targetRegion}</td>
                <td>{d.replicationLagSec}s / {d.rpoSeconds}s</td>
                <td><StatusBadge status={d.consistencyOk ? "succeeded" : "failed"} /></td>
                <td><StatusBadge status={d.status === "passed" ? "succeeded" : "failed"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p3.edgeauto.gw")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <select className="od-select" style={{ width: 220 }} value={targetGW} onChange={(e) => setTargetGW(e.target.value)}>
            <option value="kubernetes-gateway-api">kubernetes-gateway-api</option>
            <option value="apisix">apisix</option>
            <option value="traefik">traefik</option>
          </select>
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              const res = await client.checkGatewayMigration("nginx", targetGW, [
                "nginx.ingress.kubernetes.io/auth-url",
                "cors-allow-origin",
              ]);
              setGwCheck(res);
            }}
          >
            Check Migration
          </button>
        </div>
        {gwCheck && (
          <pre className="od-mono" style={{ marginTop: 8, padding: 8, background: "var(--od-bg)", borderRadius: 6 }}>
            {`${gwCheck.sourceGateway} -> ${gwCheck.targetGateway} | compatible=${gwCheck.compatible} | incompatible=${gwCheck.incompatiblePolicies.join("; ") || "none"}`}
          </pre>
        )}
      </div>
    </div>
  );
}
