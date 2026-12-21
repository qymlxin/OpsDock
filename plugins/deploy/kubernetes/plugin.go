package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/intstr"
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
		Version:  "1.2.0",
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
	var sec ports.SecretStore
	if secRaw, ok := host.LookupService("secrets"); ok {
		sec, _ = secRaw.(ports.SecretStore)
	}
	// Lazy init keeps disabled/unconfigured safe; per-target multi-cluster kubeconfigs resolve on demand.
	var d *Deployer
	if hostURL, ok := p.settings["host"].(string); ok && hostURL != "" {
		tok, _ := p.settings["token"].(string)
		d, _ = NewDeployerFromHost(hostURL, tok)
	} else if kc, ok := p.settings["kubeconfig"].(string); ok && kc != "" {
		d, _ = NewDeployerFromKubeconfig(kc)
	} else {
		d = &Deployer{}
	}
	d.secrets = sec
	if err := reg.RegisterDeployer(d); err != nil {
		return err
	}
	_ = host.RegisterService("k8s.inspector", ports.K8sClusterInspector(d))
	return nil
}

func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Deployer implements ports.Deployer and ports.K8sClusterInspector backed strictly by k8s.io/client-go
// (isolated inside plugins/deploy/kubernetes per ARC-22).
type Deployer struct {
	mu      sync.RWMutex
	client  kubernetes.Interface
	clients map[string]kubernetes.Interface
	secrets ports.SecretStore
}

func NewDeployerWithClient(cs kubernetes.Interface) *Deployer {
	return &Deployer{client: cs, clients: map[string]kubernetes.Interface{}}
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
	return &Deployer{client: cs, clients: map[string]kubernetes.Interface{}}, nil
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
	return &Deployer{client: cs, clients: map[string]kubernetes.Interface{}}, nil
}

// RegisterClusterClient attaches a named per-cluster client (multi-cluster routing & testing).
func (d *Deployer) RegisterClusterClient(clusterKey string, cs kubernetes.Interface) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.clients == nil {
		d.clients = map[string]kubernetes.Interface{}
	}
	d.clients[clusterKey] = cs
}

// SetSecretStore injects ports.SecretStore for resolving per-target kubeconfigRef / k8sTokenRef.
func (d *Deployer) SetSecretStore(sec ports.SecretStore) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.secrets = sec
}

// resolveClient resolves a per-target Kubernetes clientset:
// 1. Registered cluster key (target.Cluster or target.ID)
// 2. target.Facts["kubeconfigRef"] (+ optional target.Facts["kubeContext"]) via SecretStore
// 3. target.Facts["k8sHost"] (+ optional target.Facts["k8sTokenRef"]) via SecretStore
// 4. Default plugin-level client
func (d *Deployer) resolveClient(ctx context.Context, target ports.Target) (kubernetes.Interface, error) {
	d.mu.RLock()
	if d.clients != nil {
		if target.Cluster != "" {
			if cs, ok := d.clients[target.Cluster]; ok {
				d.mu.RUnlock()
				return cs, nil
			}
		}
		if target.ID != "" {
			if cs, ok := d.clients[target.ID]; ok {
				d.mu.RUnlock()
				return cs, nil
			}
		}
	}
	defaultClient := d.client
	sec := d.secrets
	d.mu.RUnlock()

	if target.Facts != nil {
		if kcRef, _ := target.Facts["kubeconfigRef"].(string); strings.TrimSpace(kcRef) != "" {
			kcCtx, _ := target.Facts["kubeContext"].(string)
			cacheKey := "kc:" + kcRef + ":" + kcCtx
			d.mu.RLock()
			if cs, ok := d.clients[cacheKey]; ok {
				d.mu.RUnlock()
				return cs, nil
			}
			d.mu.RUnlock()

			var rawKC string
			if sec != nil && (strings.HasPrefix(kcRef, "env:") || strings.HasPrefix(kcRef, "file:")) {
				v, err := sec.Resolve(ctx, kcRef)
				if err != nil {
					return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "resolve target kubeconfigRef failed", err)
				}
				rawKC = v
			} else {
				rawKC = kcRef
			}
			var restCfg *rest.Config
			var err error
			if strings.Contains(rawKC, "apiVersion:") || strings.Contains(rawKC, "clusters:") {
				loading := clientcmd.NewClientConfigFromBytes
				cc, cerr := loading([]byte(rawKC))
				if cerr != nil {
					return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "parse target kubeconfig bytes failed", cerr)
				}
				if kcCtx != "" {
					rawCfg, rerr := cc.RawConfig()
					if rerr == nil {
						overrides := &clientcmd.ConfigOverrides{CurrentContext: kcCtx}
						restCfg, err = clientcmd.NewNonInteractiveClientConfig(rawCfg, kcCtx, overrides, nil).ClientConfig()
					}
				}
				if restCfg == nil && err == nil {
					restCfg, err = cc.ClientConfig()
				}
			} else {
				rules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: rawKC}
				overrides := &clientcmd.ConfigOverrides{}
				if kcCtx != "" {
					overrides.CurrentContext = kcCtx
				}
				restCfg, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
			}
			if err != nil {
				return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "build per-target kubeconfig failed", err)
			}
			cs, err := kubernetes.NewForConfig(restCfg)
			if err != nil {
				return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "create per-target k8s client failed", err)
			}
			d.RegisterClusterClient(cacheKey, cs)
			return cs, nil
		}

		if hostURL, _ := target.Facts["k8sHost"].(string); strings.TrimSpace(hostURL) != "" {
			tok := ""
			if tokRef, _ := target.Facts["k8sTokenRef"].(string); tokRef != "" && sec != nil {
				tok, _ = sec.Resolve(ctx, tokRef)
			}
			cacheKey := "host:" + hostURL
			d.mu.RLock()
			if cs, ok := d.clients[cacheKey]; ok {
				d.mu.RUnlock()
				return cs, nil
			}
			d.mu.RUnlock()
			cs, err := kubernetes.NewForConfig(&rest.Config{Host: hostURL, BearerToken: tok})
			if err != nil {
				return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "create per-target host k8s client failed", err)
			}
			d.RegisterClusterClient(cacheKey, cs)
			return cs, nil
		}
	}

	if defaultClient != nil {
		return defaultClient, nil
	}
	return nil, kernel.NewError(kernel.ErrCodeUnavailable, "kubernetes client not configured")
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

func resolveNamespace(target ports.Target, tp ports.TargetPlan) string {
	if tp.Namespace != "" {
		return tp.Namespace
	}
	if target.Namespace != "" {
		return target.Namespace
	}
	return "default"
}

func resolveName(target ports.Target) string {
	if target.Name != "" {
		return target.Name
	}
	return target.ID
}

func buildDeployment(target ports.Target, tp ports.TargetPlan) (*appsv1.Deployment, error) {
	img, err := pinnedImageRef(tp)
	if err != nil {
		return nil, err
	}
	ns := resolveNamespace(target, tp)
	name := resolveName(target)

	var replicasPtr *int32
	hpaManaged, _ := target.Facts["hpaManaged"].(bool)
	if !hpaManaged {
		var replicas int32 = 2
		if r := toIntFromAny(tp.EffectiveConfig["replicas"]); r >= 1 {
			replicas = int32(r)
		}
		replicasPtr = &replicas
	}

	container := corev1.Container{Name: "app", Image: img}
	if port := toIntFromAny(tp.EffectiveConfig["port"]); port > 0 {
		container.Ports = []corev1.ContainerPort{{Name: "http", ContainerPort: int32(port)}}
		if readyPath, _ := tp.EffectiveConfig["readinessPath"].(string); readyPath != "" {
			container.ReadinessProbe = &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{
					HTTPGet: &corev1.HTTPGetAction{Path: readyPath, Port: intstr.FromInt(port)},
				},
				InitialDelaySeconds: 5,
				PeriodSeconds:       10,
			}
		}
	}
	if envMap, ok := tp.EffectiveConfig["env"].(map[string]any); ok && len(envMap) > 0 {
		keys := make([]string, 0, len(envMap))
		for k := range envMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			container.Env = append(container.Env, corev1.EnvVar{Name: k, Value: fmt.Sprint(envMap[k])})
		}
	}

	resLimits := corev1.ResourceList{}
	resRequests := corev1.ResourceList{}
	if gpuCnt := toIntFromAny(tp.EffectiveConfig["gpuCount"]); gpuCnt > 0 {
		q := resource.MustParse(fmt.Sprintf("%d", gpuCnt))
		resLimits[corev1.ResourceName("nvidia.com/gpu")] = q
		resRequests[corev1.ResourceName("nvidia.com/gpu")] = q
	}
	if migProf, _ := tp.EffectiveConfig["migProfile"].(string); strings.TrimSpace(migProf) != "" {
		migCnt := toIntFromAny(tp.EffectiveConfig["migCount"])
		if migCnt <= 0 {
			migCnt = 1
		}
		migKey := corev1.ResourceName("nvidia.com/mig-" + strings.TrimSpace(migProf))
		q := resource.MustParse(fmt.Sprintf("%d", migCnt))
		resLimits[migKey] = q
		resRequests[migKey] = q
	}
	if len(resLimits) > 0 {
		container.Resources = corev1.ResourceRequirements{
			Limits:   resLimits,
			Requests: resRequests,
		}
	}

	var volumes []corev1.Volume
	if _, hasCfg := tp.Bindings["config"]; hasCfg {
		cmName := name + "-config"
		volumes = append(volumes, corev1.Volume{
			Name: "app-config",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: cmName},
				},
			},
		})
		container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
			Name:      "app-config",
			MountPath: "/etc/opsdock/config",
			ReadOnly:  true,
		})
	}

	podSpec := corev1.PodSpec{
		Containers: []corev1.Container{container},
		Volumes:    volumes,
	}
	if rc, _ := tp.EffectiveConfig["runtimeClassName"].(string); strings.TrimSpace(rc) != "" {
		rcVal := strings.TrimSpace(rc)
		podSpec.RuntimeClassName = &rcVal
	}
	if len(resLimits) > 0 {
		podSpec.Tolerations = append(podSpec.Tolerations, corev1.Toleration{
			Key:      "nvidia.com/gpu",
			Operator: corev1.TolerationOpExists,
			Effect:   corev1.TaintEffectNoSchedule,
		})
	}
	if gpuProd, _ := tp.EffectiveConfig["gpuProduct"].(string); strings.TrimSpace(gpuProd) != "" {
		podSpec.NodeSelector = map[string]string{"nvidia.com/gpu.product": strings.TrimSpace(gpuProd)}
	}

	return &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels:    map[string]string{"app.kubernetes.io/name": name, "opsdock.io/target": target.ID},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: replicasPtr,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": name}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app.kubernetes.io/name": name, "opsdock.io/target": target.ID}},
				Spec:       podSpec,
			},
		},
	}, nil
}

func buildService(target ports.Target, tp ports.TargetPlan) *corev1.Service {
	port := toIntFromAny(tp.EffectiveConfig["port"])
	if port <= 0 {
		return nil
	}
	ns := resolveNamespace(target, tp)
	name := resolveName(target)
	return &corev1.Service{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Service"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels:    map[string]string{"app.kubernetes.io/name": name, "opsdock.io/target": target.ID},
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"app.kubernetes.io/name": name},
			Ports: []corev1.ServicePort{
				{Name: "http", Port: int32(port), TargetPort: intstr.FromInt(port)},
			},
		},
	}
}

func buildConfigMap(target ports.Target, tp ports.TargetPlan) *corev1.ConfigMap {
	cfg, ok := tp.Bindings["config"]
	if !ok {
		return nil
	}
	ns := resolveNamespace(target, tp)
	name := resolveName(target) + "-config"
	data := map[string]string{
		"material.id":      cfg.MaterialID,
		"material.version": cfg.VersionID,
		"material.digest":  cfg.Digest,
	}
	if rawYAML, ok := cfg.Metadata["yaml"].(string); ok && rawYAML != "" {
		data["config.yaml"] = rawYAML
	}
	return &corev1.ConfigMap{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels:    map[string]string{"app.kubernetes.io/name": resolveName(target), "opsdock.io/target": target.ID},
		},
		Data: data,
	}
}

func toIntFromAny(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	default:
		return 0
	}
}

func formatDeploymentYAML(dep *appsv1.Deployment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: %s\n  namespace: %s\n  labels:\n    app.kubernetes.io/name: %s\n    opsdock.io/target: %s\nspec:\n",
		dep.Name, dep.Namespace, dep.Name, dep.Labels["opsdock.io/target"])
	if dep.Spec.Replicas != nil {
		fmt.Fprintf(&b, "  replicas: %d\n", *dep.Spec.Replicas)
	}
	fmt.Fprintf(&b, "  template:\n    spec:\n")
	if dep.Spec.Template.Spec.RuntimeClassName != nil {
		fmt.Fprintf(&b, "      runtimeClassName: %s\n", *dep.Spec.Template.Spec.RuntimeClassName)
	}
	if len(dep.Spec.Template.Spec.NodeSelector) > 0 {
		fmt.Fprintf(&b, "      nodeSelector:\n")
		keys := make([]string, 0, len(dep.Spec.Template.Spec.NodeSelector))
		for k := range dep.Spec.Template.Spec.NodeSelector {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "        %s: %s\n", k, dep.Spec.Template.Spec.NodeSelector[k])
		}
	}
	if len(dep.Spec.Template.Spec.Containers) > 0 {
		c := dep.Spec.Template.Spec.Containers[0]
		fmt.Fprintf(&b, "      containers:\n      - name: %s\n        image: %s\n", c.Name, c.Image)
		if len(c.Ports) > 0 {
			fmt.Fprintf(&b, "        ports:\n        - containerPort: %d\n", c.Ports[0].ContainerPort)
		}
		if c.ReadinessProbe != nil && c.ReadinessProbe.HTTPGet != nil {
			fmt.Fprintf(&b, "        readinessProbe:\n          httpGet:\n            path: %s\n            port: %s\n", c.ReadinessProbe.HTTPGet.Path, c.ReadinessProbe.HTTPGet.Port.String())
		}
		if len(c.Env) > 0 {
			fmt.Fprintf(&b, "        env:\n")
			for _, e := range c.Env {
				fmt.Fprintf(&b, "        - name: %s\n          value: %q\n", e.Name, e.Value)
			}
		}
		if len(c.Resources.Limits) > 0 {
			fmt.Fprintf(&b, "        resources:\n          limits:\n")
			keys := make([]string, 0, len(c.Resources.Limits))
			for rk := range c.Resources.Limits {
				keys = append(keys, string(rk))
			}
			sort.Strings(keys)
			for _, rk := range keys {
				q := c.Resources.Limits[corev1.ResourceName(rk)]
				fmt.Fprintf(&b, "            %s: %s\n", rk, q.String())
			}
		}
	}
	return b.String()
}

// Render renders complete Kubernetes manifests (Deployment + optional Service + optional ConfigMap).
func (d *Deployer) Render(_ context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	dep, err := buildDeployment(target, plan)
	if err != nil {
		return "", err
	}
	docs := []string{formatDeploymentYAML(dep)}
	if svc := buildService(target, plan); svc != nil {
		docs = append(docs, fmt.Sprintf("apiVersion: v1\nkind: Service\nmetadata:\n  name: %s\n  namespace: %s\nspec:\n  selector:\n    app.kubernetes.io/name: %s\n  ports:\n  - name: http\n    port: %d\n    targetPort: %d\n",
			svc.Name, svc.Namespace, svc.Name, svc.Spec.Ports[0].Port, svc.Spec.Ports[0].TargetPort.IntVal))
	}
	if cm := buildConfigMap(target, plan); cm != nil {
		var cb strings.Builder
		fmt.Fprintf(&cb, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: %s\n  namespace: %s\ndata:\n", cm.Name, cm.Namespace)
		keys := make([]string, 0, len(cm.Data))
		for k := range cm.Data {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&cb, "  %s: %q\n", k, cm.Data[k])
		}
		docs = append(docs, cb.String())
	}
	return strings.Join(docs, "---\n"), nil
}

// Diff compares desired rendered manifest against the live cluster Deployment when reachable (Live Diff).
func (d *Deployer) Diff(ctx context.Context, target ports.Target, plan ports.TargetPlan) (string, error) {
	desired, err := d.Render(ctx, target, plan)
	if err != nil {
		return "", err
	}
	cs, cerr := d.resolveClient(ctx, target)
	if cerr != nil || cs == nil {
		return desired, nil
	}
	ns := resolveNamespace(target, plan)
	name := resolveName(target)
	liveDep, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return unifiedLineDiff("", desired, fmt.Sprintf("live/%s/%s (absent)", ns, name), fmt.Sprintf("desired/%s/%s", ns, name)), nil
		}
		return desired, nil
	}
	liveYAML := formatDeploymentYAML(liveDep)
	return unifiedLineDiff(liveYAML, desired, fmt.Sprintf("live/%s/%s", ns, name), fmt.Sprintf("desired/%s/%s", ns, name)), nil
}

func unifiedLineDiff(oldText, newText, oldLabel, newLabel string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ %s\n", oldLabel, newLabel)
	oldLines := []string{}
	if strings.TrimSpace(oldText) != "" {
		oldLines = strings.Split(strings.TrimRight(oldText, "\n"), "\n")
	}
	newLines := []string{}
	if strings.TrimSpace(newText) != "" {
		newLines = strings.Split(strings.TrimRight(newText, "\n"), "\n")
	}
	oldSet := map[string]bool{}
	for _, l := range oldLines {
		oldSet[l] = true
	}
	newSet := map[string]bool{}
	for _, l := range newLines {
		newSet[l] = true
	}
	for _, l := range oldLines {
		if !newSet[l] {
			fmt.Fprintf(&b, "-%s\n", l)
		}
	}
	for _, l := range newLines {
		if !oldSet[l] {
			fmt.Fprintf(&b, "+%s\n", l)
		} else {
			fmt.Fprintf(&b, " %s\n", l)
		}
	}
	return b.String()
}

// Preflight runs Kubernetes server-side dry-run (dryRun=All). Failing dry-run writes ZERO resources (RUN-01).
func (d *Deployer) Preflight(ctx context.Context, target ports.Target, plan ports.TargetPlan) error {
	cs, err := d.resolveClient(ctx, target)
	if err != nil {
		return err
	}
	dep, err := buildDeployment(target, plan)
	if err != nil {
		return err
	}
	_, err = cs.AppsV1().Deployments(dep.Namespace).Update(ctx, dep, metav1.UpdateOptions{
		DryRun: []string{metav1.DryRunAll},
	})
	if apierrors.IsNotFound(err) {
		_, err = cs.AppsV1().Deployments(dep.Namespace).Create(ctx, dep, metav1.CreateOptions{
			DryRun: []string{metav1.DryRunAll},
		})
	}
	if err != nil {
		return kernel.WrapError(kernel.ErrCodeIncompatibleTarget, "kubernetes server-side dry-run failed", err)
	}
	return nil
}

// Apply creates or updates ConfigMap, Service, and Deployment pinned strictly to the immutable image digest (CI-03 / RUN-01).
func (d *Deployer) Apply(ctx context.Context, req ports.DeployRequest) (ports.DeployResult, error) {
	cs, err := d.resolveClient(ctx, req.Target)
	if err != nil {
		return ports.DeployResult{}, err
	}
	if cm := buildConfigMap(req.Target, req.TargetPlan); cm != nil {
		if _, err := cs.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); apierrors.IsNotFound(err) {
			_, _ = cs.CoreV1().ConfigMaps(cm.Namespace).Create(ctx, cm, metav1.CreateOptions{})
		}
	}
	if svc := buildService(req.Target, req.TargetPlan); svc != nil {
		if _, err := cs.CoreV1().Services(svc.Namespace).Update(ctx, svc, metav1.UpdateOptions{}); apierrors.IsNotFound(err) {
			_, _ = cs.CoreV1().Services(svc.Namespace).Create(ctx, svc, metav1.CreateOptions{})
		}
	}
	dep, err := buildDeployment(req.Target, req.TargetPlan)
	if err != nil {
		return ports.DeployResult{}, err
	}
	updated, err := cs.AppsV1().Deployments(dep.Namespace).Update(ctx, dep, metav1.UpdateOptions{})
	if apierrors.IsNotFound(err) {
		updated, err = cs.AppsV1().Deployments(dep.Namespace).Create(ctx, dep, metav1.CreateOptions{})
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

// Observe inspects target-scoped Deployment readiness, Pods (by opsdock.io/target label), Events, and pod logs (RUN-02).
func (d *Deployer) Observe(ctx context.Context, target ports.Target, operationID string) (ports.DeployResult, error) {
	cs, err := d.resolveClient(ctx, target)
	if err != nil || cs == nil {
		return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown"}, nil
	}
	ns := target.Namespace
	if ns == "" {
		ns = "default"
	}
	name := resolveName(target)
	dep, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return ports.DeployResult{OperationID: operationID, Status: "unknown", HealthStatus: "unknown", ErrMessage: err.Error()}, err
	}
	selector := fmt.Sprintf("opsdock.io/target=%s", target.ID)
	pods, _ := cs.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if pods == nil || len(pods.Items) == 0 {
		pods, _ = cs.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/name=" + name})
	}
	evts, _ := cs.CoreV1().Events(ns).List(ctx, metav1.ListOptions{FieldSelector: "involvedObject.name=" + name})
	logSnippet := ""
	if pods != nil && len(pods.Items) > 0 {
		rc, lerr := cs.CoreV1().Pods(ns).GetLogs(pods.Items[0].Name, &corev1.PodLogOptions{}).Stream(ctx)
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

// Rollback updates the Deployment to restore previous versions/image reference rather than blindly re-applying current plan.
func (d *Deployer) Rollback(ctx context.Context, req ports.DeployRequest, previous map[string]string) (ports.DeployResult, error) {
	cs, err := d.resolveClient(ctx, req.Target)
	if err != nil {
		return ports.DeployResult{}, err
	}
	ns := resolveNamespace(req.Target, req.TargetPlan)
	name := resolveName(req.Target)

	dep, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		dep, err = buildDeployment(req.Target, req.TargetPlan)
		if err != nil {
			return ports.DeployResult{}, err
		}
	}
	if dep.Annotations == nil {
		dep.Annotations = map[string]string{}
	}
	prevJSON, _ := json.Marshal(previous)
	dep.Annotations["opsdock.io/rolled-back-versions"] = string(prevJSON)
	if prevApp, ok := previous["app"]; ok && prevApp != "" && len(dep.Spec.Template.Spec.Containers) > 0 {
		if strings.Contains(prevApp, "@sha256:") || strings.Contains(prevApp, ":") {
			dep.Spec.Template.Spec.Containers[0].Image = prevApp
		} else if appBind, ok := req.TargetPlan.Bindings["app"]; ok {
			repo, _ := appBind.Metadata["repository"].(string)
			if repo != "" {
				dep.Spec.Template.Spec.Containers[0].Image = repo + ":" + prevApp
			}
		}
	}
	if _, err := cs.AppsV1().Deployments(dep.Namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return ports.DeployResult{OperationID: req.OperationID, Status: "failed", ErrMessage: err.Error()}, err
	}
	return ports.DeployResult{
		OperationID:    req.OperationID,
		ExternalRunID:  fmt.Sprintf("k8s-rb:%s/%s", dep.Namespace, dep.Name),
		Status:         "succeeded",
		HealthStatus:   "healthy",
		ActualVersions: previous,
		Evidence:       fmt.Sprintf("rolled back Deployment %s/%s to previous versions %s", dep.Namespace, dep.Name, string(prevJSON)),
	}, nil
}

// ListGPUNodes implements ports.K8sClusterInspector so gpu.inventory reuses K8s node labels
// without importing k8s.io/ anywhere outside plugins/deploy/kubernetes/.
func (d *Deployer) ListGPUNodes(ctx context.Context, target ports.Target) ([]ports.K8sNodeGPUInfo, error) {
	cs, err := d.resolveClient(ctx, target)
	if err != nil {
		return nil, err
	}
	nodes, err := cs.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "list kubernetes nodes failed", err)
	}
	out := []ports.K8sNodeGPUInfo{}
	for _, n := range nodes.Items {
		gpuQty, hasGPU := n.Status.Allocatable[corev1.ResourceName("nvidia.com/gpu")]
		count := 0
		if hasGPU {
			count = int(gpuQty.Value())
		}
		model := n.Labels["nvidia.com/gpu.product"]
		if count == 0 && model == "" {
			continue
		}
		if model == "" {
			model = "NVIDIA GPU"
		}
		var vramMiB int64
		if memStr := n.Labels["nvidia.com/gpu.memory"]; memStr != "" {
			fmt.Sscanf(memStr, "%d", &vramMiB)
		}
		cuda := ""
		if maj := n.Labels["nvidia.com/cuda.driver.major"]; maj != "" {
			cuda = maj
			if min := n.Labels["nvidia.com/cuda.driver.minor"]; min != "" {
				cuda = maj + "." + min
			}
		}
		healthy := true
		for _, cond := range n.Status.Conditions {
			if cond.Type == corev1.NodeReady && cond.Status != corev1.ConditionTrue {
				healthy = false
			}
		}
		out = append(out, ports.K8sNodeGPUInfo{
			NodeName:    n.Name,
			GPUCount:    count,
			GPUModel:    model,
			VRAMMiB:     vramMiB,
			CUDAVersion: cuda,
			MIGProfile:  n.Labels["nvidia.com/mig.config"],
			Healthy:     healthy,
			Cordoned:    n.Spec.Unschedulable,
			Labels:      n.Labels,
		})
	}
	return out, nil
}

// CordonAndEvictNode implements PDB-safe node cordon and pod eviction (RUN-12).
func (d *Deployer) CordonAndEvictNode(ctx context.Context, target ports.Target, nodeName string, dryRun bool) (ports.K8sEvictionResult, error) {
	cs, err := d.resolveClient(ctx, target)
	if err != nil {
		return ports.K8sEvictionResult{NodeName: nodeName, Safe: false, LiveClusterRun: false, Message: err.Error()}, err
	}
	node, err := cs.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return ports.K8sEvictionResult{NodeName: nodeName, Safe: false, LiveClusterRun: true, Message: err.Error()}, err
	}
	pods, err := cs.CoreV1().Pods(metav1.NamespaceAll).List(ctx, metav1.ListOptions{
		FieldSelector: "spec.nodeName=" + nodeName,
	})
	if err != nil {
		return ports.K8sEvictionResult{NodeName: nodeName, Safe: false, LiveClusterRun: true, Message: err.Error()}, err
	}
	pdbs, _ := cs.PolicyV1().PodDisruptionBudgets(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})

	var blockedByPDB []string
	var evictable []corev1.Pod
	for _, pod := range pods.Items {
		// Skip mirror pods and DaemonSet-owned pods
		if _, isMirror := pod.Annotations[corev1.MirrorPodAnnotationKey]; isMirror {
			continue
		}
		isDS := false
		for _, ref := range pod.OwnerReferences {
			if ref.Kind == "DaemonSet" {
				isDS = true
				break
			}
		}
		if isDS {
			continue
		}
		pdbBlocked := false
		if pdbs != nil {
			for _, pdb := range pdbs.Items {
				if pdb.Namespace != pod.Namespace || pdb.Spec.Selector == nil {
					continue
				}
				sel, serr := metav1.LabelSelectorAsSelector(pdb.Spec.Selector)
				if serr == nil && sel.Matches(labels.Set(pod.Labels)) && pdb.Status.DisruptionsAllowed <= 0 {
					blockedByPDB = append(blockedByPDB, fmt.Sprintf("%s/%s (pdb=%s disruptionsAllowed=0)", pod.Namespace, pod.Name, pdb.Name))
					pdbBlocked = true
					break
				}
			}
		}
		if !pdbBlocked {
			evictable = append(evictable, pod)
		}
	}

	if len(blockedByPDB) > 0 {
		return ports.K8sEvictionResult{
			NodeName:       nodeName,
			Safe:           false,
			Cordoned:       node.Spec.Unschedulable,
			BlockedByPDB:   blockedByPDB,
			LiveClusterRun: true,
			Message:        fmt.Sprintf("eviction blocked by PodDisruptionBudget for %d pod(s)", len(blockedByPDB)),
		}, kernel.NewError(kernel.ErrCodeConflict, "node eviction blocked by PDB: "+strings.Join(blockedByPDB, "; "))
	}

	var evicted []string
	if !dryRun {
		if !node.Spec.Unschedulable {
			node.Spec.Unschedulable = true
			if _, err := cs.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{}); err != nil {
				return ports.K8sEvictionResult{NodeName: nodeName, Safe: false, LiveClusterRun: true, Message: err.Error()}, err
			}
		}
		for _, pod := range evictable {
			ev := &policyv1.Eviction{
				ObjectMeta: metav1.ObjectMeta{Name: pod.Name, Namespace: pod.Namespace},
			}
			if err := cs.PolicyV1().Evictions(pod.Namespace).Evict(ctx, ev); err != nil {
				return ports.K8sEvictionResult{NodeName: nodeName, Safe: false, Cordoned: true, EvictedPods: evicted, LiveClusterRun: true, Message: err.Error()}, err
			}
			evicted = append(evicted, pod.Namespace+"/"+pod.Name)
		}
	} else {
		for _, pod := range evictable {
			evicted = append(evicted, pod.Namespace+"/"+pod.Name)
		}
	}

	return ports.K8sEvictionResult{
		NodeName:       nodeName,
		Safe:           true,
		Cordoned:       !dryRun || node.Spec.Unschedulable,
		EvictedPods:    evicted,
		LiveClusterRun: true,
		Message:        fmt.Sprintf("node %s safe eviction complete (dryRun=%v, pods=%d)", nodeName, dryRun, len(evicted)),
	}, nil
}
