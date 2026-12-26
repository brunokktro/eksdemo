package cilium

import (
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// The install of the tests began at this time: a Pod is older than it unless the test says otherwise.
var began = time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)

func pod(namespace, name string, phase corev1.PodPhase, hostNetwork bool) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name, CreationTimestamp: metav1.NewTime(began.Add(-time.Hour))},
		Spec:       corev1.PodSpec{HostNetwork: hostNetwork},
		Status:     corev1.PodStatus{Phase: phase},
	}
}

func endpoint(namespace, name string) *unstructured.Unstructured {
	e := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "cilium.io/v2", "kind": "CiliumEndpoint"}}
	e.SetNamespace(namespace)
	e.SetName(name)

	return e
}

func TestUnmanaged(t *testing.T) {
	client := fake.NewSimpleClientset(
		pod("shop", "cart-1", corev1.PodRunning, false),   // started before Cilium
		pod("shop", "cart-2", corev1.PodRunning, false),   // started before Cilium
		pod("shop", "orders-1", corev1.PodRunning, false), // started after: has an endpoint
		pod("kube-system", "coredns-1", corev1.PodRunning, false),
		pod("kube-system", "aws-node-1", corev1.PodRunning, true), // on the network of the node: no CNI plugin
		pod("jobs", "done-1", corev1.PodSucceeded, false),         // not running: nothing to restart
	)
	kinds := map[schema.GroupVersionResource]string{endpointsGVR: "CiliumEndpointList"}
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, endpoint("shop", "orders-1"))

	// The Pods of Hubble are created by the install: no endpoint yet, and not a Pod that started before.
	relay := pod("kube-system", "hubble-relay-1", corev1.PodRunning, false)
	relay.CreationTimestamp = metav1.NewTime(began.Add(5 * time.Second))
	if _, err := client.CoreV1().Pods("kube-system").Create(t.Context(), relay, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	got, err := unmanaged(client, dynamicClient, began)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"shop": 2, "kube-system": 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRestartHint(t *testing.T) {
	if hint := restartHint(nil); hint != "" {
		t.Errorf("every Pod under Cilium: nothing to say, got %q", hint)
	}

	hint := restartHint(map[string]int{"shop": 2, "kube-system": 1})
	for _, want := range []string{"3 Pod(s)", "kube-system (1), shop (2)", "rollout restart deployment", "policies do not apply"} {
		if !strings.Contains(hint, want) {
			t.Errorf("the hint does not say %q: %s", want, hint)
		}
	}
}

// The operator of Cilium creates its CRDs a few seconds after the chart is installed: until then the list of the
// endpoints is "not found", and the install waits instead of giving up on the hint.
func TestUnmanagedWaitsForTheKind(t *testing.T) {
	client := fake.NewSimpleClientset(pod("shop", "cart-1", corev1.PodRunning, false))
	kinds := map[schema.GroupVersionResource]string{endpointsGVR: "CiliumEndpointList"}
	notFound := api_errors.NewNotFound(schema.GroupResource{Group: "cilium.io", Resource: "ciliumendpoints"}, "")

	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds)
	calls := 0
	dynamicClient.PrependReactor("list", "ciliumendpoints", func(k8stesting.Action) (bool, runtime.Object, error) {
		calls++
		return calls <= 3, nil, notFound // not served the first three times
	})
	got, err := unmanagedWhenServed(client, dynamicClient, began, time.Second, time.Millisecond)
	if err != nil || calls != 4 || !reflect.DeepEqual(got, map[string]int{"shop": 1}) {
		t.Errorf("after the kind is served: %v, %v, %d calls", got, err, calls)
	}

	// A kind that never comes is an error when the time is over, not a wait for ever.
	dynamicClient = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds)
	dynamicClient.PrependReactor("list", "ciliumendpoints", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, notFound
	})
	if _, err := unmanagedWhenServed(client, dynamicClient, began, 20*time.Millisecond, time.Millisecond); err == nil {
		t.Errorf("a kind that is never served must end with an error")
	}
}
