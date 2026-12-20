package approvalexample

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "example.approval"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: PluginID, Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindApprovalProvider,
		Requires: []string{"approvals"}, Roles: []string{"api", "worker"},
		Capabilities: []string{"approval.example.decide"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type Registrar interface {
	RegisterProvider(ap ports.ApprovalProvider) error
}
type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	if raw, ok := host.LookupService("approvals.service"); ok {
		return raw.(Registrar).RegisterProvider(&provider{})
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

var _ ports.ApprovalProvider = (*provider)(nil)

func (p *provider) ID() string                    { return PluginID }
func (p *provider) IsAuthoritativeExternal() bool { return false }
func (p *provider) Create(context.Context, ports.ApprovalRequest) (string, string, error) {
	return "ex-apr-1", "opsdock://example-approval/ex-apr-1", nil
}
func (p *provider) GetStatus(context.Context, string) (ports.ApprovalStatus, string, string, error) {
	return ports.ApprovalPending, "", "", nil
}
func (p *provider) VerifyEvent(context.Context, map[string]string, []byte) (string, string, ports.ApprovalStatus, string, error) {
	return "ex-evt-1", "ex-apr-1", ports.ApprovalApproved, "ex-reviewer", nil
}
func (p *provider) Cancel(context.Context, string) error { return nil }
