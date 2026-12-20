package dbexample

import (
	"context"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "example.db"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: PluginID, Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindDataSource,
		Roles: []string{"api", "worker"}, Capabilities: []string{"datasource.example.review"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	return host.RegisterService("datasource.example", &provider{})
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

var _ ports.DataSourceProvider = (*provider)(nil)

func (p *provider) ID() string                                        { return PluginID }
func (p *provider) Engine() string                                    { return "example-sql" }
func (p *provider) Introspect(context.Context, string) ([]string, error) { return []string{"orders"}, nil }
func (p *provider) ReviewSQL(context.Context, string) (string, bool, error) {
	return "low", true, nil
}
