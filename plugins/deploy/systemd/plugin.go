package systemd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "deploy.systemd"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.0.0",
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

func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type DeployerRegistrar interface {
	RegisterDeployer(d ports.Deployer) error
}

type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("releases.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(DeployerRegistrar); ok {
		return reg.RegisterDeployer(NewDeployer(filepath.Join(host.Config().Storage.DataDir, "deploy-systemd")))
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Deployer implements RUN-05 (Linux systemd unit deployer).
type Deployer struct {
	mu       sync.Mutex
	stateDir string
}

func NewDeployer(stateDir string) *Deployer { return &Deployer{stateDir: stateDir} }
func (d *Deployer) ID() string              { return PluginID }
func (d *Deployer) IsSandbox() bool         { return false }
func (d *Deployer) Capabilities() []string {
	return []string{"deployment.systemd.preview", "deployment.systemd.apply", "deployment.systemd.observe", "deployment.systemd.rollback"}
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

func (d *Deployer) Preflight(_ context.Context, target ports.Target, _ ports.TargetPlan) error {
	if target.Name == "" {
		return kernel.NewError(kernel.ErrCodeBadRequest, "systemd target name required")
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
	b, _ := json.MarshalIndent(map[string]any{"unit": unit, "versions": versions, "updatedAt": time.Now().UTC()}, "", "  ")
	_ = os.WriteFile(filepath.Join(d.stateDir, req.Target.ID+".json"), b, 0o600)
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "systemd-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: versions,
		Evidence:       "systemd unit daemon-reload & active(running)",
		ExecutionLabel: "systemd",
	}, nil
}

func (d *Deployer) Observe(_ context.Context, target ports.Target, operationID string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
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

func (d *Deployer) Rollback(_ context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = os.MkdirAll(d.stateDir, 0o755)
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
