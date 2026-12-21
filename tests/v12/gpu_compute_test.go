package v12_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/modules/gpu"
	"example.com/opsdock/internal/ports"
	dockerdep "example.com/opsdock/plugins/deploy/docker"
	k8sdep "example.com/opsdock/plugins/deploy/kubernetes"
	"example.com/opsdock/tests/pgharness"
)

type fakeK8sGPUInspector struct{}

func (f fakeK8sGPUInspector) ListGPUNodes(_ context.Context, _ ports.Target) ([]ports.K8sNodeGPUInfo, error) {
	return []ports.K8sNodeGPUInfo{
		{
			NodeName: "k8s-gpu-node-a", GPUCount: 2, GPUModel: "NVIDIA-H100-80GB",
			VRAMMiB: 81920, CUDAVersion: "12.4", MIGProfile: "3g.40gb", Healthy: true,
			Labels: map[string]string{"nvidia.com/gpu.product": "NVIDIA-H100-80GB"},
		},
	}, nil
}

func (f fakeK8sGPUInspector) CordonAndEvictNode(_ context.Context, _ ports.Target, nodeName string, dryRun bool) (ports.K8sEvictionResult, error) {
	return ports.K8sEvictionResult{NodeName: nodeName, Safe: true, Cordoned: !dryRun, LiveClusterRun: false}, nil
}

func TestV12_GPUPluginsDisabled_ZeroFactoryCalls(t *testing.T) {
	ctx := context.Background()
	cfg := baseV12Config("sqlite", t.TempDir(), "")
	var kept []string
	for _, id := range cfg.Plugins.Enabled {
		if !strings.HasPrefix(id, "gpu.") {
			kept = append(kept, id)
		}
	}
	cfg.Plugins.Enabled = kept

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	for _, id := range []string{"gpu.inventory", "gpu.quota", "gpu.telemetry"} {
		if got := app.Plugins.FactoryCalls(id); got != 0 {
			t.Fatalf("expected FactoryCalls(%s)==0 when disabled, got %d", id, got)
		}
	}
	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)
	code, _ := app.Identity.RotatePairingToken()
	adminTok, _, _, _ := app.Identity.ExchangePairingCode(ctx, code, "default")

	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/gpu/devices", adminTok, nil)
	if resp.StatusCode != 503 || !strings.Contains(string(raw), "CAPABILITY_DISABLED") {
		t.Fatalf("expected 503 CAPABILITY_DISABLED when gpu.inventory disabled, got %d %s", resp.StatusCode, raw)
	}
}

func runGPUComputeSuite(t *testing.T, driver, dataDir, dsnRef string) {
	ctx := context.Background()
	cfg := baseV12Config(driver, dataDir, dsnRef)
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp(%s): %v", driver, err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	// Wire fake K8s GPU node inspector via ports (verifies k8s-labels collector without k8s.io/ in tests)
	if raw, ok := app.Ports.Lookup("gpu.inventory.service"); ok {
		raw.(*gpu.InventoryService).SetK8sInspectorLookup(func() (ports.K8sClusterInspector, bool) {
			return fakeK8sGPUInspector{}, true
		})
	}

	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)
	code, _ := app.Identity.RotatePairingToken()
	adminTok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}

	// 1. gpu.inventory: sandbox + ssh-nvidia-smi CSV + DCGM pure-HTTP + k8s-labels port
	resp, raw := doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/devices/sync", adminTok, map[string]any{
		"source": "sandbox", "nodeName": "gpu-sb-01",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "GPU-SANDBOX-gpu-sb-01-0") {
		t.Fatalf("[%s] sandbox gpu sync failed: %d %s", driver, resp.StatusCode, raw)
	}

	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/devices/sync", adminTok, map[string]any{
		"source":   "ssh-nvidia-smi",
		"nodeName": "gpu-ssh-01",
		"rawOutput": "GPU-SMI-1001, NVIDIA A100-PCIE-40GB, 40960, 12.2, 1g.5gb\nGPU-SMI-1002, NVIDIA L4, 24576, 12.4, Disabled\n",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "GPU-SMI-1001") || !strings.Contains(string(raw), "1g.5gb") {
		t.Fatalf("[%s] ssh-nvidia-smi CSV parse failed: %d %s", driver, resp.StatusCode, raw)
	}

	dcgmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`# HELP DCGM_FI_DEV_GPU_UTIL GPU utilization
DCGM_FI_DEV_GPU_UTIL{gpu="0",UUID="GPU-DCGM-XID79",Hostname="gpu-dcgm-01",modelName="NVIDIA A100-SXM4-80GB"} 0
DCGM_FI_DEV_FB_USED{gpu="0",UUID="GPU-DCGM-XID79",Hostname="gpu-dcgm-01",modelName="NVIDIA A100-SXM4-80GB"} 1024
DCGM_FI_DEV_FB_FREE{gpu="0",UUID="GPU-DCGM-XID79",Hostname="gpu-dcgm-01",modelName="NVIDIA A100-SXM4-80GB"} 80896
DCGM_FI_DEV_GPU_TEMP{gpu="0",UUID="GPU-DCGM-XID79",Hostname="gpu-dcgm-01",modelName="NVIDIA A100-SXM4-80GB"} 52
DCGM_FI_DEV_ECC_DBE_VOL_TOTAL{gpu="0",UUID="GPU-DCGM-XID79",Hostname="gpu-dcgm-01",modelName="NVIDIA A100-SXM4-80GB"} 2
DCGM_FI_DEV_XID_ERRORS{gpu="0",UUID="GPU-DCGM-XID79",Hostname="gpu-dcgm-01",modelName="NVIDIA A100-SXM4-80GB"} 79
`))
	}))
	t.Cleanup(dcgmServer.Close)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/devices/sync", adminTok, map[string]any{
		"source": "dcgm-http", "nodeName": "gpu-dcgm-01", "endpointUrl": dcgmServer.URL,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "GPU-DCGM-XID79") || !strings.Contains(string(raw), `"cordoned":true`) {
		t.Fatalf("[%s] dcgm-http scrape & auto-cordon failed: %d %s", driver, resp.StatusCode, raw)
	}

	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/devices/sync", adminTok, map[string]any{
		"source": "k8s-labels",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "K8S-k8s-gpu-node-a-GPU-0") {
		t.Fatalf("[%s] k8s-labels collector via ports failed: %d %s", driver, resp.StatusCode, raw)
	}

	// 2. gpu.quota: card/VRAM/MIG quotas, TTL leases, cordoned-card block, preemption protection & auto-reclaim
	resp, raw = doJSON(t, http.MethodPut, ts.URL+"/api/v1/gpu/quotas", adminTok, map[string]any{
		"scopeType": "workspace", "scopeId": "default", "maxCards": 2, "maxVramMiB": 163840, "maxMigSlices": 2,
	})
	if resp.StatusCode != 200 {
		t.Fatalf("[%s] upsert gpu quota failed: %d %s", driver, resp.StatusCode, raw)
	}
	// Requesting cordoned XID-79 card rejected with 409 CONFLICT
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/leases", adminTok, map[string]any{
		"projectId": "default", "deviceIds": []string{"GPU-DCGM-XID79"}, "cards": 1, "vramMiB": 40960, "ttlSeconds": 600,
	})
	if resp.StatusCode != 409 {
		t.Fatalf("[%s] expected 409 leasing cordoned faulty GPU, got %d", driver, resp.StatusCode)
	}
	// Request protected 2-card lease -> succeeds
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/leases", adminTok, map[string]any{
		"projectId": "default", "deviceIds": []string{"GPU-SANDBOX-gpu-sb-01-0"}, "cards": 2, "vramMiB": 81920,
		"migProfile": "3g.40gb", "migSlices": 1, "ttlSeconds": 1, "preemptionProtected": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] request gpu lease failed: %d %s", driver, resp.StatusCode, raw)
	}
	var lease ports.GPULease
	_ = json.Unmarshal(raw, &lease)

	// Exceeding maxCards (2 + 1 > 2) returns 422 QUOTA_EXCEEDED
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/leases", adminTok, map[string]any{
		"projectId": "default", "cards": 1, "vramMiB": 16384, "ttlSeconds": 600,
	})
	if resp.StatusCode != 422 || !strings.Contains(string(raw), `"QUOTA_EXCEEDED"`) {
		t.Fatalf("[%s] expected 422 QUOTA_EXCEEDED for gpu cards overflow, got %d %s", driver, resp.StatusCode, raw)
	}
	// Preempting preemptionProtected lease blocked with 403 FORBIDDEN
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/leases/"+lease.ID+"/release", adminTok, map[string]any{
		"preempt": true, "reason": "low prio preemption attempt",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("[%s] expected 403 blocking preemption of protected lease, got %d", driver, resp.StatusCode)
	}
	// Reclaim expired lease via QuotaService
	qRaw, _ := app.Ports.Lookup("gpu.quota.service")
	reclaimed, err := qRaw.(*gpu.QuotaService).ReclaimExpiredLeases(ctx, time.Now().UTC().Add(10*time.Second))
	if err != nil || reclaimed < 1 {
		t.Fatalf("[%s] expected expired GPU lease reclamation >= 1, got %d err=%v", driver, reclaimed, err)
	}

	// 3. gpu.telemetry: idle FinOps advice & XID fault cordon
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gpu/telemetry/ingest", adminTok, map[string]any{
		"deviceUuid": "GPU-SANDBOX-gpu-sb-01-1", "nodeName": "gpu-sb-01",
		"utilizationPct": 3.2, "memoryUsedMiB": 1024, "memoryTotalMiB": 49152, "temperatureC": 37.0,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] ingest telemetry failed: %d", driver, resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/gpu/telemetry/recommendations", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"idle_reclaim"`) || !strings.Contains(string(raw), `"fault_cordon"`) {
		t.Fatalf("[%s] expected both idle_reclaim and fault_cordon FinOps recommendations, got %d %s", driver, resp.StatusCode, raw)
	}

	// 4. Evolved example.model VRAM/CUDA/inferenceEngine compatibility preflight
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/services", adminTok, map[string]any{
		"id": "svc-infer", "name": "svc-infer", "projectId": "default", "owner": "ml-ops", "tier": "P0",
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "T-GPU-SMALL", "name": "T-GPU-SMALL", "projectId": "default", "environment": "staging", "deployer": "deploy.sandbox",
		"facts": map[string]any{"architecture": "amd64", "runtimeProfile": "trt-10", "interfaceRevision": 1, "vramMiB": 16384, "cudaVersion": "11.8", "inferenceEngine": "onnxruntime"},
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "T-GPU-A100", "name": "T-GPU-A100", "projectId": "default", "environment": "staging", "deployer": "deploy.sandbox",
		"facts": map[string]any{"architecture": "amd64", "runtimeProfile": "trt-10", "interfaceRevision": 1, "vramMiB": 81920, "cudaVersion": "12.4", "inferenceEngine": "vllm,tensorrt", "migProfile": "3g.40gb"},
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/materials", adminTok, map[string]any{
		"id": "mat-llm-70b", "name": "mat-llm-70b", "projectId": "default", "typeId": "ai.tensorrt",
	})
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/materials/mat-llm-70b/versions", adminTok, map[string]any{
		"digest": "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		"metadata": map[string]any{
			"architecture": "amd64", "runtimeProfile": "trt-10", "interfaceRevision": 1,
			"minVramMiB": 40960, "minCudaVersion": "12.2", "inferenceEngine": "vllm", "precision": "fp8", "migProfile": "3g.40gb",
		},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create model version failed: %d %s", driver, resp.StatusCode, raw)
	}
	var modVer ports.MaterialVersion
	_ = json.Unmarshal(raw, &modVer)

	// Incompatible small GPU target rejected with INCOMPATIBLE_TARGET
	badPlanSpec := map[string]any{
		"apiVersion": "opsdock/v1", "kind": "ReleaseBundle", "service": "svc-infer", "unit": "worker",
		"materials": []any{map[string]any{"name": "model", "type": "ai.tensorrt", "materialId": "mat-llm-70b", "versionId": modVer.ID}},
		"targets":   []any{map[string]any{"id": "T-GPU-SMALL", "bindingRevision": 1}},
		"release":   map[string]any{"batches": []any{map[string]any{"targets": []string{"T-GPU-SMALL"}}}, "onHealthFailure": "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target"},
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{"spec": badPlanSpec})
	if resp.StatusCode != 400 || !strings.Contains(string(raw), "INCOMPATIBLE_TARGET") {
		t.Fatalf("[%s] expected 400 INCOMPATIBLE_TARGET for small GPU VRAM/CUDA, got %d %s", driver, resp.StatusCode, raw)
	}
	// Compatible A100 target passes preflight!
	goodPlanSpec := map[string]any{
		"apiVersion": "opsdock/v1", "kind": "ReleaseBundle", "service": "svc-infer", "unit": "worker",
		"materials": []any{map[string]any{"name": "model", "type": "ai.tensorrt", "materialId": "mat-llm-70b", "versionId": modVer.ID}},
		"targets":   []any{map[string]any{"id": "T-GPU-A100", "bindingRevision": 1}},
		"release":   map[string]any{"batches": []any{map[string]any{"targets": []string{"T-GPU-A100"}}}, "onHealthFailure": "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target"},
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{"spec": goodPlanSpec})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] expected valid plan for compatible A100 GPU target, got %d %s", driver, resp.StatusCode, raw)
	}

	// 5. K8s (nvidia.com/gpu + MIG) and Docker (--gpus) rendering checks
	kd := &k8sdep.Deployer{}
	k8sManifest, err := kd.Render(ctx, ports.Target{ID: "T-K8S-GPU", Name: "infer-svc", Namespace: "ml"}, ports.TargetPlan{
		TargetID: "T-K8S-GPU", Namespace: "ml",
		EffectiveConfig: map[string]any{"gpuCount": 2, "migProfile": "3g.40gb", "runtimeClassName": "nvidia"},
		Bindings: map[string]ports.EffectiveBinding{
			"app": {MaterialID: "infer", VersionID: "v1", Digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Metadata: map[string]any{"repository": "registry.local/infer"}},
		},
	})
	if err != nil || !strings.Contains(k8sManifest, "nvidia.com/gpu: 2") || !strings.Contains(k8sManifest, "nvidia.com/mig-3g.40gb: 1") || !strings.Contains(k8sManifest, "runtimeClassName: nvidia") {
		t.Fatalf("[%s] K8s GPU/MIG manifest missing expected fields: err=%v\n%s", driver, err, k8sManifest)
	}

	dd := dockerdep.NewDeployer(t.TempDir())
	dkPlan := ports.TargetPlan{
		TargetID: "T-DK-GPU", Environment: "prod", EffectiveConfig: map[string]any{"gpus": "all"},
		Bindings: map[string]ports.EffectiveBinding{
			"appImage": {Type: "artifact.oci", RoleName: "appImage", MaterialID: "infer", VersionID: "v1", Digest: "sha256:bbbb"},
		},
	}
	dkCompose, err := dd.Render(ctx, ports.Target{ID: "T-DK-GPU", Name: "infer-dk"}, dkPlan)
	if err != nil || !strings.Contains(dkCompose, "driver: nvidia") || !strings.Contains(dkCompose, "count: all") {
		t.Fatalf("[%s] Docker GPU compose missing nvidia reservation: err=%v\n%s", driver, err, dkCompose)
	}
	dkArgs := strings.Join(dockerdep.BuildDockerRunArgs(ports.Target{ID: "T-DK-GPU", Name: "infer-dk"}, dkPlan, "infer@sha256:bbbb"), " ")
	if !strings.Contains(dkArgs, "--gpus all") {
		t.Fatalf("[%s] Docker run args missing --gpus all: %s", driver, dkArgs)
	}
}

func TestV12_GPUCompute_SQLite(t *testing.T) {
	runGPUComputeSuite(t, "sqlite", t.TempDir(), "")
}

func TestV12_GPUCompute_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	st, err := postgres.Open(context.Background(), pg.DSN)
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate pg: %v", err)
	}
	_ = st.Close()
	t.Setenv("TEST_V12_GPU_PG_DSN", pg.DSN)
	runGPUComputeSuite(t, "postgres", t.TempDir(), "env:TEST_V12_GPU_PG_DSN")
}
