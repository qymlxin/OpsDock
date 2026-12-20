package model

import (
	"context"
	"fmt"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "example.model"

// Matches docs/opsdock-handoff/examples/model.schema.json
const schemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "模型兼容性元数据 v1",
  "type": "object",
  "required": ["architecture", "runtimeProfile", "interfaceRevision"],
  "properties": {
    "architecture": {"type": "string", "enum": ["arm64", "amd64"]},
    "runtimeProfile": {"type": "string", "minLength": 1},
    "interfaceRevision": {"type": "integer", "minimum": 1}
  },
  "additionalProperties": false
}`

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

// Descriptor matches docs/opsdock-handoff/examples/ai-tensorrt.plugin.yaml
func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.0.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindMaterialProvider,
		Requires: []string{"materials"},
		Roles:    []string{"api", "worker"},
		Provides: []kernel.ProvidedMaterialType{
			{Type: "ai.tensorrt", SchemaVersion: 1, Actions: []string{"resolve", "validate", "check-compatibility"}, SchemaJSON: schemaJSON},
		},
		Capabilities: []string{"material.model.inspect"},
		Permissions:  []string{"material.read"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "material.edit", Component: "schema-form", Requires: "material.model.inspect"},
			},
		},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type plugin struct{}
type Registrar interface {
	RegisterProvider(ctx context.Context, ownerPlugin string, mp ports.MaterialProvider) error
}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("materials.service")
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "materials.service missing")
	}
	return raw.(Registrar).RegisterProvider(ctx, PluginID, &provider{})
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

func (p *provider) TypeID() string      { return "ai.tensorrt" }
func (p *provider) DisplayName() string { return "TensorRT 推理模型（离线示例）" }
func (p *provider) Family() string      { return "ai" }
func (p *provider) SchemaVersion() int  { return 1 }
func (p *provider) SchemaJSON() string  { return schemaJSON }
func (p *provider) UIHintsJSON() string {
	return `{"fields":{"architecture":{"label":"设备架构"},"runtimeProfile":{"label":"推理运行时"},"interfaceRevision":{"label":"接口修订号"}}}`
}
func (p *provider) UIComponent() string { return "schema-form" }
func (p *provider) Actions() []string   { return []string{"resolve", "validate", "check-compatibility"} }
func (p *provider) IsReversible() bool  { return true }
func (p *provider) ValidateMetadata(context.Context, map[string]any) error {
	return nil
}

// CheckCompatibility enforces strict equality for architecture, runtimeProfile, and interfaceRevision.
func (p *provider) CheckCompatibility(_ context.Context, mv ports.MaterialVersion, target ports.Target) error {
	req := mv.Requires
	if len(req) == 0 {
		req = mv.Metadata
	}
	for _, field := range []string{"architecture", "runtimeProfile", "interfaceRevision"} {
		reqVal, hasReq := req[field]
		if !hasReq || reqVal == nil {
			continue
		}
		actual, hasActual := target.Facts[field]
		if !hasActual || actual == nil {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s missing required fact %q", target.ID, field)).WithLocation("facts."+field, "", target.ID)
		}
		if fmt.Sprint(actual) != fmt.Sprint(reqVal) {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s fact %s=%v incompatible with required %v", target.ID, field, actual, reqVal)).WithLocation("facts."+field, "", target.ID)
		}
	}
	return nil
}
