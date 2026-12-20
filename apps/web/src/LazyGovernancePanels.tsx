import React from "react";
import { useQuery } from "@tanstack/react-query";
import { t, type Locale } from "@opsdock/client-core";
import { type OpsDockClient } from "@opsdock/sdk";
import { StatusBadge } from "@opsdock/ui";

export default function LazyGovernancePanels(props: { client: OpsDockClient; locale: Locale }) {
  const { client, locale } = props;
  const relsQ = useQuery({ queryKey: ["gov-rels"], queryFn: () => client.listRelations() });
  const polsQ = useQuery({ queryKey: ["gov-pols"], queryFn: () => client.listApprovalPolicies() });
  const alertsQ = useQuery({ queryKey: ["gov-alerts"], queryFn: () => client.listAlerts() });
  const metricsQ = useQuery({ queryKey: ["gov-metrics"], queryFn: () => client.getPlatformMetrics() });

  const m = metricsQ.data;

  return (
    <div style={{ display: "grid", gap: 12 }}>
      <div className="od-card">
        <strong>{t(locale, "gov.title")}</strong>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(4, 1fr)", gap: 10, marginTop: 10 }}>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{t(locale, "gov.metrics")}</div>
            <div className="od-mono" style={{ fontSize: 16, fontWeight: 700, marginTop: 4 }}>{m?.storageDriver || "-"}</div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Active Nodes</div>
            <div style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>{m?.activeNodes ?? 0}</div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Enabled Plugins</div>
            <div style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>{m ? `${m.enabledPlugins}/${m.totalPlugins}` : "-"}</div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Firing Alerts</div>
            <div style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>{m?.firingAlerts ?? 0}</div>
          </div>
        </div>
      </div>

      <div className="od-card">
        <strong>{t(locale, "gov.topology")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>From</th><th>Relation</th><th>To</th><th>Source</th></tr></thead>
          <tbody>
            {(relsQ.data?.items ?? []).map((r) => (
              <tr key={r.id}>
                <td className="od-mono">{r.fromKind}/{r.fromId}</td>
                <td>{r.relationType}</td>
                <td className="od-mono">{r.toKind}/{r.toId}</td>
                <td>{r.source}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "gov.policies")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>ID</th><th>Env</th><th>Tier</th><th>Action</th><th>Mode</th><th>Required</th></tr></thead>
          <tbody>
            {(polsQ.data?.items ?? []).map((p) => (
              <tr key={p.id}>
                <td className="od-mono">{p.id}</td><td>{p.environment}</td><td>{p.serviceTier}</td>
                <td className="od-mono">{p.action}</td><td><StatusBadge status={p.mode} /></td><td>{p.requiredApprovals}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "gov.alerts")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Fingerprint</th><th>Target</th><th>Severity</th><th>Repeats</th><th>Status</th><th>Action</th></tr></thead>
          <tbody>
            {(alertsQ.data?.items ?? []).map((a) => (
              <tr key={a.id}>
                <td className="od-mono">{a.fingerprint}</td><td className="od-mono">{a.targetId || "-"}</td>
                <td><StatusBadge status={a.severity} /></td><td>{a.repeatCount}</td><td><StatusBadge status={a.status} /></td>
                <td>
                  {a.status === "firing" && (
                    <button className="od-btn od-btn-primary" onClick={() => void client.ackAlert(a.id).then(() => alertsQ.refetch())}>
                      {t(locale, "gov.ack")}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
