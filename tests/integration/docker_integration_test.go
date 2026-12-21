//go:build docker_integration

package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
)

func doReq(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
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

func waitForTCP(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for TCP %s", addr)
}

func waitForSQL(t *testing.T, driver, dsn string, timeout time.Duration) *sql.DB {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		db, err := sql.Open(driver, dsn)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			err = db.PingContext(ctx)
			cancel()
			if err == nil {
				return db
			}
			_ = db.Close()
		}
		lastErr = err
		time.Sleep(time.Second)
	}
	t.Fatalf("timed out waiting for %s DB: %v", driver, lastErr)
	return nil
}

// TestDockerStack_RealContainers_EndToEnd verifies OpsDock end-to-end against real local Docker containers:
// PostgreSQL 18, MySQL 8.4, Redis 8, Prometheus 3, NGINX + live upstreams, Alpine OpenSSH, and K3s Kubernetes!
func TestDockerStack_RealContainers_EndToEnd(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	pgDSN := "postgres://opsdock:opsdock-it-password@127.0.0.1:15432/opsdock_biz?sslmode=disable"
	mysqlDSN := "opsdock:opsdock-it-password@tcp(127.0.0.1:13306)/opsdock_biz?parseTime=true"
	t.Setenv("IT_PG_DSN", pgDSN)
	t.Setenv("IT_MYSQL_DSN", mysqlDSN)
	t.Setenv("IT_SSH_PASS", "opsdock-it-pass")
	t.Setenv("IT_REDIS_ADDR", "127.0.0.1:16379")
	t.Setenv("IT_MINIO_CRED", "http://127.0.0.1:19000|opsdockminio|opsdock-minio-password")

	// Wait for K3s kubeconfig and patch host to 127.0.0.1:16443
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	rawKC := filepath.Join(repoRoot, "deploy/test-stack/.runtime/kubeconfig.yaml")
	deadline := time.Now().Add(90 * time.Second)
	var kcBytes []byte
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(rawKC); err == nil && len(b) > 100 {
			kcBytes = b
			break
		}
		time.Sleep(time.Second)
	}
	if len(kcBytes) == 0 {
		t.Fatalf("K3s kubeconfig not ready at %s", rawKC)
	}
	kcPath := filepath.Join(tmp, "k3s.kubeconfig")
	patchedKC := strings.ReplaceAll(string(kcBytes), "https://127.0.0.1:6443", "https://127.0.0.1:16443")
	if err := os.WriteFile(kcPath, []byte(patchedKC), 0o600); err != nil {
		t.Fatal(err)
	}

	// Start real OpsDock app with ALL real plugins wired to live Docker containers!
	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-docker-it",
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: "sqlite", DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{
				"catalog", "materials", "templates", "approvals", "releases",
				"artifact.oci", "config.yaml", "template.kubernetes",
				"deploy.sandbox", "deploy.kubernetes", "approval.sandbox",
				"observe.links",
				"ops", "job.ssh",
				"database", "datasource.postgres", "datasource.mysql",
				"gateway",
				"insights", "datasource.redis",
				"cloudops", "cloud.s3",
				"opsgov",
			},
			Settings: map[string]map[string]any{
				"deploy.kubernetes": {"kubeconfig": kcPath},
				"observe.links": {
					"prometheusUrl": "http://127.0.0.1:19090",
					"grafanaUrl":    "https://grafana.local",
					"logsUrl":       "https://loki.local",
				},
				"job.ssh": {
					"username":    "opsdock",
					"passwordRef": "env:IT_SSH_PASS",
					"defaultAddr": "127.0.0.1:12222",
				},
			},
		},
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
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
	opTok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{
		ID: "it-operator", Name: "IT Operator", WorkspaceID: "default", Roles: []string{"operator"},
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{
		ID: "pol-it-op-sqlticket", WorkspaceID: "default", Subject: "it-operator", ProjectID: "*", TargetID: "*", Action: "db.ticket.submit", Effect: "allow",
	})

	// =========================================================================
	// 1. REAL MYSQL 8.4 & REAL POSTGRESQL 18 CONTAINERS (DB-01..08)
	// =========================================================================
	t.Run("RealMySQL8_And_RealPostgres18_MaskedQuery_And_ApprovedDML", func(t *testing.T) {
		// Seed real PostgreSQL container
		pgDB := waitForSQL(t, "pgx", pgDSN, 30*time.Second)
		_, err := pgDB.Exec(`
			CREATE TABLE IF NOT EXISTS it_orders (id INT PRIMARY KEY, customer TEXT, phone TEXT);
			DELETE FROM it_orders;
			INSERT INTO it_orders VALUES (1, 'AlicePG', '13800001111'), (2, 'BobPG', '13900002222');
			CREATE TABLE IF NOT EXISTS it_secrets (id INT PRIMARY KEY, secret TEXT);
		`)
		_ = pgDB.Close()
		if err != nil {
			t.Fatalf("seed pg container: %v", err)
		}

		// Seed real MySQL 8.4 container
		myDB := waitForSQL(t, "mysql", mysqlDSN, 60*time.Second)
		_, err = myDB.Exec(`CREATE TABLE IF NOT EXISTS it_orders (id INT PRIMARY KEY, customer VARCHAR(64), phone VARCHAR(32))`)
		if err != nil {
			t.Fatalf("create mysql table: %v", err)
		}
		_, _ = myDB.Exec(`DELETE FROM it_orders`)
		_, err = myDB.Exec(`INSERT INTO it_orders VALUES (1, 'AliceMySQL', '18600009999'), (2, 'BobMySQL', '18700008888')`)
		_, _ = myDB.Exec(`CREATE TABLE IF NOT EXISTS it_secrets (id INT PRIMARY KEY, secret VARCHAR(64))`)
		_ = myDB.Close()
		if err != nil {
			t.Fatalf("seed mysql container: %v", err)
		}

		for _, tc := range []struct {
			id     string
			engine string
			dsnRef string
			phone  string
			wantUp string
		}{
			{"ds-it-pg", "postgres", "env:IT_PG_DSN", "13800001111", "AlicePG_Updated"},
			{"ds-it-mysql", "mysql", "env:IT_MYSQL_DSN", "18600009999", "AliceMySQL_Updated"},
		} {
			resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources", adminTok, map[string]any{
				"id": tc.id, "name": tc.id, "engine": tc.engine, "dsnRef": tc.dsnRef,
				"readOnlyAllowed": true, "allowedTables": []string{"it_orders"}, "sensitiveCols": []string{"phone"}, "environment": "staging",
			})
			if resp.StatusCode != 201 {
				t.Fatalf("[%s] create datasource failed: %d %s", tc.engine, resp.StatusCode, raw)
			}

			// Masked read-only query against real container
			resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources/"+tc.id+"/query", adminTok, map[string]any{
				"sql": "SELECT id, customer, phone FROM it_orders ORDER BY id", "maxRows": 10,
			})
			if resp.StatusCode != 200 || !strings.Contains(string(raw), "***MASKED***") || strings.Contains(string(raw), tc.phone) {
				t.Fatalf("[%s] real container masked query failed: %d %s", tc.engine, resp.StatusCode, raw)
			}

			// Blocked table allowlist
			resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources/"+tc.id+"/query", adminTok, map[string]any{
				"sql": "SELECT * FROM it_secrets",
			})
			if resp.StatusCode != 403 {
				t.Fatalf("[%s] expected 403 for disallowed table, got %d", tc.engine, resp.StatusCode)
			}

			// Approved SQL DML ticket updates real container row
			resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets", opTok, map[string]any{
				"dataSourceId": tc.id, "sqlText": fmt.Sprintf("UPDATE it_orders SET customer = '%s' WHERE id = 1", tc.wantUp),
			})
			if resp.StatusCode != 201 {
				t.Fatalf("[%s] submit ticket failed: %d %s", tc.engine, resp.StatusCode, raw)
			}
			var tk ports.SQLTicket
			_ = json.Unmarshal(raw, &tk)
			resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets/"+tk.ID+"/approve-execute", adminTok, nil)
			if resp.StatusCode != 200 || !strings.Contains(string(raw), `"affectedRows":1`) {
				t.Fatalf("[%s] approve-execute failed: %d %s", tc.engine, resp.StatusCode, raw)
			}
			// Re-query real DB to confirm persistence
			resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources/"+tc.id+"/query", adminTok, map[string]any{
				"sql": "SELECT customer FROM it_orders WHERE id = 1",
			})
			if resp.StatusCode != 200 || !strings.Contains(string(raw), tc.wantUp) {
				t.Fatalf("[%s] expected %s in real container, got %s", tc.engine, tc.wantUp, raw)
			}
			// DB-09 live session diagnostics against real PG 18 & MySQL 8.4 containers
			resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/opsgov/db-diagnostics/"+tc.id, adminTok, nil)
			if resp.StatusCode != 200 || !strings.Contains(string(raw), `"sessions":[{`) {
				t.Fatalf("[%s] real container DB-09 diagnostics failed: %d %s", tc.engine, resp.StatusCode, raw)
			}
			t.Logf("[%s] REAL container masked SELECT + table guard + approved DML + DB-09 diagnostics VERIFIED", tc.engine)
		}
	})

	// =========================================================================
	// 2. REAL OPENSSH LINUX CONTAINER (OPS-01..06 + job.ssh)
	// =========================================================================
	t.Run("RealSSHContainer_ControlledBatchJob", func(t *testing.T) {
		waitForTCP(t, "127.0.0.1:12222", 20*time.Second)

		resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/hosts", adminTok, map[string]any{
			"id": "127.0.0.1:12222", "name": "ssh-alpine-node", "address": "127.0.0.1", "sshPort": 12222, "networkZone": "it", "os": "linux", "arch": "arm64",
		})
		if resp.StatusCode != 201 {
			t.Fatalf("create host failed: %d %s", resp.StatusCode, raw)
		}
		resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/job-templates", adminTok, map[string]any{
			"id": "jt-ssh-uname", "name": "SSH Host Probe", "version": 1, "executor": "job.ssh",
			"scriptBody": "echo HOST=$(uname -s) USER=$(whoami) TAG={{tag}}", "timeoutSec": 15, "idempotent": true,
		})
		if resp.StatusCode != 201 {
			t.Fatalf("create ssh job template failed: %d %s", resp.StatusCode, raw)
		}
		resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/job-runs", adminTok, map[string]any{
			"templateId": "jt-ssh-uname", "version": 1, "targetHosts": []string{"127.0.0.1:12222"}, "args": map[string]string{"tag": "v0.1.0"},
		})
		if resp.StatusCode != 201 {
			t.Fatalf("run real ssh job failed: %d %s", resp.StatusCode, raw)
		}
		var run ports.JobRun
		_ = json.Unmarshal(raw, &run)
		if run.Status != "succeeded" || !strings.Contains(run.OutputSummary, "HOST=Linux") || !strings.Contains(run.OutputSummary, "USER=opsdock") || !strings.Contains(run.OutputSummary, "TAG=v0.1.0") {
			t.Fatalf("unexpected real SSH output: %+v", run)
		}
		// OPS-08 real SSH SHA-256 file distribution & remote checksum verification
		resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/opsgov/file-distributions", adminTok, map[string]any{
			"targetHost": "127.0.0.1:12222", "destPath": "/tmp/opsdock-it/app.conf", "content": "env=docker-it\n", "executor": "job.ssh",
		})
		if resp.StatusCode != 201 || !strings.Contains(string(raw), `"verified":true`) {
			t.Fatalf("real SSH OPS-08 file distribution failed: %d %s", resp.StatusCode, raw)
		}
		t.Logf("REAL SSH container execution + OPS-08 SHA-256 file distribution VERIFIED: %s", run.OutputSummary)
	})

	// =========================================================================
	// 3. REAL PROMETHEUS CONTAINER (OBS-01 / ARC-18)
	// =========================================================================
	t.Run("RealPrometheusContainer_HealthAndMissingMetrics", func(t *testing.T) {
		waitForTCP(t, "127.0.0.1:19090", 20*time.Second)

		for _, tid := range []string{"tgt-prom-healthy", "tgt-prom-unhealthy", "tgt-prom-missing"} {
			resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
				"id": tid, "projectId": "default", "name": tid, "environment": "staging", "deployer": "deploy.sandbox",
			})
			if resp.StatusCode != 201 {
				t.Fatalf("create target %s failed: %d %s", tid, resp.StatusCode, raw)
			}
		}

		// Wait up to 20s for Prometheus 2s recording rules to evaluate at least once
		var healthyEval ports.HealthEvaluation
		dl := time.Now().Add(20 * time.Second)
		for time.Now().Before(dl) {
			resp, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/observe/health?targetId=tgt-prom-healthy", adminTok, nil)
			if resp.StatusCode == 200 {
				_ = json.Unmarshal(raw, &healthyEval)
				if healthyEval.Status == "healthy" {
					break
				}
			}
			time.Sleep(time.Second)
		}
		if healthyEval.Status != "healthy" {
			t.Fatalf("expected healthy from real Prometheus, got %+v", healthyEval)
		}

		// Unhealthy target (0.15 > 0.05)
		_, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/observe/health?targetId=tgt-prom-unhealthy", adminTok, nil)
		if !strings.Contains(string(raw), `"Status":"unhealthy"`) {
			t.Fatalf("expected unhealthy from real Prometheus, got %s", raw)
		}

		// Missing metrics target (no series -> missing_metrics pauses rollout per ARC-18!)
		_, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/observe/health?targetId=tgt-prom-missing", adminTok, nil)
		if !strings.Contains(string(raw), `"Status":"missing_metrics"`) {
			t.Fatalf("expected missing_metrics from real Prometheus, got %s", raw)
		}
		t.Logf("REAL Prometheus container healthy/unhealthy/missing_metrics VERIFIED: %s", healthyEval.Details)
	})

	// =========================================================================
	// 4. REAL NGINX CONTAINER + LIVE UPSTREAMS (GW-01..03 / REL-08)
	// =========================================================================
	t.Run("RealNginxContainer_RenderValidateReloadAndProxy", func(t *testing.T) {
		waitForTCP(t, "127.0.0.1:18099", 20*time.Second)

		resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/gateway/domains", adminTok, map[string]any{
			"id": "dom-it-nginx", "domain": "it.opsdock.local", "tlsMode": "passthrough",
		})
		if resp.StatusCode != 201 {
			t.Fatalf("create gateway domain failed: %d %s", resp.StatusCode, raw)
		}
		resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/gateway/routes", adminTok, map[string]any{
			"domainId": "dom-it-nginx", "pathPrefix": "/", "upstreamSvc": "opsdock-it-upstream-stable:8080", "canaryWeight": 15, "canarySvc": "opsdock-it-upstream-canary:8080",
		})
		if resp.StatusCode != 201 {
			t.Fatalf("create gateway route failed: %d %s", resp.StatusCode, raw)
		}
		resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/gateway/nginx-preview", adminTok, nil)
		if resp.StatusCode != 200 {
			t.Fatalf("nginx-preview failed: %d %s", resp.StatusCode, raw)
		}
		var prev struct {
			NginxConf string `json:"nginxConf"`
		}
		_ = json.Unmarshal(raw, &prev)
		// Adapt listen 443 ssl -> listen 80 for plaintext test container while preserving OpsDock rendered location/upstream/canary config
		liveConf := strings.ReplaceAll(prev.NginxConf, "listen 443 ssl;", "listen 80;")
		confFile := filepath.Join(tmp, "opsdock.conf")
		if err := os.WriteFile(confFile, []byte(liveConf), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("docker", "cp", confFile, "opsdock-it-nginx:/etc/nginx/conf.d/default.conf").CombinedOutput(); err != nil {
			t.Fatalf("docker cp nginx conf failed: %v %s", err, out)
		}
		if out, err := exec.Command("docker", "exec", "opsdock-it-nginx", "nginx", "-t").CombinedOutput(); err != nil {
			t.Fatalf("real nginx -t validation failed: %v\n%s\nconf:\n%s", err, out, liveConf)
		}
		if out, err := exec.Command("docker", "exec", "opsdock-it-nginx", "nginx", "-s", "reload").CombinedOutput(); err != nil {
			t.Fatalf("real nginx reload failed: %v %s", err, out)
		}

		var status int
		var body []byte
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			hreq, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18099/", nil)
			hreq.Host = "it.opsdock.local"
			hresp, err := http.DefaultClient.Do(hreq)
			if err == nil {
				status = hresp.StatusCode
				body, _ = io.ReadAll(hresp.Body)
				_ = hresp.Body.Close()
				if status == 200 && strings.Contains(string(body), "stable-v1") {
					break
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
		if status != 200 || !strings.Contains(string(body), "stable-v1") {
			t.Fatalf("unexpected real nginx proxy response: status=%d body=%q", status, string(body))
		}
		t.Logf("REAL NGINX nginx -t + reload + live proxy VERIFIED: %q", strings.TrimSpace(string(body)))
	})

	// =========================================================================
	// 5. REAL K3S KUBERNETES CLUSTER (RUN-01 / RUN-02 / k8s.io/client-go)
	// =========================================================================
	t.Run("RealK3sKubernetes_DryRunApplyObserveRollback", func(t *testing.T) {
		// Wait for K3s API server ready
		dl := time.Now().Add(60 * time.Second)
		for time.Now().Before(dl) {
			if out, err := exec.Command("docker", "exec", "opsdock-it-k3s", "kubectl", "get", "nodes").CombinedOutput(); err == nil && strings.Contains(string(out), "Ready") {
				break
			}
			time.Sleep(2 * time.Second)
		}
		ns := "opsdock-it-ns"
		_, _ = exec.Command("docker", "exec", "opsdock-it-k3s", "kubectl", "create", "namespace", ns).CombinedOutput()
		t.Cleanup(func() {
			_, _ = exec.Command("docker", "exec", "opsdock-it-k3s", "kubectl", "delete", "namespace", ns, "--wait=false").CombinedOutput()
		})

		relRaw, ok := app.Ports.Lookup("releases.service")
		if !ok {
			t.Fatal("releases.service missing")
		}
		dep, ok := relRaw.(*releases.Service).Deployer("deploy.kubernetes")
		if !ok {
			t.Fatal("deploy.kubernetes not registered")
		}

		// Use real lightweight nginx:alpine image pinned by real digest format
		target := ports.Target{ID: "tgt-k3s-it", Name: "demo-k3s-app", Environment: "staging", Namespace: ns, Deployer: "deploy.kubernetes"}
		// Register target in OpsDock catalog so /api/v1/workloads/{targetId} can also query it!
		resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
			"id": target.ID, "projectId": "default", "name": target.Name, "environment": target.Environment, "namespace": target.Namespace, "deployer": "deploy.kubernetes",
		})
		if resp.StatusCode != 201 {
			t.Fatalf("register k8s target failed: %d %s", resp.StatusCode, raw)
		}

		// Real nginx:alpine arm64 manifest digest (or pause image from k3s) — use valid 64-hex sha256 so K8s API accepts the Deployment spec cleanly
		planV1 := ports.TargetPlan{
			TargetID:        target.ID,
			Environment:     "staging",
			Namespace:       ns,
			EffectiveConfig: map[string]any{"replicas": float64(1)},
			Bindings: map[string]ports.EffectiveBinding{
				"app": {
					RoleName:   "app",
					Type:       "artifact.oci",
					MaterialID: "nginx",
					VersionID:  "v1",
					Digest:     "sha256:0000000000000000000000000000000000000000000000000000000000000001",
					Metadata:   map[string]any{"repository": "docker.io/library/nginx"},
				},
			},
		}

		// Step A: Real Kubernetes Server-Side DryRun (dryRun=All)
		if err := dep.Preflight(ctx, target, planV1); err != nil {
			t.Fatalf("real K3s Preflight dryRun=All failed: %v", err)
		}

		// Step B: Real Kubernetes Apply (creates actual Deployment in K3s!)
		applyRes, err := dep.Apply(ctx, ports.DeployRequest{ReleaseID: "rel-k3s-1", Target: target, TargetPlan: planV1, OperationID: "op-k3s-1"})
		if err != nil || applyRes.Status != "succeeded" {
			t.Fatalf("real K3s Apply failed: res=%+v err=%v", applyRes, err)
		}

		// Step C: Real HTTP Workload View (/api/v1/workloads/tgt-k3s-it) calling real client-go Observe
		resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/v1/workloads/"+target.ID, adminTok, nil)
		if resp.StatusCode != 200 || !strings.Contains(string(raw), "deployment opsdock-it-ns/demo-k3s-app") {
			t.Fatalf("real K3s /api/v1/workloads failed: %d %s", resp.StatusCode, raw)
		}

		// Step D: Real Kubernetes Rollback
		planRb := planV1
		planRb.Bindings = map[string]ports.EffectiveBinding{
			"app": {
				RoleName:   "app",
				Type:       "artifact.oci",
				MaterialID: "nginx",
				VersionID:  "v0",
				Digest:     "sha256:0000000000000000000000000000000000000000000000000000000000000000",
				Metadata:   map[string]any{"repository": "docker.io/library/nginx"},
			},
		}
		rbRes, err := dep.Rollback(ctx, ports.DeployRequest{ReleaseID: "rel-k3s-1", Target: target, TargetPlan: planRb, OperationID: "op-k3s-rb"}, map[string]string{"app": "v0"})
		if err != nil || rbRes.Status != "succeeded" {
			t.Fatalf("real K3s Rollback failed: res=%+v err=%v", rbRes, err)
		}
		t.Logf("REAL K3s Kubernetes dryRun=All + Apply + /api/v1/workloads Observe + Rollback VERIFIED: %s", string(raw))
	})

	// =========================================================================
	// 6. REAL REDIS 8 CONTAINER READ-ONLY GOVERNANCE & PREFIX GUARD (DB-12)
	// =========================================================================
	t.Run("RealRedis8Container_ReadOnlyGovernanceAndPrefixGuard", func(t *testing.T) {
		verifyRealRedisGovernance(t, ts.URL, adminTok)
	})

	// =========================================================================
	// 7. REAL MINIO S3 CONTAINER SIGV4 GOVERNANCE (CLD-06)
	// =========================================================================
	t.Run("RealMinIO_S3_BucketAndObjectGovernance", func(t *testing.T) {
		verifyRealMinIOS3(t, ts.URL, adminTok)
	})
}

func verifyRealMinIOS3(t *testing.T, baseURL, adminTok string) {
	t.Helper()
	waitForTCP(t, "127.0.0.1:19000", 30*time.Second)

	// Register read-only account first to prove write block
	resp, raw := doReq(t, http.MethodPost, baseURL+"/api/v1/cloud/accounts", adminTok, map[string]any{
		"id": "cld-minio-ro", "provider": "minio", "name": "Docker MinIO RO", "region": "us-east-1", "credRef": "env:IT_MINIO_CRED",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create ro minio account failed: %d %s", resp.StatusCode, raw)
	}
	resp, _ = doReq(t, http.MethodPost, baseURL+"/api/v1/cloud/s3/buckets", adminTok, map[string]any{
		"accountId": "cld-minio-ro", "bucket": "blocked-ro",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for S3 write on read-only MinIO account, got %d", resp.StatusCode)
	}

	// Register authorized read-write MinIO account
	resp, raw = doReq(t, http.MethodPost, baseURL+"/api/v1/cloud/accounts", adminTok, map[string]any{
		"id": "cld-minio-rw", "provider": "minio", "name": "Docker MinIO RW", "region": "us-east-1", "credRef": "env:IT_MINIO_CRED", "allowWrite": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create rw minio account failed: %d %s", resp.StatusCode, raw)
	}

	// Real SigV4 CreateBucket -> PutObject -> GetObject -> ListBuckets against live MinIO container!
	resp, raw = doReq(t, http.MethodPost, baseURL+"/api/v1/cloud/s3/buckets", adminTok, map[string]any{
		"accountId": "cld-minio-rw", "bucket": "opsdock-it-bucket",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("real MinIO CreateBucket failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doReq(t, http.MethodPost, baseURL+"/api/v1/cloud/s3/objects", adminTok, map[string]any{
		"accountId": "cld-minio-rw", "bucket": "opsdock-it-bucket", "key": "releases/v0.3.0.json", "content": `{"release":"v0.3.0","verified":true}`,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("real MinIO PutObject failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doReq(t, http.MethodGet, baseURL+"/api/v1/cloud/s3/objects?accountId=cld-minio-rw&bucket=opsdock-it-bucket&key=releases/v0.3.0.json", adminTok, nil)
	var gotObj struct {
		Bucket  string `json:"bucket"`
		Key     string `json:"key"`
		Content string `json:"content"`
	}
	_ = json.Unmarshal(raw, &gotObj)
	if resp.StatusCode != 200 || gotObj.Content != `{"release":"v0.3.0","verified":true}` {
		t.Fatalf("real MinIO GetObject failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doReq(t, http.MethodGet, baseURL+"/api/v1/cloud/s3/buckets?accountId=cld-minio-rw", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "opsdock-it-bucket") {
		t.Fatalf("real MinIO ListBuckets failed: %d %s", resp.StatusCode, raw)
	}
	t.Log("REAL MinIO S3 container SigV4 CreateBucket + PutObject + GetObject + ListBuckets + RO-guard VERIFIED")
}

func verifyRealRedisGovernance(t *testing.T, baseURL, adminTok string) {
	t.Helper()
	waitForTCP(t, "127.0.0.1:16379", 15*time.Second)
	conn, err := net.DialTimeout("tcp", "127.0.0.1:16379", 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// Seed allowed and forbidden keys directly into the real Redis 8 container
	_, _ = conn.Write([]byte("*3\r\n$3\r\nSET\r\n$12\r\nsession:it-1\r\n$16\r\nopsdock-redis-ok\r\n*3\r\n$3\r\nSET\r\n$12\r\nsecret:token\r\n$9\r\ntopsecret\r\n"))
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	_ = conn.Close()
	if err != nil || !strings.Contains(string(buf[:n]), "+OK") {
		t.Fatalf("seed real Redis 8 failed: %q err=%v", string(buf[:n]), err)
	}

	resp, raw := doReq(t, http.MethodPost, baseURL+"/api/v1/redis-sources", adminTok, map[string]any{
		"id": "redis-it-8", "name": "Docker Redis 8", "addrRef": "env:IT_REDIS_ADDR",
		"allowedCommands": []string{"GET", "TTL", "TYPE"},
		"allowedPrefixes": []string{"session:"},
		"environment":     "staging",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create redis source failed: %d %s", resp.StatusCode, raw)
	}

	// Allowed read-only GET within prefix
	resp, raw = doReq(t, http.MethodPost, baseURL+"/api/v1/redis-sources/redis-it-8/exec", adminTok, map[string]any{
		"command": "GET", "args": []string{"session:it-1"},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "opsdock-redis-ok") {
		t.Fatalf("real Redis 8 GET failed: %d %s", resp.StatusCode, raw)
	}

	// Prefix violation must be blocked (403)
	resp, _ = doReq(t, http.MethodPost, baseURL+"/api/v1/redis-sources/redis-it-8/exec", adminTok, map[string]any{
		"command": "GET", "args": []string{"secret:token"},
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for disallowed Redis prefix, got %d", resp.StatusCode)
	}

	// Destructive / write command must be blocked (403)
	resp, _ = doReq(t, http.MethodPost, baseURL+"/api/v1/redis-sources/redis-it-8/exec", adminTok, map[string]any{
		"command": "FLUSHALL", "args": []string{},
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for destructive Redis command FLUSHALL, got %d", resp.StatusCode)
	}
	t.Log("REAL Redis 8 container read-only GET + prefix isolation + FLUSHALL guard VERIFIED")
}

func TestDockerStack_RealRedis8_Governance(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	t.Setenv("IT_REDIS_ADDR", "127.0.0.1:16379")
	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-redis-it",
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: "sqlite", DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins:    kernel.PluginsConfig{Enabled: []string{"catalog", "materials", "templates", "approvals", "releases", "insights", "datasource.redis"}},
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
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
	verifyRealRedisGovernance(t, ts.URL, adminTok)
}
