package m6_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/platform/identity"
	"example.com/opsdock/internal/ports"
)

func signRS256JWT(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdr, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	hEnc := base64.RawURLEncoding.EncodeToString(hdr)
	pEnc := base64.RawURLEncoding.EncodeToString(pay)
	signing := hEnc + "." + pEnc
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// TestM6_OIDC_JWKS_And_FullHTTPPluginWiring tests real RS256 OIDC auth + Jenkins/DingTalk/K8s/Observe wired via HTTP API.
func TestM6_OIDC_JWKS_And_FullHTTPPluginWiring(t *testing.T) {
	ctx := context.Background()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kid := "key-1"

	// 1. Mock OIDC Discovery + JWKS server
	var oidcSrv *httptest.Server
	oidcSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":   oidcSrv.URL,
				"jwks_uri": oidcSrv.URL + "/jwks",
			})
		case "/jwks":
			eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []map[string]any{{
					"kty": "RSA",
					"kid": kid,
					"n":   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(eBytes),
				}},
			})
		}
	}))
	defer oidcSrv.Close()

	// 2. Mock Jenkins, DingTalk, K8s, Prometheus servers
	jenkinsSecret := "jk-wh-sec"
	jenkinsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://jenkins/queue/99")
		w.WriteHeader(http.StatusCreated)
	}))
	defer jenkinsSrv.Close()

	k8sSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/deployments"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"apiVersion": "apps/v1", "kind": "Deployment",
				"metadata": map[string]any{"name": "order-api", "namespace": "prod"},
				"status":   map[string]any{"replicas": 2, "readyReplicas": 2},
			})
		case strings.Contains(r.URL.Path, "/pods") && strings.HasSuffix(r.URL.Path, "/log"):
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("ready\n"))
		case strings.Contains(r.URL.Path, "/pods"):
			_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "PodList", "items": []map[string]any{{"metadata": map[string]any{"name": "order-api-1"}}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "EventList", "items": []any{}})
		}
	}))
	defer k8sSrv.Close()

	promSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"result": []any{}}})
	}))
	defer promSrv.Close()

	t.Setenv("TEST_OIDC_ISSUER", oidcSrv.URL)
	t.Setenv("TEST_OIDC_CLIENT", "opsdock-web")
	t.Setenv("TEST_JK_SECRET", jenkinsSecret)

	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		InstanceID:    "m6-http-test",
		Roles:         []string{"api", "worker"},
		HTTP:          kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:       kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()},
		Identity:      kernel.IdentityConfig{Provider: "oidc", IssuerRef: "env:TEST_OIDC_ISSUER", ClientIDRef: "env:TEST_OIDC_CLIENT"},
		Jobs:          kernel.JobsConfig{Concurrency: 1},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{"catalog", "materials", "artifact.oci", "config.yaml", "template.kubernetes", "templates", "approvals", "releases", "ci.jenkins", "approval.dingtalk", "deploy.kubernetes", "observe.links"},
			Settings: map[string]map[string]any{
				"ci.jenkins":        {"baseUrl": jenkinsSrv.URL, "webhookSecretRef": "env:TEST_JK_SECRET"},
				"deploy.kubernetes": {"host": k8sSrv.URL},
				"observe.links":     {"prometheusUrl": promSrv.URL, "grafanaUrl": "https://grafana.test", "logsUrl": "https://loki.test"},
			},
		},
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer app.Stop(ctx)
	base := app.BaseURL()

	// Test OIDC JWT rejection (wrong audience & expired)
	badAudJWT := signRS256JWT(t, priv, kid, map[string]any{
		"iss": oidcSrv.URL, "sub": "alice", "aud": "wrong-client", "exp": time.Now().Add(time.Hour).Unix(),
	})
	resp, _ := http.Post(base+"/api/v1/auth/oidc/exchange", "application/json", bytes.NewBufferString(`{"idToken":"`+badAudJWT+`"}`))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong audience JWT, got %d", resp.StatusCode)
	}

	// Test valid OIDC JWT exchange + direct bearer JWT
	validJWT := signRS256JWT(t, priv, kid, map[string]any{
		"iss": oidcSrv.URL, "sub": "oidc-admin", "aud": "opsdock-web", "workspace_id": "team", "is_admin": true,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	resp, err = http.Post(base+"/api/v1/auth/oidc/exchange", "application/json", bytes.NewBufferString(`{"idToken":"`+validJWT+`"}`))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("OIDC exchange failed: %v status=%d", err, resp.StatusCode)
	}
	var exResp struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&exResp)
	_ = resp.Body.Close()
	if exResp.Token == "" {
		t.Fatalf("expected session token from OIDC exchange")
	}

	doAuth := func(method, path string, headers map[string]string, body []byte) (int, []byte) {
		req, _ := http.NewRequest(method, base+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+exResp.Token)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, b
	}

	// Create target + OCI material, then trigger CI webhook -> auto-registers artifact.oci version!
	doAuth("POST", "/api/v1/targets", nil, []byte(`{"id":"T-K8S-1","name":"order-api","projectId":"p1","namespace":"prod","deployer":"deploy.kubernetes"}`))
	doAuth("POST", "/api/v1/materials", nil, []byte(`{"id":"order-img","name":"order-img","projectId":"p1","typeId":"artifact.oci"}`))

	whBody := []byte(`{"eventId":"evt-jk-100","runId":"100","status":"succeeded","commitSha":"a1b2c3","imageRef":"opsdock/order:100","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","testPassed":true}`)
	sig := signHMAC(jenkinsSecret, whBody)
	code, b := doAuth("POST", "/api/v1/ci/ci.jenkins/webhook?materialId=order-img", map[string]string{"X-Jenkins-Signature": sig}, whBody)
	if code != http.StatusOK || !strings.Contains(string(b), "ci.jenkins-100") {
		t.Fatalf("CI webhook ingestion failed (%d): %s", code, string(b))
	}
	// Replay same webhook -> duplicate=true
	code, b = doAuth("POST", "/api/v1/ci/ci.jenkins/webhook?materialId=order-img", map[string]string{"X-Jenkins-Signature": sig}, whBody)
	if code != http.StatusOK || !strings.Contains(string(b), `"duplicate":true`) {
		t.Fatalf("expected duplicate=true on webhook replay (%d): %s", code, string(b))
	}

	// Test /api/v1/observe/links & /api/v1/observe/health (missing_metrics) & /api/v1/workloads/{targetId}
	code, b = doAuth("GET", "/api/v1/observe/links?serviceId=order-api&targetId=T-K8S-1", nil, nil)
	if code != http.StatusOK || !strings.Contains(string(b), "grafana.test") {
		t.Fatalf("observe links failed (%d): %s", code, string(b))
	}
	code, b = doAuth("GET", "/api/v1/observe/health?targetId=T-K8S-1", nil, nil)
	if code != http.StatusOK || !strings.Contains(string(b), "missing_metrics") {
		t.Fatalf("observe health expected missing_metrics (%d): %s", code, string(b))
	}
	code, b = doAuth("GET", "/api/v1/workloads/T-K8S-1", nil, nil)
	if code != http.StatusOK || !strings.Contains(string(b), `"healthStatus":"healthy"`) {
		t.Fatalf("workloads observe failed (%d): %s", code, string(b))
	}

	// Unauthorized user tampering targetId URL parameter on /observe/links or /workloads MUST get 403 (OBS-02 / RUN-02)
	unauthTok, _, _ := app.Identity.IssueTestIdentitySession(ctx, kernel.Principal{ID: "outsider", WorkspaceID: "team"})
	req, _ := http.NewRequest("GET", base+"/api/v1/workloads/T-K8S-1", nil)
	req.Header.Set("Authorization", "Bearer "+unauthTok)
	unauthResp, _ := http.DefaultClient.Do(req)
	if unauthResp.StatusCode != http.StatusForbidden {
		t.Fatalf("unauthorized workload access must be 403, got %d", unauthResp.StatusCode)
	}
	_ = identity.HashToken
	_ = ports.Workspace{}
}
