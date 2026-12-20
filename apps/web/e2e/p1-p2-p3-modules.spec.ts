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

test("Full P1 / P2 / P3 lazy module navigation & bilingual toggle E2E (zero runtime errors)", async ({ page }) => {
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

    // Verify all P1/P2/P3 lazy capability-gated tabs load cleanly in zh-CN default
    for (const [navId, expectedText] of [
      ["nav-governance", "依赖拓扑"],
      ["nav-insights", "DORA"],
      ["nav-cloudops", "多云成本分摊"],
      ["nav-opsgov", "生命周期阻断"],
      ["nav-edgeauto", "边缘节点"],
      ["nav-ecosystem", "SLO 错误预算"],
    ] as const) {
      await page.getByTestId(navId).click();
      await expect(page.getByText(expectedText).first()).toBeVisible({ timeout: 10_000 });
    }

    // Switch locale to English (en-US) and verify instant bilingual re-render
    await page.getByTestId("lang-toggle").click();
    await expect(page.getByText("SLO Error Budgets").first()).toBeVisible();
    await page.getByTestId("nav-cloudops").click();
    await expect(page.getByText("Multi-Cloud FinOps").first()).toBeVisible();

    expect(pageErrors).toEqual([]);
  } finally {
    proc.kill("SIGTERM");
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});
