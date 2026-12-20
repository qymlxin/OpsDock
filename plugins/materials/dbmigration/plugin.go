package dbmigration

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "db.migration"

const schemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "数据库迁移物料 v1",
  "type": "object",
  "required": ["engine", "sharedResourceId"],
  "properties": {
    "engine": {"type": "string", "enum": ["postgres", "mysql", "sqlite"]},
    "sharedResourceId": {"type": "string", "minLength": 1},
    "reversible": {"type": "boolean"},
    "manualRecovery": {"type": "string"},
    "sqlChecksum": {"type": "string"}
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
			{Type: "db.migration", SchemaVersion: 1, Actions: []string{"resolve", "validate"}, SchemaJSON: schemaJSON},
		},
		Capabilities: []string{"material.db.migration"},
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

func (p *provider) TypeID() string                                        { return "db.migration" }
func (p *provider) DisplayName() string                                   { return "数据库迁移脚本" }
func (p *provider) Family() string                                        { return "database" }
func (p *provider) SchemaVersion() int                                    { return 1 }
func (p *provider) SchemaJSON() string                                    { return schemaJSON }
func (p *provider) UIHintsJSON() string                                   { return `{"fields":{"engine":{"label":"数据库引擎"},"sharedResourceId":{"label":"共享资源 ID"},"reversible":{"label":"可自动回退"}}}` }
func (p *provider) UIComponent() string                                   { return "schema-form" }
func (p *provider) Actions() []string                                     { return []string{"resolve", "validate"} }
func (p *provider) IsReversible() bool                                    { return false } // explicitly disclose non-reversibility
func (p *provider) ValidateMetadata(context.Context, map[string]any) error { return nil }
func (p *provider) CheckCompatibility(context.Context, ports.MaterialVersion, ports.Target) error {
	return nil
}
