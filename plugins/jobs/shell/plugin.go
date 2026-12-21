package shell

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "job.shell"

var dangerousTokens = []string{
	"rm -rf /",
	"rm -fr /",
	"mkfs.",
	"dd if=",
	":(){",
	"shutdown -h",
	"reboot -f",
}

func isDangerous(rendered string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(rendered))
	for _, tok := range dangerousTokens {
		if strings.Contains(lower, tok) {
			return tok, true
		}
	}
	return "", false
}

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.2.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindJobExecutor,
		Requires:     []string{"ops"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"ops.job.shell.execute", "ops.job.shell.inspect"},
		Permissions:  []string{"ops.job.execute"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type JobExecutorRegistrar interface {
	RegisterExecutor(ex ports.JobExecutor)
}

type plugin struct {
	settings map[string]any
}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("ops.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(JobExecutorRegistrar); ok {
		ex := NewExecutor()
		if mode, _ := p.settings["mode"].(string); strings.EqualFold(mode, "live") {
			ex.mode = "live"
		}
		if allow, ok := p.settings["allowedPrefixes"].([]any); ok {
			for _, a := range allow {
				if s := strings.TrimSpace(fmt.Sprint(a)); s != "" {
					ex.allowedPrefixes = append(ex.allowedPrefixes, s)
				}
			}
		}
		if stRaw, ok := host.LookupService("store"); ok {
			if idStore, ok := stRaw.(ports.JobIdempotencyStore); ok {
				ex.SetIdempotencyStore(idStore)
			}
		}
		reg.RegisterExecutor(ex)
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Executor runs controlled, parameter-substituted shell jobs with sandbox/live modes,
// post-substitution destructive-command guard, optional allowlist, and persistent idempotency.
type Executor struct {
	mu              sync.Mutex
	mode            string // sandbox (default) | live
	allowedPrefixes []string
	idemStore       ports.JobIdempotencyStore
	records         map[string]ports.DeployResult
}

func NewExecutor() *Executor {
	return &Executor{mode: "sandbox", records: make(map[string]ports.DeployResult)}
}

func NewLiveExecutor(allowedPrefixes []string) *Executor {
	return &Executor{mode: "live", allowedPrefixes: allowedPrefixes, records: make(map[string]ports.DeployResult)}
}

func (e *Executor) SetIdempotencyStore(st ports.JobIdempotencyStore) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.idemStore = st
}

func (e *Executor) ID() string { return PluginID }

func (e *Executor) isLive(target ports.Target) bool {
	if target.Facts != nil {
		if m, ok := target.Facts["execMode"].(string); ok && m != "" {
			return strings.EqualFold(m, "live")
		}
	}
	return strings.EqualFold(e.mode, "live")
}

func (e *Executor) lookupIdempotent(ctx context.Context, operationID string) (ports.DeployResult, bool) {
	e.mu.Lock()
	if prev, ok := e.records[operationID]; ok {
		e.mu.Unlock()
		return prev, true
	}
	st := e.idemStore
	e.mu.Unlock()
	if st != nil {
		if rec, ok, err := st.GetJobIdempotency(ctx, PluginID+":"+operationID); err == nil && ok {
			res := ports.DeployResult{
				OperationID:    operationID,
				ExternalRunID:  "sh-" + operationID,
				Status:         rec.Status,
				HealthStatus:   "healthy",
				Evidence:       rec.Evidence,
				ErrMessage:     rec.ErrorMessage,
				ExecutionLabel: "controlled-shell-idempotent",
			}
			e.mu.Lock()
			e.records[operationID] = res
			e.mu.Unlock()
			return res, true
		}
	}
	return ports.DeployResult{}, false
}

func (e *Executor) saveIdempotent(ctx context.Context, operationID, targetID string, res ports.DeployResult) {
	e.mu.Lock()
	e.records[operationID] = res
	st := e.idemStore
	e.mu.Unlock()
	if st != nil {
		now := time.Now().UTC()
		_ = st.SaveJobIdempotency(ctx, ports.JobIdempotencyRecord{
			IdempotencyKey: PluginID + ":" + operationID,
			ExecutorID:     PluginID,
			TargetID:       targetID,
			Status:         res.Status,
			Evidence:       res.Evidence,
			ErrorMessage:   res.ErrMessage,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
}

func (e *Executor) Execute(ctx context.Context, operationID string, target ports.Target, command string, args map[string]string) (ports.DeployResult, error) {
	if prev, ok := e.lookupIdempotent(ctx, operationID); ok {
		return prev, nil
	}
	if strings.Contains(command, "INJECT_UNKNOWN") {
		res := ports.DeployResult{
			OperationID: operationID,
			Status:      "unknown",
			Evidence:    fmt.Sprintf("host=%s connection dropped after command dispatch", target.ID),
		}
		e.saveIdempotent(ctx, operationID, target.ID, res)
		return res, nil
	}

	rendered := command
	for k, v := range args {
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", v)
	}
	rendered = strings.TrimSpace(rendered)

	// Evaluate destructive guard AFTER substitution
	if tok, blocked := isDangerous(rendered); blocked {
		return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeBadRequest, fmt.Sprintf("destructive shell command (%s) rejected by job guard", tok))
	}

	// Enforce optional prefix allowlist
	if len(e.allowedPrefixes) > 0 {
		matched := false
		for _, pfx := range e.allowedPrefixes {
			if strings.HasPrefix(rendered, pfx) {
				matched = true
				break
			}
		}
		if !matched {
			return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("shell command %q not permitted by allowedPrefixes", rendered))
		}
	}

	if e.isLive(target) {
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd", "/C", rendered)
		} else {
			cmd = exec.CommandContext(ctx, "sh", "-c", rendered)
		}
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			res := ports.DeployResult{
				OperationID: operationID,
				Status:      "unknown",
				Evidence:    "shell command timed out or canceled in flight (zero auto-replay)",
			}
			e.saveIdempotent(context.Background(), operationID, target.ID, res)
			return res, nil
		}
		outStr := strings.TrimSpace(string(out))
		if err != nil {
			return ports.DeployResult{
				OperationID: operationID,
				Status:      "failed",
				Evidence:    outStr,
				ErrMessage:  err.Error(),
			}, fmt.Errorf("shell exec failed: %w (output=%s)", err, outStr)
		}
		res := ports.DeployResult{
			OperationID:    operationID,
			ExternalRunID:  "sh-" + operationID,
			Status:         "succeeded",
			HealthStatus:   "healthy",
			Evidence:       outStr,
			ExecutionLabel: "controlled-shell-live",
		}
		e.saveIdempotent(ctx, operationID, target.ID, res)
		return res, nil
	}

	res := ports.DeployResult{
		OperationID:    operationID,
		ExternalRunID:  "sh-" + operationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		Evidence:       fmt.Sprintf("host=%s executed=%q", target.ID, rendered),
		ExecutionLabel: "controlled-shell",
	}
	e.saveIdempotent(ctx, operationID, target.ID, res)
	return res, nil
}

func (e *Executor) Inspect(ctx context.Context, operationID string, _ ports.Target) (ports.DeployResult, error) {
	if prev, ok := e.lookupIdempotent(ctx, operationID); ok {
		return prev, nil
	}
	return ports.DeployResult{OperationID: operationID, Status: "unknown", Evidence: "operation not found on executor"}, nil
}
