import React from "react";
import { t, type Locale } from "@opsdock/client-core";
import { CheckCircle2, Sparkles } from "lucide-react";

export interface OnboardingCardProps {
  locale: Locale;
  serviceCount: number;
  targetCount: number;
  materialCount: number;
  releaseCount: number;
  seeding: boolean;
  seedMessage: string;
  onSeedDemo: () => void;
  onNavigate: (tab: "services" | "materials" | "releases") => void;
  onDismiss: () => void;
}

export function OnboardingCard({
  locale,
  serviceCount,
  targetCount,
  materialCount,
  releaseCount,
  seeding,
  seedMessage,
  onSeedDemo,
  onNavigate,
  onDismiss,
}: OnboardingCardProps) {
  const steps = [
    {
      done: serviceCount > 0,
      count: serviceCount,
      title: t(locale, "wb.onboarding.step1Title"),
      desc: t(locale, "wb.onboarding.step1Desc"),
      cta: t(locale, "wb.onboarding.step1Cta"),
      targetTab: "services" as const,
    },
    {
      done: targetCount > 0,
      count: targetCount,
      title: t(locale, "wb.onboarding.step2Title"),
      desc: t(locale, "wb.onboarding.step2Desc"),
      cta: t(locale, "wb.onboarding.step2Cta"),
      targetTab: "services" as const,
    },
    {
      done: materialCount > 0,
      count: materialCount,
      title: t(locale, "wb.onboarding.step3Title"),
      desc: t(locale, "wb.onboarding.step3Desc"),
      cta: t(locale, "wb.onboarding.step3Cta"),
      targetTab: "materials" as const,
    },
    {
      done: releaseCount > 0,
      count: releaseCount,
      title: t(locale, "wb.onboarding.step4Title"),
      desc: t(locale, "wb.onboarding.step4Desc"),
      cta: t(locale, "wb.onboarding.step4Cta"),
      targetTab: "releases" as const,
    },
  ];

  const completed = steps.filter((s) => s.done).length;
  const pct = Math.round((completed / steps.length) * 100);

  return (
    <section className="od-card od-onboarding" data-testid="onboarding-card">
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 12, flexWrap: "wrap" }}>
        <div>
          <strong style={{ fontSize: 14 }}>{t(locale, "wb.onboarding.title")}</strong>
          <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 3 }}>
            {t(locale, "wb.onboarding.subtitle")}
          </div>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
          <span className={`od-badge ${completed === 4 ? "od-badge-ok" : ""}`} data-testid="onboarding-progress">
            {completed} / 4
          </span>
          <button
            type="button"
            className="od-btn od-btn-primary"
            data-testid="seed-demo-btn"
            disabled={seeding}
            onClick={onSeedDemo}
          >
            <Sparkles size={13} />
            <span>{seeding ? t(locale, "wb.demo.loading") : t(locale, "wb.demo.btn")}</span>
          </button>
          <button type="button" className="od-btn" onClick={onDismiss} data-testid="onboarding-hide-btn">
            {t(locale, "wb.onboarding.hide")}
          </button>
        </div>
      </div>

      <div className="od-progress" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
        <div className="od-progress-fill" style={{ width: `${pct}%` }} />
      </div>

      {seedMessage && (
        <div className="od-badge od-badge-ok" data-testid="seed-demo-msg" style={{ marginBottom: 10 }}>
          {seedMessage}
        </div>
      )}

      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(210px, 1fr))", gap: 10 }}>
        {steps.map((s) => (
          <div
            key={s.title}
            className="od-card"
            style={{
              padding: "10px 12px",
              display: "grid",
              gap: 6,
              borderColor: s.done ? "var(--od-success)" : undefined,
            }}
          >
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6 }}>
              <strong style={{ fontSize: 12.5 }}>{s.title}</strong>
              {s.done ? (
                <span className="od-badge od-badge-ok">
                  <CheckCircle2 size={11} /> {s.count}
                </span>
              ) : (
                <span className="od-badge">0</span>
              )}
            </div>
            <div style={{ color: "var(--od-text-muted)", fontSize: 11.5 }}>{s.desc}</div>
            <button type="button" className="od-btn od-btn-soft" onClick={() => onNavigate(s.targetTab)}>
              {s.cta}
            </button>
          </div>
        ))}
      </div>
    </section>
  );
}
