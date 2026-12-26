package cilium

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

func crd(name, group string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"metadata": map[string]any{"name": name},
		"spec":     map[string]any{"group": group},
	}}
}

func crdClient(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	kinds := map[schema.GroupVersionResource]string{crdsGVR: "CustomResourceDefinitionList"}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, objects...)
}

func TestRemoveDefinitions(t *testing.T) {
	client := crdClient(
		crd("ciliumnetworkpolicies.cilium.io", "cilium.io"),
		crd("ciliumendpoints.cilium.io", "cilium.io"),
		crd("gateways.gateway.networking.k8s.io", "gateway.networking.k8s.io"), // of another project
		crd("clusterpolicies.kyverno.io", "kyverno.io"),
		crd("tracing.isovalent.cilium.example", "isovalent.cilium.example"), // a name with cilium in it, another group
	)

	if err := removeDefinitions(client, time.Second, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	left, err := client.Resource(crdsGVR).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range left.Items {
		names = append(names, item.GetName())
	}
	if got := strings.Join(names, " "); got != "clusterpolicies.kyverno.io gateways.gateway.networking.k8s.io tracing.isovalent.cilium.example" {
		t.Errorf("only the CRDs of the group cilium.io go: left %q", got)
	}
}

func TestRemoveDefinitionsWithNothingToDo(t *testing.T) {
	client := crdClient(crd("clusterpolicies.kyverno.io", "kyverno.io"))
	if err := removeDefinitions(client, time.Second, time.Millisecond); err != nil {
		t.Errorf("no CRD of Cilium: %v", err)
	}
	for _, action := range client.Actions() {
		if action.GetVerb() == "delete" {
			t.Errorf("deleted something with no CRD of Cilium: %v", action)
		}
	}
}

// A CRD stays while one of its objects has a finalizer that nothing removes. The uninstall says which one.
func TestRemoveDefinitionsSaysWhatStays(t *testing.T) {
	client := crdClient(crd("ciliumnodes.cilium.io", "cilium.io"))
	client.PrependReactor("delete", "customresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, nil // accepted, and the object stays
	})

	err := removeDefinitions(client, 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "ciliumnodes.cilium.io") || !strings.Contains(err.Error(), "kubectl get") {
		t.Errorf("a CRD that stays is an error with its name: %v", err)
	}
}
