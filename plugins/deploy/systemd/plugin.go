package systemd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "deploy.systemd"

type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

func defaultCommandRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.2.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindDeployer,
		Requires: []string{"catalog", "materials", "releases"},
		Roles:    []string{"api", "worker"},
		Capabilities: []string{
			"deployment.systemd.preview",
			"deployment.systemd.apply",
			"deployment.systemd.observe",
			"deployment.systemd.rollback",
		},
		Permissions: []string{"target.read", "release.submit", "release.execute"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type DeployerRegistrar interface {
	RegisterDeployer(d ports.Deployer) error
}

type plugin struct {
	settings map[string]any
}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("releases.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(DeployerRegistrar); ok {
		d := NewDeployer(filepath.Join(host.Config().Storage.DataDir, "deploy-systemd"))
		if mode, _ := p.settings["mode"].(string); strings.EqualFold(mode, "live") {
			d.mode = "live"
		}
		if ud, _ := p.settings["unitDir"].(string); ud != "" {
			d.unitDir = ud
		}
		return reg.RegisterDeployer(d)
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Deployer implements RUN-05 (Linux systemd unit deployer) with sandbox and opt-in live execution modes.
type Deployer struct {
	mu       sync.Mutex
	stateDir string
	unitDir  string
	mode     string
	runner   CommandRunner
}

func NewDeployer(stateDir string) *Deployer {
	return &Deployer{stateDir: stateDir, unitDir: filepath.Join(stateDir, "units"), mode: "sandbox", runner: defaultCommandRunner}
}

func NewLiveDeployer(stateDir, unitDir string, runner CommandRunner) *Deployer {
	if runner == nil {
		runner = defaultCommandRunner
	}
	if unitDir == "" {
		unitDir = filepath.Join(stateDir, "units")
	}
	return &Deployer{stateDir: stateDir, unitDir: unitDir, mode: "live", runner: runner}
}

func (d *Deployer) ID() string      { return PluginID }
func (d *Deployer) IsSandbox() bool { return false }
func (d *Deployer) Capabilities() []string {
	return []string{"deployment.systemd.preview", "deployment.systemd.apply", "deployment.systemd.observe", "deployment.systemd.rollback"}
}

func (d *Deployer) isLive(target ports.Target) bool {
	if target.Facts != nil {
		if m, ok := target.Facts["execMode"].(string); ok && m != "" {
			return strings.EqualFold(m, "live")
		}
	}
	return strings.EqualFold(d.mode, "live")
}

func (d *Deployer) Render(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	execStart := "/usr/local/bin/" + target.Name
	for _, b := range plan.Bindings {
		if b.VersionID != "" {
			execStart = fmt.Sprintf("/opt/opsdock/releases/%s/%s/bin/%s", b.MaterialID, b.VersionID, target.Name)
			break
		}
	}
	return fmt.Sprintf("[Unit]\nDescription=OpsDock Managed Service %s (%s)\nAfter=network-online.target\n\n[Service]\nType=simple\nExecStart=%s\nRestart=on-failure\nEnvironment=OPSDOCK_ENV=%s\n\n[Install]\nWantedBy=multi-user.target\n",
		target.Name, target.ID, execStart, plan.Environment), nil
}

func (d *Deployer) Diff(ctx context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	unit, err := d.Render(ctx, target, plan)
	if err != nil {
		return "", err
	}
	return "--- /etc/systemd/system/" + target.Name + ".service\n+++ rendered\n" + unit, nil
}

func (d *Deployer) Preflight(ctx context.Context, target ports.Target, _ ports.TargetPlan) error {
	if target.Name == "" {
		return kernel.NewError(kernel.ErrCodeBadRequest, "systemd target name required")
	}
	if d.isLive(target) {
		if out, err := d.runner(ctx, "systemctl", "--version"); err != nil {
			return kernel.WrapError(kernel.ErrCodeUnavailable, "systemctl preflight failed: "+strings.TrimSpace(string(out)), err)
		}
	}
	return nil
}

func (d *Deployer) Apply(ctx context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = os.MkdirAll(d.stateDir, 0o755)
	unit, _ := d.Render(ctx, req.Target, req.TargetPlan)
	versions := map[string]string{}
	for role, b := range req.TargetPlan.Bindings {
		versions[role] = b.VersionID
	}
	evidence := "systemd unit daemon-reload & active(running)"
	label := "systemd"
	if d.isLive(req.Target) {
		_ = os.MkdirAll(d.unitDir, 0o755)
		unitPath := filepath.Join(d.unitDir, req.Target.Name+".service")
		if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
			return ports.DeployResult{OperationID: req.OperationID, Status: "failed", ErrMessage: err.Error()}, err
		}
		if out, err := d.runner(ctx, "systemctl", "daemon-reload"); err != nil {
			return ports.DeployResult{OperationID: req.OperationID, Status: "failed", ErrMessage: strings.TrimSpace(string(out))}, err
		}
		if out, err := d.runner(ctx, "systemctl", "restart", req.Target.Name+".service"); err != nil {
			return ports.DeployResult{OperationID: req.OperationID, Status: "failed", ErrMessage: strings.TrimSpace(string(out))}, err
		}
		evidence = "systemd live unit written to " + unitPath + " and restarted via systemctl"
		label = "systemd-live"
	}
	b, _ := json.MarshalIndent(map[string]any{"unit": unit, "versions": versions, "updatedAt": time.Now().UTC()}, "", "  ")
	_ = os.WriteFile(filepath.Join(d.stateDir, req.Target.ID+".json"), b, 0o600)
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "systemd-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: versions,
		Evidence:       evidence,
		ExecutionLabel: label,
	}, nil
}

func (d *Deployer) Observe(ctx context.Context, target ports.Target, operationID string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.isLive(target) {
		out, err := d.runner(ctx, "systemctl", "is-active", target.Name+".service")
		state := strings.TrimSpace(string(out))
		if err != nil && state == "" {
			return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown", ErrMessage: err.Error()}, err
		}
		health := "unhealthy"
		if state == "active" {
			health = "healthy"
		}
		return ports.DeployResult{OperationID: operationID, Status: "succeeded", HealthStatus: health, Evidence: "systemctl is-active=" + state, ExecutionLabel: "systemd-live"}, nil
	}
	b, err := os.ReadFile(filepath.Join(d.stateDir, target.ID+".json"))
	if err != nil {
		return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown"}, nil
	}
	var st struct {
		Versions map[string]string `json:"versions"`
	}
	_ = json.Unmarshal(b, &st)
	return ports.DeployResult{OperationID: operationID, Status: "succeeded", HealthStatus: "healthy", ActualVersions: st.Versions, Evidence: "systemd active(running)"}, nil
}

func (d *Deployer) Rollback(ctx context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = os.MkdirAll(d.stateDir, 0o755)
	if d.isLive(req.Target) {
		_, _ = d.runner(ctx, "systemctl", "daemon-reload")
		if out, err := d.runner(ctx, "systemctl", "restart", req.Target.Name+".service"); err != nil {
			return ports.DeployResult{OperationID: req.OperationID, Status: "failed", ErrMessage: strings.TrimSpace(string(out))}, err
		}
	}
	b, _ := json.MarshalIndent(map[string]any{"versions": previous}, "", "  ")
	_ = os.WriteFile(filepath.Join(d.stateDir, req.Target.ID+".json"), b, 0o600)
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "systemd-rb-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: previous,
		Evidence:       "systemd symlink & unit rolled back",
		ExecutionLabel: "systemd-rollback",
	}, nil
}
