package kubevirt

import (
	"errors"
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
	k8stesting "k8s.io/client-go/testing"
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

	// An answer that is not "no object yet" is an error, which the wait keeps as its reason: a wait that ended
	// with "still waiting" alone did not say that the API server had refused every question.
	refused := cdiClient(cdiObject("Deployed"))
	refused.PrependReactor("get", "cdis", func(_ k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, api_errors.NewForbidden(cdisGVR.GroupResource(), "cdi", errors.New("not allowed"))
	})
	got, err := cdiDeployed(refused)
	if got || err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("a question that the API server refuses: got %v, %v", got, err)
	}
}

func TestTheWaitForTheImporterSaysWhyItEnded(t *testing.T) {
	if err := waitForImporter(cdiClient(cdiObject("Deployed")), time.Second, time.Millisecond); err != nil {
		t.Errorf("an importer that is deployed: %v", err)
	}

	// Still deploying when the time is up: the wait has no reason to give but the time.
	err := waitForImporter(cdiClient(cdiObject("Deploying")), 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still waiting") || strings.Contains(err.Error(), "last answer") {
		t.Errorf("an importer that is still deploying: %v", err)
	}

	// The API server refuses every question: the wait goes on to its end, and then says what it was told.
	refused := cdiClient()
	questions := 0
	refused.PrependReactor("get", "cdis", func(_ k8stesting.Action) (bool, runtime.Object, error) {
		questions++

		return true, nil, api_errors.NewForbidden(cdisGVR.GroupResource(), "cdi", errors.New("not allowed"))
	})
	err = waitForImporter(refused, 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still waiting") || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("a wait that was refused all along says so: %v", err)
	}
	if questions < 2 {
		t.Errorf("an error does not end the wait: the API server was asked %d time(s)", questions)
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

	if gone, err := namespaceGone(cdiClient(namespace)); err != nil || gone {
		t.Errorf("a namespace that is there: %v, %v", gone, err)
	}
	if gone, err := namespaceGone(cdiClient()); err != nil || !gone {
		t.Errorf("a namespace that is gone: %v, %v", gone, err)
	}

	err := waitUntil(20*time.Millisecond, time.Millisecond, func() (bool, error) { return namespaceGone(cdiClient(namespace)) })
	if err == nil || !strings.Contains(err.Error(), "still waiting") {
		t.Errorf("a namespace that stays ends the wait with an error: %v", err)
	}
}
