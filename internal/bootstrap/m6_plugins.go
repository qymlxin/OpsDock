//go:build !opsdock_minimal

package bootstrap

import (
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/plugins/approval/dingtalk"
	"example.com/opsdock/plugins/ci/jenkins"
	deployk8s "example.com/opsdock/plugins/deploy/kubernetes"
	"example.com/opsdock/plugins/observe/links"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			jenkins.NewFactory(),
			dingtalk.NewFactory(),
			deployk8s.NewFactory(),
			links.NewFactory(),
		}
	})
}
