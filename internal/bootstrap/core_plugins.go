package bootstrap

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/catalog"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/ports"
)

// CatalogPluginFactory wraps the catalog module as a lifecycle-managed plugin.
type CatalogPluginFactory struct{}

func NewCatalogPluginFactory() *CatalogPluginFactory { return &CatalogPluginFactory{} }

func (f *CatalogPluginFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "catalog",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "scheduler", "worker"},
		Capabilities: []string{"catalog.read", "catalog.write", "target.read", "target.write"},
		Permissions:  []string{"catalog.read", "catalog.write"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "nav.primary", Component: "services-nav", Requires: "catalog.read"},
			},
		},
	}
}

func (f *CatalogPluginFactory) ValidateConfig(_ map[string]any) error { return nil }
func (f *CatalogPluginFactory) New(_ map[string]any) (kernel.Plugin, error) {
	return &catalogPlugin{}, nil
}

type catalogPlugin struct{}

func (p *catalogPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	storeRaw, _ := host.LookupService("store")
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	store := storeRaw.(ports.Store)
	authz := authzRaw.(kernel.Authorizer)
	audit := auditRaw.(ports.AuditWriter)
	svc := catalog.NewService(store, authz, audit)
	return host.RegisterService("catalog.service", svc)
}

func (p *catalogPlugin) Start(context.Context) error  { return nil }
func (p *catalogPlugin) Health(context.Context) error { return nil }
func (p *catalogPlugin) Drain(context.Context) error  { return nil }
func (p *catalogPlugin) Stop(context.Context) error   { return nil }

// MaterialsPluginFactory wraps the materials module as a lifecycle-managed plugin.
type MaterialsPluginFactory struct{}

func NewMaterialsPluginFactory() *MaterialsPluginFactory { return &MaterialsPluginFactory{} }

func (f *MaterialsPluginFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "materials",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "scheduler", "worker"},
		Capabilities: []string{"material.read", "material.create", "bundle.create"},
		Permissions:  []string{"material.read", "material.create"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "nav.primary", Component: "materials-nav", Requires: "material.read"},
			},
		},
	}
}

func (f *MaterialsPluginFactory) ValidateConfig(_ map[string]any) error { return nil }
func (f *MaterialsPluginFactory) New(_ map[string]any) (kernel.Plugin, error) {
	return &materialsPlugin{}, nil
}

type materialsPlugin struct{}

func (p *materialsPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	storeRaw, _ := host.LookupService("store")
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	mgrRaw, _ := host.LookupService("plugin.manager")
	store := storeRaw.(ports.Store)
	authz := authzRaw.(kernel.Authorizer)
	audit := auditRaw.(ports.AuditWriter)
	var mgr *kernel.Manager
	if m, ok := mgrRaw.(*kernel.Manager); ok {
		mgr = m
	}
	svc := materials.NewService(store, authz, audit, mgr)
	return host.RegisterService("materials.service", svc)
}

func (p *materialsPlugin) Start(context.Context) error  { return nil }
func (p *materialsPlugin) Health(context.Context) error { return nil }
func (p *materialsPlugin) Drain(context.Context) error  { return nil }
func (p *materialsPlugin) Stop(context.Context) error   { return nil }
