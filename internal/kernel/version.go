package kernel

// Version is injected at build time via -ldflags.
var Version = "0.1.0-dev"

const (
	AppName          = "OpsDock"
	AppNameZH        = "运维坞"
	CLIName          = "opsdock"
	PluginContractV1 = "opsdock.plugin/v1"
	BundleAPIV1      = "opsdock/v1"
	EnvPrefix        = "OPSDOCK_"
)
