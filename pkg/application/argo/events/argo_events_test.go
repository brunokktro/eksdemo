package events

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"sigs.k8s.io/yaml"
)

func object(kind, namespace, name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": kind, "metadata": map[string]any{"name": name, "namespace": namespace},
	}}
}

func client(objects ...runtime.Object) *fake.FakeDynamicClient {
	return fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		kinds[0]: "SensorList", kinds[1]: "EventSourceList", kinds[2]: "EventBusList",
	}, objects...)
}

func TestObjectsInUse(t *testing.T) {
	if got := objectsInUse(client()); len(got) != 0 {
		t.Errorf("an empty cluster has %v", got)
	}

	// The plural of EventBus is "eventbus", which a fake client would not guess: it is created by its resource.
	c := client(object("Sensor", "argo-events", "webhook"), object("EventSource", "shop", "orders"))
	if _, err := c.Resource(kinds[2]).Namespace("argo-events").Create(t.Context(), object("EventBus", "argo-events", "default"), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	got := objectsInUse(c)
	if strings.Join(got, ", ") != "Sensor argo-events/webhook, EventSource shop/orders, EventBus argo-events/default" {
		t.Errorf("in use: %v", got)
	}
}

func TestValues(t *testing.T) {
	o := NewApp().Options.(*Options)
	o.Version = "v1.9.14"
	out, err := (&template.TextTemplate{Template: valuesTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Global struct {
			Image struct {
				Tag string `json:"tag"`
			} `json:"image"`
		} `json:"global"`
		CRDs struct {
			Install bool `json:"install"`
			Keep    bool `json:"keep"`
		} `json:"crds"`
	}
	if err := yaml.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("not YAML: %s\n%s", err, out)
	}
	if v.Global.Image.Tag != "v1.9.14" || !v.CRDs.Install || v.CRDs.Keep {
		t.Errorf("values: %+v", v)
	}
}
