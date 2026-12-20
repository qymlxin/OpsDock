package materialexample

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "example.material"

const schemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "properties": { "note": { "type": "string" } },
  "additionalProperties": false
}`

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: PluginID, Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindMaterialProvider,
		Requires: []string{"materials"}, Roles: []string{"api", "worker"},
		Provides: []kernel.ProvidedMaterialType{{Type: "example.bundle", SchemaVersion: 1, Actions: []string{"resolve", "validate"}, SchemaJSON: schemaJSON}},
		Capabilities: []string{"material.example.inspect"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type Registrar interface {
	RegisterProvider(ctx context.Context, ownerPlugin string, mp ports.MaterialProvider) error
}
type plugin struct{}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	if raw, ok := host.LookupService("materials.service"); ok {
		return raw.(Registrar).RegisterProvider(ctx, PluginID, &provider{})
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

var _ ports.MaterialProvider = (*provider)(nil)

func (p *provider) TypeID() string                                        { return "example.bundle" }
func (p *provider) DisplayName() string                                   { return "离线示例物料" }
func (p *provider) Family() string                                        { return "example" }
func (p *provider) SchemaVersion() int                                    { return 1 }
func (p *provider) SchemaJSON() string                                    { return schemaJSON }
func (p *provider) UIHintsJSON() string                                   { return `{}` }
func (p *provider) UIComponent() string                                   { return "schema-form" }
func (p *provider) Actions() []string                                     { return []string{"resolve", "validate"} }
func (p *provider) IsReversible() bool                                    { return true }
func (p *provider) ValidateMetadata(context.Context, map[string]any) error { return nil }
func (p *provider) CheckCompatibility(context.Context, ports.MaterialVersion, ports.Target) error {
	return nil
}
