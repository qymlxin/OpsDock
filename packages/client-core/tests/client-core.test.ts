import { describe, expect, it } from "vitest";
import {
  ConnectionEpochGuard,
  DEFAULT_LOCALE,
  MESSAGES,
  formatErrorMessage,
  mergePreservingUnknown,
  normalizeLocale,
  parseSchemaForm,
  t,
  validateMobileRemoteUrl,
} from "../src/index.js";

describe("client-core ARC-34 / ARC-15 / ARC-36", () => {
  it("parses standard JSON Schema fields and allows save", () => {
    const schema = JSON.stringify({
      type: "object",
      required: ["filename"],
      properties: {
        filename: { type: "string" },
        reloadMode: { type: "string", enum: ["hot-reload", "restart"] },
        replicas: { type: "integer" },
        enabled: { type: "boolean" },
      },
    });
    const parsed = parseSchemaForm(schema);
    expect(parsed.canSave).toBe(true);
    expect(parsed.fields).toHaveLength(4);
  });

  it("blocks save when unknown required field exists (ARC-34 / ARC-36)", () => {
    const schema = JSON.stringify({
      type: "object",
      required: ["filename", "customWidget"],
      properties: {
        filename: { type: "string" },
        customWidget: { type: "object" },
      },
    });
    const parsed = parseSchemaForm(schema);
    expect(parsed.canSave).toBe(false);
    expect(parsed.unknownRequiredFields).toContain("customWidget");
  });

  it("preserves untouched unknown fields when merging edits (ARC-34)", () => {
    const orig = { filename: "app.yaml", unknownNested: { foo: "bar" } };
    const merged = mergePreservingUnknown(orig, { filename: "prod.yaml" }, ["filename"]);
    expect(merged.filename).toBe("prod.yaml");
    expect(merged.unknownNested).toEqual({ foo: "bar" });
  });

  it("drops stale instance responses on epoch switch (ARC-15)", () => {
    const guard = new ConnectionEpochGuard();
    const oldEpoch = guard.getEpoch();
    const oldSignal = guard.getSignal();
    const newEpoch = guard.switchTo("remote-team");
    expect(oldSignal.aborted).toBe(true);
    expect(guard.isCurrent(oldEpoch)).toBe(false);
    expect(guard.isCurrent(newEpoch)).toBe(true);
  });

  it("rejects phone loopback URL on mobile (A3 / ARC-16)", () => {
    expect(validateMobileRemoteUrl("http://127.0.0.1:8080").ok).toBe(false);
    expect(validateMobileRemoteUrl("https://opsdock.team.example.com").ok).toBe(true);
    expect(formatErrorMessage("PLAN_STALE")).toContain("过期");
    expect(formatErrorMessage("PLAN_STALE", undefined, "en-US")).toContain("stale");
  });

  it("supports bilingual i18n with zh-CN default and 100% key parity with en-US", () => {
    expect(DEFAULT_LOCALE).toBe("zh-CN");
    expect(normalizeLocale(undefined)).toBe("zh-CN");
    expect(normalizeLocale("en-GB")).toBe("en-US");
    expect(t("zh-CN", "nav.workbench")).toBe("交付总览");
    expect(t("en-US", "nav.workbench")).toBe("Overview");
    const zhKeys = Object.keys(MESSAGES["zh-CN"]).sort();
    const enKeys = Object.keys(MESSAGES["en-US"]).sort();
    expect(enKeys).toEqual(zhKeys);
  });
});
