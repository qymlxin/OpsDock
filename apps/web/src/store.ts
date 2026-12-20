import { create } from "zustand";
import { ConnectionEpochGuard, DEFAULT_LOCALE, normalizeLocale, type Locale } from "@opsdock/client-core";
import { OpsDockClient } from "@opsdock/sdk";

export interface InstanceProfile {
  key: string;
  label: string;
  baseUrl: string;
  mode: "local" | "remote";
}

interface ConnectionState {
  instances: InstanceProfile[];
  activeKey: string;
  baseUrl: string;
  token: string | null;
  instanceId: string;
  profile: string;
  targetId: string;
  theme: "light" | "dark";
  locale: Locale;
  guard: ConnectionEpochGuard;
  setConnection: (baseUrl: string, token: string | null, mode?: "local" | "remote", label?: string) => void;
  setMeta: (instanceId: string, profile: string) => void;
  setTargetId: (targetId: string) => void;
  toggleTheme: () => void;
  toggleLocale: () => void;
  client: () => OpsDockClient;
  switchInstance: (next: InstanceProfile, nextToken: string | null) => number;
}

const sharedGuard = new ConnectionEpochGuard();

export const useConnectionStore = create<ConnectionState>((set, get) => ({
  instances: [
    { key: "local", label: "本机实例", baseUrl: window.location.origin, mode: "local" },
  ],
  activeKey: "local",
  baseUrl: typeof window !== "undefined" ? window.location.origin : "http://127.0.0.1:8080",
  token: null,
  instanceId: "",
  profile: "",
  targetId: "",
  theme: "light",
  locale: typeof window !== "undefined" ? normalizeLocale(window.localStorage?.getItem("opsdock.locale")) : DEFAULT_LOCALE,
  guard: sharedGuard,
  setConnection: (baseUrl, token, mode = "local", label = "当前实例") => {
    const key = `${mode}:${baseUrl}`;
    sharedGuard.switchTo(key);
    set((s) => ({
      baseUrl: baseUrl.replace(/\/+$/, ""),
      token,
      activeKey: key,
      targetId: "",
      instances: s.instances.some((i) => i.key === key)
        ? s.instances
        : [...s.instances, { key, label, baseUrl: baseUrl.replace(/\/+$/, ""), mode }],
    }));
  },
  switchInstance: (next, nextToken) => {
    const nextEpoch = sharedGuard.switchTo(next.key);
    set({
      activeKey: next.key,
      baseUrl: next.baseUrl.replace(/\/+$/, ""),
      token: nextToken,
      targetId: "", // Clear selected target to prevent cross-instance mis-operation (ARC-15)
      instanceId: "",
    });
    return nextEpoch;
  },
  setMeta: (instanceId, profile) => set({ instanceId, profile }),
  setTargetId: (targetId) => set({ targetId }),
  toggleTheme: () =>
    set((s) => {
      const next = s.theme === "light" ? "dark" : "light";
      document.documentElement.setAttribute("data-theme", next);
      return { theme: next };
    }),
  toggleLocale: () =>
    set((s) => {
      const next: Locale = s.locale === "zh-CN" ? "en-US" : "zh-CN";
      try {
        window.localStorage?.setItem("opsdock.locale", next);
      } catch {
        // ignore storage restrictions
      }
      return { locale: next };
    }),
  client: () =>
    new OpsDockClient({
      baseUrl: get().baseUrl,
      getToken: () => get().token,
      getEpoch: () => sharedGuard.getEpoch(),
    }),
}));
