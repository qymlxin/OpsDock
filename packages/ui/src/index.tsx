import React from "react";
import { parseSchemaForm, type DiffRow, type Locale } from "@opsdock/client-core";
import { AlertTriangle, CheckCircle2, Inbox, Info, ShieldAlert } from "lucide-react";

export function StatusBadge({ status, label }: { status: string; label?: string }) {
  const text = label || status;
  let cls = "od-badge";
  if (["succeeded", "approved", "healthy", "active", "started", "ok", "ready"].includes(status)) {
    cls += " od-badge-ok";
  } else if (["failed", "rejected", "unhealthy", "revoked", "error", "deny"].includes(status)) {
    cls += " od-badge-err";
  } else if (["paused", "pending_approval", "pending", "result_unknown", "partial_failure", "draining"].includes(status)) {
    cls += " od-badge-warn";
  }
  return <span className={cls}>{text}</span>;
}

export function EnvironmentBadge({
  env,
  isProduction,
  locale = "zh-CN",
}: {
  env: string;
  isProduction?: boolean;
  locale?: Locale;
}) {
  if (isProduction || env === "prod") {
    return (
      <span className="od-badge od-badge-prod">
        <ShieldAlert size={11} /> {locale === "en-US" ? `PROD ${env}` : `生产 ${env}`}
      </span>
    );
  }
  return <span className="od-badge">{env || "demo"}</span>;
}

export function EmptyState({
  title,
  description,
  action,
}: {
  title: string;
  description?: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="od-empty" data-testid="empty-state">
      <Inbox size={18} style={{ opacity: 0.65 }} />
      <div style={{ fontWeight: 600, color: "var(--od-text)", fontSize: 12.5 }}>{title}</div>
      {description && <div style={{ fontSize: 12, maxWidth: 460 }}>{description}</div>}
      {action && <div style={{ marginTop: 4 }}>{action}</div>}
    </div>
  );
}

export function GenericSchemaForm({
  schemaJson,
  uiHintsJson,
  initialValues,
  disabled,
  locale = "zh-CN",
  onSave,
}: {
  schemaJson: string;
  uiHintsJson?: string;
  initialValues?: Record<string, unknown>;
  disabled?: boolean;
  locale?: Locale;
  onSave: (values: Record<string, unknown>) => void;
}) {
  const parsed = React.useMemo(() => parseSchemaForm(schemaJson, uiHintsJson), [schemaJson, uiHintsJson]);
  const [values, setValues] = React.useState<Record<string, unknown>>(initialValues ?? {});
  const isEn = locale === "en-US";

  React.useEffect(() => {
    setValues(initialValues ?? {});
  }, [initialValues]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!parsed.canSave || disabled) return;
    onSave(values);
  };

  return (
    <form onSubmit={handleSubmit} className="od-card" style={{ display: "grid", gap: 10 }}>
      {!parsed.canSave && (
        <div className="od-badge od-badge-err" style={{ padding: "6px 8px", display: "flex", gap: 6 }}>
          <AlertTriangle size={14} />
          <span>{parsed.reason}</span>
        </div>
      )}
      {parsed.fields.map((f) => (
        <label key={f.name} style={{ display: "grid", gap: 4 }}>
          <span style={{ fontSize: 12, fontWeight: 500 }}>
            {f.label} {f.required && <span style={{ color: "var(--od-danger)" }}>*</span>}
            <span className="od-mono" style={{ color: "var(--od-text-muted)", marginLeft: 6 }}>({f.name})</span>
          </span>
          {f.kind === "enum" && (
            <select
              className="od-select"
              disabled={disabled}
              value={String(values[f.name] ?? "")}
              onChange={(e) => setValues((v) => ({ ...v, [f.name]: e.target.value }))}
            >
              <option value="">{isEn ? "Select…" : "请选择"}</option>
              {f.enumValues?.map((opt) => (
                <option key={opt} value={opt}>{opt}</option>
              ))}
            </select>
          )}
          {f.kind === "string" && (
            <input
              className="od-input"
              disabled={disabled}
              value={String(values[f.name] ?? "")}
              onChange={(e) => setValues((v) => ({ ...v, [f.name]: e.target.value }))}
            />
          )}
          {f.kind === "number" && (
            <input
              type="number"
              className="od-input"
              disabled={disabled}
              value={values[f.name] !== undefined ? String(values[f.name]) : ""}
              onChange={(e) => setValues((v) => ({ ...v, [f.name]: e.target.value === "" ? undefined : Number(e.target.value) }))}
            />
          )}
          {f.kind === "boolean" && (
            <input
              type="checkbox"
              disabled={disabled}
              checked={Boolean(values[f.name])}
              onChange={(e) => setValues((v) => ({ ...v, [f.name]: e.target.checked }))}
            />
          )}
          {f.kind === "unsupported" && (
            <div className="od-badge od-badge-warn" style={{ padding: "4px 8px" }}>
              <Info size={12} /> {isEn ? "Specialized field preserved read-only; edit with a supported client" : "专用字段只读保留，请使用支持的客户端编辑"}
            </div>
          )}
        </label>
      ))}
      <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
        <button
          type="submit"
          className="od-btn od-btn-primary"
          disabled={disabled || !parsed.canSave}
          data-testid="schema-form-save"
        >
          <CheckCircle2 size={13} /> {isEn ? "Save Material Parameters" : "保存物料参数"}
        </button>
      </div>
    </form>
  );
}

export function DiffTable({
  rows,
  showUnchanged,
  locale = "zh-CN",
}: {
  rows: DiffRow[];
  showUnchanged: boolean;
  locale?: Locale;
}) {
  const isEn = locale === "en-US";
  const visible = showUnchanged ? rows : rows.filter((r) => r.changed);
  if (visible.length === 0) {
    return (
      <div style={{ color: "var(--od-text-muted)", padding: 12 }}>
        {isEn ? "No changed bindings (toggle to inspect full effective set)" : "当前无变化绑定（可展开查看完整组合）"}
      </div>
    );
  }
  return (
    <table className="od-table">
      <thead>
        <tr>
          <th>{isEn ? "Target" : "目标"}</th>
          <th>{isEn ? "Role" : "角色"}</th>
          <th>{isEn ? "Type" : "类型"}</th>
          <th>{isEn ? "Current" : "当前版本"}</th>
          <th>{isEn ? "Candidate" : "候选版本"}</th>
          <th>{isEn ? "Source" : "来源"}</th>
          <th>{isEn ? "Reversible" : "可回退"}</th>
        </tr>
      </thead>
      <tbody>
        {visible.map((r) => (
          <tr key={`${r.targetId}:${r.roleName}`}>
            <td className="od-mono">{r.targetId}</td>
            <td className="od-mono">{r.roleName}</td>
            <td className="od-mono">{r.type}</td>
            <td className="od-mono">{r.currentVersion}</td>
            <td className="od-mono" style={{ fontWeight: r.changed ? 600 : 400 }}>{r.candidateVersion}</td>
            <td>{r.source === "override" ? (isEn ? "Target Override" : "目标覆盖") : (isEn ? "Shared Binding" : "公共绑定")}</td>
            <td>{r.reversible ? (isEn ? "Yes" : "是") : (isEn ? "No (manual plan)" : "否（需人工预案）")}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

// Lazy-loaded text diff viewer slot (Monaco loaded on demand only in Web/Desktop, never initial bundle)
export const LazyCodeDiff = React.lazy(async () => ({
  default: ({ before, after }: { before: string; after: string }) => (
    <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
      <pre className="od-card od-mono" style={{ margin: 0, overflow: "auto", maxHeight: 240 }}>{before || "(empty)"}</pre>
      <pre className="od-card od-mono" style={{ margin: 0, overflow: "auto", maxHeight: 240 }}>{after || "(empty)"}</pre>
    </div>
  ),
}));
