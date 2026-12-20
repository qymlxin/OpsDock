import React from "react";
import { useQuery } from "@tanstack/react-query";
import { t, type Locale } from "@opsdock/client-core";
import { type AuditExportArchive, type OpsDockClient } from "@opsdock/sdk";
import { StatusBadge } from "@opsdock/ui";

export default function LazyEcosystemPanel(props: { client: OpsDockClient; locale: Locale }) {
  const { client, locale } = props;
  const slosQ = useQuery({ queryKey: ["eco-slos"], queryFn: () => client.listSLOs() });
  const incQ = useQuery({ queryKey: ["eco-inc"], queryFn: () => client.listIncidents() });
  const mqQ = useQuery({ queryKey: ["eco-mq"], queryFn: () => client.listMQTopics() });
  const dialQ = useQuery({ queryKey: ["eco-dial"], queryFn: () => client.listDialectCapabilities() });
  const cfgQ = useQuery({ queryKey: ["eco-cfg"], queryFn: () => client.listExternalConfigs() });
  const gitopsQ = useQuery({ queryKey: ["eco-gitops"], queryFn: () => client.listGitOpsSyncStates() });
  const patchQ = useQuery({ queryKey: ["eco-patch"], queryFn: () => client.listOSPatchBatches() });
  const quotaQ = useQuery({ queryKey: ["eco-quota"], queryFn: () => client.listRunnerQuotaPools() });
  const rotQ = useQuery({ queryKey: ["eco-rot"], queryFn: () => client.listCredentialRotations() });

  const [exportRes, setExportRes] = React.useState<AuditExportArchive | null>(null);

  return (
    <div style={{ display: "grid", gap: 12 }}>
      <div className="od-card" style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
        <strong>{t(locale, "eco.title")}</strong>
        <button
          className="od-btn od-btn-primary"
          onClick={async () => {
            const res = await client.exportAuditArchive(90);
            setExportRes(res);
          }}
        >
          {t(locale, "eco.exportAudit")}
        </button>
      </div>
      {exportRes && (
        <div className="od-card od-mono" style={{ fontSize: 12 }}>
          Exported {exportRes.eventCount} events ({exportRes.retentionDays}d retention) · {exportRes.archiveSha256} · self-audited
        </div>
      )}

      <div className="od-card">
        <strong>{t(locale, "eco.sre")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Service</th><th>Target</th><th>Budget Remaining</th><th>Traffic</th><th>Release Policy</th></tr></thead>
          <tbody>
            {(slosQ.data?.items ?? []).map((s) => (
              <tr key={s.id}>
                <td className="od-mono">{s.serviceId}</td>
                <td>{s.targetAvailability}%</td>
                <td>
                  <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                    <span className="od-mono">{s.budgetRemainingPct.toFixed(1)}%</span>
                    <svg width="80" height="8" aria-label="slo-budget-bar">
                      <rect x="0" y="0" width="80" height="8" rx="4" fill="var(--od-border)" />
                      <rect x="0" y="0" width={Math.max(2, Math.min(80, (s.budgetRemainingPct / 100) * 80))} height="8" rx="4" fill={s.releaseRestricted ? "#ef4444" : "#10b981"} />
                    </svg>
                  </div>
                </td>
                <td>{s.trafficState}</td>
                <td><StatusBadge status={s.releaseRestricted ? "failed" : "succeeded"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
        <table className="od-table" style={{ marginTop: 10 }}>
          <thead><tr><th>Incident</th><th>Service</th><th>Severity</th><th>Commander</th><th>Status</th></tr></thead>
          <tbody>
            {(incQ.data?.items ?? []).map((i) => (
              <tr key={i.id}>
                <td className="od-mono">{i.id}</td>
                <td className="od-mono">{i.serviceId}</td>
                <td><StatusBadge status={i.severity} /></td>
                <td>{i.commander}</td>
                <td>{i.status}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "eco.mqDialects")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Engine</th><th>Connect</th><th>Read</th><th>AST</th><th>Audit</th><th>DML</th><th>Restore</th><th>Note</th></tr></thead>
          <tbody>
            {(dialQ.data?.items ?? []).map((d) => (
              <tr key={d.engine}>
                <td className="od-mono">{d.engine}</td>
                <td>{d.connect ? "✓" : "—"}</td>
                <td>{d.readQuery ? "✓" : "—"}</td>
                <td>{d.astParse ? "✓" : "—"}</td>
                <td>{d.audit ? "✓" : "—"}</td>
                <td>{d.dmlWrite ? "✓" : "—"}</td>
                <td>{d.restore ? "✓" : "—"}</td>
                <td style={{ color: "var(--od-text-muted)", fontSize: 11 }}>{d.unsupportedNote || "full"}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {(mqQ.data?.items ?? []).length > 0 && (
          <table className="od-table" style={{ marginTop: 10 }}>
            <thead><tr><th>Broker</th><th>Topic</th><th>Group</th><th>Lag</th><th>DLQ</th></tr></thead>
            <tbody>
              {(mqQ.data?.items ?? []).map((m) => (
                <tr key={m.id}>
                  <td>{m.broker}</td>
                  <td className="od-mono">{m.topic}</td>
                  <td className="od-mono">{m.consumerGroup}</td>
                  <td>{m.lag}</td>
                  <td>{m.dlqCount}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="od-card">
        <strong>{t(locale, "eco.connectors")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Provider / Tool</th><th>Key / App</th><th>Writer / Git</th><th>Status</th></tr></thead>
          <tbody>
            {(cfgQ.data?.items ?? []).map((c) => (
              <tr key={c.id}>
                <td>{c.provider}</td>
                <td className="od-mono">{c.configKey}</td>
                <td>{c.singleWriter}</td>
                <td><StatusBadge status={c.driftDetected ? "failed" : "succeeded"} /></td>
              </tr>
            ))}
            {(gitopsQ.data?.items ?? []).map((g) => (
              <tr key={g.id}>
                <td>{g.tool}</td>
                <td className="od-mono">{g.application}</td>
                <td>git={String(g.gitMerged)} ready={String(g.workloadReady)}</td>
                <td><StatusBadge status={g.releaseStatus === "synced" ? "succeeded" : "paused"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "eco.gov")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Control</th><th>Target / Project</th><th>Progress</th><th>Status</th></tr></thead>
          <tbody>
            {(patchQ.data?.items ?? []).map((p) => (
              <tr key={p.id}>
                <td>OS Patch · {p.batchName}</td>
                <td className="od-mono">{p.baselineVersion}</td>
                <td>failed={p.failedNodes.length} incomplete={p.incompleteNodes.length}</td>
                <td><StatusBadge status={p.status === "completed" ? "succeeded" : "failed"} /></td>
              </tr>
            ))}
            {(quotaQ.data?.items ?? []).map((q) => (
              <tr key={q.id}>
                <td>CI Pool · {q.id}</td>
                <td className="od-mono">{q.projectId}</td>
                <td>{q.activeJobs}/{q.maxConcurrent} (protected={String(q.protectedPool)})</td>
                <td><StatusBadge status={q.activeJobs >= q.maxConcurrent ? "paused" : "succeeded"} /></td>
              </tr>
            ))}
            {(rotQ.data?.items ?? []).map((r) => (
              <tr key={r.id}>
                <td>Rotation · {r.kind}</td>
                <td className="od-mono">{r.targetId}</td>
                <td>verified={String(r.newCredVerified)} retired={String(r.oldCredRetired)}</td>
                <td><StatusBadge status={r.status === "completed" ? "succeeded" : "paused"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
