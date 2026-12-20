package p2_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
)

func doJSON(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

// startMiniRESPServer spins up an in-process RESP2 TCP server for offline CI verification of datasource.redis.
func startMiniRESPServer(t *testing.T, kv map[string]string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				r := bufio.NewReader(conn)
				line, err := r.ReadString('\n')
				if err != nil || !strings.HasPrefix(line, "*") {
					return
				}
				n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
				args := make([]string, 0, n)
				for i := 0; i < n; i++ {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					sz, _ := strconv.Atoi(strings.TrimSpace(l[1:]))
					buf := make([]byte, sz+2)
					_, _ = io.ReadFull(r, buf)
					args = append(args, string(buf[:sz]))
				}
				if len(args) == 0 {
					return
				}
				switch strings.ToUpper(args[0]) {
				case "PING":
					_, _ = conn.Write([]byte("+PONG\r\n"))
				case "GET":
					if len(args) > 1 {
						if val, ok := kv[args[1]]; ok {
							_, _ = fmt.Fprintf(conn, "$%d\r\n%s\r\n", len(val), val)
							return
						}
					}
					_, _ = conn.Write([]byte("$-1\r\n"))
				case "DBSIZE":
					_, _ = fmt.Fprintf(conn, ":%d\r\n", len(kv))
				default:
					_, _ = conn.Write([]byte("-ERR unsupported\r\n"))
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func runP2InsightsSuite(t *testing.T, driver, dsnEnv string) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	redisAddr := startMiniRESPServer(t, map[string]string{
		"session:u1":  "active-ok",
		"secret:root": "DO_NOT_READ",
	})
	t.Setenv("TEST_P2_REDIS_ADDR", redisAddr)

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p2a-" + driver,
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: driver, DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{
				"catalog", "materials", "templates", "approvals", "releases",
				"artifact.oci", "config.yaml",
				"deploy.sandbox", "approval.sandbox",
				"insights", "datasource.redis",
			},
		},
	}
	if driver == "postgres" {
		cfg.Storage.DSNRef = "env:" + dsnEnv
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("[%s] NewApp: %v", driver, err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)

	code, err := app.Identity.RotatePairingToken()
	if err != nil {
		t.Fatal(err)
	}
	adminTok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}

	// 1. REL-12: DORA Metrics endpoint
	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/insights/dora", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"totalReleases":0`) {
		t.Fatalf("dora metrics failed: %d %s", resp.StatusCode, raw)
	}

	// 2. REL-11: Cross-service frozen release train
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-trains", adminTok, map[string]any{
		"name": "2026-W51 Release Train", "version": "2026.51", "services": map[string]string{"order-api": "v2.1.0", "billing-api": "v1.8.3"},
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"status":"frozen"`) {
		t.Fatalf("create release train failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/release-trains", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "2026-W51 Release Train") {
		t.Fatalf("list release trains failed: %d %s", resp.StatusCode, raw)
	}

	// 3. CI-08: Multi-Arch Guard (ARM64 target rejects AMD64-only artifact, accepts multi-arch)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "tgt-arm64", "projectId": "default", "name": "edge-arm", "environment": "prod", "deployer": "deploy.sandbox",
		"facts": map[string]any{"os": "linux", "arch": "arm64"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create arm64 target failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/multiarch/check", adminTok, map[string]any{
		"targetId": "tgt-arm64", "artifactArchs": []string{"linux/amd64"},
	})
	if resp.StatusCode == 200 || !strings.Contains(string(raw), "INCOMPATIBLE_TARGET") {
		t.Fatalf("expected INCOMPATIBLE_TARGET for arm64 target with amd64-only artifact, got %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/multiarch/check", adminTok, map[string]any{
		"targetId": "tgt-arm64", "artifactArchs": []string{"linux/amd64", "linux/arm64"},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"compatible":true`) {
		t.Fatalf("expected compatible=true for multi-arch artifact, got %d %s", resp.StatusCode, raw)
	}

	// 4. DB-12: Redis Source Governance (plaintext rejected, allowed GET succeeds, prefix violation 403, FLUSHALL 403)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/redis-sources", adminTok, map[string]any{
		"id": "rds-bad", "name": "Bad Plaintext", "addrRef": redisAddr,
	})
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for plaintext redis addrRef, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/redis-sources", adminTok, map[string]any{
		"id": "rds-main", "name": "Main Redis", "addrRef": "env:TEST_P2_REDIS_ADDR",
		"allowedCommands": []string{"GET", "PING", "DBSIZE"}, "allowedPrefixes": []string{"session:"}, "environment": "prod",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create redis source failed: %d %s", resp.StatusCode, raw)
	}
	// Allowed GET on session:u1 succeeds
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/redis-sources/rds-main/exec", adminTok, map[string]any{
		"command": "GET", "args": []string{"session:u1"},
	})
	var rres ports.RedisExecResult
	_ = json.Unmarshal(raw, &rres)
	if resp.StatusCode != 200 || rres.Result != "active-ok" {
		t.Fatalf("expected active-ok from Redis GET, got %d %s", resp.StatusCode, raw)
	}
	// Disallowed prefix secret:root blocked (403)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/redis-sources/rds-main/exec", adminTok, map[string]any{
		"command": "GET", "args": []string{"secret:root"},
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for disallowed key prefix secret:root, got %d", resp.StatusCode)
	}
	// Destructive FLUSHALL blocked (403)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/redis-sources/rds-main/exec", adminTok, map[string]any{
		"command": "FLUSHALL",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for FLUSHALL on read-only Redis, got %d", resp.StatusCode)
	}
}

func TestP2A_InsightsAndRedis_SQLite(t *testing.T) {
	runP2InsightsSuite(t, "sqlite", "")
}

func TestP2A_InsightsAndRedis_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_P2A_PG_DSN"
	t.Setenv(envKey, pg.DSN)
	ctx := context.Background()
	st, err := postgres.Open(ctx, pg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	runP2InsightsSuite(t, "postgres", envKey)
}
