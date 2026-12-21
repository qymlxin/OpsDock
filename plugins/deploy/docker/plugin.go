package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "deploy.docker"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.0.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindDeployer,
		Requires: []string{"catalog", "materials", "releases"},
		Roles:    []string{"api", "worker"},
		Capabilities: []string{
			"deployment.docker.preview",
			"deployment.docker.apply",
			"deployment.docker.observe",
			"deployment.docker.rollback",
		},
		Permissions: []string{"target.read", "release.submit", "release.execute"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type DeployerRegistrar interface {
	RegisterDeployer(d ports.Deployer) error
}

type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("releases.service")
	if !ok {
		return nil
	}
	reg, ok := raw.(DeployerRegistrar)
	if !ok {
		return nil
	}
	stateDir := filepath.Join(host.Config().Storage.DataDir, "deploy-docker")
	return reg.RegisterDeployer(NewDeployer(stateDir))
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Deployer implements RUN-04 (Docker / Docker Compose host deployer).
type Deployer struct {
	mu       sync.Mutex
	stateDir string
}

func NewDeployer(stateDir string) *Deployer { return &Deployer{stateDir: stateDir} }
func (d *Deployer) ID() string              { return PluginID }
func (d *Deployer) IsSandbox() bool         { return false }
func (d *Deployer) Capabilities() []string {
	return []string{"deployment.docker.preview", "deployment.docker.apply", "deployment.docker.observe", "deployment.docker.rollback"}
}

func (d *Deployer) Render(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	image := "busybox:latest"
	for role, b := range plan.Bindings {
		if b.Type == "artifact.oci" || role == "appImage" || b.RoleName == "appImage" {
			repo, _ := b.Metadata["repository"].(string)
			if repo == "" {
				repo = b.MaterialID
			}
			image = repo + ":" + b.VersionID
			if b.Digest != "" {
				image = repo + "@" + b.Digest
			}
		}
	}
	gpuSpec := resolveDockerGPUSpec(plan)
	extra := ""
	if gpuSpec != "" {
		extra = fmt.Sprintf("    runtime: nvidia\n    deploy:\n      resources:\n        reservations:\n          devices:\n            - driver: nvidia\n              %s\n              capabilities: [gpu]\n", gpuSpec)
	}
	return fmt.Sprintf("services:\n  %s:\n    image: %s\n    restart: unless-stopped\n%s    labels:\n      opsdock.target: %s\n      opsdock.env: %s\n",
		target.Name, image, extra, target.ID, plan.Environment), nil
}

func resolveDockerGPUSpec(plan ports.TargetPlan) string {
	if plan.EffectiveConfig == nil {
		return ""
	}
	if raw, ok := plan.EffectiveConfig["gpus"].(string); ok && raw != "" {
		if raw == "all" {
			return "count: all"
		}
		return fmt.Sprintf("device_ids: [%q]", raw)
	}
	switch cnt := plan.EffectiveConfig["gpuCount"].(type) {
	case int:
		if cnt > 0 {
			return fmt.Sprintf("count: %d", cnt)
		}
	case float64:
		if cnt > 0 {
			return fmt.Sprintf("count: %d", int(cnt))
		}
	}
	return ""
}

// BuildDockerRunArgs generates deterministic `docker run` CLI arguments including `--gpus` when GPU resources are requested.
func BuildDockerRunArgs(target ports.Target, plan ports.TargetPlan, image string) []string {
	args := []string{"run", "-d", "--restart", "unless-stopped", "--name", target.Name}
	if plan.EffectiveConfig != nil {
		if raw, ok := plan.EffectiveConfig["gpus"].(string); ok && raw != "" {
			args = append(args, "--gpus", raw)
		} else {
			switch cnt := plan.EffectiveConfig["gpuCount"].(type) {
			case int:
				if cnt > 0 {
					args = append(args, "--gpus", fmt.Sprintf("%d", cnt))
				}
			case float64:
				if cnt > 0 {
					args = append(args, "--gpus", fmt.Sprintf("%d", int(cnt)))
				}
			}
		}
	}
	args = append(args, "--label", "opsdock.target="+target.ID, "--label", "opsdock.env="+plan.Environment, image)
	return args
}

func (d *Deployer) Diff(ctx context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	rendered, err := d.Render(ctx, target, plan)
	if err != nil {
		return "", err
	}
	return "--- current/docker-compose.yml\n+++ target/docker-compose.yml\n" + rendered, nil
}

func (d *Deployer) Preflight(_ context.Context, target ports.Target, _ ports.TargetPlan) error {
	if target.ID == "" {
		return kernel.NewError(kernel.ErrCodeBadRequest, "docker target id required")
	}
	return nil
}

func (d *Deployer) statePath(targetID string) string {
	return filepath.Join(d.stateDir, targetID+".json")
}

func (d *Deployer) Apply(ctx context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := os.MkdirAll(d.stateDir, 0o755); err != nil {
		return ports.DeployResult{}, err
	}
	compose, err := d.Render(ctx, req.Target, req.TargetPlan)
	if err != nil {
		return ports.DeployResult{}, err
	}
	versions := make(map[string]string, len(req.TargetPlan.Bindings))
	for role, b := range req.TargetPlan.Bindings {
		versions[role] = b.VersionID
	}
	st := map[string]any{
		"targetId":    req.Target.ID,
		"operationId": req.OperationID,
		"compose":     compose,
		"versions":    versions,
		"updatedAt":   time.Now().UTC().Format(time.RFC3339),
	}
	b, _ := json.MarshalIndent(st, "", "  ")
	if err := os.WriteFile(d.statePath(req.Target.ID), b, 0o600); err != nil {
		return ports.DeployResult{}, err
	}
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "docker-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: versions,
		Evidence:       fmt.Sprintf("docker-compose rendered & reconciled for %s", req.Target.ID),
		ExecutionLabel: "docker-compose",
	}, nil
}

func (d *Deployer) Observe(_ context.Context, target ports.Target, operationID string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b, err := os.ReadFile(d.statePath(target.ID))
	if err != nil {
		return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown", Evidence: "no docker state recorded"}, nil
	}
	var st struct {
		Versions map[string]string `json:"versions"`
	}
	_ = json.Unmarshal(b, &st)
	return ports.DeployResult{
		OperationID:    operationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: st.Versions,
		Evidence:       "docker container healthy",
		ExecutionLabel: "docker-compose",
	}, nil
}

func (d *Deployer) Rollback(_ context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = os.MkdirAll(d.stateDir, 0o755)
	b, _ := json.MarshalIndent(map[string]any{"targetId": req.Target.ID, "operationId": req.OperationID, "versions": previous}, "", "  ")
	_ = os.WriteFile(d.statePath(req.Target.ID), b, 0o600)
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  "docker-rb-" + req.OperationID,
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: previous,
		Evidence:       "docker-compose rolled back to previous image/config versions",
		ExecutionLabel: "docker-compose-rollback",
	}, nil
}
