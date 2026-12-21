package kubernetes

import (
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"example.com/opsdock/internal/ports"
)

func TestK8sDeployer_MultiCluster_LiveDiff_Rollback_Observe_And_GPUNodes(t *testing.T) {
	ctx := context.Background()
	csA := fake.NewSimpleClientset(&corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name: "gpu-worker-01",
			Labels: map[string]string{
				"nvidia.com/gpu.product":       "NVIDIA-H100-80GB-HBM3",
				"nvidia.com/gpu.memory":        "81920",
				"nvidia.com/cuda.driver.major": "12",
				"nvidia.com/cuda.driver.minor": "4",
				"nvidia.com/mig.config":        "all-3g.40gb",
			},
		},
		Status: corev1.NodeStatus{
			Allocatable: corev1.ResourceList{
				corev1.ResourceName("nvidia.com/gpu"): resource.MustParse("8"),
			},
			Capacity: corev1.ResourceList{
				corev1.ResourceName("nvidia.com/gpu"): resource.MustParse("8"),
			},
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
		},
	})
	csB := fake.NewSimpleClientset()

	d := NewDeployerWithClient(csA)
	d.RegisterClusterClient("cluster-a", csA)
	d.RegisterClusterClient("cluster-b", csB)

	targetA := ports.Target{ID: "t-a", Name: "vllm-gateway", Cluster: "cluster-a", Namespace: "ai-prod"}
	targetB := ports.Target{ID: "t-b", Name: "vllm-gateway", Cluster: "cluster-b", Namespace: "ai-prod"}

	digestV1 := "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	digestV2 := "sha256:2222222222222222222222222222222222222222222222222222222222222222"

	planV1 := ports.TargetPlan{
		TargetID:  targetA.ID,
		Namespace: "ai-prod",
		EffectiveConfig: map[string]any{
			"replicas":   2,
			"port":       8000,
			"gpuCount":   1,
			"migProfile": "3g.40gb",
		},
		Bindings: map[string]ports.EffectiveBinding{
			"app": {
				RoleName:   "app",
				Type:       "artifact.oci",
				MaterialID: "vllm-image",
				VersionID:  "ver-v1",
				Digest:     digestV1,
				Metadata:   map[string]any{"repository": "registry.local/vllm"},
			},
			"config": {
				RoleName:   "config",
				Type:       "config.yaml",
				MaterialID: "vllm-cfg",
				VersionID:  "cfg-v1",
				Digest:     "sha256:aaaa",
				Metadata:   map[string]any{"MODEL_NAME": "llama3"},
			},
		},
	}

	// 1. Render includes Deployment + Service + ConfigMap + nvidia.com/gpu + MIG.
	rendered, err := d.Render(ctx, targetA, planV1)
	if err != nil {
		t.Fatalf("Render v1 failed: %v", err)
	}
	for _, want := range []string{"kind: Deployment", "kind: Service", "kind: ConfigMap", "nvidia.com/gpu", "nvidia.com/mig-3g.40gb", "registry.local/vllm@" + digestV1} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered manifest to contain %q, got:\n%s", want, rendered)
		}
	}

	// 2. Apply v1 to cluster-a only -> cluster-b must stay empty.
	resV1, err := d.Apply(ctx, ports.DeployRequest{OperationID: "op-v1", Target: targetA, TargetPlan: planV1})
	if err != nil || resV1.Status != "succeeded" {
		t.Fatalf("Apply v1 failed: res=%+v err=%v", resV1, err)
	}
	if _, err := csA.AppsV1().Deployments("ai-prod").Get(ctx, "vllm-gateway", metav1.GetOptions{}); err != nil {
		t.Fatalf("expected deployment in cluster-a: %v", err)
	}
	if _, err := csA.CoreV1().Services("ai-prod").Get(ctx, "vllm-gateway", metav1.GetOptions{}); err != nil {
		t.Fatalf("expected service in cluster-a: %v", err)
	}
	if _, err := csA.CoreV1().ConfigMaps("ai-prod").Get(ctx, "vllm-gateway-config", metav1.GetOptions{}); err != nil {
		t.Fatalf("expected configmap in cluster-a: %v", err)
	}
	if listB, _ := csB.AppsV1().Deployments("ai-prod").List(ctx, metav1.ListOptions{}); len(listB.Items) != 0 {
		t.Fatalf("cluster-b should have 0 deployments, got %d", len(listB.Items))
	}

	// 3. Diff v2 against LIVE cluster-a state (not merely static template).
	planV2 := planV1
	planV2.EffectiveConfig = map[string]any{"replicas": 4, "port": 8000, "gpuCount": 2}
	planV2.Bindings = map[string]ports.EffectiveBinding{
		"app": {
			RoleName:   "app",
			Type:       "artifact.oci",
			MaterialID: "vllm-image",
			VersionID:  "ver-v2",
			Digest:     digestV2,
			Metadata:   map[string]any{"repository": "registry.local/vllm"},
		},
	}
	diffOut, err := d.Diff(ctx, targetA, planV2)
	if err != nil {
		t.Fatalf("Diff v2 failed: %v", err)
	}
	if !strings.Contains(diffOut, digestV1) || !strings.Contains(diffOut, digestV2) {
		t.Fatalf("expected live image diff v1->v2, got:\n%s", diffOut)
	}
	if !strings.Contains(diffOut, "-") || !strings.Contains(diffOut, "+") {
		t.Fatalf("expected unified diff markers (+/-), got:\n%s", diffOut)
	}

	// 4. Apply v2 then Rollback -> restores v1 pinned image on the Deployment.
	if _, err := d.Apply(ctx, ports.DeployRequest{OperationID: "op-v2", Target: targetA, TargetPlan: planV2}); err != nil {
		t.Fatalf("Apply v2 failed: %v", err)
	}
	rbRes, err := d.Rollback(ctx, ports.DeployRequest{OperationID: "op-rb", Target: targetA, TargetPlan: planV2}, map[string]string{
		"app": "registry.local/vllm@" + digestV1,
	})
	if err != nil || rbRes.Status != "succeeded" {
		t.Fatalf("Rollback failed: res=%+v err=%v", rbRes, err)
	}
	depAfterRB, err := csA.AppsV1().Deployments("ai-prod").Get(ctx, "vllm-gateway", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get deployment after rollback: %v", err)
	}
	if depAfterRB.Spec.Template.Spec.Containers[0].Image != "registry.local/vllm@"+digestV1 {
		t.Fatalf("expected rolled-back image v1, got %s", depAfterRB.Spec.Template.Spec.Containers[0].Image)
	}

	// 5. Label-scoped Observe checks deployment & matching pods.
	_, _ = csA.CoreV1().Pods("ai-prod").Create(ctx, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "vllm-gateway-pod-1",
			Namespace: "ai-prod",
			Labels:    map[string]string{"opsdock.io/target": targetA.ID},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}, metav1.CreateOptions{})
	obs, err := d.Observe(ctx, targetA, "op-obs")
	if err != nil {
		t.Fatalf("Observe failed: %v", err)
	}
	if !strings.Contains(obs.Evidence, "pods=1") {
		t.Fatalf("expected Observe evidence to include pods=1, got %+v", obs)
	}

	// 6. K8sClusterInspector ListGPUNodes extracts GPU inventory from node labels/allocatable.
	gpuNodes, err := d.ListGPUNodes(ctx, targetA)
	if err != nil {
		t.Fatalf("ListGPUNodes failed: %v", err)
	}
	if len(gpuNodes) != 1 || gpuNodes[0].GPUCount != 8 || gpuNodes[0].GPUModel != "NVIDIA-H100-80GB-HBM3" || gpuNodes[0].VRAMMiB != 81920 {
		t.Fatalf("unexpected GPU node info: %+v", gpuNodes)
	}

	// Apply to cluster-b verifies independent multi-cluster isolation.
	planB := planV1
	planB.TargetID = targetB.ID
	if _, err := d.Apply(ctx, ports.DeployRequest{OperationID: "op-b", Target: targetB, TargetPlan: planB}); err != nil {
		t.Fatalf("Apply cluster-b failed: %v", err)
	}
	if listB, _ := csB.AppsV1().Deployments("ai-prod").List(ctx, metav1.ListOptions{}); len(listB.Items) != 1 {
		t.Fatalf("expected 1 deployment in cluster-b, got %d", len(listB.Items))
	}
}

func TestK8sDeployer_CordonAndEvictNode_PDBSafety(t *testing.T) {
	ctx := context.Background()
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "worker-pdb-1"}}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "payments-0",
			Namespace: "prod",
			Labels:    map[string]string{"app": "payments"},
		},
		Spec: corev1.PodSpec{NodeName: "worker-pdb-1"},
	}
	blockingPDB := &policyv1.PodDisruptionBudget{
		ObjectMeta: metav1.ObjectMeta{Name: "payments-pdb", Namespace: "prod"},
		Spec: policyv1.PodDisruptionBudgetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "payments"}},
		},
		Status: policyv1.PodDisruptionBudgetStatus{DisruptionsAllowed: 0},
	}

	// Case A: PDB DisruptionsAllowed == 0 MUST block drain!
	csBlocked := fake.NewSimpleClientset(node.DeepCopy(), pod.DeepCopy(), blockingPDB.DeepCopy())
	dBlocked := NewDeployerWithClient(csBlocked)
	target := ports.Target{ID: "t-pdb", Name: "prod", Cluster: "c-pdb"}
	dBlocked.RegisterClusterClient("c-pdb", csBlocked)

	resBlocked, err := dBlocked.CordonAndEvictNode(ctx, target, "worker-pdb-1", false)
	if err == nil {
		t.Fatalf("expected PDB conflict error when DisruptionsAllowed==0, got nil (res=%+v)", resBlocked)
	}
	if resBlocked.Safe || len(resBlocked.BlockedByPDB) == 0 {
		t.Fatalf("expected eviction blocked by PDB, got %+v", resBlocked)
	}

	// Case B: PDB DisruptionsAllowed >= 1 cordons node and evicts pod cleanly.
	safePDB := blockingPDB.DeepCopy()
	safePDB.Status.DisruptionsAllowed = 1
	csSafe := fake.NewSimpleClientset(node.DeepCopy(), pod.DeepCopy(), safePDB, &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "payments", Namespace: "prod"},
	})
	dSafe := NewDeployerWithClient(csSafe)
	dSafe.RegisterClusterClient("c-pdb", csSafe)

	resSafe, err := dSafe.CordonAndEvictNode(ctx, target, "worker-pdb-1", false)
	if err != nil {
		t.Fatalf("CordonAndEvictNode safe case err: %v", err)
	}
	if !resSafe.Safe || !resSafe.Cordoned || len(resSafe.EvictedPods) != 1 {
		t.Fatalf("expected safe cordon & eviction of 1 pod, got %+v", resSafe)
	}
	updatedNode, _ := csSafe.CoreV1().Nodes().Get(ctx, "worker-pdb-1", metav1.GetOptions{})
	if !updatedNode.Spec.Unschedulable {
		t.Fatalf("expected worker-pdb-1 to be marked Unschedulable=true")
	}
}
