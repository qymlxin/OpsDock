import React from "react";
import { useQuery } from "@tanstack/react-query";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { OpsDockApiError, type OpsDockClient, type PolicySimulationResult } from "@opsdock/sdk";
import { StatusBadge } from "@opsdock/ui";

export default function LazyCloudOpsPanel(props: { client: OpsDockClient; locale: Locale }) {
  const { client, locale } = props;
  const costQ = useQuery({ queryKey: ["p2-cost"], queryFn: () => client.getCostAllocationReport() });
  const assetsQ = useQuery({ queryKey: ["p2-assets"], queryFn: () => client.listCloudAssets() });
  const accountsQ = useQuery({ queryKey: ["p2-accounts"], queryFn: () => client.listCloudAccounts() });
  const flagsQ = useQuery({ queryKey: ["p2-flags"], queryFn: () => client.listFeatureFlags() });
  const consumersQ = useQuery({ queryKey: ["p2-consumers"], queryFn: () => client.listAPIConsumers() });
  const runbooksQ = useQuery({ queryKey: ["p2-runbooks"], queryFn: () => client.listRunbooks() });

  const [flagKey, setFlagKey] = React.useState("checkout.canary_v2");
  const [flagPct, setFlagPct] = React.useState(25);
  const [consumerName, setConsumerName] = React.useState("partner-sync");
  const [issuedKey, setIssuedKey] = React.useState("");

  const [simAction, setSimAction] = React.useState("release.execute");
  const [simEffect, setSimEffect] = React.useState<"allow" | "deny">("deny");
  const [simRes, setSimRes] = React.useState<PolicySimulationResult | null>(null);
  const [errMsg, setErrMsg] = React.useState("");

  const cost = costQ.data;

  return (
    <div style={{ display: "grid", gap: 12 }}>
      <div className="od-card">
        <strong>{t(locale, "p2.cloud.title")}</strong>
        <div className="od-badge" style={{ marginTop: 8, display: "block" }}>
          {t(locale, "p2.cloud.guard")}
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(4, 1fr)", gap: 10, marginTop: 10 }}>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Total Monthly (USD)</div>
            <div className="od-mono" style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>
              ${(cost?.totalMonthlyUsd ?? 0).toFixed(2)}
            </div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Unallocated (USD)</div>
            <div className="od-mono" style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>
              ${(cost?.unallocatedUsd ?? 0).toFixed(2)}
            </div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Idle (&gt;=14d) / Public</div>
            <div style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>
              {cost ? `${cost.idleAssets.length} / ${cost.publicExposedAssets.length}` : "0 / 0"}
            </div>
          </div>
          <div className="od-card">
            <div style={{ fontSize: 11, color: "var(--od-text-muted)" }}>Cloud Accounts</div>
            <div style={{ fontSize: 18, fontWeight: 700, marginTop: 4 }}>
              {accountsQ.data?.items.length ?? 0}
            </div>
          </div>
        </div>
      </div>

      {errMsg && <div className="od-badge od-badge-danger">{errMsg}</div>}

      <div className="od-card">
        <strong>{t(locale, "p2.cloud.assets")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Asset</th><th>Kind</th><th>Project</th><th>Idle</th><th>Public</th><th>$/mo</th></tr></thead>
          <tbody>
            {(assetsQ.data?.items ?? []).map((a) => (
              <tr key={a.id}>
                <td className="od-mono">{a.name}</td>
                <td>{a.kind}</td>
                <td>{a.projectId || "unallocated"}</td>
                <td>{a.idleDays}d</td>
                <td><StatusBadge status={a.publicExposed ? "failed" : "succeeded"} /></td>
                <td className="od-mono">${a.monthlyCostUsd.toFixed(2)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.cloud.flags")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <input className="od-input" style={{ width: 200 }} value={flagKey} onChange={(e) => setFlagKey(e.target.value)} />
          <input className="od-input" type="number" style={{ width: 80 }} value={flagPct} onChange={(e) => setFlagPct(Number(e.target.value))} />
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              setErrMsg("");
              try {
                await client.upsertFeatureFlag({ key: flagKey, enabled: true, rolloutPct: flagPct });
                void flagsQ.refetch();
              } catch (err) {
                setErrMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            Save Flag
          </button>
        </div>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Key</th><th>Rollout</th><th>Owner</th><th>Status</th></tr></thead>
          <tbody>
            {(flagsQ.data?.items ?? []).map((f) => (
              <tr key={f.id}>
                <td className="od-mono">{f.key}</td>
                <td>{f.rolloutPct}%</td>
                <td>{f.owner}</td>
                <td><StatusBadge status={f.enabled ? "succeeded" : "paused"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.cloud.consumers")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <input className="od-input" style={{ width: 180 }} value={consumerName} onChange={(e) => setConsumerName(e.target.value)} />
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              setErrMsg("");
              try {
                const res = await client.createAPIConsumer({ name: consumerName, scopes: ["release.read"] });
                setIssuedKey(res.plainKey);
                void consumersQ.refetch();
              } catch (err) {
                setErrMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            Issue Key
          </button>
          {issuedKey && <span className="od-badge od-mono">One-time key: {issuedKey}</span>}
        </div>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Name</th><th>Key Hash</th><th>Scopes</th><th>Status</th><th>Action</th></tr></thead>
          <tbody>
            {(consumersQ.data?.items ?? []).map((c) => (
              <tr key={c.id}>
                <td>{c.name}</td>
                <td className="od-mono">{c.keyHash}</td>
                <td className="od-mono">{c.scopes.join(", ")}</td>
                <td><StatusBadge status={c.status === "active" ? "succeeded" : "failed"} /></td>
                <td>
                  {c.status === "active" && (
                    <button className="od-btn od-btn-danger" onClick={() => void client.revokeAPIConsumer(c.id).then(() => consumersQ.refetch())}>
                      {t(locale, "p2.cloud.revoke")}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.cloud.simulate")}</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 8 }}>
          <input className="od-input" style={{ width: 180 }} value={simAction} onChange={(e) => setSimAction(e.target.value)} />
          <select className="od-select" style={{ width: 110 }} value={simEffect} onChange={(e) => setSimEffect(e.target.value as "allow" | "deny")}>
            <option value="deny">deny</option>
            <option value="allow">allow</option>
          </select>
          <button
            className="od-btn od-btn-primary"
            onClick={async () => {
              setErrMsg("");
              try {
                const res = await client.simulatePolicyChange({
                  action: simAction,
                  environment: "prod",
                  targetRoles: simEffect === "deny" ? ["admin"] : ["operator"],
                  effect: simEffect,
                  candidates: [
                    { principalId: "alice-admin", roles: ["admin"] },
                    { principalId: "carol-op", roles: ["operator"] },
                    { principalId: "bob-viewer", roles: ["viewer"] },
                  ],
                });
                setSimRes(res);
              } catch (err) {
                setErrMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message, locale) : "failed");
              }
            }}
          >
            Simulate
          </button>
        </div>
        {simRes && (
          <pre className="od-mono" style={{ marginTop: 8, padding: 8, background: "var(--od-bg)", borderRadius: 6 }}>
            {`action=${simRes.action} effect=${simRes.effect} mutated=${simRes.mutated} impacted=[${simRes.impactedPrincipals.join(",")}] newlyDenied=[${simRes.newlyDenied.join(",")}] newlyAllowed=[${simRes.newlyAllowed.join(",")}]`}
          </pre>
        )}
      </div>

      <div className="od-card">
        <strong>{t(locale, "p2.cloud.runbooks")}</strong>
        <table className="od-table" style={{ marginTop: 8 }}>
          <thead><tr><th>Service</th><th>Title</th><th>Version</th><th>Owner</th></tr></thead>
          <tbody>
            {(runbooksQ.data?.items ?? []).map((rb) => (
              <tr key={rb.id}>
                <td className="od-mono">{rb.serviceId}</td>
                <td>{rb.title}</td>
                <td>v{rb.version}</td>
                <td>{rb.owner}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
