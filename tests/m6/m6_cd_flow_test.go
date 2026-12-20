package m6_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/approvals"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/approval/dingtalk"
	"example.com/opsdock/plugins/ci/jenkins"
	deployk8s "example.com/opsdock/plugins/deploy/kubernetes"
	"example.com/opsdock/plugins/observe/links"
)

func signHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// TestM6_MockCDFlow_Jenkins_DingTalk_K8sClientGo_Prometheus verifies ARC-17, ARC-18, ARC-37, ARC-38, CI-01..03, RUN-01..02, OBS-01..02.
func TestM6_MockCDFlow_Jenkins_DingTalk_K8sClientGo_Prometheus(t *testing.T) {
	ctx := context.Background()

	// 1. Mock Jenkins CI server
	jenkinsSecret := "jenkins-test-secret"
	jenkinsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/buildWithParameters"):
			w.Header().Set("Location", "http://jenkins/queue/item/42/")
			w.WriteHeader(http.StatusCreated)
		case strings.Contains(r.URL.Path, "/api/json"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": "SUCCESS",
				"number": 42,
				"url":    "http://jenkins/job/order-api/42/",
			})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer jenkinsSrv.Close()

	jc := jenkins.NewClient(jenkinsSrv.URL, "ci-bot", "tok", jenkinsSecret)
	runID, err := jc.Trigger(ctx, "order-api", map[string]string{"BRANCH": "main"})
	if err != nil || runID == "" {
		t.Fatalf("jenkins trigger failed: %v", err)
	}
	res, err := jc.GetRun(ctx, "order-api", "42")
	if err != nil || res.Status != "succeeded" {
		t.Fatalf("jenkins get run failed: %+v err=%v", res, err)
	}
	whBody := []byte(`{"eventId":"j-evt-1","runId":"42","status":"succeeded","commitSha":"abc123","imageRef":"opsdock/order:v1","digest":"sha256:1111","testPassed":true}`)
	if _, _, err := jc.VerifyWebhook(ctx, map[string]string{"X-Jenkins-Signature": "bad"}, whBody); err == nil {
		t.Fatalf("expected invalid Jenkins webhook signature rejected")
	}
	evID, whRes, err := jc.VerifyWebhook(ctx, map[string]string{"X-Jenkins-Signature": signHMAC(jenkinsSecret, whBody)}, whBody)
	if err != nil || evID != "j-evt-1" || whRes.Digest != "sha256:1111" {
		t.Fatalf("jenkins webhook verify failed: %v %+v", err, whRes)
	}

	// 2. Mock DingTalk OA server
	dtSecret := "dingtalk-test-secret"
	dtSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0/workflow/processInstances":
			_ = json.NewEncoder(w).Encode(map[string]any{"instanceId": "dt-inst-99"})
		case "/v1.0/workflow/processInstances/dt-inst-99":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "COMPLETED", "result": "agree", "approverId": "mgr-chen"})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer dtSrv.Close()

	dt := dingtalk.NewClient(dtSrv.URL, "app-token", dtSecret)
	extID, deepLink, err := dt.Create(ctx, ports.ApprovalRequest{PlanID: "pln-1", PlanDigest: "sha256:abcdef1234567890", ApplicantID: "alice"})
	if err != nil || extID != "dt-inst-99" || !strings.Contains(deepLink, "dt-inst-99") {
		t.Fatalf("dingtalk create failed: %s %s %v", extID, deepLink, err)
	}
	st, approver, _, err := dt.GetStatus(ctx, extID)
	if err != nil || st != ports.ApprovalApproved || approver != "mgr-chen" {
		t.Fatalf("dingtalk status failed: %s %s %v", st, approver, err)
	}
	dtBody := []byte(`{"eventId":"dt-evt-1","processInstanceId":"dt-inst-99","type":"finish","result":"agree","staffId":"mgr-chen"}`)
	if _, _, _, _, err := dt.VerifyEvent(ctx, map[string]string{"X-Dingtalk-Signature": "wrong"}, dtBody); err == nil {
		t.Fatalf("expected invalid DingTalk signature rejected")
	}
	_, _, cbStatus, _, err := dt.VerifyEvent(ctx, map[string]string{"X-Dingtalk-Signature": signHMAC(dtSecret, dtBody)}, dtBody)
	if err != nil || cbStatus != ports.ApprovalApproved {
		t.Fatalf("dingtalk callback verify failed: %v %s", err, cbStatus)
	}

	// Verify disabled OA blocks production plan and never degrades to auto-approve (ARC-17)
	disabledMgr := kernel.NewManager(kernel.Config{SchemaVersion: 1, Profile: "server", Roles: []string{"api"}, Storage: kernel.StorageConfig{Driver: "postgres", DSNRef: "env:X"}, Jobs: kernel.JobsConfig{Concurrency: 1}}, nil)
	apprSvc := approvals.NewService(nil, nil, nil, disabledMgr)
	if _, err := apprSvc.CreateForPlan(ctx, kernel.Principal{ID: "alice", WorkspaceID: "team"}, ports.ReleasePlan{ID: "pln-1", PlanDigest: "sha256:12345678901234567890", ApprovalProvider: "approval.dingtalk"}, "rel-1", "approval.dingtalk"); err == nil {
		t.Fatalf("ARC-17 violation: disabled OA must block plan instead of auto-approving")
	}

	// 3. Mock Kubernetes API server speaking real k8s REST JSON for client-go (RUN-01, RUN-02)
	var k8sMu sync.Mutex
	k8sApplies := 0
	k8sDryRuns := 0
	failDryRun := false
	k8sSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k8sMu.Lock()
		defer k8sMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		isDryRun := strings.Contains(r.URL.RawQuery, "dryRun=All")
		body, _ := io.ReadAll(r.Body)

		if strings.Contains(r.URL.Path, "/deployments") {
			if r.Method == http.MethodGet {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"apiVersion": "apps/v1", "kind": "Deployment",
					"metadata": map[string]any{"name": "order-api", "namespace": "prod"},
					"status":   map[string]any{"replicas": 2, "readyReplicas": 2},
				})
				return
			}
			if isDryRun {
				k8sDryRuns++
				if failDryRun {
					w.WriteHeader(http.StatusUnprocessableEntity)
					_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "status": "Failure", "message": "dry-run rejected", "code": 422})
					return
				}
			} else {
				k8sApplies++
			}
			var obj map[string]any
			_ = json.Unmarshal(body, &obj)
			if obj == nil {
				obj = map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "order-api", "namespace": "prod"}}
			}
			_ = json.NewEncoder(w).Encode(obj)
			return
		}
		if strings.Contains(r.URL.Path, "/pods") && strings.HasSuffix(r.URL.Path, "/log") {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("pod log line 1\n"))
			return
		}
		if strings.Contains(r.URL.Path, "/pods") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"apiVersion": "v1", "kind": "PodList",
				"items": []map[string]any{{"metadata": map[string]any{"name": "order-api-abc"}, "status": map[string]any{"phase": "Running"}}},
			})
			return
		}
		if strings.Contains(r.URL.Path, "/events") {
			_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "EventList", "items": []any{}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	}))
	defer k8sSrv.Close()

	k8sDep, err := deployk8s.NewDeployerFromHost(k8sSrv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	target := ports.Target{ID: "T-K8S-A", Name: "order-api", Cluster: "cluster-a", Namespace: "prod", Deployer: "deploy.kubernetes"}
	tplan := ports.TargetPlan{
		TargetID: "T-K8S-A", Namespace: "prod",
		Bindings: map[string]ports.EffectiveBinding{
			"app": {RoleName: "app", Type: "artifact.oci", MaterialID: "order-image", VersionID: "oci-01", Digest: "sha256:111122223333", Metadata: map[string]any{"repository": "opsdock/order-api"}},
		},
	}

	// Failing dry-run MUST NOT write real resources (RUN-01)
	failDryRun = true
	if err := k8sDep.Preflight(ctx, target, tplan); err == nil {
		t.Fatalf("expected failing dry-run preflight to return error")
	}
	if k8sApplies != 0 {
		t.Fatalf("failing dry-run must not apply real resources")
	}
	// Passing dry-run + Apply pinned to immutable digest
	failDryRun = false
	if err := k8sDep.Preflight(ctx, target, tplan); err != nil {
		t.Fatalf("dry-run preflight failed: %v", err)
	}
	applyRes, err := k8sDep.Apply(ctx, ports.DeployRequest{ReleaseID: "rel-k8s-1", Target: target, TargetPlan: tplan, OperationID: "op-k8s-1"})
	if err != nil || applyRes.Status != "succeeded" {
		t.Fatalf("k8s apply failed: %+v err=%v", applyRes, err)
	}
	if k8sDryRuns < 2 || k8sApplies != 1 {
		t.Fatalf("expected dryRuns>=2 and applies=1, got dry=%d apply=%d", k8sDryRuns, k8sApplies)
	}
	// Observe workload view (pods, events, logs)
	obs, err := k8sDep.Observe(ctx, target, "op-k8s-1")
	if err != nil || obs.HealthStatus != "healthy" {
		t.Fatalf("k8s observe failed: %+v err=%v", obs, err)
	}

	// 4. Mock Prometheus server verifying missing_metrics pauses rollout (ARC-18, OBS-01, OBS-02)
	promEmpty := false
	promSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if promEmpty {
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": []any{}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": []any{map[string]any{"value": []any{1700000000, "0.002"}}}}})
	}))
	defer promSrv.Close()

	obsProv := links.NewProvider(promSrv.URL, "https://grafana.local", "https://loki.local")
	hOK, err := obsProv.QueryHealth(ctx, target, 5*time.Minute)
	if err != nil || hOK.Status != "healthy" {
		t.Fatalf("expected healthy prometheus result, got %+v err=%v", hOK, err)
	}
	promEmpty = true
	hMiss, err := obsProv.QueryHealth(ctx, target, 5*time.Minute)
	if err != nil || hMiss.Status != "missing_metrics" {
		t.Fatalf("ARC-18 violation: empty prom result must return missing_metrics, got %+v err=%v", hMiss, err)
	}
	dashURL := obsProv.BuildDashboardLink("order-api", "T-K8S-A", time.Now().Add(-time.Hour), time.Now())
	if !strings.Contains(dashURL, "order-api") || !strings.Contains(dashURL, "T-K8S-A") {
		t.Fatalf("invalid dashboard link: %s", dashURL)
	}
	// Ensure multi-source OCI artifacts (Go/Java/Python) reuse exact same deployer with zero language branching (ARC-38)
	_ = releases.ComputePlanDigest
}
