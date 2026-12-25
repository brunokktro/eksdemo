package kubevirt

import (
	"context"
	"strings"
	"testing"
	"time"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// The Deployment of the operator as the manifest of v1.10.0 has it: only on nodes with the role of control plane,
// and a preference that has to stay.
func operator() *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: operatorName, Namespace: "kubevirt"},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Affinity: &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{
					MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "node-role.kubernetes.io/control-plane", Operator: corev1.NodeSelectorOpExists}},
				}}},
				PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{{Weight: 100}},
			},
			PodAntiAffinity: &corev1.PodAntiAffinity{},
		}}}},
	}
}

func TestRunOperatorOnWorkersRemovesOnlyTheRequirement(t *testing.T) {
	client := fake.NewSimpleClientset(operator())

	if err := runOperatorOnWorkers(client, "kubevirt"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, _ := client.AppsV1().Deployments("kubevirt").Get(context.Background(), operatorName, metav1.GetOptions{})
	affinity := got.Spec.Template.Spec.Affinity
	if affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
		t.Error("the Pods of the operator still ask for a control plane node")
	}
	if len(affinity.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution) != 1 || affinity.PodAntiAffinity == nil {
		t.Error("the rest of the affinity was changed")
	}

	// A manifest with no such rule, as before v1.10.0, is left alone.
	updates := 0
	client.PrependReactor("update", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		updates++
		return false, nil, nil
	})
	if err := runOperatorOnWorkers(client, "kubevirt"); err != nil || updates != 0 {
		t.Errorf("second pass: error %v, %d updates, want none", err, updates)
	}
}

func node(name, kvm string) unstructured.Unstructured {
	u := unstructured.Unstructured{}
	u.SetAPIVersion("v1")
	u.SetKind("Node")
	u.SetName(name)
	if kvm != "" {
		_ = unstructured.SetNestedStringMap(u.Object, map[string]string{kvmResource: kvm, "cpu": "4"}, "status", "allocatable")
	}
	return u
}

func TestCountKVM(t *testing.T) {
	nodes := []unstructured.Unstructured{node("with", "1k"), node("zero", "0"), node("without", "")}
	if got := countKVM(nodes); got != 1 {
		t.Errorf("countKVM = %d, want 1: a node with the device at zero, or with no device, cannot run a virtual machine", got)
	}
}

func kubevirtObject() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("kubevirt.io/v1")
	u.SetKind("KubeVirt")
	u.SetName("kubevirt")
	u.SetNamespace("kubevirt")
	return u
}

func fakeDynamic(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{kubevirtsGVR: "KubeVirtList", nodesGVR: "NodeList"}, objects...)
}

// The operator takes a moment to remove what it created: the uninstall waits for the object to be gone.
func TestRemoveKubeVirtWaitsForTheOperator(t *testing.T) {
	client := fakeDynamic(kubevirtObject())
	client.PrependReactor("delete", "kubevirts", func(k8stesting.Action) (bool, runtime.Object, error) {
		go func() {
			time.Sleep(50 * time.Millisecond)
			_ = client.Tracker().Delete(kubevirtsGVR, "kubevirt", "kubevirt")
		}()
		return true, nil, nil
	})

	start := time.Now()
	if err := removeKubeVirt(client, "kubevirt", 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 50*time.Millisecond {
		t.Errorf("returned after %s, before the object was gone", waited)
	}
}

func TestRemoveKubeVirtStopsWhenTheOperatorDoesNotFinish(t *testing.T) {
	client := fakeDynamic(kubevirtObject())
	client.PrependReactor("delete", "kubevirts", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, nil
	})

	err := removeKubeVirt(client, "kubevirt", 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "has not removed KubeVirt") {
		t.Fatalf("got %v, want the error that keeps the operator", err)
	}
}

func TestRemoveKubeVirtWithNothingThere(t *testing.T) {
	if err := removeKubeVirt(fakeDynamic(), "kubevirt", time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// On EKS Auto Mode the agent of KubeVirt does not start, so the install stops before it creates anything, and
// says which cluster works. A cluster with node groups goes on.
func TestPreInstallStopsOnAutoMode(t *testing.T) {
	enabled := true
	auto := &Options{}
	auto.ClusterName = "demo"
	auto.Cluster = &ekstypes.Cluster{ComputeConfig: &ekstypes.ComputeConfigResponse{Enabled: &enabled}}

	err := auto.PreInstall()
	if err == nil {
		t.Fatal("the install must stop on EKS Auto Mode")
	}
	for _, want := range []string{`"demo"`, "EKS Auto Mode", "--nested-virtualization"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q: %v", want, err)
		}
	}

	nodeGroups := &Options{}
	nodeGroups.Cluster = &ekstypes.Cluster{}
	if err := nodeGroups.PreInstall(); err != nil {
		t.Errorf("a cluster with node groups was refused: %v", err)
	}
}
