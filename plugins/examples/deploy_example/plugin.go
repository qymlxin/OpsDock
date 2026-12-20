package deployexample

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "example.deployer"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: PluginID, Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindDeployer,
		Requires: []string{"catalog", "materials", "templates", "releases"},
		Roles:    []string{"api", "worker"}, Capabilities: []string{"deployment.example.apply"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type Registrar interface {
	RegisterDeployer(d ports.Deployer) error
}
type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	if raw, ok := host.LookupService("releases.service"); ok {
		return raw.(Registrar).RegisterDeployer(&deployer{})
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type deployer struct{}

var _ ports.Deployer = (*deployer)(nil)

func (d *deployer) ID() string              { return PluginID }
func (d *deployer) Capabilities() []string  { return []string{"deployment.example.apply"} }
func (d *deployer) IsSandbox() bool         { return true }
func (d *deployer) Render(context.Context, ports.Target, ports.TargetPlan) (string, error) {
	return "example-manifest", nil
}
func (d *deployer) Diff(context.Context, ports.Target, ports.TargetPlan) (string, error) {
	return "example-diff", nil
}
func (d *deployer) Preflight(context.Context, ports.Target, ports.TargetPlan) error { return nil }
func (d *deployer) Apply(_ context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	return ports.DeployResult{OperationID: req.OperationID, Status: "succeeded", HealthStatus: "healthy", ExecutionLabel: "演练 (example)"}, nil
}
func (d *deployer) Observe(_ context.Context, _ ports.Target, opID string) (ports.DeployResult, error) {
	return ports.DeployResult{OperationID: opID, Status: "succeeded", HealthStatus: "healthy"}, nil
}
func (d *deployer) Rollback(_ context.Context, req ports.DeployRequest, prev map[string]string) (ports.DeployResult, error) {
	return ports.DeployResult{OperationID: req.OperationID, Status: "succeeded", HealthStatus: "healthy", ActualVersions: prev}, nil
}
