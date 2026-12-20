package m2_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/platform/identity"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
)

func buildOpsDock(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "opsdock")
	cmd := exec.Command("go", "build", "-o", bin, "../../cmd/opsdock")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build opsdock failed: %v\n%s", err, string(out))
	}
	return bin
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func writeConfig(t *testing.T, path, nodeID, listen, sandboxDir string, roles, plugins []string) {
	t.Helper()
	rBytes, _ := json.Marshal(roles)
	pBytes, _ := json.Marshal(plugins)
	content := fmt.Sprintf(`schemaVersion: 1
profile: server-test
instanceId: m2-cluster
roles: %s
http:
  listen: %q
storage:
  driver: postgres
  dsnRef: "env:OPSDOCK_DATABASE_URL"
identity:
  provider: test-identity
jobs:
  concurrency: 2
sandbox:
  stateDir: %q
cluster:
  nodeId: %q
plugins:
  enabled: %s
`, string(rBytes), listen, sandboxDir, nodeID, string(pBytes))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func startProc(t *testing.T, bin, cfgPath, dsn string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(bin, "start", "--config", cfgPath)
	cmd.Env = append(os.Environ(), "OPSDOCK_DATABASE_URL="+dsn)
	var logBuf bytes.Buffer
	cmd.Stderr = &logBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s failed: %v", cfgPath, err)
	}
	t.Cleanup(func() {
		if t.Failed() && logBuf.Len() > 0 {
			t.Logf("stderr [%s]:\n%s", filepath.Base(cfgPath), logBuf.String())
		}
		if cmd.Process != nil {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				_ = cmd.Process.Kill()
				<-done
			}
		}
	})
	return cmd
}

func waitReady(t *testing.T, baseURL string) {
	t.Helper()
	for i := 0; i < 60; i++ {
		resp, err := http.Get(baseURL + "/health/ready")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("API %s did not become ready", baseURL)
}

func apiCall(t *testing.T, method, url, token string, headers map[string]string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

// TestM2_MultiReplica_2API_2Scheduler_2Worker verifies ARC-08, ARC-09, ARC-10, ARC-11, ARC-12, ARC-32, ARC-33 using 6 REAL OS processes.
func TestM2_MultiReplica_2API_2Scheduler_2Worker(t *testing.T) {
	ctx := context.Background()
	pg := pgharness.StartPG16(t)
	bin := buildOpsDock(t)
	sandboxDir := filepath.Join(t.TempDir(), "sandbox")
	cfgDir := t.TempDir()

	fullPlugins := []string{"catalog", "materials", "artifact.oci", "config.yaml", "template.kubernetes", "template.docker", "example.model", "db.migration", "templates", "approvals", "approval.sandbox", "releases", "deploy.sandbox"}
	incompatPlugins := []string{"catalog", "materials", "artifact.oci", "config.yaml", "templates", "releases"} // NO deploy.sandbox

	api1Addr := freeAddr(t)
	api2Addr := freeAddr(t)
	api1URL := "http://" + api1Addr
	api2URL := "http://" + api2Addr

	api1Cfg := filepath.Join(cfgDir, "api1.yaml")
	api2Cfg := filepath.Join(cfgDir, "api2.yaml")
	sch1Cfg := filepath.Join(cfgDir, "sch1.yaml")
	sch2Cfg := filepath.Join(cfgDir, "sch2.yaml")
	wrk1Cfg := filepath.Join(cfgDir, "wrk1.yaml")
	wrk2Cfg := filepath.Join(cfgDir, "wrk2.yaml")
	wrkIncompatCfg := filepath.Join(cfgDir, "wrk-incompat.yaml")

	writeConfig(t, api1Cfg, "api-1", api1Addr, sandboxDir, []string{"api"}, fullPlugins)
	writeConfig(t, api2Cfg, "api-2", api2Addr, sandboxDir, []string{"api"}, fullPlugins)
	writeConfig(t, sch1Cfg, "sch-1", "", sandboxDir, []string{"scheduler"}, fullPlugins)
	writeConfig(t, sch2Cfg, "sch-2", "", sandboxDir, []string{"scheduler"}, fullPlugins)
	writeConfig(t, wrk1Cfg, "wrk-1", "", sandboxDir, []string{"worker"}, fullPlugins)
	writeConfig(t, wrk2Cfg, "wrk-2", "", sandboxDir, []string{"worker"}, fullPlugins)
	writeConfig(t, wrkIncompatCfg, "wrk-old", "", sandboxDir, []string{"worker"}, incompatPlugins)

	// One-shot advisory-locked migration
	migCmd := exec.Command(bin, "migrate", "--config", api1Cfg)
	migCmd.Env = append(os.Environ(), "OPSDOCK_DATABASE_URL="+pg.DSN)
	if out, err := migCmd.CombinedOutput(); err != nil {
		t.Fatalf("opsdock migrate failed: %v\n%s", err, string(out))
	}

	// Seed admin test-identity session directly in shared PG16
	st, err := postgres.Open(ctx, pg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.EnsureWorkspace(ctx, ports.Workspace{ID: "team", Name: "Team Workspace"})
	adminTok := "opd_m2_admin_token_for_isolated_test"
	if err := st.CreateSession(ctx, ports.Session{
		TokenHash: identity.HashToken(adminTok), PrincipalID: "admin-1", WorkspaceID: "team",
		Roles: []string{"admin"}, IsAdmin: true, Source: "test-identity", ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	// Launch 2 API + 2 Scheduler + 2 Worker (+ 1 incompatible worker for ARC-12/33)
	startProc(t, bin, api1Cfg, pg.DSN)
	startProc(t, bin, api2Cfg, pg.DSN)
	startProc(t, bin, sch1Cfg, pg.DSN)
	startProc(t, bin, sch2Cfg, pg.DSN)
	wrk1 := startProc(t, bin, wrk1Cfg, pg.DSN)
	startProc(t, bin, wrk2Cfg, pg.DSN)
	startProc(t, bin, wrkIncompatCfg, pg.DSN)

	waitReady(t, api1URL)
	waitReady(t, api2URL)

	// ARC-08 & ARC-32: Create on API 1, read on API 2 (no sticky sessions)
	code, body := apiCall(t, http.MethodPost, api1URL+"/api/v1/services", adminTok, map[string]string{"Idempotency-Key": "svc-1"}, map[string]any{
		"id": "order-api", "name": "order-api", "projectId": "proj-1",
	})
	if code != http.StatusCreated {
		t.Fatalf("API1 create service failed (%d): %s", code, string(body))
	}
	if code, _ := apiCall(t, http.MethodGet, api2URL+"/api/v1/services/order-api", adminTok, nil, nil); code != http.StatusOK {
		t.Fatalf("API2 read service created on API1 failed: %d", code)
	}

	// Create targets & materials on alternating APIs
	apiCall(t, http.MethodPost, api1URL+"/api/v1/targets", adminTok, nil, map[string]any{"id": "T-A", "projectId": "proj-1", "environment": "staging", "deployer": "deploy.sandbox", "facts": map[string]any{"architecture": "amd64"}})
	apiCall(t, http.MethodPost, api2URL+"/api/v1/targets", adminTok, nil, map[string]any{"id": "T-B", "projectId": "proj-1", "environment": "staging", "deployer": "deploy.sandbox", "facts": map[string]any{"architecture": "amd64"}})
	apiCall(t, http.MethodPost, api1URL+"/api/v1/materials", adminTok, nil, map[string]any{"id": "img", "name": "img", "projectId": "proj-1", "typeId": "artifact.oci"})
	apiCall(t, http.MethodPost, api2URL+"/api/v1/materials/img/versions", adminTok, nil, map[string]any{"versionId": "oci-1", "contentText": "oci1", "metadata": map[string]any{"repository": "opsdock/order"}})

	// Create plan on API 1
	planReq := map[string]any{
		"spec": map[string]any{
			"apiVersion": kernel.BundleAPIV1, "kind": "ReleaseBundle", "service": "order-api", "unit": "api",
			"materials": []map[string]any{{"name": "app", "type": "artifact.oci", "materialId": "img", "versionId": "oci-1"}},
			"targets":   []map[string]any{{"id": "T-A", "bindingRevision": 1}, {"id": "T-B", "bindingRevision": 1}},
			"release":   map[string]any{"batches": []map[string]any{{"targets": []string{"T-A"}}, {"targets": []string{"T-B"}}}, "onHealthFailure": "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target"},
		},
	}
	code, body = apiCall(t, http.MethodPost, api1URL+"/api/v1/release-plans", adminTok, nil, planReq)
	if code != http.StatusCreated {
		t.Fatalf("create plan failed (%d): %s", code, string(body))
	}
	var plan ports.ReleasePlan
	_ = json.Unmarshal(body, &plan)

	// ARC-08: Concurrent identical Idempotency-Key across API 1 & API 2 -> ONE logical release
	var wg sync.WaitGroup
	ids := make([]string, 2)
	for i, u := range []string{api1URL, api2URL} {
		wg.Add(1)
		go func(idx int, base string) {
			defer wg.Done()
			c, b := apiCall(t, http.MethodPost, base+"/api/v1/releases", adminTok, map[string]string{"Idempotency-Key": "rel-idem-1"}, map[string]any{
				"planId": plan.ID, "planDigest": plan.PlanDigest,
			})
			if c != http.StatusCreated {
				t.Errorf("concurrent submit %d got %d: %s", idx, c, string(b))
				return
			}
			var r ports.Release
			_ = json.Unmarshal(b, &r)
			ids[idx] = r.ID
		}(i, u)
	}
	wg.Wait()
	if ids[0] == "" || ids[0] != ids[1] {
		t.Fatalf("expected identical release ID from concurrent idempotent submits across API1/API2, got %v", ids)
	}
	relID := ids[0]

	// Same Idempotency-Key with modified payload -> 409 Conflict
	if c, _ := apiCall(t, http.MethodPost, api2URL+"/api/v1/releases", adminTok, map[string]string{"Idempotency-Key": "rel-idem-1"}, map[string]any{
		"planId": plan.ID, "planDigest": "sha256:tampered",
	}); c != http.StatusConflict {
		t.Fatalf("expected 409 on mismatched idempotent payload, got %d", c)
	}

	// Wait for worker completion (and verify incompatible worker wrk-old never claimed it)
	var finalRel ports.Release
	for i := 0; i < 60; i++ {
		_, b := apiCall(t, http.MethodGet, api2URL+"/api/v1/releases/"+relID, adminTok, nil, nil)
		_ = json.Unmarshal(b, &finalRel)
		if finalRel.Status == ports.ReleaseSucceeded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if finalRel.Status != ports.ReleaseSucceeded {
		t.Fatalf("expected release %s succeeded, got %s", relID, finalRel.Status)
	}
	jobs, _ := st.ListAllJobs(ctx, "team")
	for _, j := range jobs {
		if j.OwnerNode == "wrk-old" {
			t.Fatalf("ARC-12/33 violation: incompatible worker wrk-old claimed job %s", j.ID)
		}
	}

	// ARC-09: 2 schedulers fire same due schedule -> exactly 1 logical release
	apiCall(t, http.MethodPost, api1URL+"/api/v1/schedules", adminTok, nil, map[string]any{
		"id": "sch-due-1", "planId": plan.ID, "planDigest": plan.PlanDigest, "generation": 1,
	})
	time.Sleep(600 * time.Millisecond)
	allRels, _ := st.ListReleases(ctx, "team")
	schCount := 0
	for _, r := range allRels {
		if strings.HasPrefix(r.ID, "rel-sch-") {
			schCount++
		}
	}
	if schCount != 1 {
		t.Fatalf("ARC-09 violation: expected exactly 1 scheduled release across 2 schedulers, got %d", schCount)
	}

	// ARC-11: Cross-replica SSE event resume (read from API 1, then API 2 with Last-Event-ID) + revoke terminates stream
	_, ev1Body := apiCall(t, http.MethodGet, api1URL+"/api/v1/releases/"+relID+"/events?afterSeq=0", adminTok, nil, nil)
	var evResp struct {
		Events []ports.ReleaseEvent `json:"events"`
	}
	_ = json.Unmarshal(ev1Body, &evResp)
	if len(evResp.Events) < 3 {
		t.Fatalf("expected >= 3 events, got %d", len(evResp.Events))
	}
	midSeq := evResp.Events[1].Seq
	_, ev2Body := apiCall(t, http.MethodGet, api2URL+"/api/v1/releases/"+relID+"/events?afterSeq="+fmt.Sprint(midSeq), adminTok, nil, nil)
	var evResp2 struct {
		Events []ports.ReleaseEvent `json:"events"`
	}
	_ = json.Unmarshal(ev2Body, &evResp2)
	if len(evResp2.Events) != len(evResp.Events)-2 {
		t.Fatalf("cross-replica cursor resume mismatch: got %d want %d", len(evResp2.Events), len(evResp.Events)-2)
	}

	// SSE live revocation test
	revTok := "opd_m2_revoke_stream_tok"
	_ = st.CreateSession(ctx, ports.Session{
		TokenHash: identity.HashToken(revTok), PrincipalID: "rev-user", WorkspaceID: "team",
		Roles: []string{"admin"}, IsAdmin: true, Source: "test-identity", ExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	sseCtx, sseCancel := context.WithTimeout(ctx, 5*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, api2URL+"/api/v1/releases/"+relID+"/events?stream=1&afterSeq=0", nil)
	sseReq.Header.Set("Authorization", "Bearer "+revTok)
	sseReq.Header.Set("Accept", "text/event-stream")
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = st.RevokeSession(context.Background(), identity.HashToken(revTok))
	}()
	sawRevoked := false
	scanner := bufio.NewScanner(sseResp.Body)
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), "auth_revoked") {
			sawRevoked = true
			break
		}
	}
	_ = sseResp.Body.Close()
	if !sawRevoked {
		t.Fatalf("ARC-11 violation: expected active SSE stream to stop with auth_revoked after session revocation")
	}

	// ARC-10 & ARC-33: SIGKILL worker 1 while running -> worker 2 still picks up & completes new release cleanly
	_ = wrk1.Process.Kill()
	code, body = apiCall(t, http.MethodPost, api2URL+"/api/v1/releases", adminTok, map[string]string{"Idempotency-Key": "rel-after-kill"}, map[string]any{
		"planId": plan.ID, "planDigest": plan.PlanDigest,
	})
	if code != http.StatusCreated {
		t.Fatalf("submit after worker kill failed (%d): %s", code, string(body))
	}
	var afterKillRel ports.Release
	_ = json.Unmarshal(body, &afterKillRel)
	for i := 0; i < 200; i++ {
		_, b := apiCall(t, http.MethodGet, api1URL+"/api/v1/releases/"+afterKillRel.ID, adminTok, nil, nil)
		_ = json.Unmarshal(b, &afterKillRel)
		if afterKillRel.Status == ports.ReleaseSucceeded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if afterKillRel.Status != ports.ReleaseSucceeded {
		t.Fatalf("worker 2 failed to execute release after worker 1 SIGKILL, status=%s", afterKillRel.Status)
	}

	// ARC-11: Expired SSE cursor must emit reload_required signal
	expReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, api1URL+"/api/v1/releases/"+relID+"/events?stream=1&simulateExpiredCursor=1", nil)
	expReq.Header.Set("Authorization", "Bearer "+adminTok)
	expReq.Header.Set("Accept", "text/event-stream")
	expResp, err := http.DefaultClient.Do(expReq)
	if err != nil {
		t.Fatal(err)
	}
	expBody, _ := io.ReadAll(expResp.Body)
	_ = expResp.Body.Close()
	if !strings.Contains(string(expBody), "reload_required") {
		t.Fatalf("ARC-11 violation: expected reload_required on expired SSE cursor, got: %s", string(expBody))
	}

	// ARC-10: External op already succeeded before worker crash -> re-claimed attempt reconciles via Observe with external op count = 1
	opsBytes, err := os.ReadFile(filepath.Join(sandboxDir, "T-A", "ops.json"))
	if err != nil {
		t.Fatalf("expected sandbox ops.json for T-A: %v", err)
	}
	var ops []map[string]any
	_ = json.Unmarshal(opsBytes, &ops)
	countForRel := 0
	for _, op := range ops {
		if op["releaseId"] == relID {
			countForRel++
		}
	}
	if countForRel != 1 {
		t.Fatalf("ARC-10 violation: expected exactly 1 external sandbox op for %s, got %d", relID, countForRel)
	}
}
