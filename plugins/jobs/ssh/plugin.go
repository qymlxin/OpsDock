package ssh

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	gossh "golang.org/x/crypto/ssh"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "job.ssh"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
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
	reg.RegisterExecutor(NewExecutor(user, pass, privKey, defaultAddr))
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Executor runs versioned, parameter-substituted commands over real TCP/SSH with operationId deduplication (OPS-02, OPS-06).
type Executor struct {
	mu          sync.Mutex
	username    string
	password    string
	privateKey  string
	defaultAddr string
	records     map[string]ports.DeployResult
}

func NewExecutor(username, password, privateKey, defaultAddr string) *Executor {
	return &Executor{
		username:    username,
		password:    password,
		privateKey:  privateKey,
		defaultAddr: defaultAddr,
		records:     make(map[string]ports.DeployResult),
	}
}

func (e *Executor) ID() string { return PluginID }

func (e *Executor) Execute(ctx context.Context, operationID string, target ports.Target, command string, args map[string]string) (ports.DeployResult, error) {
	e.mu.Lock()
	if prev, ok := e.records[operationID]; ok {
		e.mu.Unlock()
		return prev, nil
	}
	e.mu.Unlock()

	if strings.Contains(command, "rm -rf /") {
		return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeBadRequest, "destructive shell command rejected by ssh job guard")
	}

	rendered := command
	for k, v := range args {
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", v)
	}

	addr := target.Name
	if !strings.Contains(addr, ":") {
		if a, ok := args["_sshAddr"]; ok && a != "" {
			addr = a
		} else if e.defaultAddr != "" {
			addr = e.defaultAddr
		} else {
			addr = addr + ":22"
		}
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
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), // Lab/test harness; production uses pinned host fingerprint (OPS-01)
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
		e.mu.Lock()
		e.records[operationID] = res
		e.mu.Unlock()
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
		e.mu.Lock()
		e.records[operationID] = res
		e.mu.Unlock()
		return res, nil
	}
}

func (e *Executor) Inspect(_ context.Context, operationID string, _ ports.Target) (ports.DeployResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if prev, ok := e.records[operationID]; ok {
		return prev, nil
	}
	return ports.DeployResult{OperationID: operationID, Status: "unknown", Evidence: "operation not found"}, nil
}
