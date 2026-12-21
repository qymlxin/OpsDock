package ssh

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	gossh "golang.org/x/crypto/ssh"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "job.ssh"

var dangerousShellTokens = []string{
	"rm -rf /",
	"rm -fr /",
	"mkfs.",
	"dd if=",
	":(){",
	"shutdown -h",
	"reboot -f",
}

func isDangerousCommand(rendered string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(rendered))
	for _, tok := range dangerousShellTokens {
		if strings.Contains(lower, tok) {
			return tok, true
		}
	}
	return "", false
}

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.2.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindJobExecutor,
		Requires:     []string{"ops"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"ops.job.ssh.execute", "ops.job.ssh.inspect"},
		Permissions:  []string{"ops.job.execute"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type JobExecutorRegistrar interface {
	RegisterExecutor(ex ports.JobExecutor)
}

type plugin struct {
	settings map[string]any
}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("ops.service")
	if !ok {
		return nil
	}
	reg, ok := raw.(JobExecutorRegistrar)
	if !ok {
		return nil
	}
	user, _ := p.settings["username"].(string)
	if user == "" {
		user = "opsdock"
	}
	defaultAddr, _ := p.settings["defaultAddr"].(string)
	pass := ""
	privKey := ""
	if secRaw, ok := host.LookupService("secrets"); ok {
		if sec, ok := secRaw.(ports.SecretStore); ok {
			if ref, _ := p.settings["passwordRef"].(string); ref != "" {
				pass, _ = sec.Resolve(ctx, ref)
			}
			if ref, _ := p.settings["privateKeyRef"].(string); ref != "" {
				privKey, _ = sec.Resolve(ctx, ref)
			}
		}
	}
	ex := NewExecutor(user, pass, privKey, defaultAddr)
	if kh, ok := p.settings["knownHosts"].(map[string]any); ok {
		for k, v := range kh {
			ex.PinHostKey(k, fmt.Sprint(v))
		}
	}
	if insec, ok := p.settings["insecureIgnoreHostKey"].(bool); ok {
		ex.insecureIgnoreHostKey = insec
	}
	if stRaw, ok := host.LookupService("store"); ok {
		if idStore, ok := stRaw.(ports.JobIdempotencyStore); ok {
			ex.SetIdempotencyStore(idStore)
		}
	}
	reg.RegisterExecutor(ex)
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Executor runs versioned, parameter-substituted commands over real TCP/SSH with
// SHA-256 HostKey fingerprint verification and persistent dual-DB idempotency (OPS-01, OPS-02, OPS-06).
type Executor struct {
	mu                    sync.Mutex
	username              string
	password              string
	privateKey            string
	defaultAddr           string
	knownHosts            map[string]string // addr -> SHA256:... fingerprint
	insecureIgnoreHostKey bool
	idemStore             ports.JobIdempotencyStore
	records               map[string]ports.DeployResult
}

func NewExecutor(username, password, privateKey, defaultAddr string) *Executor {
	return &Executor{
		username:    username,
		password:    password,
		privateKey:  privateKey,
		defaultAddr: defaultAddr,
		knownHosts:  make(map[string]string),
		records:     make(map[string]ports.DeployResult),
	}
}

func (e *Executor) PinHostKey(addr, sha256Fingerprint string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.knownHosts == nil {
		e.knownHosts = make(map[string]string)
	}
	e.knownHosts[strings.TrimSpace(addr)] = strings.TrimSpace(sha256Fingerprint)
}

func (e *Executor) SetIdempotencyStore(st ports.JobIdempotencyStore) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.idemStore = st
}

func (e *Executor) ID() string { return PluginID }

func (e *Executor) lookupIdempotent(ctx context.Context, operationID string) (ports.DeployResult, bool) {
	e.mu.Lock()
	if prev, ok := e.records[operationID]; ok {
		e.mu.Unlock()
		return prev, true
	}
	st := e.idemStore
	e.mu.Unlock()

	if st != nil {
		if rec, ok, err := st.GetJobIdempotency(ctx, PluginID+":"+operationID); err == nil && ok {
			res := ports.DeployResult{
				OperationID:    operationID,
				ExternalRunID:  "ssh-" + operationID,
				Status:         rec.Status,
				HealthStatus:   "healthy",
				Evidence:       rec.Evidence,
				ErrMessage:     rec.ErrorMessage,
				ExecutionLabel: "real-ssh-idempotent",
			}
			e.mu.Lock()
			e.records[operationID] = res
			e.mu.Unlock()
			return res, true
		}
	}
	return ports.DeployResult{}, false
}

func (e *Executor) saveIdempotent(ctx context.Context, operationID, targetID string, res ports.DeployResult) {
	e.mu.Lock()
	e.records[operationID] = res
	st := e.idemStore
	e.mu.Unlock()
	if st != nil {
		now := time.Now().UTC()
		_ = st.SaveJobIdempotency(ctx, ports.JobIdempotencyRecord{
			IdempotencyKey: PluginID + ":" + operationID,
			ExecutorID:     PluginID,
			TargetID:       targetID,
			Status:         res.Status,
			Evidence:       res.Evidence,
			ErrorMessage:   res.ErrMessage,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
}

func (e *Executor) Execute(ctx context.Context, operationID string, target ports.Target, command string, args map[string]string) (ports.DeployResult, error) {
	if prev, ok := e.lookupIdempotent(ctx, operationID); ok {
		return prev, nil
	}

	rendered := command
	for k, v := range args {
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", v)
	}
	// Evaluate dangerous-command guard AFTER template substitution so args cannot smuggle destructive commands!
	if tok, blocked := isDangerousCommand(rendered); blocked {
		return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeBadRequest, fmt.Sprintf("destructive shell command (%s) rejected by ssh job guard", tok))
	}

	addr := target.Name
	if !strings.Contains(addr, ":") {
		if target.Facts != nil {
			if a, ok := target.Facts["sshAddr"].(string); ok && a != "" {
				addr = a
			}
		}
	}
	if !strings.Contains(addr, ":") {
		if a, ok := args["_sshAddr"]; ok && a != "" {
			addr = a
		} else if e.defaultAddr != "" {
			addr = e.defaultAddr
		} else {
			addr = addr + ":22"
		}
	}

	expectedFP := ""
	if target.Facts != nil {
		if fp, ok := target.Facts["sshHostKeyFingerprint"].(string); ok && fp != "" {
			expectedFP = strings.TrimSpace(fp)
		}
	}
	if expectedFP == "" && args != nil {
		if fp, ok := args["_sshHostKeyFingerprint"]; ok && fp != "" {
			expectedFP = strings.TrimSpace(fp)
		}
	}
	if expectedFP == "" {
		e.mu.Lock()
		expectedFP = e.knownHosts[addr]
		if expectedFP == "" {
			expectedFP = e.knownHosts[target.ID]
		}
		e.mu.Unlock()
	}

	hostKeyCallback := func(hostname string, _ net.Addr, key gossh.PublicKey) error {
		actualFP := gossh.FingerprintSHA256(key)
		if expectedFP != "" {
			if actualFP != expectedFP {
				return fmt.Errorf("ssh host key fingerprint mismatch for %s: got %s, expected %s", hostname, actualFP, expectedFP)
			}
			return nil
		}
		if e.insecureIgnoreHostKey {
			return nil
		}
		return fmt.Errorf("ssh host key not pinned for %s (fingerprint=%s); configure sshHostKeyFingerprint or knownHosts", hostname, actualFP)
	}

	var authMethods []gossh.AuthMethod
	if e.privateKey != "" {
		if signer, err := gossh.ParsePrivateKey([]byte(e.privateKey)); err == nil {
			authMethods = append(authMethods, gossh.PublicKeys(signer))
		}
	}
	if e.password != "" {
		authMethods = append(authMethods, gossh.Password(e.password))
	}

	cfg := &gossh.ClientConfig{
		User:            e.username,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCallback,
		Timeout:         8 * time.Second,
	}

	conn, err := gossh.Dial("tcp", addr, cfg)
	if err != nil {
		return ports.DeployResult{}, fmt.Errorf("ssh dial %s: %w", addr, err)
	}
	defer conn.Close()

	sess, err := conn.NewSession()
	if err != nil {
		return ports.DeployResult{}, fmt.Errorf("ssh new session: %w", err)
	}
	defer sess.Close()

	var stdout, stderr bytes.Buffer
	sess.Stdout = &stdout
	sess.Stderr = &stderr

	done := make(chan error, 1)
	go func() {
		done <- sess.Run(rendered)
	}()

	select {
	case <-ctx.Done():
		res := ports.DeployResult{
			OperationID: operationID,
			Status:      "unknown",
			Evidence:    "ssh context canceled while command in flight (zero auto-replay)",
		}
		e.saveIdempotent(context.Background(), operationID, target.ID, res)
		return res, nil
	case runErr := <-done:
		outStr := strings.TrimSpace(stdout.String())
		if runErr != nil {
			return ports.DeployResult{}, fmt.Errorf("ssh exec failed: %v (stderr=%s)", runErr, strings.TrimSpace(stderr.String()))
		}
		res := ports.DeployResult{
			OperationID:    operationID,
			ExternalRunID:  "ssh-" + operationID,
			Status:         "succeeded",
			HealthStatus:   "healthy",
			Evidence:       outStr,
			ExecutionLabel: "real-ssh",
		}
		e.saveIdempotent(ctx, operationID, target.ID, res)
		return res, nil
	}
}

func (e *Executor) Inspect(ctx context.Context, operationID string, _ ports.Target) (ports.DeployResult, error) {
	if prev, ok := e.lookupIdempotent(ctx, operationID); ok {
		return prev, nil
	}
	return ports.DeployResult{OperationID: operationID, Status: "unknown", Evidence: "operation not found"}, nil
}
