package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "deploy.sandbox"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.0.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindDeployer,
		Requires: []string{"catalog", "materials", "templates", "releases"},
		Roles:    []string{"api", "worker"},
		Capabilities: []string{
			"deployment.sandbox.preview",
			"deployment.sandbox.apply",
			"deployment.sandbox.observe",
			"deployment.sandbox.rollback",
		},
		Permissions: []string{"target.read", "release.submit", "release.execute"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "service.tabs", Component: "sandbox-targets", Requires: "deployment.sandbox.observe"},
			},
		},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type DeployerRegistrar interface {
	RegisterDeployer(d ports.Deployer) error
}

type plugin struct {
	stateDir string
	metrics  *kernel.PluginMetrics
}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	p.stateDir = host.Config().Sandbox.StateDir
	if p.stateDir == "" {
		p.stateDir = filepath.Join(host.Config().Storage.DataDir, "sandbox")
	}
	p.metrics = host.Metrics(PluginID)
	raw, ok := host.LookupService("releases.service")
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "releases.service missing")
	}
	reg, ok := raw.(DeployerRegistrar)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "releases.service does not implement DeployerRegistrar")
	}
	return reg.RegisterDeployer(&deployer{stateDir: p.stateDir})
}

func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type targetState struct {
	TargetID       string            `json:"targetId"`
	Versions       map[string]string `json:"versions"`
	LastOpID       string            `json:"lastOpId"`
	Health         string            `json:"health"`
	ExecutionLabel string            `json:"executionLabel"`
	UpdatedAt      string            `json:"updatedAt"`
}

type opRecord struct {
	OperationID    string            `json:"operationId"`
	ReleaseID      string            `json:"releaseId"`
	TargetID       string            `json:"targetId"`
	Kind           string            `json:"kind"` // apply | rollback
	Status         string            `json:"status"`
	HealthStatus   string            `json:"healthStatus"`
	ActualVersions map[string]string `json:"actualVersions"`
	Timestamp      string            `json:"timestamp"`
}

type deployer struct {
	mu       sync.Mutex
	stateDir string
}

func (d *deployer) ID() string { return PluginID }
func (d *deployer) Capabilities() []string {
	return []string{"deployment.sandbox.preview", "deployment.sandbox.apply", "deployment.sandbox.observe", "deployment.sandbox.rollback"}
}
func (d *deployer) IsSandbox() bool { return true }

func (d *deployer) Render(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	b, err := json.MarshalIndent(map[string]any{
		"executionLabel": "演练 (sandbox)",
		"targetId":       target.ID,
		"environment":    plan.Environment,
		"bindings":       plan.Bindings,
		"config":         plan.EffectiveConfig,
	}, "", "  ")
	return string(b), err
}

func (d *deployer) Diff(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	roles := make([]string, 0, len(plan.Bindings))
	for rk := range plan.Bindings {
		roles = append(roles, rk)
	}
	sort.Strings(roles)
	var sb strings.Builder
	fmt.Fprintf(&sb, "[演练 (sandbox)] 目标 %s (rev=%d)\n", target.ID, plan.BindingRevision)
	for _, rk := range roles {
		eb := plan.Bindings[rk]
		prev := plan.BaselineBindings[rk]
		if prev == "" {
			prev = "(none)"
		}
		if prev == eb.VersionID {
			fmt.Fprintf(&sb, "  = %s (%s): %s\n", rk, eb.Type, eb.VersionID)
		} else {
			fmt.Fprintf(&sb, "  ~ %s (%s): %s -> %s [%s]\n", rk, eb.Type, prev, eb.VersionID, eb.Digest[:19])
		}
	}
	return sb.String(), nil
}

func (d *deployer) Preflight(_ context.Context, _ ports.Target, _ ports.TargetPlan) error {
	return nil
}

func (d *deployer) targetDir(targetID string) string {
	return filepath.Join(d.stateDir, targetID)
}

func (d *deployer) Apply(_ context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	tdir := d.targetDir(req.Target.ID)
	if err := os.MkdirAll(tdir, 0o700); err != nil {
		return ports.DeployResult{}, err
	}

	// Idempotent operation ledger check: if op already succeeded, return recorded result without double-applying.
	ops := d.readOps(tdir)
	for _, existing := range ops {
		if existing.OperationID == req.OperationID && existing.Status == "succeeded" {
			return ports.DeployResult{
				OperationID:    existing.OperationID,
				ExternalRunID:  "sbx-run-" + existing.OperationID,
				Status:         "succeeded",
				HealthStatus:   existing.HealthStatus,
				ActualVersions: existing.ActualVersions,
				Evidence:       fmt.Sprintf("reconciled existing sandbox op %s (演练)", existing.OperationID),
				ExecutionLabel: "演练 (sandbox)",
			}, nil
		}
	}

	desired := map[string]string{}
	for rk, eb := range req.TargetPlan.Bindings {
		desired[rk] = eb.VersionID
	}

	switch req.InjectFailure {
	case "missing_metrics":
		d.appendOp(tdir, opRecord{
			OperationID: req.OperationID, ReleaseID: req.ReleaseID, TargetID: req.Target.ID,
			Kind: "apply", Status: "paused", HealthStatus: "missing_metrics", ActualVersions: desired, Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		})
		return ports.DeployResult{
			OperationID: req.OperationID, ExternalRunID: "sbx-" + req.OperationID,
			Status: "paused", HealthStatus: "missing_metrics", ExecutionLabel: "演练 (sandbox)",
			ErrMessage: "metrics source missing; rollout paused per onMissingMetrics=pause (演练)",
		}, nil
	case "unknown":
		d.appendOp(tdir, opRecord{
			OperationID: req.OperationID, ReleaseID: req.ReleaseID, TargetID: req.Target.ID,
			Kind: "apply", Status: "unknown", HealthStatus: "unknown", Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		})
		return ports.DeployResult{
			OperationID: req.OperationID, ExternalRunID: "sbx-" + req.OperationID,
			Status: "unknown", HealthStatus: "unknown", ExecutionLabel: "演练 (sandbox)",
			ErrMessage: "non-idempotent external call timed out; result unknown (演练)",
		}, nil
	case "health":
		// Record applied versions so rollback restores baseline, then report unhealthy failure.
		d.writeState(tdir, targetState{
			TargetID: req.Target.ID, Versions: desired, LastOpID: req.OperationID,
			Health: "unhealthy", ExecutionLabel: "演练 (sandbox)", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		})
		d.appendOp(tdir, opRecord{
			OperationID: req.OperationID, ReleaseID: req.ReleaseID, TargetID: req.Target.ID,
			Kind: "apply", Status: "failed", HealthStatus: "unhealthy", ActualVersions: desired, Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		})
		return ports.DeployResult{
			OperationID: req.OperationID, ExternalRunID: "sbx-" + req.OperationID,
			Status: "failed", HealthStatus: "unhealthy", ActualVersions: desired, ExecutionLabel: "演练 (sandbox)",
			ErrMessage: "injected health probe failure (演练)",
		}, nil
	}

	d.writeState(tdir, targetState{
		TargetID: req.Target.ID, Versions: desired, LastOpID: req.OperationID,
		Health: "healthy", ExecutionLabel: "演练 (sandbox)", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	})
	d.appendOp(tdir, opRecord{
		OperationID: req.OperationID, ReleaseID: req.ReleaseID, TargetID: req.Target.ID,
		Kind: "apply", Status: "succeeded", HealthStatus: "healthy", ActualVersions: desired, Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	})
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "sbx-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: desired,
		Evidence:       fmt.Sprintf("sandbox state persisted at %s/state.json (演练)", tdir),
		ExecutionLabel: "演练 (sandbox)",
	}, nil
}

func (d *deployer) Observe(_ context.Context, target ports.Target, operationID string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	tdir := d.targetDir(target.ID)
	ops := d.readOps(tdir)
	for i := len(ops) - 1; i >= 0; i-- {
		if ops[i].OperationID == operationID {
			return ports.DeployResult{
				OperationID:    ops[i].OperationID,
				ExternalRunID:  "sbx-" + ops[i].OperationID,
				Status:         ops[i].Status,
				HealthStatus:   ops[i].HealthStatus,
				ActualVersions: ops[i].ActualVersions,
				Evidence:       fmt.Sprintf("observed sandbox op %s status=%s (演练)", ops[i].OperationID, ops[i].Status),
				ExecutionLabel: "演练 (sandbox)",
			}, nil
		}
	}
	return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown", ExecutionLabel: "演练 (sandbox)"}, nil
}

func (d *deployer) Rollback(_ context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	tdir := d.targetDir(req.Target.ID)
	if err := os.MkdirAll(tdir, 0o700); err != nil {
		return ports.DeployResult{}, err
	}
	d.writeState(tdir, targetState{
		TargetID: req.Target.ID, Versions: previous, LastOpID: req.OperationID,
		Health: "healthy", ExecutionLabel: "演练 (sandbox)", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	})
	d.appendOp(tdir, opRecord{
		OperationID: req.OperationID, ReleaseID: req.ReleaseID, TargetID: req.Target.ID,
		Kind: "rollback", Status: "succeeded", HealthStatus: "healthy", ActualVersions: previous, Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	})
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "sbx-rb-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: previous,
		Evidence:       fmt.Sprintf("sandbox target %s rolled back and verified healthy (演练)", req.Target.ID),
		ExecutionLabel: "演练 (sandbox)",
	}, nil
}

func (d *deployer) writeState(tdir string, st targetState) {
	b, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(tdir, "state.json"), b, 0o600)
}

func (d *deployer) readOps(tdir string) []opRecord {
	data, err := os.ReadFile(filepath.Join(tdir, "ops.json"))
	if err != nil {
		return nil
	}
	var ops []opRecord
	_ = json.Unmarshal(data, &ops)
	return ops
}

func (d *deployer) appendOp(tdir string, rec opRecord) {
	ops := d.readOps(tdir)
	ops = append(ops, rec)
	b, _ := json.MarshalIndent(ops, "", "  ")
	_ = os.WriteFile(filepath.Join(tdir, "ops.json"), b, 0o600)
}
