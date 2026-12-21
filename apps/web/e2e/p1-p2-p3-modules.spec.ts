import { test, expect } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../../..");

async function waitReady(url: string) {
  for (let i = 0; i < 60; i++) {
    try {
      const r = await fetch(`${url}/health/ready`);
      if (r.ok) return;
    } catch {
      // retry
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`Backend ${url} did not become ready`);
}

test("Full P1 / P2 / P3 lazy module navigation, onboarding, Demo Seeder, Cmd+K & zero en-US i18n leaks E2E", async ({ page }) => {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "opsdock-full-e2e-"));
  const port = 18932;
  const baseUrl = `http://127.0.0.1:${port}`;
  const binPath = path.join(repoRoot, "bin/opsdock");
  const cfgPath = path.join(repoRoot, "configs/p1-full.yaml");
  const staticDir = path.join(repoRoot, "apps/web/dist");

  const pageErrors: string[] = [];
  page.on("pageerror", (err) => pageErrors.push(err.message));

  const proc: ChildProcess = spawn(binPath, ["start", "--config", cfgPath, "--listen", `127.0.0.1:${port}`, "--data-dir", tmpDir], {
    env: { ...process.env, OPSDOCK_HTTP_STATIC_DIR: staticDir },
    stdio: "ignore",
  });

  try {
    await waitReady(baseUrl);
    const pairingCode = fs.readFileSync(path.join(tmpDir, "pairing.token"), "utf8").trim();

    await page.goto(baseUrl);
    await page.getByTestId("login-pairing").fill(pairingCode);
    await page.getByTestId("login-submit").click();
    await expect(page.getByTestId("header-instance")).toContainText("opsdock-p1-full");

    // 1. Verify Workbench Onboarding Guide & 1-Click Demo Seeder
    await expect(page.getByTestId("onboarding-card")).toBeVisible();
    await expect(page.getByTestId("onboarding-progress")).toContainText("0 / 4");
    await page.getByTestId("seed-demo-btn").click();
    await expect(page.getByTestId("seed-demo-msg")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("onboarding-progress")).toContainText("3 / 4");
    await expect(page.getByTestId("kpi-services")).toHaveText("2");
    await expect(page.getByTestId("kpi-targets")).toHaveText("2");

    // 2. Verify high-contrast PROD target context banner
    await page.getByTestId("target-switcher").selectOption("T-PROD-A");
    await expect(page.getByTestId("prod-context-banner")).toBeVisible();

    // 3. Verify Cmd+K Command Palette search & jump
    await page.getByTestId("cmdk-trigger").click();
    await expect(page.getByTestId("cmdk-modal")).toBeVisible();
    await page.getByTestId("cmdk-input").fill("SLO");
    await page.keyboard.press("Enter");
    await expect(page.getByText("SLO 错误预算").first()).toBeVisible({ timeout: 10_000 });

    // 4. Verify all lazy capability-gated CD modules load cleanly in zh-CN default
    for (const [navId, expectedText] of [
      ["nav-governance", "依赖拓扑"],
      ["nav-insights", "DORA"],
      ["nav-cloudops", "多云成本 FinOps"],
      ["nav-opsgov", "应用生命周期"],
      ["nav-edgeauto", "边缘离线集群"],
      ["nav-ecosystem", "SLO 错误预算"],
    ] as const) {
      await page.getByTestId(navId).click();
      await expect(page.getByText(expectedText).first()).toBeVisible({ timeout: 10_000 });
    }

    // 5. Verify v1.1 Enterprise IAM Checkbox Role Matrix, Bindings, ABAC, Scoped PAT & Audited Console
    await page.getByTestId("nav-rbacconsole").click();
    await expect(page.getByTestId("rbac-console-panel")).toBeVisible({ timeout: 10_000 });
    await expect(page.getByTestId("rbac-checkbox-matrix")).toBeVisible({ timeout: 10_000 });
    await page.getByTestId("rbac-save-role-btn").click();
    await expect(page.getByTestId("iam-feedback-msg")).toContainText("staging_deployer", { timeout: 10_000 });
    await page.getByTestId("rbac-bind-btn").click();
    await expect(page.getByText("alice").first()).toBeVisible({ timeout: 10_000 });
    await page.getByTestId("rbac-sim-btn").click();
    await expect(page.getByTestId("rbac-sim-result")).toContainText("ALLOW");
    await page.getByTestId("console-open-btn").click();
    await expect(page.getByTestId("console-cmd-input")).toBeVisible({ timeout: 10_000 });
    await page.getByTestId("console-exec-btn").click();
    await expect(page.getByTestId("console-transcript")).toContainText("[OK]");
    await page.getByTestId("console-cmd-input").fill("rm -rf /");
    await page.getByTestId("console-exec-btn").click();
    await expect(page.getByTestId("console-transcript")).toContainText("BLOCKED_DANGEROUS_COMMAND");

    // 5b. Verify ABAC Policies & Scoped PAT tabs (v1.1.0)
    await page.getByTestId("iam-tab-abac").click();
    await expect(page.getByTestId("iam-abac-panel")).toBeVisible();
    await page.getByTestId("abac-create-btn").click();
    await expect(page.getByText("deny-prod-submit").first()).toBeVisible({ timeout: 10_000 });

    await page.getByTestId("iam-tab-tokens").click();
    await expect(page.getByTestId("iam-tokens-panel")).toBeVisible();
    await page.getByTestId("pat-mint-btn").click();
    await expect(page.getByTestId("pat-plaintext-banner")).toContainText("opd_pat_", { timeout: 10_000 });

    // 6. Verify Tiered Edition Switchboard, Workspace Edition Overrides & System Self-Check
    await page.getByTestId("header-edition-pill").click();
    await expect(page.getByTestId("edition-panel")).toBeVisible({ timeout: 10_000 });
    await expect(page.getByTestId("readiness-scorecard")).toBeVisible();
    await expect(page.getByTestId("system-settings-selfcheck")).toBeVisible({ timeout: 10_000 });
    await page.getByTestId("ws-override-save-btn").click();
    await expect(page.getByText("sandbox-dev").first()).toBeVisible({ timeout: 10_000 });
    await page.getByTestId("edition-switch-personal").click();
    await expect(page.getByTestId("header-edition-pill")).toContainText("PERSONAL", { timeout: 10_000 });
    await expect(page.getByTestId("nav-ecosystem")).toBeHidden();
    await page.getByTestId("override-ecosystem.center").selectOption("enabled");
    await expect(page.getByTestId("nav-ecosystem")).toBeVisible({ timeout: 10_000 });
    await page.getByTestId("override-ecosystem.center").selectOption("inherit");
    await page.getByTestId("edition-switch-enterprise").click();
    await expect(page.getByTestId("header-edition-pill")).toContainText("ENTERPRISE", { timeout: 10_000 });

    // 6. Switch locale to English (en-US) and verify instant bilingual re-render & ZERO leaked Chinese on Workbench
    await page.getByTestId("lang-toggle").click();
    await expect(page.getByText("Tiered Edition").first()).toBeVisible();
    await page.getByTestId("nav-cloudops").click();
    await expect(page.getByText("Multi-Cloud FinOps").first()).toBeVisible();

    await page.getByTestId("nav-workbench").click();
    await expect(page.getByText("Quick-Start Guide").first()).toBeVisible();
    const leakedChinese = await page.evaluate(() => {
      const out: string[] = [];
      const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
      let node: Node | null;
      while ((node = walker.nextNode())) {
        const txt = (node.nodeValue || "").trim();
        if (!txt || txt === "中文") continue;
        if (/[\u4e00-\u9fff]/.test(txt)) out.push(txt);
      }
      return out;
    });
    expect(leakedChinese).toEqual([]);
    expect(pageErrors).toEqual([]);
  } finally {
    proc.kill("SIGTERM");
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});
