package argo_events

import (
	"context"
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/yaml"
)

type object struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Spec  map[string]any   `json:"spec"`
	Rules []map[string]any `json:"rules"`
}

func render(t *testing.T, namespace string) (string, []object) {
	t.Helper()
	o := NewApp().Options.(*Options)
	if namespace != "" {
		o.Namespace = namespace
	}
	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}

	objects := []object{}
	for _, doc := range strings.Split(out, "\n---\n") {
		if strings.TrimSpace(strings.TrimPrefix(doc, "---")) == "" {
			continue
		}
		var obj object
		if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
			t.Fatalf("not YAML: %s\n%s", err, doc)
		}
		objects = append(objects, obj)
	}
	return out, objects
}

func TestManifest(t *testing.T) {
	out, objects := render(t, "")

	kinds := []string{}
	for _, obj := range objects {
		kinds = append(kinds, obj.Kind)
		if obj.Metadata.Namespace != "argo-events" {
			t.Errorf("%s %s is in namespace %q", obj.Kind, obj.Metadata.Name, obj.Metadata.Namespace)
		}
	}
	if got := strings.Join(kinds, ","); got != "EventBus,EventSource,ServiceAccount,Role,RoleBinding,Sensor" {
		t.Errorf("kinds = %s", got)
	}

	// The sensor waits for the event that the event source names, and acts as the service account of the Role.
	for _, want := range []string{
		"eventSourceName: webhook", "eventName: example", "endpoint: /example", "serviceAccountName: example-sensor",
		"dataKey: body.message", "dest: data.message", "eksdemo.io/argo-event: webhook", "generateName: event-",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the manifest does not have %q", want)
		}
	}

	// The Role is for ConfigMaps, to create, and for nothing else.
	for _, obj := range objects {
		if obj.Kind != "Role" {
			continue
		}
		if len(obj.Rules) != 1 || len(obj.Rules[0]["resources"].([]any)) != 1 || obj.Rules[0]["resources"].([]any)[0] != "configmaps" ||
			len(obj.Rules[0]["verbs"].([]any)) != 1 || obj.Rules[0]["verbs"].([]any)[0] != "create" {
			t.Errorf("rules of the sensor: %v", obj.Rules)
		}
	}
}

func TestAnotherNamespace(t *testing.T) {
	out, objects := render(t, "events-demo")
	for _, obj := range objects {
		if obj.Metadata.Namespace != "events-demo" {
			t.Errorf("%s %s is in namespace %q", obj.Kind, obj.Metadata.Name, obj.Metadata.Namespace)
		}
	}
	if strings.Contains(out, "namespace: argo-events") {
		t.Error("the default namespace is still somewhere in the manifest")
	}
}

func TestCleanupDeletesTheEventsOnly(t *testing.T) {
	cm := func(name, namespace string, labels map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels}}
	}
	client := fake.NewSimpleClientset(
		cm("event-1", "argo-events", map[string]string{EventLabel: "webhook"}),
		cm("event-2", "argo-events", map[string]string{EventLabel: "webhook"}),
		cm("kube-root-ca.crt", "argo-events", nil),
		cm("other", "argo-events", map[string]string{"app": "other"}),
		cm("event-9", "default", map[string]string{EventLabel: "webhook"}),
	)

	if err := deleteEvents(client, "argo-events"); err != nil {
		t.Fatal(err)
	}

	left := []string{}
	for _, namespace := range []string{"argo-events", "default"} {
		list, err := client.CoreV1().ConfigMaps(namespace).List(context.Background(), metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range list.Items {
			left = append(left, namespace+"/"+item.Name)
		}
	}
	if got := strings.Join(left, ","); got != "argo-events/kube-root-ca.crt,argo-events/other,default/event-9" {
		t.Errorf("left: %s", got)
	}
}
