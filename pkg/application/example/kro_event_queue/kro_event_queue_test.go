package kro_event_queue

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"sigs.k8s.io/yaml"
)

func options() *Options {
	o := NewApp().Options.(*Options)
	o.ClusterName, o.Region, o.Account, o.Partition = "blue", "us-east-2", "123456789012", "aws"
	return o
}

type definition struct {
	Spec struct {
		Schema struct {
			Kind   string            `json:"kind"`
			Spec   map[string]string `json:"spec"`
			Status map[string]string `json:"status"`
		} `json:"schema"`
		Resources []struct {
			ID       string `json:"id"`
			Template struct {
				Kind string         `json:"kind"`
				Spec map[string]any `json:"spec"`
			} `json:"template"`
		} `json:"resources"`
	} `json:"spec"`
}

func TestDefinition(t *testing.T) {
	out, err := (&template.TextTemplate{Template: definitionTemplate}).Render(options())
	if err != nil {
		t.Fatal(err)
	}
	var d definition
	if err := yaml.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("the definition is not YAML: %s\n%s", err, out)
	}

	if d.Spec.Schema.Kind != "EventQueue" || len(d.Spec.Resources) != 2 || d.Spec.Resources[0].ID != "queue" || d.Spec.Resources[1].ID != "rule" {
		t.Fatalf("definition: %+v", d.Spec)
	}
	queue, rule := d.Spec.Resources[0].Template, d.Spec.Resources[1].Template
	if queue.Kind != "Queue" || rule.Kind != "Rule" {
		t.Errorf("kinds: %s, %s", queue.Kind, rule.Kind)
	}

	// The policy of the queue is JSON, for the queue and the rule of this EventQueue, by the names they get.
	var policy struct {
		Statement []struct {
			Principal map[string]string            `json:"Principal"`
			Action    string                       `json:"Action"`
			Resource  string                       `json:"Resource"`
			Condition map[string]map[string]string `json:"Condition"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(queue.Spec["policy"].(string)), &policy); err != nil {
		t.Fatalf("the policy of the queue is not JSON: %s\n%s", err, queue.Spec["policy"])
	}
	s := policy.Statement[0]
	if s.Principal["Service"] != "events.amazonaws.com" || s.Action != "sqs:SendMessage" {
		t.Errorf("statement: %+v", s)
	}
	queueName, ruleName := queue.Spec["queueName"].(string), rule.Spec["name"].(string)
	if !strings.HasSuffix(s.Resource, ":"+queueName) || s.Resource != "arn:aws:sqs:us-east-2:123456789012:eksdemo-blue-${schema.metadata.name}-events" {
		t.Errorf("the policy is for %q and the queue is %q", s.Resource, queueName)
	}
	if got := s.Condition["ArnEquals"]["aws:SourceArn"]; got != "arn:aws:events:us-east-2:123456789012:rule/"+ruleName {
		t.Errorf("the policy lets in %q and the rule is %q", got, ruleName)
	}

	// The pattern of the rule is JSON once kro has put the source in, and its target is the queue.
	pattern := strings.ReplaceAll(rule.Spec["eventPattern"].(string), "${schema.spec.source}", "eksdemo.demo")
	var parsed map[string][]string
	if err := json.Unmarshal([]byte(pattern), &parsed); err != nil || len(parsed["source"]) != 1 || parsed["source"][0] != "eksdemo.demo" {
		t.Errorf("event pattern %q: %v", pattern, err)
	}
	targets := rule.Spec["targets"].([]any)
	if len(targets) != 1 || targets[0].(map[string]any)["arn"] != "${queue.status.ackResourceMetadata.arn}" {
		t.Errorf("targets: %v", targets)
	}
	// An ACK Queue leaves status.queueARN empty: the ARN is read from the metadata of ACK.
	if strings.Contains(out, "queue.status.queueARN") {
		t.Error("the definition reads status.queueARN of the queue, which ACK leaves empty")
	}
}

func TestInstance(t *testing.T) {
	o := options()
	o.Queue, o.Namespace = "orders", "shop"

	out, err := (&template.TextTemplate{Template: instanceTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var obj struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Spec map[string]string `json:"spec"`
	}
	if err := yaml.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatal(err)
	}
	if obj.Kind != "EventQueue" || obj.Metadata.Name != "orders" || obj.Metadata.Namespace != "shop" || obj.Spec["source"] != "eksdemo.orders" {
		t.Errorf("instance: %+v", obj)
	}
}

func crd(name string, isEstablished bool) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"metadata": map[string]any{"name": name},
	}}
	if isEstablished {
		u.Object["status"] = map[string]any{"conditions": []any{map[string]any{"type": "Established", "status": "True"}}}
	}
	return u
}

func client(objects ...runtime.Object) *fake.FakeDynamicClient {
	return fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		crdGVR: "CustomResourceDefinitionList", instanceGVR: "EventQueueList", definitionGVR: "ResourceGraphDefinitionList", deploymentGVR: "DeploymentList",
	}, objects...)
}

func controller(release string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": release, "namespace": "anywhere", "labels": map[string]any{releaseLabel: release}},
	}}
}

// The example needs the API of each controller and the controller itself. Helm leaves the definitions of a
// chart behind: on a cluster where the controllers were uninstalled the three APIs are there, with nothing
// behind them, and the example was installed and never made a queue.
func TestMissingCommands(t *testing.T) {
	apis := []runtime.Object{crd("resourcegraphdefinitions.kro.run", true), crd("queues.sqs.services.k8s.aws", true),
		crd("rules.eventbridge.services.k8s.aws", true)}
	controllers := []runtime.Object{controller("kro"), controller("ack-sqs-controller"), controller("ack-eventbridge-controller")}

	if got := missingCommands(client()); len(got) != 3 {
		t.Errorf("an empty cluster misses %v", got)
	}
	if got := missingCommands(client(apis...)); len(got) != 3 {
		t.Errorf("the APIs with no controller: misses %v, want the three", got)
	}
	if got := missingCommands(client(controllers...)); len(got) != 3 {
		t.Errorf("the controllers with no API: misses %v, want the three", got)
	}
	got := missingCommands(client(append(append([]runtime.Object{}, apis...), controllers[0], controllers[1])...))
	if len(got) != 1 || got[0] != "eksdemo install ack eventbridge-controller" {
		t.Errorf("missing = %v", got)
	}
	if got := missingCommands(client(append(append([]runtime.Object{}, apis...), controllers...)...)); len(got) != 0 {
		t.Errorf("a cluster with the three misses %v", got)
	}
}

func TestWaitForAPI(t *testing.T) {
	if err := waitForAPI(client(crd(instanceCRD, true)), time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("an API that is served: %v", err)
	}
	for name, c := range map[string]*fake.FakeDynamicClient{"no definition": client(), "a definition not yet served": client(crd(instanceCRD, false))} {
		err := waitForAPI(c, 40*time.Millisecond, 10*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), "kubectl describe resourcegraphdefinition") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWaitForNoInstances(t *testing.T) {
	if err := waitForNoInstances(client(), time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("no instance: %v", err)
	}

	instance := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "kro.run/v1alpha1", "kind": "EventQueue", "metadata": map[string]any{"name": "demo", "namespace": "default"},
	}}
	c := client(instance)
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = c.Resource(instanceGVR).Namespace("default").Delete(t.Context(), "demo", metav1.DeleteOptions{})
	}()
	if err := waitForNoInstances(c, 3*time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("an instance that goes: %v", err)
	}

	err := waitForNoInstances(client(instance), 40*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "default/demo") || !strings.Contains(err.Error(), "the definition was left in place") {
		t.Errorf("an instance that stays: %v", err)
	}
}

// kro leaves the API of a definition in the cluster. The uninstall deletes it once the definition is gone, and
// only when it carries the label of this definition.
func TestDeleteLeftAPI(t *testing.T) {
	labeled := func(definition string) *unstructured.Unstructured {
		u := crd(instanceCRD, true)
		if definition != "" {
			u.SetLabels(map[string]string{definitionLabel: definition})
		}
		return u
	}
	definition := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "kro.run/v1alpha1", "kind": "ResourceGraphDefinition", "metadata": map[string]any{"name": definitionName},
	}}
	left := func(c *fake.FakeDynamicClient) bool {
		_, err := c.Resource(crdGVR).Get(context.Background(), instanceCRD, metav1.GetOptions{})
		return err == nil
	}

	c := client(labeled(definitionName))
	if deleted, err := deleteLeftAPI(c, time.Second, time.Millisecond); err != nil || !deleted || left(c) {
		t.Errorf("the API of the definition: deleted %v, err %v, still there %v", deleted, err, left(c))
	}

	c = client(labeled("another.definition"))
	if deleted, err := deleteLeftAPI(c, time.Second, time.Millisecond); err != nil || deleted || !left(c) {
		t.Errorf("an API of another definition: deleted %v, err %v, still there %v", deleted, err, left(c))
	}

	c = client(labeled(""))
	if deleted, err := deleteLeftAPI(c, time.Second, time.Millisecond); err != nil || deleted || !left(c) {
		t.Errorf("an API with no label: deleted %v, err %v, still there %v", deleted, err, left(c))
	}

	if deleted, err := deleteLeftAPI(client(), time.Second, time.Millisecond); err != nil || deleted {
		t.Errorf("no API: deleted %v, err %v", deleted, err)
	}

	c = client(definition, labeled(definitionName))
	deleted, err := deleteLeftAPI(c, 20*time.Millisecond, time.Millisecond)
	if err == nil || deleted || !left(c) || !strings.Contains(err.Error(), "still there") {
		t.Errorf("while the definition is there the API stays: deleted %v, err %v, still there %v", deleted, err, left(c))
	}
}
