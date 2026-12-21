package v12_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/adapters/storage/sqlite"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/cloudops"
	"example.com/opsdock/internal/modules/ecosystem"
	"example.com/opsdock/internal/modules/edgeauto"
	"example.com/opsdock/internal/modules/opsgov"
	"example.com/opsdock/internal/modules/rbacconsole"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/deploy/docker"
	"example.com/opsdock/plugins/deploy/pm2"
	"example.com/opsdock/plugins/deploy/systemd"
	"example.com/opsdock/plugins/jobs/shell"
	sshjob "example.com/opsdock/plugins/jobs/ssh"
	"example.com/opsdock/tests/pgharness"
)

// --- 1. Docker / systemd / PM2 Live Execution + Sandbox Retention ---

func TestV12_HostDeployers_LiveAndSandboxModes(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// Docker live mode with --gpus
	var dockerCalls []string
	dockerRunner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		dockerCalls = append(dockerCalls, name+" "+strings.Join(args, " "))
		return []byte("container-ok"), nil
	}
	dLive := docker.NewLiveDeployer(filepath.Join(tmp, "docker-live"), dockerRunner)
	target := ports.Target{ID: "host-1", Name: "triton-srv"}
	plan := ports.TargetPlan{
		TargetID: target.ID,
		EffectiveConfig: map[string]any{
			"gpus": "device=0,1",
			"port": 8000,
		},
		Bindings: map[string]ports.EffectiveBinding{
			"app": {
				RoleName:   "app",
				Type:       "artifact.oci",
				MaterialID: "triton",
				VersionID:  "24.08",
				Digest:     "sha256:abcdef0123456789",
				Metadata:   map[string]any{"repository": "nvcr.io/nvidia/tritonserver"},
			},
		},
	}
	req := ports.DeployRequest{OperationID: "op-dk-live", Target: target, TargetPlan: plan}
	res, err := dLive.Apply(ctx, req)
	if err != nil || res.Status != "succeeded" {
		t.Fatalf("docker live apply failed: res=%+v err=%v", res, err)
	}
	joinedDocker := strings.Join(dockerCalls, "\n")
	if !strings.Contains(joinedDocker, "docker run -d") || !strings.Contains(joinedDocker, "--gpus device=0,1") {
		t.Fatalf("expected docker live CLI with --gpus device=0,1, got:\n%s", joinedDocker)
	}

	// Docker sandbox mode default must succeed cleanly without invoking live CLI
	dSandbox := docker.NewDeployer(filepath.Join(tmp, "docker-sandbox"))
	if resSB, err := dSandbox.Apply(ctx, ports.DeployRequest{OperationID: "op-dk-sb", Target: target, TargetPlan: plan}); err != nil || resSB.Status != "succeeded" {
		t.Fatalf("docker sandbox apply failed: %+v %v", resSB, err)
	}

	// systemd live mode
	var sysCalls []string
	sysRunner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		sysCalls = append(sysCalls, name+" "+strings.Join(args, " "))
		if len(args) > 0 && args[0] == "is-active" {
			return []byte("active\n"), nil
		}
		return []byte("ok"), nil
	}
	sLive := systemd.NewLiveDeployer(filepath.Join(tmp, "systemd"), filepath.Join(tmp, "units"), sysRunner)
	if res, err := sLive.Apply(ctx, ports.DeployRequest{OperationID: "op-sys-live", Target: target, TargetPlan: plan}); err != nil || res.Status != "succeeded" {
		t.Fatalf("systemd live apply failed: %+v %v", res, err)
	}
	obsSys, err := sLive.Observe(ctx, target, "op-sys-obs")
	if err != nil || obsSys.HealthStatus != "healthy" {
		t.Fatalf("systemd live observe failed: %+v %v", obsSys, err)
	}
	if !strings.Contains(strings.Join(sysCalls, "\n"), "systemctl daemon-reload") {
		t.Fatalf("expected systemctl daemon-reload, got %v", sysCalls)
	}

	// PM2 live mode
	var pm2Calls []string
	pm2Runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		pm2Calls = append(pm2Calls, name+" "+strings.Join(args, " "))
		if len(args) > 0 && args[0] == "jlist" {
			return []byte(`[{"name":"triton-srv","pm2_env":{"status":"online"}}]`), nil
		}
		return []byte("ok"), nil
	}
	pLive := pm2.NewLiveDeployer(filepath.Join(tmp, "pm2"), pm2Runner)
	if res, err := pLive.Apply(ctx, ports.DeployRequest{OperationID: "op-pm2-live", Target: target, TargetPlan: plan}); err != nil || res.Status != "succeeded" {
		t.Fatalf("pm2 live apply failed: %+v %v", res, err)
	}
	obsPM2, err := pLive.Observe(ctx, target, "op-pm2-obs")
	if err != nil || obsPM2.HealthStatus != "healthy" {
		t.Fatalf("pm2 live observe failed: %+v %v", obsPM2, err)
	}
	if !strings.Contains(strings.Join(pm2Calls, "\n"), "pm2 startOrReload") {
		t.Fatalf("expected pm2 startOrReload, got %v", pm2Calls)
	}
}

// --- 2. job.ssh Real In-Process SSH Server: HostKey Pinning + Post-Sub Guard + Dual-DB Persistent Idempotency ---

func startTestSSHServer(t *testing.T, user, pass string) (addr string, fingerprint string, execCount *atomic.Int32, closeFn func()) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa host key: %v", err)
	}
	hostSigner, err := gossh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	fp := gossh.FingerprintSHA256(hostSigner.PublicKey())

	cfg := &gossh.ServerConfig{
		PasswordCallback: func(c gossh.ConnMetadata, p []byte) (*gossh.Permissions, error) {
			if c.User() == user && string(p) == pass {
				return &gossh.Permissions{}, nil
			}
			return nil, fmt.Errorf("unauthorized")
		},
	}
	cfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ssh: %v", err)
	}
	var count atomic.Int32
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, chans, reqs, err := gossh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go gossh.DiscardRequests(reqs)
				for newChan := range chans {
					if newChan.ChannelType() != "session" {
						_ = newChan.Reject(gossh.UnknownChannelType, "unknown")
						continue
					}
					ch, requests, err := newChan.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer ch.Close()
						for req := range requests {
							if req.Type == "exec" {
								var payload struct{ Cmd string }
								_ = gossh.Unmarshal(req.Payload, &payload)
								count.Add(1)
								_ = req.Reply(true, nil)
								_, _ = io.WriteString(ch, "EXEC_OK:"+payload.Cmd)
								status := make([]byte, 4)
								binary.BigEndian.PutUint32(status, 0)
								_, _ = ch.SendRequest("exit-status", false, status)
								return
							}
						}
					}()
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), fp, &count, func() {
		_ = ln.Close()
		wg.Wait()
	}
}

func runSSHIdempotencyAndHostKeySuite(t *testing.T, idStore ports.JobIdempotencyStore) {
	t.Helper()
	ctx := context.Background()
	addr, fp, execCount, stopSSH := startTestSSHServer(t, "opsuser", "opspass")
	defer stopSSH()

	target := ports.Target{ID: "node-ssh-1", Name: "node-ssh-1", Facts: map[string]any{"sshAddr": addr}}

	// 1. Unpinned host MUST be rejected!
	exUnpinned := sshjob.NewExecutor("opsuser", "opspass", "", addr)
	if _, err := exUnpinned.Execute(ctx, "k-unpinned", target, "echo hi", nil); err == nil {
		t.Fatalf("expected unpinned SSH host to be rejected")
	}

	// 2. Mismatched SHA-256 fingerprint MUST be rejected!
	exWrong := sshjob.NewExecutor("opsuser", "opspass", "", addr)
	exWrong.PinHostKey(addr, "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if _, err := exWrong.Execute(ctx, "k-mismatch", target, "echo hi", nil); err == nil {
		t.Fatalf("expected mismatched SSH host key fingerprint to be rejected")
	}

	// 3. Post-substitution dangerous command MUST be blocked before SSH dial!
	exPinned := sshjob.NewExecutor("opsuser", "opspass", "", addr)
	exPinned.PinHostKey(addr, fp)
	exPinned.SetIdempotencyStore(idStore)
	if _, err := exPinned.Execute(ctx, "k-danger", target, "rm -rf {{path}}", map[string]string{"path": "/"}); err == nil {
		t.Fatalf("expected post-substitution dangerous command to be blocked")
	}
	if execCount.Load() != 0 {
		t.Fatalf("blocked dangerous command must not dial SSH, got count=%d", execCount.Load())
	}

	// 4. Pinned host key succeeds and persists idempotency record in DB.
	res1, err := exPinned.Execute(ctx, "k-persist-1", target, "echo deploy-{{env}}", map[string]string{"env": "prod"})
	if err != nil || res1.Status != "succeeded" || !strings.Contains(res1.Evidence, "EXEC_OK:echo deploy-prod") {
		t.Fatalf("pinned SSH execution failed: res=%+v err=%v", res1, err)
	}
	if execCount.Load() != 1 {
		t.Fatalf("expected SSH server execCount=1, got %d", execCount.Load())
	}

	// 5. Simulate process restart: brand new ssh.Executor backed by the same DB idempotency store!
	exRestarted := sshjob.NewExecutor("opsuser", "opspass", "", addr)
	exRestarted.PinHostKey(addr, fp)
	exRestarted.SetIdempotencyStore(idStore)
	res2, err := exRestarted.Execute(ctx, "k-persist-1", target, "echo deploy-{{env}}", map[string]string{"env": "prod"})
	if err != nil || res2.Status != "succeeded" {
		t.Fatalf("restarted idempotent replay failed: res=%+v err=%v", res2, err)
	}
	if execCount.Load() != 1 {
		t.Fatalf("persistent DB idempotency must prevent re-execution after restart; got count=%d", execCount.Load())
	}
	if !strings.Contains(res2.ExecutionLabel, "idempotent") || res2.Evidence != res1.Evidence {
		t.Fatalf("expected idempotent replay label & preserved evidence, got %+v", res2)
	}
}

func TestV12_JobSSH_HostKey_And_PersistentIdempotency_DualDB(t *testing.T) {
	ctx := context.Background()

	t.Run("SQLite", func(t *testing.T) {
		st, err := sqlite.Open(t.TempDir())
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		defer st.Close()
		if err := st.Migrate(ctx); err != nil {
			t.Fatalf("migrate sqlite: %v", err)
		}
		runSSHIdempotencyAndHostKeySuite(t, st)
	})

	t.Run("Postgres16", func(t *testing.T) {
		pg := pgharness.StartPG16(t)
		st, err := postgres.Open(ctx, pg.DSN)
		if err != nil {
			t.Fatalf("open pg16: %v", err)
		}
		defer st.Close()
		if err := st.Migrate(ctx); err != nil {
			t.Fatalf("migrate pg16: %v", err)
		}
		runSSHIdempotencyAndHostKeySuite(t, st)
	})
}

// --- 3. job.shell Controlled Live Execution & Persistent Idempotency ---

func TestV12_JobShell_LiveMode_Guards_And_Idempotency(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate sqlite: %v", err)
	}

	ex := shell.NewLiveExecutor([]string{"echo "})
	ex.SetIdempotencyStore(st)
	target := ports.Target{ID: "local-1", Name: "local-1"}

	// Disallowed prefix rejected
	if _, err := ex.Execute(ctx, "sh-deny-prefix", target, "uname -a", nil); err == nil {
		t.Fatalf("expected non-allowlisted command prefix to be rejected")
	}

	// Post-substitution dangerous command rejected
	exAny := shell.NewLiveExecutor(nil)
	if _, err := exAny.Execute(ctx, "sh-deny-danger", target, "rm -rf {{dir}}", map[string]string{"dir": "/"}); err == nil {
		t.Fatalf("expected post-substitution dangerous command to be rejected")
	}

	// Controlled live execution succeeds and persists idempotency
	res, err := ex.Execute(ctx, "sh-live-1", target, "echo {{msg}}", map[string]string{"msg": "opsdock-v12-live"})
	if err != nil || res.Status != "succeeded" || !strings.Contains(res.Evidence, "opsdock-v12-live") {
		t.Fatalf("job.shell live execute failed: res=%+v err=%v", res, err)
	}

	// Restarted executor replays from SQLite without re-running
	ex2 := shell.NewLiveExecutor([]string{"echo "})
	ex2.SetIdempotencyStore(st)
	resReplay, err := ex2.Execute(ctx, "sh-live-1", target, "echo {{msg}}", map[string]string{"msg": "opsdock-v12-live"})
	if err != nil || resReplay.Status != "succeeded" || !strings.Contains(resReplay.ExecutionLabel, "idempotent") || resReplay.Evidence != res.Evidence {
		t.Fatalf("expected persistent replay from SQLite, got res=%+v err=%v", resReplay, err)
	}
}

// --- 4. Audited Console, ScheduledJob Cron Loop, and Pluggable Real Adapters (Self-Healing, Cloud, MQ) ---

func TestV12_Console_CronLoop_And_RealAdapters_EndToEnd(t *testing.T) {
	ctx := context.Background()

	// Cron parser unit checks
	refTime := time.Date(2026, 6, 15, 14, 30, 0, 0, time.UTC) // Monday
	if ok, err := opsgov.MatchesCron("30 14 15 6 1", refTime); err != nil || !ok {
		t.Fatalf("expected exact cron match, ok=%v err=%v", ok, err)
	}
	if ok, err := opsgov.MatchesCron("*/15 14 * * 1-5", refTime); err != nil || !ok {
		t.Fatalf("expected step/range cron match, ok=%v err=%v", ok, err)
	}
	if ok, err := opsgov.MatchesCron("0 3 * * *", refTime); err != nil || ok {
		t.Fatalf("expected cron mismatch, ok=%v err=%v", ok, err)
	}
	if err := opsgov.ValidateCronExpr("bad cron"); err == nil {
		t.Fatalf("expected invalid cron to fail validation")
	}

	// Start real mock HTTP endpoints for self-healing webhook, cloud provider, RabbitMQ, and Kafka
	var webhookHits atomic.Int32
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"remediated":true}`))
	}))
	defer webhookSrv.Close()

	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assets" || r.Header.Get("Authorization") != "Bearer cloud-secret-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []ports.CloudAsset{
				{ID: "vm-gpu-01", Kind: "vm", Name: "h100-node-1", Region: "cn-hangzhou", MonthlyCostUSD: 4200, ProjectID: "proj-ai"},
			},
		})
	}))
	defer cloudSrv.Close()

	var rabbitReplays atomic.Int32
	rabbitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/queues":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "orders.dlq", "vhost": "/prod", "messages_ready": 12, "messages_unacknowledged": 0, "messages": 12},
			})
		case "/api/dlq/replay":
			rabbitReplays.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"replayed":12}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer rabbitSrv.Close()

	kafkaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/topics" {
			_ = json.NewEncoder(w).Encode([]ports.MQTopic{
				{Topic: "payments.events", ConsumerGroup: "billing-cg", Lag: 45, DLQCount: 3},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer kafkaSrv.Close()

	// Boot full OpsDock app (enterprise edition + scheduler role)
	cfg := baseV12Config("sqlite", t.TempDir(), "")
	cfg.Roles = []string{"api", "worker", "scheduler"}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	defer app.Stop(ctx)

	admin := kernel.Principal{ID: "admin-v12", WorkspaceID: "default", IsAdmin: true, Roles: []string{"workspace-admin"}}

	// A. Audited Console delegates ExecCommand to real job.shell executor
	rawConsole, ok := app.Ports.Lookup("rbacconsole.service")
	if !ok {
		t.Fatalf("rbacconsole.service not registered")
	}
	consoleSvc := rawConsole.(*rbacconsole.Service)
	sess, err := consoleSvc.CreateSession(ctx, admin, "node-1", "verify live console")
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	line, err := consoleSvc.ExecCommand(ctx, admin, sess.ID, "echo audit-console-ok")
	if err != nil {
		t.Fatalf("ExecCommand failed: %v", err)
	}
	if !strings.Contains(line.Output, "job.shell") {
		t.Fatalf("expected audited console output routed through real job.shell executor, got %q", line.Output)
	}

	// B. ScheduledJob Cron loop execution + missed dangerous job hold
	rawOpsGov, ok := app.Ports.Lookup("opsgov.service")
	if !ok {
		t.Fatalf("opsgov.service not registered")
	}
	opsGovSvc := rawOpsGov.(*opsgov.Service)

	normalJob, err := opsGovSvc.UpsertScheduledJob(ctx, admin, ports.ScheduledJob{
		Name:       "hourly-check",
		CronExpr:   "30 14 * * *",
		TemplateID: "echo cron-tick-ok",
		Dangerous:  false,
	})
	if err != nil {
		t.Fatalf("UpsertScheduledJob normal failed: %v", err)
	}
	dangerJob, err := opsGovSvc.UpsertScheduledJob(ctx, admin, ports.ScheduledJob{
		Name:       "prod-db-vacuum",
		CronExpr:   "0 12 * * *",
		TemplateID: "echo vacuum",
		Dangerous:  true,
	})
	if err != nil {
		t.Fatalf("UpsertScheduledJob danger failed: %v", err)
	}
	// Backdate dangerous job UpdatedAt to 10:00 UTC so 12:00 UTC window is missed at 14:30 UTC!
	dangerJob.UpdatedAt = time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	if err := app.Store.(ports.ExtendedStore).UpsertScheduledJob(ctx, dangerJob); err != nil {
		t.Fatalf("backdate danger job: %v", err)
	}

	ran, err := opsGovSvc.RunScheduledJobsOnce(ctx, refTime)
	if err != nil {
		t.Fatalf("RunScheduledJobsOnce failed: %v", err)
	}
	if ran != 1 {
		t.Fatalf("expected exactly 1 normal job executed on 14:30 tick, got %d (normal=%s)", ran, normalJob.ID)
	}
	// Re-ticking same minute must NOT double-fire
	ran2, err := opsGovSvc.RunScheduledJobsOnce(ctx, refTime.Add(20*time.Second))
	if err != nil || ran2 != 0 {
		t.Fatalf("expected 0 executions on duplicate minute tick, got %d err=%v", ran2, err)
	}
	// Dangerous job must have transitioned to pending_confirmation
	jobsAfter, err := opsGovSvc.ListScheduledJobs(ctx, admin)
	if err != nil {
		t.Fatalf("ListScheduledJobs failed: %v", err)
	}
	var foundDanger *ports.ScheduledJob
	for i := range jobsAfter {
		if jobsAfter[i].ID == dangerJob.ID {
			foundDanger = &jobsAfter[i]
		}
	}
	if foundDanger == nil || foundDanger.Status != "pending_confirmation" {
		t.Fatalf("expected missed dangerous job to hold in pending_confirmation, got %+v", foundDanger)
	}

	// C. Self-Healing Remediation Real Webhook Adapter + Circuit Breaker
	rawEdge, ok := app.Ports.Lookup("edgeauto.service")
	if !ok {
		t.Fatalf("edgeauto.service not registered")
	}
	edgeSvc := rawEdge.(*edgeauto.Service)
	rule, err := edgeSvc.UpsertRemediationRule(ctx, admin, ports.RemediationRule{
		AlertFingerprint: "gpu-xid-79",
		RunbookID:        webhookSrv.URL,
		CooldownSec:      0,
		MaxRetries:       1,
	})
	if err != nil {
		t.Fatalf("UpsertRemediationRule failed: %v", err)
	}
	trig1, err := edgeSvc.TriggerRemediation(ctx, admin, rule.ID)
	if err != nil || !trig1.Executed || webhookHits.Load() != 1 {
		t.Fatalf("expected webhook remediation execution, res=%+v hits=%d err=%v", trig1, webhookHits.Load(), err)
	}
	trig2, err := edgeSvc.TriggerRemediation(ctx, admin, rule.ID)
	if err != nil || trig2.Executed || !trig2.CircuitOpen || webhookHits.Load() != 1 {
		t.Fatalf("expected circuit breaker to open at MaxRetries=1, res=%+v hits=%d err=%v", trig2, webhookHits.Load(), err)
	}

	// D. Cloudops Pluggable HTTP CloudProvider Discovery
	rawCloud, ok := app.Ports.Lookup("cloudops.service")
	if !ok {
		t.Fatalf("cloudops.service not registered")
	}
	cloudSvc := rawCloud.(*cloudops.Service)
	credEnv := "OPSDOCK_TEST_CLOUD_CRED_V12"
	t.Setenv(credEnv, fmt.Sprintf(`{"endpoint":%q,"token":"cloud-secret-tok"}`, cloudSrv.URL))
	acc, err := cloudSvc.CreateCloudAccount(ctx, admin, ports.CloudAccount{
		Provider: "aliyun",
		Name:     "prod-aliyun-ro",
		Region:   "cn-hangzhou",
		CredRef:  "env:" + credEnv,
	}, false)
	if err != nil {
		t.Fatalf("CreateCloudAccount failed: %v", err)
	}
	synced, err := cloudSvc.SyncCloudAccountAssets(ctx, admin, acc.ID)
	if err != nil || len(synced) != 1 || synced[0].Name != "h100-node-1" {
		t.Fatalf("SyncCloudAccountAssets failed: synced=%+v err=%v", synced, err)
	}

	// E. Ecosystem Pluggable RabbitMQ & Kafka HTTP Broker Adapters + DLQ Replay Guard
	rawEco, ok := app.Ports.Lookup("ecosystem.service")
	if !ok {
		t.Fatalf("ecosystem.service not registered")
	}
	ecoSvc := rawEco.(*ecosystem.Service)
	ecoSvc.RegisterMQBroker(&bootstrap.RabbitMQHTTPAdapter{BaseURL: rabbitSrv.URL})
	rabbitTopics, err := ecoSvc.InspectMQBroker(ctx, admin, "rabbitmq", rabbitSrv.URL, "")
	if err != nil || len(rabbitTopics) != 1 || rabbitTopics[0].Topic != "orders.dlq" || rabbitTopics[0].DLQCount != 12 {
		t.Fatalf("InspectMQBroker rabbitmq failed: topics=%+v err=%v", rabbitTopics, err)
	}
	kafkaTopics, err := ecoSvc.InspectMQBroker(ctx, admin, "kafka", kafkaSrv.URL, "")
	if err != nil || len(kafkaTopics) != 1 || kafkaTopics[0].Topic != "payments.events" {
		t.Fatalf("InspectMQBroker kafka failed: topics=%+v err=%v", kafkaTopics, err)
	}
	// Replay without dual confirmation MUST remain blocked
	if _, err := ecoSvc.ReplayMQDLQ(ctx, admin, rabbitTopics[0].ID, true, false); err == nil {
		t.Fatalf("expected ReplayMQDLQ without idempotencyAck to be blocked")
	}
	// Replay with BOTH offsetApproved && idempotencyAck invokes live RabbitMQ HTTP endpoint
	repRes, err := ecoSvc.ReplayMQDLQ(ctx, admin, rabbitTopics[0].ID, true, true)
	if err != nil || repRes.Status != "replayed" || rabbitReplays.Load() != 1 {
		t.Fatalf("expected live RabbitMQ replay, res=%+v hits=%d err=%v", repRes, rabbitReplays.Load(), err)
	}

	_ = os.Stderr
}
