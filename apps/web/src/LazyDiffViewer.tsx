import React from "react";

// Dedicated async chunk loaded ONLY when user opens source/diff drawer (never in initial bundle per A5).
export default function LazyDiffViewer({ title, renderedDiff }: { title: string; renderedDiff: string }) {
  return (
    <div className="od-card" data-testid="lazy-diff-viewer">
      <div style={{ fontWeight: 600, marginBottom: 6 }}>{title}</div>
      <pre className="od-mono" style={{ margin: 0, overflow: "auto", maxHeight: 260, background: "var(--od-surface-muted)", padding: 10, borderRadius: 4 }}>
        {renderedDiff || "(no rendered diff)"}
      </pre>
    </div>
  );
}
