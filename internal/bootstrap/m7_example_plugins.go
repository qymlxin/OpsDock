//go:build !opsdock_minimal

package bootstrap

import (
	"example.com/opsdock/internal/kernel"
	approvalexample "example.com/opsdock/plugins/examples/approval_example"
	dbexample "example.com/opsdock/plugins/examples/db_example"
	deployexample "example.com/opsdock/plugins/examples/deploy_example"
	materialexample "example.com/opsdock/plugins/examples/material_example"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			dbexample.NewFactory(),
			deployexample.NewFactory(),
			materialexample.NewFactory(),
			approvalexample.NewFactory(),
		}
	})
}
