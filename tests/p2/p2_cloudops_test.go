package p2_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
)

// startMiniS3Server runs an in-process SigV4-checking S3/MinIO server for deterministic offline CI verification.
func startMiniS3Server(t *testing.T) string {
	t.Helper()
	var mu sync.Mutex
	buckets := map[string]map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=") || r.Header.Get("x-amz-date") == "" || r.Header.Get("x-amz-content-sha256") == "" {
			http.Error(w, "missing SigV4 headers", http.StatusForbidden)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		mu.Lock()
		defer mu.Unlock()
		if path == "" && r.Method == http.MethodGet {
			var sb strings.Builder
			sb.WriteString(`<ListAllMyBucketsResult><Buckets>`)
			for b := range buckets {
				fmt.Fprintf(&sb, `<Bucket><Name>%s</Name></Bucket>`, b)
			}
			sb.WriteString(`</Buckets></ListAllMyBucketsResult>`)
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(sb.String()))
			return
		}
		parts := strings.SplitN(path, "/", 2)
		bucket := parts[0]
		if len(parts) == 1 && r.Method == http.MethodPut {
			if _, ok := buckets[bucket]; !ok {
				buckets[bucket] = map[string][]byte{}
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		if len(parts) == 2 {
			key := parts[1]
			if r.Method == http.MethodPut {
				if _, ok := buckets[bucket]; !ok {
					http.Error(w, "no such bucket", http.StatusNotFound)
					return
				}
				body, _ := io.ReadAll(r.Body)
				buckets[bucket][key] = body
				w.WriteHeader(http.StatusOK)
				return
			}
			if r.Method == http.MethodGet {
				b, ok := buckets[bucket]
				if !ok {
					http.Error(w, "no such bucket", http.StatusNotFound)
					return
				}
				data, ok := b[key]
				if !ok {
					http.Error(w, "no such key", http.StatusNotFound)
					return
				}
				_, _ = w.Write(data)
				return
			}
		}
		http.Error(w, "not found", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func runP2BCloudOpsSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	s3URL := startMiniS3Server(t)
	t.Setenv("TEST_CLOUD_RO_CRED", s3URL+"|minioadmin|minioadmin")
	t.Setenv("TEST_S3_RW_CRED", fmt.Sprintf(`{"endpoint":%q,"accessKey":"minioadmin","secretKey":"minioadmin"}`, s3URL))

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p2b-test",
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    storageCfg,
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{"catalog", "materials", "templates", "approvals", "releases", "cloudops", "cloud.s3"},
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
	tok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}

	// 1. CLD-01: Cloud account defaults read-only and rejects plaintext credentials
	resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/accounts", tok, map[string]any{
		"id": "cld-bad", "provider": "aws", "name": "Bad Plaintext", "region": "us-east-1", "credRef": "AKIA-PLAINTEXT",
	})
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for plaintext credRef, got %d", resp.StatusCode)
	}

	resp, raw := doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/accounts", tok, map[string]any{
		"id": "cld-ro", "provider": "aws", "name": "AWS ReadOnly", "region": "us-east-1", "credRef": "env:TEST_CLOUD_RO_CRED",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create ro cloud account failed: %d %s", resp.StatusCode, raw)
	}
	var roAcc ports.CloudAccount
	_ = json.Unmarshal(raw, &roAcc)
	if !roAcc.ReadOnly {
		t.Fatalf("expected cloud account readOnly=true by default")
	}

	// Read-only cloud account MUST block S3 bucket creation (403)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/s3/buckets", tok, map[string]any{
		"accountId": "cld-ro", "bucket": "blocked-bucket",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for S3 write on read-only account, got %d", resp.StatusCode)
	}

	// 2. CLD-02..07: Cloud assets, cost allocation, unallocated cost, idle >=14d & public exposure (zero auto-delete)
	for _, a := range []map[string]any{
		{"id": "a-vm1", "projectId": "proj-order", "accountId": "cld-ro", "kind": "vm", "name": "order-prod-01", "region": "us-east-1", "monthlyCostUsd": 400.0, "idleDays": 0, "publicExposed": false, "owner": "team-order"},
		{"id": "a-eip", "projectId": "", "accountId": "cld-ro", "kind": "eip", "name": "eip-orphan", "region": "us-east-1", "monthlyCostUsd": 85.0, "idleDays": 21, "publicExposed": true, "owner": ""},
		{"id": "a-disk", "projectId": "unallocated", "accountId": "cld-ro", "kind": "disk", "name": "disk-idle", "region": "us-east-1", "monthlyCostUsd": 115.0, "idleDays": 15, "publicExposed": false, "owner": ""},
	} {
		resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/assets", tok, a)
		if resp.StatusCode != 201 {
			t.Fatalf("upsert cloud asset failed: %d %s", resp.StatusCode, raw)
		}
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/cloud/cost-report", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("cost report failed: %d %s", resp.StatusCode, raw)
	}
	var costRep ports.CostAllocationReport
	_ = json.Unmarshal(raw, &costRep)
	if costRep.TotalMonthlyUSD != 600.0 || costRep.UnallocatedUSD != 200.0 || costRep.AllocatedByProj["proj-order"] != 400.0 {
		t.Fatalf("unexpected cost allocation: %+v", costRep)
	}
	if len(costRep.IdleAssets) != 2 || len(costRep.PublicExposedList) != 1 {
		t.Fatalf("expected 2 idle and 1 public-exposed assets, got idle=%d public=%d", len(costRep.IdleAssets), len(costRep.PublicExposedList))
	}
	// Verify zero auto-delete: all 3 assets still exist in inventory
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/cloud/assets", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "a-eip") || !strings.Contains(string(raw), "a-disk") {
		t.Fatalf("assets must never be auto-deleted: %s", raw)
	}

	// 3. CLD-06: SigV4 S3/MinIO CreateBucket -> PutObject -> GetObject -> ListBuckets
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/accounts", tok, map[string]any{
		"id": "cld-s3-rw", "provider": "minio", "name": "MinIO Artifacts", "region": "us-east-1", "credRef": "env:TEST_S3_RW_CRED", "allowWrite": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create rw minio account failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/s3/buckets", tok, map[string]any{
		"accountId": "cld-s3-rw", "bucket": "opsdock-releases",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("s3 create bucket failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/cloud/s3/objects", tok, map[string]any{
		"accountId": "cld-s3-rw", "bucket": "opsdock-releases", "key": "v0.3.0/manifest.json", "content": `{"version":"v0.3.0"}`,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("s3 put object failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/cloud/s3/objects?accountId=cld-s3-rw&bucket=opsdock-releases&key=v0.3.0/manifest.json", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "v0.3.0") {
		t.Fatalf("s3 get object failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/cloud/s3/buckets?accountId=cld-s3-rw", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "opsdock-releases") {
		t.Fatalf("s3 list buckets failed: %d %s", resp.StatusCode, raw)
	}

	// 4. TPL-09: Feature flags
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/feature-flags", tok, map[string]any{
		"key": "checkout.canary_v2", "projectId": "proj-order", "enabled": true, "rolloutPct": 30,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("upsert feature flag failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/feature-flags", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "checkout.canary_v2") {
		t.Fatalf("list feature flags failed: %d %s", resp.StatusCode, raw)
	}

	// 5. GW-07: API Consumers (SHA-256 hash stored, plaintext shown once, instant revocation)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/api-consumers", tok, map[string]any{
		"name": "billing-webhook", "scopes": []string{"release.read"}, "quotaPerMin": 300,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create api consumer failed: %d %s", resp.StatusCode, raw)
	}
	var cRes ports.CreateAPIConsumerResult
	_ = json.Unmarshal(raw, &cRes)
	if !strings.HasPrefix(cRes.PlainKey, "odk_live_") || cRes.Consumer.KeyHash == cRes.PlainKey {
		t.Fatalf("expected odk_live_ plainKey and hashed KeyHash, got %+v", cRes)
	}
	// List must never leak plaintext key
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/api-consumers", tok, nil)
	if resp.StatusCode != 200 || strings.Contains(string(raw), cRes.PlainKey) || !strings.Contains(string(raw), "sha256:") {
		t.Fatalf("list api consumers leaked key or missing hash mask: %s", raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/api-consumers/"+cRes.Consumer.ID+"/revoke", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("revoke api consumer failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/api-consumers", tok, nil)
	if !strings.Contains(string(raw), `"status":"revoked"`) {
		t.Fatalf("expected revoked status after revoke, got %s", raw)
	}

	// 6. PLT-09: Runbooks
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/runbooks", tok, map[string]any{
		"serviceId": "order-api", "title": "High 5xx Triage", "stepsMd": "1. Check canary\n2. Rollback target",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("upsert runbook failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/runbooks", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "High 5xx Triage") {
		t.Fatalf("list runbooks failed: %d %s", resp.StatusCode, raw)
	}

	// 7. IAM-13: Policy Dry-Run Simulation (non-mutating: deny on admin & allow on operator)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/policies/simulate", tok, map[string]any{
		"action": "release.execute", "environment": "prod", "targetRoles": []string{"admin"}, "effect": "deny",
		"candidates": []map[string]any{
			{"principalId": "alice-admin", "roles": []string{"admin"}},
			{"principalId": "bob-viewer", "roles": []string{"viewer"}},
		},
	})
	if resp.StatusCode != 200 {
		t.Fatalf("policy simulate deny failed: %d %s", resp.StatusCode, raw)
	}
	var sim ports.PolicySimulationResult
	_ = json.Unmarshal(raw, &sim)
	if sim.Mutated {
		t.Fatalf("policy simulation must NEVER mutate live policies")
	}
	if len(sim.NewlyDenied) != 1 || sim.NewlyDenied[0] != "alice-admin" {
		t.Fatalf("expected alice-admin newlyDenied, got %+v", sim)
	}

	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/policies/simulate", tok, map[string]any{
		"action": "release.execute", "environment": "prod", "targetRoles": []string{"operator"}, "effect": "allow",
		"candidates": []map[string]any{
			{"principalId": "carol-op", "roles": []string{"operator"}},
			{"principalId": "bob-viewer", "roles": []string{"viewer"}},
		},
	})
	if resp.StatusCode != 200 {
		t.Fatalf("policy simulate allow failed: %d %s", resp.StatusCode, raw)
	}
	var simAllow ports.PolicySimulationResult
	_ = json.Unmarshal(raw, &simAllow)
	if simAllow.Mutated || len(simAllow.NewlyAllowed) != 1 || simAllow.NewlyAllowed[0] != "carol-op" {
		t.Fatalf("expected carol-op newlyAllowed with mutated=false, got %+v", simAllow)
	}
}

func TestP2B_CloudOps_SQLite(t *testing.T) {
	runP2BCloudOpsSuite(t, kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()})
}

func TestP2B_CloudOps_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_P2B_PG_DSN"
	t.Setenv(envKey, pg.DSN)
	ctx := context.Background()
	st, err := postgres.Open(ctx, pg.DSN)
	if err != nil {
		t.Fatalf("pg open: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("pg migrate: %v", err)
	}
	_ = st.Close()
	runP2BCloudOpsSuite(t, kernel.StorageConfig{Driver: "postgres", DSNRef: "env:" + envKey})
}

func TestP2B_DisabledPlugins_ZeroInstantiation(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p2b-disabled",
		Roles:      []string{"api"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: "sqlite", DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins:    kernel.PluginsConfig{Enabled: []string{"catalog"}},
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })
	for _, st := range app.Plugins.Statuses(ctx) {
		if (st.ID == "cloudops" || st.ID == "cloud.s3" || st.ID == "insights" || st.ID == "datasource.redis") && st.FactoryCalls != 0 {
			t.Fatalf("disabled plugin %s instantiated: factoryCalls=%d", st.ID, st.FactoryCalls)
		}
	}
}
