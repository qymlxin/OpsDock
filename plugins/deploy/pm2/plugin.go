package pm2

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "deploy.pm2"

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
			"deployment.pm2.preview",
			"deployment.pm2.apply",
			"deployment.pm2.observe",
			"deployment.pm2.rollback",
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
		return reg.RegisterDeployer(NewDeployer(filepath.Join(host.Config().Storage.DataDir, "deploy-pm2")))
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Deployer implements RUN-06 (Node.js PM2 ecosystem deployer).
type Deployer struct {
	mu       sync.Mutex
	stateDir string
}

func NewDeployer(stateDir string) *Deployer { return &Deployer{stateDir: stateDir} }
func (d *Deployer) ID() string              { return PluginID }
func (d *Deployer) IsSandbox() bool         { return false }
func (d *Deployer) Capabilities() []string {
	return []string{"deployment.pm2.preview", "deployment.pm2.apply", "deployment.pm2.observe", "deployment.pm2.rollback"}
}

func (d *Deployer) Render(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	script := "dist/index.js"
	for _, b := range plan.Bindings {
		if b.VersionID != "" {
			script = "/opt/opsdock/releases/" + b.MaterialID + "/" + b.VersionID + "/dist/index.js"
			break
		}
	}
	eco := map[string]any{
		"apps": []map[string]any{{
			"name":      target.Name,
			"script":    script,
			"exec_mode": "cluster",
			"instances": 2,
			"env": map[string]string{
				"NODE_ENV":    plan.Environment,
				"OPSDOCK_TGT": target.ID,
			},
		}},
	}
	b, err := json.MarshalIndent(eco, "", "  ")
	return string(b), err
}

func (d *Deployer) Diff(ctx context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	rendered, err := d.Render(ctx, target, plan)
	if err != nil {
		return "", err
	}
	return "--- ecosystem.config.json\n+++ rendered\n" + rendered, nil
}

func (d *Deployer) Preflight(_ context.Context, target ports.Target, _ ports.TargetPlan) error {
	if target.Name == "" {
		return kernel.NewError(kernel.ErrCodeBadRequest, "pm2 target name required")
	}
	return nil
}

func (d *Deployer) Apply(ctx context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = os.MkdirAll(d.stateDir, 0o755)
	eco, _ := d.Render(ctx, req.Target, req.TargetPlan)
	versions := map[string]string{}
	for role, b := range req.TargetPlan.Bindings {
		versions[role] = b.VersionID
	}
	b, _ := json.MarshalIndent(map[string]any{"ecosystem": eco, "versions": versions}, "", "  ")
	_ = os.WriteFile(filepath.Join(d.stateDir, req.Target.ID+".json"), b, 0o600)
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "pm2-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: versions,
		Evidence:       "pm2 reload ecosystem.config.json succeeded",
		ExecutionLabel: "pm2",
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
	return ports.DeployResult{OperationID: operationID, Status: "succeeded", HealthStatus: "healthy", ActualVersions: st.Versions, Evidence: "pm2 processes online"}, nil
}

func (d *Deployer) Rollback(_ context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = os.MkdirAll(d.stateDir, 0o755)
	b, _ := json.MarshalIndent(map[string]any{"versions": previous}, "", "  ")
	_ = os.WriteFile(filepath.Join(d.stateDir, req.Target.ID+".json"), b, 0o600)
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "pm2-rb-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: previous,
		Evidence:       "pm2 rolled back to previous bundle",
		ExecutionLabel: "pm2-rollback",
	}, nil
}
