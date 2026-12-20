import React from "react";
import { t, type Locale } from "@opsdock/client-core";
import { Search } from "lucide-react";

export interface PaletteEntry {
  id: string;
  label: string;
  group: string;
  keywords?: string;
  onSelect: () => void;
}

export function CommandPalette({
  open,
  locale,
  entries,
  onClose,
}: {
  open: boolean;
  locale: Locale;
  entries: PaletteEntry[];
  onClose: () => void;
}) {
  const [query, setQuery] = React.useState("");
  const [activeIdx, setActiveIdx] = React.useState(0);
  const inputRef = React.useRef<HTMLInputElement>(null);

  React.useEffect(() => {
    if (open) {
      setQuery("");
      setActiveIdx(0);
      setTimeout(() => inputRef.current?.focus(), 0);
    }
  }, [open]);

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return entries;
    return entries.filter((e) => `${e.label} ${e.group} ${e.keywords ?? ""}`.toLowerCase().includes(q));
  }, [entries, query]);

  React.useEffect(() => {
    setActiveIdx(0);
  }, [query]);

  if (!open) return null;

  return (
    <div
      className="od-modal-backdrop"
      data-testid="cmdk-modal"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="od-cmdk-modal"
        role="dialog"
        aria-modal="true"
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            onClose();
          } else if (e.key === "ArrowDown") {
            e.preventDefault();
            setActiveIdx((i) => Math.min(i + 1, Math.max(0, filtered.length - 1)));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setActiveIdx((i) => Math.max(0, i - 1));
          } else if (e.key === "Enter" && filtered[activeIdx]) {
            e.preventDefault();
            filtered[activeIdx].onSelect();
            onClose();
          }
        }}
      >
        <div style={{ display: "flex", alignItems: "center", paddingLeft: 12, borderBottom: "1px solid var(--od-border)" }}>
          <Search size={14} style={{ color: "var(--od-text-muted)", flexShrink: 0 }} />
          <input
            ref={inputRef}
            className="od-cmdk-input"
            style={{ borderBottom: 0 }}
            data-testid="cmdk-input"
            placeholder={t(locale, "cmdk.placeholder")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <div style={{ maxHeight: 320, overflowY: "auto", padding: 6, display: "grid", gap: 2 }}>
          {filtered.length === 0 ? (
            <div style={{ padding: 20, textAlign: "center", color: "var(--od-text-muted)", fontSize: 12 }}>
              {t(locale, "cmdk.empty")}
            </div>
          ) : (
            filtered.map((item, idx) => (
              <button
                key={item.id}
                type="button"
                data-testid={`cmdk-item-${item.id}`}
                className={`od-cmdk-item ${idx === activeIdx ? "od-cmdk-item-active" : ""}`}
                onMouseEnter={() => setActiveIdx(idx)}
                onClick={() => {
                  item.onSelect();
                  onClose();
                }}
              >
                <span>{item.label}</span>
                <span className="od-badge">{item.group}</span>
              </button>
            ))
          )}
        </div>
        <div
          style={{
            borderTop: "1px solid var(--od-border)",
            padding: "6px 12px",
            display: "flex",
            justifyContent: "space-between",
            fontSize: 11,
            color: "var(--od-text-muted)",
            background: "var(--od-surface-muted)",
          }}
        >
          <span>{t(locale, "cmdk.hint")}</span>
          <span className="od-kbd">Esc</span>
        </div>
      </div>
    </div>
  );
}
