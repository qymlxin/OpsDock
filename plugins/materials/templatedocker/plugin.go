package templatedocker

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "template.docker"

const schemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "Docker 部署模板 v1",
  "type": "object",
  "properties": {
    "runtime": {"type": "string"},
    "command": {"type": "string"}
  },
  "additionalProperties": true
}`

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.0.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindMaterialProvider,
		Requires: []string{"materials"},
		Roles:    []string{"api", "worker"},
		Provides: []kernel.ProvidedMaterialType{
			{Type: "template.docker", SchemaVersion: 1, Actions: []string{"resolve", "validate", "render"}, SchemaJSON: schemaJSON},
		},
		Capabilities: []string{"material.template.docker"},
		Permissions:  []string{"material.read"},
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

func (p *provider) TypeID() string                                        { return "template.docker" }
func (p *provider) DisplayName() string                                   { return "Docker 部署模板" }
func (p *provider) Family() string                                        { return "template" }
func (p *provider) SchemaVersion() int                                    { return 1 }
func (p *provider) SchemaJSON() string                                    { return schemaJSON }
func (p *provider) UIHintsJSON() string                                   { return `{}` }
func (p *provider) UIComponent() string                                   { return "schema-form" }
func (p *provider) Actions() []string                                     { return []string{"resolve", "validate", "render"} }
func (p *provider) IsReversible() bool                                    { return true }
func (p *provider) ValidateMetadata(context.Context, map[string]any) error { return nil }
func (p *provider) CheckCompatibility(context.Context, ports.MaterialVersion, ports.Target) error {
	return nil
}
