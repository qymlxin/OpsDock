import React, { useEffect, useMemo, useState } from "react";
import {
  AppState,
  Linking,
  Pressable,
  SafeAreaView,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";
import { DEFAULT_LOCALE, formatErrorMessage, hasAction, t, type Locale } from "@opsdock/client-core";
import { OpsDockApiError, type Approval, type Release } from "@opsdock/sdk";
import { MobileController } from "./mobileController";

type MobileTab = "releases" | "approvals" | "schema";

export default function App() {
  const controller = useMemo(() => new MobileController(), []);
  const [serverUrl, setServerUrl] = useState("https://opsdock.team.local");
  const [tokenInput, setTokenInput] = useState("");
  const [loggedIn, setLoggedIn] = useState(false);
  const [tab, setTab] = useState<MobileTab>("releases");
  const [releases, setReleases] = useState<Release[]>([]);
  const [approvals, setApprovals] = useState<Approval[]>([]);
  const [selectedRelease, setSelectedRelease] = useState<Release | null>(null);
  const [offline, setOffline] = useState(false);
  const [locale, setLocale] = useState<Locale>(DEFAULT_LOCALE);
  const [statusMsg, setStatusMsg] = useState("");
  const toggleLocale = () => setLocale((l) => (l === "zh-CN" ? "en-US" : "zh-CN"));

  // Re-verify capabilities & revocation whenever the mobile app resumes to foreground (ARC-16 / ARC-36)
  useEffect(() => {
    const sub = AppState.addEventListener("change", (next) => {
      if (next === "active" && loggedIn) {
        void controller.onResumeOrReconnect().then((res) => {
          if (res.revoked) {
            setLoggedIn(false);
            setStatusMsg("权限已撤回或会话已过期，请重新认证");
          }
        });
      }
    });
    return () => sub.remove();
  }, [controller, loggedIn]);

  const handleLogin = async () => {
    setStatusMsg("");
    const check = controller.configureRemote(serverUrl);
    if (!check.ok) {
      setStatusMsg(check.reason || "服务端地址不合法");
      return;
    }
    try {
      await controller.loginWithToken(tokenInput.trim());
      setLoggedIn(true);
      const list = await controller.refreshReleases();
      setReleases(list);
      setApprovals(controller.getCache()?.approvals ?? []);
    } catch (err) {
      setStatusMsg(err instanceof OpsDockApiError ? formatErrorMessage(err.code, err.message) : "连接失败");
    }
  };

  const toggleOffline = () => {
    const next = !offline;
    setOffline(next);
    controller.setOnline(!next);
    if (!next && loggedIn) {
      void controller.onResumeOrReconnect().then((res) => {
        if (res.revoked) {
          setLoggedIn(false);
          setStatusMsg("重连鉴权失败：授权已撤回");
        }
      });
    }
  };

  const caps = controller.getCapabilities();
  const sampleSchema = controller.inspectSchema(
    JSON.stringify({
      type: "object",
      required: ["filename", "customWidget"],
      properties: {
        filename: { type: "string" },
        customWidget: { type: "object" },
      },
    })
  );

  if (!loggedIn) {
    return (
      <SafeAreaView style={styles.root}>
        <View style={styles.card}>
          <View style={styles.header}>
            <Text style={styles.title}>{t(locale, "mobile.title")}</Text>
            <Pressable style={styles.btn} onPress={toggleLocale}>
              <Text>{t(locale, "topbar.switchLang")}</Text>
            </Pressable>
          </View>
          <Text style={styles.muted}>{t(locale, "mobile.connectHint")}</Text>
          {statusMsg ? <Text style={styles.err}>{statusMsg}</Text> : null}
          <TextInput style={styles.input} value={serverUrl} onChangeText={setServerUrl} placeholder="https://opsdock.example.com" autoCapitalize="none" />
          <TextInput style={styles.input} value={tokenInput} onChangeText={setTokenInput} placeholder={t(locale, "mobile.tokenPlaceholder")} secureTextEntry />
          <Pressable style={styles.btnPrimary} onPress={() => void handleLogin()}>
            <Text style={styles.btnPrimaryText}>{t(locale, "mobile.loginBtn")}</Text>
          </Pressable>
        </View>
      </SafeAreaView>
    );
  }

  return (
    <SafeAreaView style={styles.root}>
      <View style={styles.header}>
        <Text style={styles.title}>{t(locale, "mobile.shortTitle")}</Text>
        <View style={{ flexDirection: "row", gap: 6 }}>
          <Pressable style={styles.btn} onPress={toggleLocale}>
            <Text>{t(locale, "topbar.switchLang")}</Text>
          </Pressable>
          <Pressable style={styles.btn} onPress={toggleOffline}>
            <Text>{offline ? t(locale, "mobile.offlineBtn") : t(locale, "mobile.online")}</Text>
          </Pressable>
        </View>
      </View>

      {offline ? (
        <View style={styles.warnBanner}>
          <Text style={styles.warnText}>{t(locale, "mobile.offlineBanner")}</Text>
        </View>
      ) : null}

      {statusMsg ? <Text style={styles.err}>{statusMsg}</Text> : null}

      <View style={styles.tabs}>
        <Pressable style={[styles.tab, tab === "releases" && styles.tabActive]} onPress={() => setTab("releases")}>
          <Text>发布进度</Text>
        </Pressable>
        <Pressable style={[styles.tab, tab === "approvals" && styles.tabActive]} onPress={() => setTab("approvals")}>
          <Text>审批 ({approvals.length})</Text>
        </Pressable>
        <Pressable style={[styles.tab, tab === "schema" && styles.tabActive]} onPress={() => setTab("schema")}>
          <Text>模式降级</Text>
        </Pressable>
      </View>

      <ScrollView style={styles.body}>
        {tab === "releases" && (
          <View style={{ gap: 10 }}>
            {releases.map((r) => (
              <Pressable key={r.id} style={styles.card} onPress={() => setSelectedRelease(r)}>
                <Text style={styles.mono}>{r.id} · {r.serviceId}</Text>
                <Text>状态：{r.status} | 摘要：{r.planDigest.slice(0, 19)}</Text>
                {r.executionLabel ? <Text style={styles.muted}>{r.executionLabel}</Text> : null}
              </Pressable>
            ))}
            {selectedRelease && (
              <View style={styles.card}>
                <Text style={styles.title}>发布详情：{selectedRelease.id}</Text>
                <Text style={styles.mono}>PlanDigest: {selectedRelease.planDigest}</Text>
                {Object.values(selectedRelease.targets ?? {}).map((t) => (
                  <Text key={t.targetId} style={styles.mono}>
                    • {t.targetId}: {t.status} ({JSON.stringify(t.actualVersions)})
                  </Text>
                ))}
              </View>
            )}
          </View>
        )}

        {tab === "approvals" && (
          <View style={{ gap: 10 }}>
            {approvals.map((a) => (
              <View key={a.id} style={styles.card}>
                <Text style={styles.mono}>{a.id} ({a.provider})</Text>
                <Text>状态：{a.status} | 摘要：{a.planDigest.slice(0, 19)}</Text>
                <View style={{ flexDirection: "row", gap: 8, marginTop: 8 }}>
                  {a.deepLink ? (
                    <Pressable style={styles.btn} onPress={() => void Linking.openURL(a.deepLink!)}>
                      <Text>打开外部 OA</Text>
                    </Pressable>
                  ) : null}
                  {a.status === "pending" && hasAction(caps, "approval.decide") && (
                    <Pressable
                      disabled={offline}
                      style={[styles.btnPrimary, offline && styles.disabled]}
                      onPress={async () => {
                        try {
                          await controller.decideApproval(a.id, "approved", "mobile approved");
                          setStatusMsg(`审批 ${a.id} 已通过`);
                        } catch (err) {
                          setStatusMsg(err instanceof OpsDockApiError ? err.message : "操作失败");
                        }
                      }}
                    >
                      <Text style={styles.btnPrimaryText}>同意</Text>
                    </Pressable>
                  )}
                </View>
              </View>
            ))}
          </View>
        )}

        {tab === "schema" && (
          <View style={styles.card}>
            <Text style={styles.title}>通用模式渲染与未知控件降级（ARC-36）</Text>
            <Text style={styles.warnText}>{sampleSchema.reason || "所有字段可编辑"}</Text>
            {sampleSchema.fields.map((f) => (
              <Text key={f.name} style={styles.mono}>
                • {f.name} ({f.kind}) {f.required ? "[必填]" : ""}
              </Text>
            ))}
          </View>
        )}
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: "#f5f6f8", padding: 14 },
  header: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", marginBottom: 10 },
  title: { fontSize: 16, fontWeight: "600", color: "#1f2328" },
  muted: { fontSize: 12, color: "#59636e", marginVertical: 4 },
  mono: { fontFamily: "Courier", fontSize: 12, color: "#1f2328" },
  card: { backgroundColor: "#fff", borderRadius: 8, padding: 12, borderWidth: 1, borderColor: "#e1e4e8", gap: 6 },
  input: { borderWidth: 1, borderColor: "#d0d7de", borderRadius: 6, padding: 8, backgroundColor: "#fff" },
  btn: { borderWidth: 1, borderColor: "#d0d7de", borderRadius: 6, paddingHorizontal: 10, paddingVertical: 6, backgroundColor: "#fff" },
  btnPrimary: { backgroundColor: "#2f54eb", borderRadius: 6, paddingHorizontal: 12, paddingVertical: 8, alignItems: "center" },
  btnPrimaryText: { color: "#fff", fontWeight: "600" },
  disabled: { opacity: 0.4 },
  tabs: { flexDirection: "row", gap: 8, marginBottom: 10 },
  tab: { paddingHorizontal: 10, paddingVertical: 6, borderRadius: 6, backgroundColor: "#eaeef2" },
  tabActive: { backgroundColor: "#dbe4ff" },
  warnBanner: { backgroundColor: "#fff7e6", borderColor: "#ffd591", borderWidth: 1, borderRadius: 6, padding: 8, marginBottom: 8 },
  warnText: { color: "#ad4e00", fontSize: 12 },
  err: { color: "#cf1322", fontSize: 12, marginBottom: 6 },
  body: { flex: 1 },
});
