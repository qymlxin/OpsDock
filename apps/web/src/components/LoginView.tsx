import React from "react";
import { formatErrorMessage, t, type Locale } from "@opsdock/client-core";
import { OpsDockApiError, OpsDockClient } from "@opsdock/sdk";

export interface LoginViewProps {
  locale: Locale;
  defaultUrl: string;
  globalErr: string;
  onToggleLocale: () => void;
  onAuthenticated: (params: {
    baseUrl: string;
    token: string;
    mode: "local" | "remote";
    instanceId: string;
    profile: string;
  }) => void;
}

export function LoginView({
  locale,
  defaultUrl,
  globalErr,
  onToggleLocale,
  onAuthenticated,
}: LoginViewProps) {
  const [authMode, setAuthMode] = React.useState<"local" | "server">("local");
  const [loginUrl, setLoginUrl] = React.useState(defaultUrl);
  const [pairingCode, setPairingCode] = React.useState("");
  const [bearerToken, setBearerToken] = React.useState("");
  const [loginErr, setLoginErr] = React.useState("");

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoginErr("");
    const targetUrl = loginUrl.trim().replace(/\/+$/, "");
    try {
      const tmp = new OpsDockClient({
        baseUrl: targetUrl,
        getToken: () => bearerToken.trim() || null,
      });
      if (bearerToken.trim()) {
        const sess = await tmp.getSession();
        onAuthenticated({
          baseUrl: targetUrl,
          token: bearerToken.trim(),
          mode: "remote",
          instanceId: sess.instanceId,
          profile: sess.profile,
        });
      } else if (pairingCode.trim()) {
        const res = await tmp.exchangePairing(pairingCode.trim(), "personal");
        setPairingCode("");
        onAuthenticated({
          baseUrl: targetUrl,
          token: res.token,
          mode: "local",
          instanceId: res.instanceId,
          profile: "local",
        });
      } else {
        setLoginErr(t(locale, "login.errEmpty"));
      }
    } catch (err) {
      if (err instanceof OpsDockApiError) {
        setLoginErr(formatErrorMessage(err.code, err.message, locale));
      } else {
        setLoginErr(t(locale, "login.errConnect"));
      }
    }
  };

  return (
    <div style={{ minHeight: "100vh", display: "grid", placeItems: "center", padding: 24 }}>
      <form
        onSubmit={handleLogin}
        className="od-card"
        style={{ width: 420, maxWidth: "100%", display: "grid", gap: 14, padding: "22px 24px" }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 10 }}>
          <div>
            <h1 style={{ margin: 0, fontSize: 17, fontWeight: 600, letterSpacing: "-0.015em", display: "flex", alignItems: "center", gap: 9 }}>
              <span
                style={{
                  width: 22,
                  height: 22,
                  borderRadius: 6,
                  background: "var(--od-accent)",
                  color: "var(--od-accent-fg)",
                  display: "inline-grid",
                  placeItems: "center",
                  fontSize: 12,
                  fontWeight: 700,
                }}
              >
                O
              </span>
              {t(locale, "app.title")}
            </h1>
            <div style={{ color: "var(--od-text-muted)", fontSize: 12, marginTop: 4 }}>
              {t(locale, "app.tagline")}
            </div>
          </div>
          <button type="button" className="od-btn" data-testid="lang-toggle" onClick={onToggleLocale}>
            {t(locale, "topbar.switchLang")}
          </button>
        </div>

        <div className="od-tab-pill-bar" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={authMode === "local"}
            className={`od-tab-pill ${authMode === "local" ? "od-tab-pill-active" : ""}`}
            data-testid="login-mode-local"
            onClick={() => setAuthMode("local")}
          >
            {t(locale, "login.modeLocal")}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={authMode === "server"}
            className={`od-tab-pill ${authMode === "server" ? "od-tab-pill-active" : ""}`}
            data-testid="login-mode-server"
            onClick={() => setAuthMode("server")}
          >
            {t(locale, "login.modeServer")}
          </button>
        </div>

        {(loginErr || globalErr) && (
          <div className="od-badge od-badge-err" style={{ padding: "7px 9px" }}>
            {loginErr || globalErr}
          </div>
        )}

        <label style={{ display: "grid", gap: 4 }}>
          <span style={{ fontSize: 12, fontWeight: 500 }}>{t(locale, "login.instanceUrl")}</span>
          <input className="od-input" value={loginUrl} onChange={(e) => setLoginUrl(e.target.value)} data-testid="login-url" />
        </label>

        {authMode === "local" ? (
          <label style={{ display: "grid", gap: 4 }}>
            <span style={{ fontSize: 12, fontWeight: 500 }}>{t(locale, "login.pairingCode")}</span>
            <input
              className="od-input od-mono"
              value={pairingCode}
              onChange={(e) => setPairingCode(e.target.value)}
              placeholder="dataDir/pairing.token"
              data-testid="login-pairing"
            />
            <span style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{t(locale, "login.pairingHint")}</span>
          </label>
        ) : (
          <label style={{ display: "grid", gap: 4 }}>
            <span style={{ fontSize: 12, fontWeight: 500 }}>{t(locale, "login.token")}</span>
            <input
              className="od-input od-mono"
              type="password"
              value={bearerToken}
              onChange={(e) => setBearerToken(e.target.value)}
              placeholder="opd_..."
              data-testid="login-token"
            />
            <span style={{ fontSize: 11, color: "var(--od-text-muted)" }}>{t(locale, "login.tokenHint")}</span>
          </label>
        )}

        <button type="submit" className="od-btn od-btn-primary" style={{ justifyContent: "center", padding: "8px 12px" }} data-testid="login-submit">
          {t(locale, "login.submit")}
        </button>
      </form>
    </div>
  );
}
