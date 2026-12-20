package ocimaterial

import (
	"context"
	"fmt"
	"strings"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "artifact.oci"

const ociSchemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "OCI 镜像制品元数据 v1",
  "type": "object",
  "required": ["repository"],
  "properties": {
    "repository": {"type": "string", "minLength": 1},
    "tag": {"type": "string"},
    "architecture": {"type": "string", "enum": ["amd64", "arm64", "multi"]},
    "os": {"type": "string"},
    "commitSha": {"type": "string"},
    "buildRunId": {"type": "string"},
    "language": {"type": "string"}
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
			{Type: "artifact.oci", SchemaVersion: 1, Actions: []string{"resolve", "validate", "check-compatibility"}, SchemaJSON: ociSchemaJSON},
		},
		Capabilities: []string{"material.oci.inspect"},
		Permissions:  []string{"material.read"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "material.edit", Component: "schema-form", Requires: "material.oci.inspect"},
			},
		},
	}
}

func (f *Factory) ValidateConfig(_ map[string]any) error { return nil }

func (f *Factory) New(_ map[string]any) (kernel.Plugin, error) {
	return &plugin{}, nil
}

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

func (p *provider) TypeID() string      { return "artifact.oci" }
func (p *provider) DisplayName() string { return "OCI 容器镜像" }
func (p *provider) Family() string      { return "artifact" }
func (p *provider) SchemaVersion() int  { return 1 }
func (p *provider) SchemaJSON() string  { return ociSchemaJSON }
func (p *provider) UIHintsJSON() string {
	return `{"fields":{"repository":{"label":"镜像仓库"},"tag":{"label":"镜像标签"},"architecture":{"label":"CPU 架构"}}}`
}
func (p *provider) UIComponent() string { return "schema-form" }
func (p *provider) Actions() []string   { return []string{"resolve", "validate", "check-compatibility"} }
func (p *provider) IsReversible() bool  { return true }

func (p *provider) ValidateMetadata(_ context.Context, meta map[string]any) error {
	repo, _ := meta["repository"].(string)
	if strings.TrimSpace(repo) == "" {
		return kernel.NewError(kernel.ErrCodeSchemaInvalid, "artifact.oci metadata.repository is required")
	}
	return nil
}

func (p *provider) CheckCompatibility(_ context.Context, mv ports.MaterialVersion, target ports.Target) error {
	reqArch, _ := mv.Metadata["architecture"].(string)
	if reqArch == "" {
		reqArch, _ = mv.Requires["architecture"].(string)
	}
	if reqArch == "" || reqArch == "multi" {
		return nil
	}
	tgtArch, _ := target.Facts["architecture"].(string)
	if tgtArch == "" {
		return nil
	}
	if reqArch != tgtArch {
		return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("image requires arch=%s but target %s is %s", reqArch, target.ID, tgtArch)).WithLocation("architecture", "", target.ID)
	}
	return nil
}
