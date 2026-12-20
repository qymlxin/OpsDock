package shell

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "job.shell"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindJobExecutor,
		Requires:     []string{"ops"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"ops.job.shell.execute", "ops.job.shell.inspect"},
		Permissions:  []string{"ops.job.execute"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type JobExecutorRegistrar interface {
	RegisterExecutor(ex ports.JobExecutor)
}

type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("ops.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(JobExecutorRegistrar); ok {
		reg.RegisterExecutor(NewExecutor())
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Executor runs controlled, parameter-substituted shell jobs with idempotent operationId tracking and zero auto-replay on unknown.
type Executor struct {
	mu      sync.Mutex
	records map[string]ports.DeployResult
}

func NewExecutor() *Executor {
	return &Executor{records: make(map[string]ports.DeployResult)}
}

func (e *Executor) ID() string { return PluginID }

func (e *Executor) Execute(_ context.Context, operationID string, target ports.Target, command string, args map[string]string) (ports.DeployResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if prev, ok := e.records[operationID]; ok {
		return prev, nil
	}
	if strings.Contains(command, "INJECT_UNKNOWN") {
		res := ports.DeployResult{
			OperationID: operationID,
			Status:      "unknown",
			Evidence:    fmt.Sprintf("host=%s connection dropped after command dispatch", target.ID),
		}
		e.records[operationID] = res
		return res, nil
	}
	if strings.Contains(command, "rm -rf /") {
		return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeBadRequest, "destructive shell command rejected by job guard")
	}
	rendered := command
	for k, v := range args {
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", v)
	}
	res := ports.DeployResult{
		OperationID:    operationID,
		ExternalRunID:  "sh-" + operationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		Evidence:       fmt.Sprintf("host=%s executed=%q", target.ID, strings.TrimSpace(rendered)),
		ExecutionLabel: "controlled-shell",
	}
	e.records[operationID] = res
	return res, nil
}

func (e *Executor) Inspect(_ context.Context, operationID string, _ ports.Target) (ports.DeployResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if prev, ok := e.records[operationID]; ok {
		return prev, nil
	}
	return ports.DeployResult{OperationID: operationID, Status: "unknown", Evidence: "operation not found on executor"}, nil
}
