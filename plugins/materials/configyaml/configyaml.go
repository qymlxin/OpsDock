package configyaml

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "config.yaml"

const configSchemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "YAML 配置物料 v1",
  "type": "object",
  "required": ["filename"],
  "properties": {
    "filename": {"type": "string", "minLength": 1},
    "reloadMode": {"type": "string", "enum": ["hot-reload", "restart"]},
    "sensitiveKeys": {"type": "array", "items": {"type": "string"}},
    "scope": {"type": "string"}
  },
  "additionalProperties": false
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
			{Type: "config.yaml", SchemaVersion: 1, Actions: []string{"resolve", "validate", "diff"}, SchemaJSON: configSchemaJSON},
		},
		Capabilities: []string{"material.config.inspect"},
		Permissions:  []string{"material.read"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "material.edit", Component: "schema-form", Requires: "material.config.inspect"},
			},
		},
	}
}

func (f *Factory) ValidateConfig(_ map[string]any) error { return nil }

func (f *Factory) New(_ map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type plugin struct{}

type Registrar interface {
	RegisterProvider(ctx context.Context, ownerPlugin string, mp ports.MaterialProvider) error
}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("materials.service")
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "materials.service port missing")
	}
	reg, ok := raw.(Registrar)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "materials.service does not implement Registrar")
	}
	return reg.RegisterProvider(ctx, PluginID, &provider{})
}

func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

func (p *provider) TypeID() string      { return "config.yaml" }
func (p *provider) DisplayName() string { return "YAML 配置" }
func (p *provider) Family() string      { return "config" }
func (p *provider) SchemaVersion() int  { return 1 }
func (p *provider) SchemaJSON() string  { return configSchemaJSON }
func (p *provider) UIHintsJSON() string {
	return `{"fields":{"filename":{"label":"配置文件名"},"reloadMode":{"label":"生效方式"}}}`
}
func (p *provider) UIComponent() string { return "schema-form" }
func (p *provider) Actions() []string   { return []string{"resolve", "validate", "diff"} }
func (p *provider) IsReversible() bool  { return true }
func (p *provider) ValidateMetadata(context.Context, map[string]any) error {
	return nil
}
func (p *provider) CheckCompatibility(context.Context, ports.MaterialVersion, ports.Target) error {
	return nil
}
