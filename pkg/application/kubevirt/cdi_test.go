package kubevirt

import (
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

var cdiKinds = map[schema.GroupVersionResource]string{cdisGVR: "CDIList", namespacesGVR: "NamespaceList"}

func cdiObject(phase string) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "cdi.kubevirt.io/v1beta1", "kind": "CDI"}}
	o.SetName("cdi")
	if phase != "" {
		_ = unstructured.SetNestedField(o.Object, phase, "status", "phase")
	}

	return o
}

func cdiClient(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)

	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, cdiKinds, objects...)
}

func TestTheImporterIsDeployedWhenItsOperatorSaysSo(t *testing.T) {
	cases := []struct {
		name    string
		objects []runtime.Object
		want    bool
	}{
		{"deployed", []runtime.Object{cdiObject("Deployed")}, true},
		{"still deploying", []runtime.Object{cdiObject("Deploying")}, false},
		{"no phase yet", []runtime.Object{cdiObject("")}, false},
		{"no object yet", nil, false},
	}
	for _, c := range cases {
		got, err := cdiDeployed(cdiClient(c.objects...))
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v", c.name, got, err)
		}
	}
}

func TestRemoveTheImporter(t *testing.T) {
	// No object: an uninstall that was interrupted, or run twice, ends well.
	if err := removeCDI(cdiClient(), time.Second, time.Millisecond); err != nil {
		t.Errorf("no CDI object: %v", err)
	}

	// The object is deleted, and the wait ends when it is gone.
	client := cdiClient(cdiObject("Deployed"))
	if err := removeCDI(client, time.Second, time.Millisecond); err != nil {
		t.Errorf("the object was deleted: %v", err)
	}
	if list, _ := client.Resource(cdisGVR).List(t.Context(), metav1.ListOptions{}); len(list.Items) != 0 {
		t.Errorf("the CDI object is still there")
	}
}

// The uninstall returns when the namespace is gone, not when its delete was accepted: an install right after it
// would lose its operator with the old namespace.
func TestTheNamespaceOfTheImporter(t *testing.T) {
	namespace := &corev1.Namespace{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Namespace"}, ObjectMeta: metav1.ObjectMeta{Name: cdiNamespace}}

	if gone, err := namespaceGone(cdiClient(namespace), cdiNamespace); err != nil || gone {
		t.Errorf("a namespace that is there: %v, %v", gone, err)
	}
	if gone, err := namespaceGone(cdiClient(), cdiNamespace); err != nil || !gone {
		t.Errorf("a namespace that is gone: %v, %v", gone, err)
	}

	err := waitUntil(20*time.Millisecond, time.Millisecond, func() (bool, error) { return namespaceGone(cdiClient(namespace), cdiNamespace) })
	if err == nil || !strings.Contains(err.Error(), "still waiting") {
		t.Errorf("a namespace that stays ends the wait with an error: %v", err)
	}
}
