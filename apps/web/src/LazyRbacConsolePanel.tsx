import React from "react";
import { useQuery } from "@tanstack/react-query";
import { OpsDockApiError, type OpsDockClient, type PermissionCheckResult } from "@opsdock/sdk";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { EmptyState, StatusBadge } from "@opsdock/ui";

export default function LazyRbacConsolePanel({
  client,
  locale,
  canWrite,
}: {
  client: OpsDockClient;
  locale: Locale;
  canWrite: boolean;
}) {
  const isEn = locale === "en-US";
  const [msg, setMsg] = React.useState("");

  // Binding form
  const [bindSub, setBindSub] = React.useState("alice");
  const [bindRole, setBindRole] = React.useState("release_manager");
  const [bindTarget, setBindTarget] = React.useState("T-DEMO-A");

  // Simulator form
  const [simSub, setSimSub] = React.useState("alice");
  const [simTarget, setSimTarget] = React.useState("T-DEMO-A");
  const [simAction, setSimAction] = React.useState("release.submit");
  const [simRes, setSimRes] = React.useState<PermissionCheckResult | null>(null);

  // Console state
  const [consoleTarget, setConsoleTarget] = React.useState("T-DEMO-A");
  const [activeSessionId, setActiveSessionId] = React.useState("");
  const [cmdText, setCmdText] = React.useState("status --service order-api");

  const rolesQ = useQuery({ queryKey: ["rbac-roles"], queryFn: () => client.listRBACRoles() });
  const bindingsQ = useQuery({ queryKey: ["rbac-bindings"], queryFn: () => client.listRBACBindings() });
  const sessionsQ = useQuery({ queryKey: ["console-sessions"], queryFn: () => client.listConsoleSessions() });

  const effectiveSessionId = activeSessionId || sessionsQ.data?.items?.[0]?.id || "";
  const transcriptQ = useQuery({
    queryKey: ["console-transcript", effectiveSessionId],
    queryFn: () => client.listConsoleTranscript(effectiveSessionId),
    enabled: Boolean(effectiveSessionId),
  });

  return (
    <div style={{ display: "grid", gap: 14 }} data-testid="rbac-console-panel">
      <div className="od-card" style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
        <div>
          <strong style={{ fontSize: 15 }}>{t(locale, "rc.title")}</strong>
          <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 3 }}>{t(locale, "rc.subtitle")}</div>
        </div>
        {msg && <span className="od-badge od-badge-ok">{msg}</span>}
      </div>

      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(420px, 1fr))", gap: 14 }}>
        {/* Roles Matrix */}
        <div className="od-card">
          <strong>{t(locale, "rc.rolesTitle")}</strong>
          <table className="od-table" style={{ marginTop: 8 }}>
            <thead>
              <tr>
                <th>{isEn ? "Role" : "角色"}</th>
                <th>{isEn ? "Description" : "说明"}</th>
                <th>{isEn ? "Actions" : "动作数"}</th>
              </tr>
            </thead>
            <tbody>
              {(rolesQ.data?.items ?? []).map((r) => (
                <tr key={r.id}>
                  <td className="od-mono" style={{ fontWeight: 600 }}>{r.name}</td>
                  <td>{r.description}</td>
                  <td className="od-mono">{r.actions.slice(0, 3).join(", ")}{r.actions.length > 3 ? ` (+${r.actions.length - 3})` : ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {/* Bindings & Live Permission Simulator */}
        <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
          <strong>{t(locale, "rc.bindingsTitle")}</strong>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <input className="od-input" style={{ width: 120 }} value={bindSub} onChange={(e) => setBindSub(e.target.value)} placeholder={t(locale, "rc.subject")} data-testid="rbac-bind-subject" />
            <select className="od-select" style={{ width: 145 }} value={bindRole} onChange={(e) => setBindRole(e.target.value)} data-testid="rbac-bind-role">
              {(rolesQ.data?.items ?? []).map((r) => (
                <option key={r.id} value={r.name}>{r.name}</option>
              ))}
            </select>
            <input className="od-input" style={{ width: 115 }} value={bindTarget} onChange={(e) => setBindTarget(e.target.value)} placeholder={t(locale, "rc.target")} data-testid="rbac-bind-target" />
            <button
              type="button"
              className="od-btn od-btn-primary"
              disabled={!canWrite}
              data-testid="rbac-bind-btn"
              onClick={async () => {
                try {
                  await client.createRBACBinding({ subject: bindSub, roleId: bindRole, targetId: bindTarget, effect: "allow" });
                  setMsg(`${bindSub} → ${bindRole} (${bindTarget})`);
                  void bindingsQ.refetch();
                } catch (e) {
                  setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : "Error");
                }
              }}
            >
              {t(locale, "rc.bindBtn")}
            </button>
          </div>

          {(bindingsQ.data?.items ?? []).length === 0 ? (
            <EmptyState title={t(locale, "empty.noData")} description={isEn ? "Bind a subject to a role above to sync live Casbin rules." : "在上方创建主体绑定，即时同步 Casbin 策略。"} />
          ) : (
            <table className="od-table">
              <thead>
                <tr>
                  <th>{isEn ? "Subject" : "主体"}</th>
                  <th>{isEn ? "Role" : "角色"}</th>
                  <th>{isEn ? "Target" : "目标"}</th>
                  <th>{isEn ? "Action" : "操作"}</th>
                </tr>
              </thead>
              <tbody>
                {(bindingsQ.data?.items ?? []).map((b) => (
                  <tr key={b.id}>
                    <td className="od-mono">{b.subject}</td>
                    <td className="od-mono">{b.roleId}</td>
                    <td className="od-mono">{b.targetId}</td>
                    <td>
                      <button
                        type="button"
                        className="od-btn od-btn-danger"
                        disabled={!canWrite}
                        onClick={() => void client.deleteRBACBinding(b.id).then(() => bindingsQ.refetch())}
                      >
                        {t(locale, "rc.revokeBtn")}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {/* Simulator */}
          <div style={{ borderTop: "1px solid var(--od-border)", paddingTop: 10, display: "grid", gap: 6 }}>
            <strong style={{ fontSize: 12.5 }}>{t(locale, "rc.simTitle")}</strong>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center" }}>
              <input className="od-input" style={{ width: 100 }} value={simSub} onChange={(e) => setSimSub(e.target.value)} data-testid="rbac-sim-subject" />
              <input className="od-input" style={{ width: 105 }} value={simTarget} onChange={(e) => setSimTarget(e.target.value)} data-testid="rbac-sim-target" />
              <input className="od-input" style={{ width: 130 }} value={simAction} onChange={(e) => setSimAction(e.target.value)} data-testid="rbac-sim-action" />
              <button
                type="button"
                className="od-btn"
                data-testid="rbac-sim-btn"
                onClick={async () => {
                  const res = await client.checkRBACPermission({ subject: simSub, targetId: simTarget, action: simAction });
                  setSimRes(res);
                }}
              >
                {t(locale, "rc.simBtn")}
              </button>
            </div>
            {simRes && (
              <div data-testid="rbac-sim-result" className={`od-badge ${simRes.allowed ? "od-badge-ok" : "od-badge-err"}`}>
                {simRes.allowed ? "ALLOW" : "DENY"} · {simRes.reason}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Controlled Audited Console */}
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
          <strong>{t(locale, "rc.consoleTitle")}</strong>
          <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
            <input className="od-input" style={{ width: 130 }} value={consoleTarget} onChange={(e) => setConsoleTarget(e.target.value)} data-testid="console-target-input" />
            <button
              type="button"
              className="od-btn od-btn-primary"
              data-testid="console-open-btn"
              onClick={async () => {
                const s = await client.createConsoleSession({ targetId: consoleTarget, reason: "workbench inspection" });
                setActiveSessionId(s.id);
                void sessionsQ.refetch();
              }}
            >
              {t(locale, "rc.openSession")}
            </button>
          </div>
        </div>

        <div className="od-badge od-badge-prod" style={{ padding: "7px 10px", justifyContent: "flex-start" }}>
          {t(locale, "rc.consoleGuard")}
        </div>

        {effectiveSessionId && (
          <>
            <div style={{ display: "flex", gap: 8 }}>
              <input
                className="od-input od-mono"
                value={cmdText}
                onChange={(e) => setCmdText(e.target.value)}
                placeholder={t(locale, "rc.cmdPlaceholder")}
                data-testid="console-cmd-input"
              />
              <button
                type="button"
                className="od-btn od-btn-primary"
                style={{ whiteSpace: "nowrap", flexShrink: 0 }}
                data-testid="console-exec-btn"
                onClick={async () => {
                  await client.execConsoleCommand(effectiveSessionId, cmdText);
                  void transcriptQ.refetch();
                }}
              >
                {t(locale, "rc.execBtn")}
              </button>
            </div>
            <div
              data-testid="console-transcript"
              className="od-mono"
              style={{
                background: "#0d1117",
                color: "#e6edf3",
                borderRadius: 6,
                padding: 12,
                minHeight: 130,
                display: "grid",
                gap: 6,
                alignContent: "start",
              }}
            >
              {(transcriptQ.data?.items ?? []).length === 0 ? (
                <div style={{ color: "#8b949e" }}># session {effectiveSessionId} ready</div>
              ) : (
                (transcriptQ.data?.items ?? []).map((en) => (
                  <div key={en.id} style={{ display: "grid", gap: 2 }}>
                    <div>
                      <span style={{ color: "#58a6ff" }}>${" "}</span>
                      <span>{en.command}</span>
                      <span style={{ marginLeft: 8 }}><StatusBadge status={en.outcome === "executed" ? "ok" : "failed"} label={en.outcome} /></span>
                    </div>
                    <div style={{ color: en.outcome === "blocked" ? "#f85149" : "#3fb950" }}>{en.output}</div>
                  </div>
                ))
              )}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
