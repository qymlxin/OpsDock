package kubernetes

import (
	"context"
	"fmt"
	"io"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "deploy.kubernetes"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

// Descriptor matches docs/opsdock-handoff/examples/deploy-kubernetes.plugin.yaml.
func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.0.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindDeployer,
		Requires: []string{"catalog", "materials", "templates", "releases", "artifact.oci", "config.yaml", "template.kubernetes"},
		Consumes: []kernel.ConsumedMaterial{
			{Name: "app", Types: []string{"artifact.oci"}, Required: true},
			{Name: "config", Types: []string{"config.yaml"}, Required: false, Multiple: true},
			{Name: "runtime", Types: []string{"template.kubernetes"}, Required: true},
		},
		Roles: []string{"api", "worker"},
		Capabilities: []string{
			"deployment.kubernetes.preview",
			"deployment.kubernetes.apply",
			"deployment.kubernetes.observe",
		},
		Permissions: []string{"target.read", "release.submit", "release.execute"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "service.tabs", Component: "workload-list", Requires: "deployment.kubernetes.observe"},
			},
		},
	}
}

func (f *Factory) ValidateConfig(_ map[string]any) error { return nil }

func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type plugin struct {
	settings map[string]any
}

type DeployerRegistrar interface {
	RegisterDeployer(d ports.Deployer) error
}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("releases.service")
	if !ok {
		return nil
	}
	reg, ok := raw.(DeployerRegistrar)
	if !ok {
		return nil
	}
	// Do NOT open kubeconfig or connect during Register when settings are absent; lazy init keeps disabled/unconfigured safe.
	var d *Deployer
	if hostURL, ok := p.settings["host"].(string); ok && hostURL != "" {
		tok, _ := p.settings["token"].(string)
		d, _ = NewDeployerFromHost(hostURL, tok)
	} else if kc, ok := p.settings["kubeconfig"].(string); ok && kc != "" {
		d, _ = NewDeployerFromKubeconfig(kc)
	} else {
		d = &Deployer{}
	}
	return reg.RegisterDeployer(d)
}

func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Deployer implements ports.Deployer backed strictly by k8s.io/client-go (isolated inside plugins/deploy/kubernetes).
type Deployer struct {
	client kubernetes.Interface
}

func NewDeployerFromHost(host, bearerToken string) (*Deployer, error) {
	cfg := &rest.Config{
		Host:        host,
		BearerToken: bearerToken,
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Deployer{client: cs}, nil
}

func NewDeployerFromKubeconfig(path string) (*Deployer, error) {
	cfg, err := clientcmd.BuildConfigFromFlags("", path)
	if err != nil {
		return nil, err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Deployer{client: cs}, nil
}

func (d *Deployer) ID() string { return PluginID }
func (d *Deployer) Capabilities() []string {
	return []string{"deployment.kubernetes.preview", "deployment.kubernetes.apply", "deployment.kubernetes.observe"}
}
func (d *Deployer) IsSandbox() bool { return false }

func pinnedImageRef(tp ports.TargetPlan) (string, error) {
	app, ok := tp.Bindings["app"]
	if !ok {
		return "", kernel.NewError(kernel.ErrCodeSchemaInvalid, "missing required app binding")
	}
	repo, _ := app.Metadata["repository"].(string)
	if repo == "" {
		repo = app.MaterialID
	}
	if !strings.HasPrefix(app.Digest, "sha256:") {
		return "", kernel.NewError(kernel.ErrCodeVersionConflict, "deployment requires immutable sha256 digest")
	}
	return fmt.Sprintf("%s@%s", repo, app.Digest), nil
}

func buildDeployment(target ports.Target, tp ports.TargetPlan) (*appsv1.Deployment, error) {
	img, err := pinnedImageRef(tp)
	if err != nil {
		return nil, err
	}
	ns := tp.Namespace
	if ns == "" {
		ns = target.Namespace
	}
	if ns == "" {
		ns = "default"
	}
	name := target.Name
	if name == "" {
		name = target.ID
	}
	var replicas int32 = 2
	if r, ok := tp.EffectiveConfig["replicas"].(float64); ok && r >= 1 {
		replicas = int32(r)
	}
	return &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels:    map[string]string{"app.kubernetes.io/name": name, "opsdock.io/target": target.ID},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": name}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app.kubernetes.io/name": name}},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{Name: "app", Image: img},
					},
				},
			},
		},
	}, nil
}

func (d *Deployer) Render(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	img, err := pinnedImageRef(plan)
	if err != nil {
		return "", err
	}
	ns := plan.Namespace
	if ns == "" {
		ns = target.Namespace
	}
	return fmt.Sprintf("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: %s\n  namespace: %s\nspec:\n  template:\n    spec:\n      containers:\n      - name: app\n        image: %s\n", target.Name, ns, img), nil
}

func (d *Deployer) Diff(ctx context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	return d.Render(ctx, target, plan)
}

// Preflight runs Kubernetes server-side dry-run (dryRun=All). Failing dry-run writes ZERO resources (RUN-01).
func (d *Deployer) Preflight(ctx context.Context, target ports.Target, plan ports.TargetPlan) error {
	if d.client == nil {
		return kernel.NewError(kernel.ErrCodeUnavailable, "kubernetes client not configured")
	}
	dep, err := buildDeployment(target, plan)
	if err != nil {
		return err
	}
	_, err = d.client.AppsV1().Deployments(dep.Namespace).Update(ctx, dep, metav1.UpdateOptions{
		DryRun: []string{metav1.DryRunAll},
	})
	if apierrors.IsNotFound(err) {
		_, err = d.client.AppsV1().Deployments(dep.Namespace).Create(ctx, dep, metav1.CreateOptions{
			DryRun: []string{metav1.DryRunAll},
		})
	}
	if err != nil {
		return kernel.WrapError(kernel.ErrCodeIncompatibleTarget, "kubernetes server-side dry-run failed", err)
	}
	return nil
}

// Apply creates or updates the Deployment pinned strictly to the immutable image digest (CI-03 / RUN-01).
func (d *Deployer) Apply(ctx context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	if d.client == nil {
		return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeUnavailable, "kubernetes client not configured")
	}
	dep, err := buildDeployment(req.Target, req.TargetPlan)
	if err != nil {
		return ports.DeployResult{}, err
	}
	updated, err := d.client.AppsV1().Deployments(dep.Namespace).Update(ctx, dep, metav1.UpdateOptions{})
	if apierrors.IsNotFound(err) {
		updated, err = d.client.AppsV1().Deployments(dep.Namespace).Create(ctx, dep, metav1.CreateOptions{})
	}
	if err != nil {
		return ports.DeployResult{
			OperationID: req.OperationID,
			Status:      "failed",
			ErrMessage:  err.Error(),
		}, err
	}
	actual := map[string]string{}
	for rk, eb := range req.TargetPlan.Bindings {
		actual[rk] = eb.VersionID
	}
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  fmt.Sprintf("k8s:%s/%s", updated.Namespace, updated.Name),
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: actual,
		Evidence:       fmt.Sprintf("applied Deployment %s/%s via client-go", updated.Namespace, updated.Name),
	}, nil
}

// Observe inspects Deployment readiness, Pods, Events, and pod logs (RUN-02).
func (d *Deployer) Observe(ctx context.Context, target ports.Target, operationID string) (ports.DeployResult, error) {
	if d.client == nil {
		return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown"}, nil
	}
	ns := target.Namespace
	if ns == "" {
		ns = "default"
	}
	dep, err := d.client.AppsV1().Deployments(ns).Get(ctx, target.Name, metav1.GetOptions{})
	if err != nil {
		return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown", ErrMessage: err.Error()}, err
	}
	pods, _ := d.client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	evts, _ := d.client.CoreV1().Events(ns).List(ctx, metav1.ListOptions{})
	logSnippet := ""
	if pods != nil && len(pods.Items) > 0 {
		rc, lerr := d.client.CoreV1().Pods(ns).GetLogs(pods.Items[0].Name, &corev1.PodLogOptions{}).Stream(ctx)
		if lerr == nil {
			b, _ := io.ReadAll(io.LimitReader(rc, 512))
			_ = rc.Close()
			logSnippet = strings.TrimSpace(string(b))
		}
	}
	health := "healthy"
	if dep.Status.ReadyReplicas < dep.Status.Replicas {
		health = "unhealthy"
	}
	podCount := 0
	if pods != nil {
		podCount = len(pods.Items)
	}
	evtCount := 0
	if evts != nil {
		evtCount = len(evts.Items)
	}
	return ports.DeployResult{
		OperationID:  operationID,
		Status:       "succeeded",
		HealthStatus: health,
		Evidence:     fmt.Sprintf("deployment %s/%s ready=%d/%d pods=%d events=%d log=%q", ns, dep.Name, dep.Status.ReadyReplicas, dep.Status.Replicas, podCount, evtCount, logSnippet),
	}, nil
}

func (d *Deployer) Rollback(ctx context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	if d.client == nil {
		return ports.DeployResult{}, kernel.NewError(kernel.ErrCodeUnavailable, "kubernetes client not configured")
	}
	dep, err := buildDeployment(req.Target, req.TargetPlan)
	if err != nil {
		return ports.DeployResult{}, err
	}
	if _, err := d.client.AppsV1().Deployments(dep.Namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return ports.DeployResult{OperationID: req.OperationID, Status: "failed", ErrMessage: err.Error()}, err
	}
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  fmt.Sprintf("k8s-rb:%s/%s", dep.Namespace, dep.Name),
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: previous,
		Evidence:       fmt.Sprintf("rolled back Deployment %s/%s", dep.Namespace, dep.Name),
	}, nil
}
