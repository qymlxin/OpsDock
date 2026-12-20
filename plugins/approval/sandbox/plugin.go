package approvalsandbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "approval.sandbox"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindApprovalProvider,
		Requires:     []string{"approvals"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"approval.sandbox.decide"},
		Permissions:  []string{"approval.read", "approval.decide"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type Registrar interface {
	RegisterProvider(ap ports.ApprovalProvider) error
}
type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("approvals.service")
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "approvals.service missing")
	}
	return raw.(Registrar).RegisterProvider(&provider{})
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

func (p *provider) ID() string                    { return PluginID }
func (p *provider) IsAuthoritativeExternal() bool { return false }
func (p *provider) Create(_ context.Context, req ports.ApprovalRequest) (string, string, error) {
	extID := "sbx-apr-" + uuid.NewString()[:8]
	return extID, fmt.Sprintf("opsdock://sandbox-approval/%s?digest=%s", extID, req.PlanDigest[:12]), nil
}
func (p *provider) GetStatus(_ context.Context, _ string) (ports.ApprovalStatus, string, string, error) {
	return ports.ApprovalPending, "", "", nil
}
func (p *provider) VerifyEvent(_ context.Context, _ map[string]string, body []byte) (string, string, ports.ApprovalStatus, string, error) {
	var payload struct {
		EventID    string               `json:"eventId"`
		ExternalID string               `json:"externalId"`
		Status     ports.ApprovalStatus `json:"status"`
		ApproverID string               `json:"approverId"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", "", "", err
	}
	return payload.EventID, payload.ExternalID, payload.Status, payload.ApproverID, nil
}
func (p *provider) Cancel(context.Context, string) error { return nil }
