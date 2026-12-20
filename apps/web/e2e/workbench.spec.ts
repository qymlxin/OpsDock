import { test, expect } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../../..");
const evidenceDir = path.join(repoRoot, "docs/evidence/m3");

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

test("M3 ARC-13 / ARC-34 full browser workbench flow: pairing login, dual-target release, lazy diff, rollback & screenshots", async ({ page }) => {
  fs.mkdirSync(evidenceDir, { recursive: true });
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "opsdock-e2e-"));
  const port = 18931;
  const baseUrl = `http://127.0.0.1:${port}`;
  const binPath = path.join(repoRoot, "bin/opsdock");
  const cfgPath = path.join(repoRoot, "configs/local.yaml");
  const staticDir = path.join(repoRoot, "apps/web/dist");

  const proc: ChildProcess = spawn(binPath, ["start", "--config", cfgPath, "--listen", `127.0.0.1:${port}`, "--data-dir", tmpDir], {
    env: { ...process.env, OPSDOCK_HTTP_STATIC_DIR: staticDir },
    stdio: "ignore",
  });

  try {
    await waitReady(baseUrl);
    const pairingCode = fs.readFileSync(path.join(tmpDir, "pairing.token"), "utf8").trim();

    // 1. Open Web workbench & login via real one-time pairing code
    await page.goto(baseUrl);
    await expect(page.getByText("OpsDock · 运维坞")).toBeVisible();
    await page.getByTestId("login-pairing").fill(pairingCode);
    await page.getByTestId("login-submit").click();
    await expect(page.getByTestId("header-instance")).toContainText("local-01");

    // 2. Create service & two isolated targets (T-DEMO-A, T-DEMO-B)
    await page.getByTestId("nav-services").click();
    await page.getByTestId("create-service-id").fill("order-api");
    await page.getByTestId("create-service-btn").click();
    await expect(page.getByText("order-api").first()).toBeVisible();

    await page.getByTestId("create-target-id").fill("T-DEMO-A");
    await page.getByTestId("create-target-btn").click();
    await expect(page.getByRole("cell", { name: "T-DEMO-A" })).toBeVisible();

    await page.getByTestId("create-target-id").fill("T-DEMO-B");
    await page.getByTestId("create-target-btn").click();
    await expect(page.getByRole("cell", { name: "T-DEMO-B" })).toBeVisible();

    // Screenshot 1: Workbench services & dual targets
    await page.screenshot({ path: path.join(evidenceDir, "workbench-services.png"), fullPage: true });

    // 3. Seed OCI & YAML materials via authenticated browser fetch to prepare dual-target plan
    await page.getByTestId("nav-materials").click();
    await page.getByTestId("create-material-id").fill("order-image");
    await page.getByTestId("create-material-btn").click();
    await expect(page.getByText("order-image").first()).toBeVisible();

    // Register material versions via API using cookie session
    await page.evaluate(async () => {
      await fetch("/api/v1/materials", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: "order-config", name: "order-config", projectId: "proj-order", typeId: "config.yaml" }),
      });
      await fetch("/api/v1/materials/order-image/versions", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ versionId: "oci-01", contentText: "img-v1", metadata: { repository: "opsdock/order-api" } }),
      });
      await fetch("/api/v1/materials/order-config/versions", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ versionId: "prod-a-v9", contentText: "cfg-a9", metadata: { filename: "a.yaml" } }),
      });
      await fetch("/api/v1/materials/order-config/versions", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ versionId: "prod-b-v6", contentText: "cfg-b6", metadata: { filename: "b.yaml" } }),
      });
    });

    // 4. Generate dual-target release plan, open lazy diff viewer, screenshot, and submit!
    await page.getByTestId("nav-releases").click();
    await page.getByTestId("generate-plan-btn").click();
    await expect(page.getByTestId("plan-preview-card")).toBeVisible();
    await page.getByTestId("toggle-raw-diff").click();
    await expect(page.getByTestId("lazy-diff-viewer")).toBeVisible();

    // Screenshot 2: Dual-target diff & lazy viewer
    await page.screenshot({ path: path.join(evidenceDir, "release-diff.png"), fullPage: true });

    await page.getByTestId("submit-plan-btn").click();
    await expect(page.getByText("succeeded").first()).toBeVisible({ timeout: 10_000 });

    // Switch target context in header
    await page.getByTestId("target-switcher").selectOption("T-DEMO-A");

    // Trigger rollback from Web UI and verify rolled_back state & timeline
    await page.getByRole("button", { name: "回退", exact: true }).first().click();
    await expect(page.getByText("rolled_back").first()).toBeVisible({ timeout: 10_000 });

    // Screenshot 3: Rollback & live timeline
    await page.screenshot({ path: path.join(evidenceDir, "rollback-timeline.png"), fullPage: true });
  } finally {
    proc.kill("SIGTERM");
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});
