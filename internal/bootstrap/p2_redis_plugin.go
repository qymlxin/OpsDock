//go:build !opsdock_minimal

package bootstrap

import (
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/plugins/datasource/redis_ds"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			redis_ds.NewFactory(),
		}
	})
}
