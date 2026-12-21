import React from "react";
import { useQuery } from "@tanstack/react-query";
import { OpsDockApiError, type DirectorySyncDiff, type MintedToken, type OpsDockClient, type PermissionCheckResult } from "@opsdock/sdk";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { EmptyState, StatusBadge } from "@opsdock/ui";

type IamTab = "overview" | "usersGroups" | "abac" | "tokens" | "directory";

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
  const [tab, setTab] = React.useState<IamTab>("overview");
  const [msg, setMsg] = React.useState("");

  // Custom role checkbox matrix form
  const [roleName, setRoleName] = React.useState("staging_deployer");
  const [roleDesc, setRoleDesc] = React.useState("Staging SRE deployer (checkbox matrix)");
  const [checkedActions, setCheckedActions] = React.useState<string[]>([
    "catalog.read",
    "target.read",
    "material.read",
    "release.read",
    "release.preview",
    "release.submit",
  ]);

  // Binding form
  const [bindSub, setBindSub] = React.useState("alice");
  const [bindRole, setBindRole] = React.useState("release_manager");
  const [bindTarget, setBindTarget] = React.useState("T-DEMO-A");

  // Simulator form (supports ABAC environment simulation!)
  const [simSub, setSimSub] = React.useState("alice");
  const [simTarget, setSimTarget] = React.useState("T-DEMO-A");
  const [simAction, setSimAction] = React.useState("release.submit");
  const [simEnv, setSimEnv] = React.useState("");
  const [simRes, setSimRes] = React.useState<PermissionCheckResult | null>(null);

  // Console state
  const [consoleTarget, setConsoleTarget] = React.useState("T-DEMO-A");
  const [activeSessionId, setActiveSessionId] = React.useState("");
  const [cmdText, setCmdText] = React.useState("status --service order-api");

  // Users & Groups forms
  const [newUsername, setNewUsername] = React.useState("bob");
  const [newUserEmail, setNewUserEmail] = React.useState("bob@corp.local");
  const [newGroupName, setNewGroupName] = React.useState("pay-team");
  const [newGroupParent, setNewGroupParent] = React.useState("");
  const [memberGroupId, setMemberGroupId] = React.useState("");
  const [memberUserId, setMemberUserId] = React.useState("bob");

  // ABAC form
  const [abacName, setAbacName] = React.useState("deny-prod-submit");
  const [abacSubject, setAbacSubject] = React.useState("group:pay-team");
  const [abacEffect, setAbacEffect] = React.useState<"allow" | "deny">("deny");
  const [abacAction, setAbacAction] = React.useState("release.submit");
  const [abacEnv, setAbacEnv] = React.useState("prod");
  const [abacProd, setAbacProd] = React.useState("true");

  // PAT / Service Account form
  const [patName, setPatName] = React.useState("ci-deployer-bot");
  const [patPrincipal, setPatPrincipal] = React.useState("alice");
  const [patActions, setPatActions] = React.useState("catalog.read,release.read,release.submit");
  const [patScope, setPatScope] = React.useState("T-DEMO-*");
  const [patTTL, setPatTTL] = React.useState(720);
  const [minted, setMinted] = React.useState<MintedToken | null>(null);

  // Directory Sync & Field Masking
  const [syncProvider, setSyncProvider] = React.useState("ldap");
  const [syncExtGroup, setSyncExtGroup] = React.useState("cn=sre-team,ou=eng");
  const [syncLocalGroup, setSyncLocalGroup] = React.useState("sre-team");
  const [syncRole, setSyncRole] = React.useState("operator");
  const [syncMembers, setSyncMembers] = React.useState("charlie,diana");
  const [syncDiff, setSyncDiff] = React.useState<DirectorySyncDiff | null>(null);
  const [maskRole, setMaskRole] = React.useState("operator");
  const [maskTable, setMaskTable] = React.useState("orders");
  const [maskCol, setMaskCol] = React.useState("phone");
  const [maskMode, setMaskMode] = React.useState<"mask" | "unmask">("mask");

  const catalogQ = useQuery({ queryKey: ["rbac-action-catalog"], queryFn: () => client.getRBACActionCatalog() });
  const rolesQ = useQuery({ queryKey: ["rbac-roles"], queryFn: () => client.listRBACRoles() });
  const bindingsQ = useQuery({ queryKey: ["rbac-bindings"], queryFn: () => client.listRBACBindings() });
  const sessionsQ = useQuery({ queryKey: ["console-sessions"], queryFn: () => client.listConsoleSessions() });
  const usersQ = useQuery({ queryKey: ["iam-users"], queryFn: () => client.listIAMUsers(), enabled: tab === "usersGroups" });
  const groupsQ = useQuery({ queryKey: ["iam-groups"], queryFn: () => client.listIAMGroups(), enabled: tab === "usersGroups" });
  const abacQ = useQuery({ queryKey: ["iam-abac"], queryFn: () => client.listABACRules(), enabled: tab === "abac" });
  const tokensQ = useQuery({ queryKey: ["iam-tokens"], queryFn: () => client.listIAMTokens(), enabled: tab === "tokens" });
  const maskQ = useQuery({ queryKey: ["iam-mask-policies"], queryFn: () => client.listFieldMaskPolicies(), enabled: tab === "directory" });

  const effectiveSessionId = activeSessionId || sessionsQ.data?.items?.[0]?.id || "";
  const transcriptQ = useQuery({
    queryKey: ["console-transcript", effectiveSessionId],
    queryFn: () => client.listConsoleTranscript(effectiveSessionId),
    enabled: Boolean(effectiveSessionId),
  });

  const toggleAction = (act: string) => {
    setCheckedActions((prev) => (prev.includes(act) ? prev.filter((a) => a !== act) : [...prev, act]));
  };

  const toggleGroupAll = (acts: string[]) => {
    const allSelected = acts.every((a) => checkedActions.includes(a));
    if (allSelected) {
      setCheckedActions((prev) => prev.filter((a) => !acts.includes(a)));
    } else {
      setCheckedActions((prev) => Array.from(new Set([...prev, ...acts])));
    }
  };

  const handleErr = (e: unknown) => {
    setMsg(e instanceof OpsDockApiError ? formatErrorMessage(e.code, e.message, locale) : String(e));
  };

  return (
    <div style={{ display: "grid", gap: 14 }} data-testid="rbac-console-panel">
      {/* Header + Sub-Tab Strip */}
      <div className="od-card" style={{ display: "grid", gap: 10 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
          <div>
            <strong style={{ fontSize: 15 }}>{t(locale, "rc.title")}</strong>
            <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 3 }}>{t(locale, "rc.subtitle")}</div>
          </div>
          {msg && <span className="od-badge od-badge-ok" data-testid="iam-feedback-msg">{msg}</span>}
        </div>
        <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
          {(
            [
              ["overview", `${t(locale, "rc.tabMatrix")} & ${t(locale, "rc.tabConsole")}`],
              ["usersGroups", t(locale, "rc.tabUsersGroups")],
              ["abac", t(locale, "rc.tabAbac")],
              ["tokens", t(locale, "rc.tabTokens")],
              ["directory", t(locale, "rc.tabDirectory")],
            ] as Array<[IamTab, string]>
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              data-testid={`iam-tab-${id}`}
              className={`od-btn ${tab === id ? "od-btn-primary" : ""}`}
              onClick={() => setTab(id)}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      {/* TAB 1: Checkbox Role Matrix, Bindings, Simulator & Audited Console */}
      {tab === "overview" && (
        <>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(430px, 1fr))", gap: 14 }}>
            {/* Visual Checkbox Role Permission Matrix */}
            <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                <strong>{t(locale, "rc.rolesTitle")}</strong>
                <span className="od-badge od-mono">{checkedActions.length} {isEn ? "selected" : "已选动作"}</span>
              </div>

              <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                <input
                  className="od-input od-mono"
                  style={{ width: 150 }}
                  value={roleName}
                  onChange={(e) => setRoleName(e.target.value)}
                  placeholder={isEn ? "Role name" : "角色名"}
                  data-testid="rbac-role-name"
                />
                <input
                  className="od-input"
                  style={{ flex: 1, minWidth: 160 }}
                  value={roleDesc}
                  onChange={(e) => setRoleDesc(e.target.value)}
                  placeholder={isEn ? "Role description" : "角色说明"}
                />
                <button
                  type="button"
                  className="od-btn od-btn-primary"
                  disabled={!canWrite || checkedActions.length === 0}
                  data-testid="rbac-save-role-btn"
                  onClick={async () => {
                    try {
                      await client.upsertRBACRole({ name: roleName, description: roleDesc, actions: checkedActions });
                      setMsg(`${roleName} (${checkedActions.length})`);
                      void rolesQ.refetch();
                    } catch (e) {
                      handleErr(e);
                    }
                  }}
                >
                  {t(locale, "rc.saveRoleBtn")}
                </button>
              </div>

              {/* Grouped Permission Checkboxes */}
              <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(215px, 1fr))", gap: 8 }} data-testid="rbac-checkbox-matrix">
                {(catalogQ.data?.groups ?? []).map((grp) => (
                  <div key={grp.id} style={{ border: "1px solid var(--od-border)", borderRadius: 6, padding: 9, background: "var(--od-surface-muted)", display: "grid", gap: 4, alignContent: "start", minWidth: 0 }}>
                    <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6, borderBottom: "1px solid var(--od-border)", paddingBottom: 5 }}>
                      <strong style={{ fontSize: 11.5, lineHeight: 1.3 }}>{isEn ? grp.titleEn : grp.titleZh}</strong>
                      <button type="button" className="od-btn" style={{ padding: "1px 6px", fontSize: 10.5, whiteSpace: "nowrap", flexShrink: 0 }} onClick={() => toggleGroupAll(grp.actions)}>
                        {isEn ? "All" : "全选"}
                      </button>
                    </div>
                    {grp.actions.map((act) => (
                      <label key={act} style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 11, cursor: "pointer", minWidth: 0 }}>
                        <input
                          type="checkbox"
                          style={{ flexShrink: 0 }}
                          checked={checkedActions.includes(act)}
                          onChange={() => toggleAction(act)}
                          data-testid={`perm-chk-${act}`}
                        />
                        <span className="od-mono" style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }} title={act}>{act}</span>
                      </label>
                    ))}
                  </div>
                ))}
              </div>

              {/* Existing Roles Table (click to load into checkbox matrix) */}
              <table className="od-table">
                <thead>
                  <tr>
                    <th>{isEn ? "Role" : "角色"}</th>
                    <th>{isEn ? "Description" : "说明"}</th>
                    <th>{isEn ? "Actions" : "权限数"}</th>
                  </tr>
                </thead>
                <tbody>
                  {(rolesQ.data?.items ?? []).map((r) => (
                    <tr
                      key={r.id}
                      style={{ cursor: "pointer" }}
                      onClick={() => {
                        setRoleName(r.name);
                        setRoleDesc(r.description);
                        if (!r.actions.includes("*")) setCheckedActions(r.actions);
                      }}
                    >
                      <td className="od-mono" style={{ fontWeight: 600 }}>{r.name}</td>
                      <td>{r.description}</td>
                      <td className="od-mono">{r.actions.slice(0, 2).join(", ")}{r.actions.length > 2 ? ` (+${r.actions.length - 2})` : ""}</td>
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
                      handleErr(e);
                    }
                  }}
                >
                  {t(locale, "rc.bindBtn")}
                </button>
              </div>

              {(bindingsQ.data?.items ?? []).length === 0 ? (
                <EmptyState title={t(locale, "empty.noData")} description={isEn ? "Bind a user or group:<name> above to sync live Casbin rules." : "在上方绑定用户或 group:<组名>，即时同步 Casbin 策略。"} />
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

              {/* Live Policy Simulator (Casbin + Nested Groups + ABAC) */}
              <div style={{ borderTop: "1px solid var(--od-border)", paddingTop: 10, display: "grid", gap: 6 }}>
                <strong style={{ fontSize: 12.5 }}>{t(locale, "rc.simTitle")}</strong>
                <div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center" }}>
                  <input className="od-input" style={{ width: 95 }} value={simSub} onChange={(e) => setSimSub(e.target.value)} data-testid="rbac-sim-subject" />
                  <input className="od-input" style={{ width: 95 }} value={simTarget} onChange={(e) => setSimTarget(e.target.value)} data-testid="rbac-sim-target" />
                  <input className="od-input" style={{ width: 120 }} value={simAction} onChange={(e) => setSimAction(e.target.value)} data-testid="rbac-sim-action" />
                  <select className="od-select" style={{ width: 110 }} value={simEnv} onChange={(e) => setSimEnv(e.target.value)}>
                    <option value="">{isEn ? "env: auto" : "环境: 自动"}</option>
                    <option value="staging">env=staging</option>
                    <option value="prod">env=prod</option>
                  </select>
                  <button
                    type="button"
                    className="od-btn"
                    data-testid="rbac-sim-btn"
                    onClick={async () => {
                      const attrs: Record<string, string> = {};
                      if (simEnv) {
                        attrs.environment = simEnv;
                        attrs.isProduction = simEnv === "prod" ? "true" : "false";
                      }
                      const res = await client.checkRBACPermission({
                        subject: simSub,
                        targetId: simTarget,
                        action: simAction,
                        attributes: Object.keys(attrs).length > 0 ? attrs : undefined,
                      });
                      setSimRes(res);
                    }}
                  >
                    {t(locale, "rc.simBtn")}
                  </button>
                </div>
                {simRes && (
                  <div data-testid="rbac-sim-result" className={`od-badge ${simRes.allowed ? "od-badge-ok" : "od-badge-err"}`}>
                    {simRes.allowed ? "ALLOW" : "DENY"} · {simRes.reason}
                    {simRes.resolvedGroups && simRes.resolvedGroups.length > 0 ? ` · groups=[${simRes.resolvedGroups.join(", ")}]` : ""}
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
        </>
      )}

      {/* TAB 2: Users & Nested Groups */}
      {tab === "usersGroups" && (
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(400px, 1fr))", gap: 14 }}>
          <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
            <strong>{isEn ? "Enterprise Users Directory" : "企业用户目录"}</strong>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
              <input className="od-input" style={{ width: 120 }} value={newUsername} onChange={(e) => setNewUsername(e.target.value)} placeholder="username" data-testid="iam-user-name" />
              <input className="od-input" style={{ flex: 1 }} value={newUserEmail} onChange={(e) => setNewUserEmail(e.target.value)} placeholder="email" />
              <button
                type="button"
                className="od-btn od-btn-primary"
                disabled={!canWrite}
                data-testid="iam-user-create-btn"
                onClick={async () => {
                  try {
                    await client.upsertIAMUser({ username: newUsername, email: newUserEmail, displayName: newUsername });
                    setMsg(`User ${newUsername}`);
                    void usersQ.refetch();
                  } catch (e) {
                    handleErr(e);
                  }
                }}
              >
                {isEn ? "Add User" : "添加用户"}
              </button>
            </div>
            <table className="od-table">
              <thead><tr><th>{isEn ? "Username" : "用户名"}</th><th>Email</th><th>{isEn ? "Source" : "来源"}</th><th>{isEn ? "Status" : "状态"}</th></tr></thead>
              <tbody>
                {(usersQ.data?.items ?? []).map((u) => (
                  <tr key={u.id}>
                    <td className="od-mono">{u.username}</td>
                    <td>{u.email || "-"}</td>
                    <td className="od-mono">{u.externalSource || "local"}</td>
                    <td><StatusBadge status={u.status === "active" ? "ok" : "disabled"} label={u.status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
            <strong>{isEn ? "Hierarchical Groups (Recursive Inheritance)" : "分层用户组（嵌套权限继承）"}</strong>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
              <input className="od-input" style={{ width: 130 }} value={newGroupName} onChange={(e) => setNewGroupName(e.target.value)} placeholder={isEn ? "Group name" : "组名"} data-testid="iam-group-name" />
              <select className="od-select" style={{ width: 150 }} value={newGroupParent} onChange={(e) => setNewGroupParent(e.target.value)}>
                <option value="">{isEn ? "No parent group" : "无上级组"}</option>
                {(groupsQ.data?.items ?? []).map((g) => (
                  <option key={g.id} value={g.id}>{g.name}</option>
                ))}
              </select>
              <button
                type="button"
                className="od-btn od-btn-primary"
                disabled={!canWrite}
                data-testid="iam-group-create-btn"
                onClick={async () => {
                  try {
                    const g = await client.upsertIAMGroup({ name: newGroupName, parentGroupId: newGroupParent });
                    setMemberGroupId(g.id);
                    setMsg(`Group ${g.name}`);
                    void groupsQ.refetch();
                  } catch (e) {
                    handleErr(e);
                  }
                }}
              >
                {isEn ? "Create Group" : "创建组"}
              </button>
            </div>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
              <select className="od-select" style={{ width: 160 }} value={memberGroupId} onChange={(e) => setMemberGroupId(e.target.value)}>
                <option value="">{isEn ? "Select group…" : "选择用户组…"}</option>
                {(groupsQ.data?.items ?? []).map((g) => (
                  <option key={g.id} value={g.id}>{g.name}</option>
                ))}
              </select>
              <input className="od-input" style={{ width: 120 }} value={memberUserId} onChange={(e) => setMemberUserId(e.target.value)} placeholder="userId" />
              <button
                type="button"
                className="od-btn"
                disabled={!canWrite || !memberGroupId}
                data-testid="iam-group-add-member-btn"
                onClick={async () => {
                  try {
                    await client.addIAMGroupMember(memberGroupId, memberUserId);
                    setMsg(`${memberUserId} → ${memberGroupId}`);
                  } catch (e) {
                    handleErr(e);
                  }
                }}
              >
                {isEn ? "Assign Member" : "加入组"}
              </button>
            </div>
            <table className="od-table">
              <thead><tr><th>{isEn ? "Group" : "组名"}</th><th>{isEn ? "Parent" : "上级组"}</th><th>{isEn ? "External ID" : "外部标识"}</th></tr></thead>
              <tbody>
                {(groupsQ.data?.items ?? []).map((g) => (
                  <tr key={g.id}>
                    <td className="od-mono">{g.name}</td>
                    <td className="od-mono">{g.parentGroupId || "-"}</td>
                    <td className="od-mono">{g.externalId || "-"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* TAB 3: ABAC Attribute Policies */}
      {tab === "abac" && (
        <div className="od-card" style={{ display: "grid", gap: 10 }} data-testid="iam-abac-panel">
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
            <strong>{isEn ? "ABAC Attribute-Based Access Control (Explicit DENY Always Wins)" : "ABAC 属性访问控制策略（显式 DENY 永远优先）"}</strong>
            <span className="od-badge od-badge-prod">{isEn ? "Evaluated live against target env/prod/tier" : "实时联动目标环境/生产标识/等级"}</span>
          </div>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <input className="od-input" style={{ width: 140 }} value={abacName} onChange={(e) => setAbacName(e.target.value)} placeholder="rule name" data-testid="abac-name" />
            <input className="od-input od-mono" style={{ width: 135 }} value={abacSubject} onChange={(e) => setAbacSubject(e.target.value)} placeholder="group:pay-team" data-testid="abac-subject" />
            <input className="od-input od-mono" style={{ width: 130 }} value={abacAction} onChange={(e) => setAbacAction(e.target.value)} placeholder="release.submit" data-testid="abac-action" />
            <select className="od-select" style={{ width: 110 }} value={abacEnv} onChange={(e) => setAbacEnv(e.target.value)}>
              <option value="*">env=*</option>
              <option value="prod">env=prod</option>
              <option value="staging">env=staging</option>
              <option value="demo">env=demo</option>
            </select>
            <select className="od-select" style={{ width: 115 }} value={abacProd} onChange={(e) => setAbacProd(e.target.value)}>
              <option value="any">prod=any</option>
              <option value="true">prod=true</option>
              <option value="false">prod=false</option>
            </select>
            <select className="od-select" style={{ width: 90 }} value={abacEffect} onChange={(e) => setAbacEffect(e.target.value as "allow" | "deny")}>
              <option value="deny">DENY</option>
              <option value="allow">ALLOW</option>
            </select>
            <button
              type="button"
              className="od-btn od-btn-primary"
              disabled={!canWrite}
              data-testid="abac-create-btn"
              onClick={async () => {
                try {
                  await client.upsertABACRule({
                    name: abacName,
                    subject: abacSubject,
                    effect: abacEffect,
                    action: abacAction,
                    environment: abacEnv,
                    isProduction: abacProd,
                  });
                  setMsg(`ABAC ${abacName}`);
                  void abacQ.refetch();
                } catch (e) {
                  handleErr(e);
                }
              }}
            >
              {t(locale, "rc.addAbacBtn")}
            </button>
          </div>
          <table className="od-table">
            <thead>
              <tr>
                <th>{isEn ? "Name" : "名称"}</th>
                <th>{isEn ? "Subject" : "主体"}</th>
                <th>{isEn ? "Action" : "动作"}</th>
                <th>{isEn ? "Attributes" : "属性条件"}</th>
                <th>{isEn ? "Effect" : "效果"}</th>
                <th>{isEn ? "Remove" : "操作"}</th>
              </tr>
            </thead>
            <tbody>
              {(abacQ.data?.items ?? []).map((r) => (
                <tr key={r.id}>
                  <td style={{ fontWeight: 600 }}>{r.name}</td>
                  <td className="od-mono">{r.subject}</td>
                  <td className="od-mono">{r.action}</td>
                  <td className="od-mono">env={r.environment} · prod={r.isProduction}</td>
                  <td><StatusBadge status={r.effect === "deny" ? "failed" : "ok"} label={r.effect.toUpperCase()} /></td>
                  <td>
                    <button type="button" className="od-btn od-btn-danger" disabled={!canWrite} onClick={() => void client.deleteABACRule(r.id).then(() => abacQ.refetch())}>
                      {t(locale, "rc.revokeBtn")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {/* TAB 4: Scoped PAT & Service Accounts */}
      {tab === "tokens" && (
        <div className="od-card" style={{ display: "grid", gap: 10 }} data-testid="iam-tokens-panel">
          <strong>{isEn ? "Scoped Service Accounts & Personal Access Tokens (PAT)" : "最小权限服务账号与个人访问令牌（PAT）"}</strong>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <input className="od-input" style={{ width: 145 }} value={patName} onChange={(e) => setPatName(e.target.value)} placeholder="token name" data-testid="pat-name-input" />
            <input className="od-input od-mono" style={{ width: 110 }} value={patPrincipal} onChange={(e) => setPatPrincipal(e.target.value)} placeholder="principal" />
            <input className="od-input od-mono" style={{ flex: 1, minWidth: 190 }} value={patActions} onChange={(e) => setPatActions(e.target.value)} placeholder="catalog.read,release.submit" />
            <input className="od-input od-mono" style={{ width: 110 }} value={patScope} onChange={(e) => setPatScope(e.target.value)} placeholder="T-STG-*" />
            <input className="od-input" type="number" style={{ width: 85 }} value={patTTL} onChange={(e) => setPatTTL(Number(e.target.value))} title="TTL hours" />
            <button
              type="button"
              className="od-btn od-btn-primary"
              disabled={!canWrite}
              data-testid="pat-mint-btn"
              onClick={async () => {
                try {
                  const res = await client.mintIAMToken({
                    name: patName,
                    principalId: patPrincipal,
                    tokenType: "pat",
                    allowedActions: patActions.split(",").map((s) => s.trim()).filter(Boolean),
                    targetScope: patScope,
                    ttlHours: patTTL,
                  });
                  setMinted(res);
                  void tokensQ.refetch();
                } catch (e) {
                  handleErr(e);
                }
              }}
            >
              {t(locale, "rc.mintTokenBtn")}
            </button>
          </div>
          {minted && (
            <div data-testid="pat-plaintext-banner" style={{ padding: 10, borderRadius: 6, border: "1px dashed var(--od-accent)", background: "var(--od-accent-soft)", display: "grid", gap: 4 }}>
              <strong style={{ fontSize: 12 }}>{t(locale, "rc.tokenShowOnce")}</strong>
              <code className="od-mono" style={{ wordBreak: "break-all" }}>{minted.plaintext}</code>
            </div>
          )}
          <table className="od-table">
            <thead>
              <tr>
                <th>{isEn ? "Name" : "名称"}</th>
                <th>{isEn ? "Prefix" : "前缀"}</th>
                <th>{isEn ? "Allowed Actions" : "允许动作"}</th>
                <th>{isEn ? "Target Scope" : "目标范围"}</th>
                <th>{isEn ? "Status" : "状态"}</th>
                <th>{isEn ? "Action" : "操作"}</th>
              </tr>
            </thead>
            <tbody>
              {(tokensQ.data?.items ?? []).map((tk) => (
                <tr key={tk.id}>
                  <td style={{ fontWeight: 600 }}>{tk.name}</td>
                  <td className="od-mono">{tk.tokenPrefix}</td>
                  <td className="od-mono">{tk.allowedActions.join(", ")}</td>
                  <td className="od-mono">{tk.targetScope}</td>
                  <td><StatusBadge status={tk.revokedAt ? "failed" : "ok"} label={tk.revokedAt ? "REVOKED" : "ACTIVE"} /></td>
                  <td>
                    <button
                      type="button"
                      className="od-btn od-btn-danger"
                      disabled={!canWrite || Boolean(tk.revokedAt)}
                      onClick={() => void client.revokeIAMToken(tk.id).then(() => tokensQ.refetch())}
                    >
                      {t(locale, "rc.revokeBtn")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {/* TAB 5: Directory Sync & Role-Based SQL Masking */}
      {tab === "directory" && (
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(400px, 1fr))", gap: 14 }}>
          <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
            <strong>{isEn ? "Enterprise Directory Sync (LDAP / SAML / Feishu / DingTalk)" : "企业目录同步（LDAP / SAML / 飞书 / 钉钉）"}</strong>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
              <select className="od-select" style={{ width: 120 }} value={syncProvider} onChange={(e) => setSyncProvider(e.target.value)}>
                <option value="ldap">LDAP / AD</option>
                <option value="saml">SAML 2.0</option>
                <option value="feishu">Feishu / Lark</option>
                <option value="dingtalk">DingTalk</option>
              </select>
              <input className="od-input od-mono" style={{ flex: 1 }} value={syncExtGroup} onChange={(e) => setSyncExtGroup(e.target.value)} />
            </div>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
              <input className="od-input od-mono" style={{ width: 115 }} value={syncLocalGroup} onChange={(e) => setSyncLocalGroup(e.target.value)} placeholder="opsdock group" />
              <input className="od-input od-mono" style={{ width: 115 }} value={syncRole} onChange={(e) => setSyncRole(e.target.value)} placeholder="role" />
              <input className="od-input od-mono" style={{ flex: 1 }} value={syncMembers} onChange={(e) => setSyncMembers(e.target.value)} placeholder="charlie,diana" />
            </div>
            <div style={{ display: "flex", gap: 8 }}>
              <button
                type="button"
                className="od-btn"
                onClick={async () => {
                  const res = await client.previewDirectorySync({
                    provider: syncProvider,
                    mappings: [{ externalGroup: syncExtGroup, opsdockGroup: syncLocalGroup, roleName: syncRole, members: syncMembers.split(",").map((s) => s.trim()).filter(Boolean) }],
                  });
                  setSyncDiff(res);
                }}
              >
                {t(locale, "rc.syncPreviewBtn")}
              </button>
              <button
                type="button"
                className="od-btn od-btn-primary"
                disabled={!canWrite}
                onClick={async () => {
                  const res = await client.applyDirectorySync({
                    provider: syncProvider,
                    mappings: [{ externalGroup: syncExtGroup, opsdockGroup: syncLocalGroup, roleName: syncRole, members: syncMembers.split(",").map((s) => s.trim()).filter(Boolean) }],
                  });
                  setSyncDiff(res);
                  setMsg(`Synced ${res.groupsCreated} group(s)`);
                }}
              >
                {t(locale, "rc.syncApplyBtn")}
              </button>
            </div>
            {syncDiff && (
              <pre className="od-mono" style={{ margin: 0, padding: 10, borderRadius: 6, background: "#0d1117", color: "#86efac", fontSize: 11.5, overflowX: "auto" }}>
                {`[${syncDiff.dryRun ? "DRY-RUN" : "APPLIED"}] ${syncDiff.provider} · groups=${syncDiff.groupsCreated} users=${syncDiff.usersSynced} bindings=${syncDiff.bindingsAdded}\n${syncDiff.changes.join("\n")}`}
              </pre>
            )}
          </div>

          <div className="od-card" style={{ display: "grid", gap: 10, alignContent: "start" }}>
            <strong>{isEn ? "Role-Based SQL Column Masking Policies" : "分角色 SQL 敏感列脱敏策略"}</strong>
            <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
              <input className="od-input od-mono" style={{ width: 105 }} value={maskRole} onChange={(e) => setMaskRole(e.target.value)} placeholder="role" />
              <input className="od-input od-mono" style={{ width: 95 }} value={maskTable} onChange={(e) => setMaskTable(e.target.value)} placeholder="table" />
              <input className="od-input od-mono" style={{ width: 95 }} value={maskCol} onChange={(e) => setMaskCol(e.target.value)} placeholder="column" />
              <select className="od-select" style={{ width: 95 }} value={maskMode} onChange={(e) => setMaskMode(e.target.value as "mask" | "unmask")}>
                <option value="mask">mask</option>
                <option value="unmask">unmask</option>
              </select>
              <button
                type="button"
                className="od-btn od-btn-primary"
                disabled={!canWrite}
                onClick={async () => {
                  await client.upsertFieldMaskPolicy({ roleName: maskRole, tablePattern: maskTable, columnPattern: maskCol, maskMode });
                  void maskQ.refetch();
                }}
              >
                {isEn ? "Save Policy" : "保存策略"}
              </button>
            </div>
            <table className="od-table">
              <thead><tr><th>{isEn ? "Role" : "角色"}</th><th>{isEn ? "Table.Column" : "表.列"}</th><th>{isEn ? "Mode" : "模式"}</th><th></th></tr></thead>
              <tbody>
                {(maskQ.data?.items ?? []).map((p) => (
                  <tr key={p.id}>
                    <td className="od-mono">{p.roleName}</td>
                    <td className="od-mono">{p.tablePattern}.{p.columnPattern}</td>
                    <td><StatusBadge status={p.maskMode === "mask" ? "ok" : "pending"} label={p.maskMode.toUpperCase()} /></td>
                    <td>
                      <button type="button" className="od-btn od-btn-danger" disabled={!canWrite} onClick={() => void client.deleteFieldMaskPolicy(p.id).then(() => maskQ.refetch())}>
                        {t(locale, "rc.revokeBtn")}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
