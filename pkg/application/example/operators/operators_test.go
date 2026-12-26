package operators

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/brunokktro/eksdemo/pkg/template"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"sigs.k8s.io/yaml"
)

// The source of the operator, next to this package in the repository.
const source = "../../../../examples/operators"

func documents(t *testing.T, manifest string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, doc := range strings.Split(manifest, "\n---\n") {
		object := map[string]any{}
		if err := yaml.Unmarshal([]byte(doc), &object); err != nil {
			t.Fatalf("a document of the manifest is not YAML: %v", err)
		}
		if len(object) > 0 {
			out = append(out, object)
		}
	}

	return out
}

func find(docs []map[string]any, kind, name string) map[string]any {
	for _, d := range docs {
		metadata, _ := d["metadata"].(map[string]any)
		if d["kind"] == kind && metadata["name"] == name {
			return d
		}
	}

	return nil
}

func TestTheManifestIsTheOneOfTheSource(t *testing.T) {
	docs := documents(t, operatorManifest)

	// The CRDs: a change of api/ that did not reach the manifest would install an operator that the API server
	// refuses objects for, or accepts with fields the manager does not know.
	bases, err := filepath.Glob(filepath.Join(source, "config/crd/bases/*.yaml"))
	if err != nil || len(bases) != len(crdNames) {
		t.Fatalf("the source has %d CRDs (%v), the install waits for %d", len(bases), err, len(crdNames))
	}
	for _, path := range bases {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{}
		if err := yaml.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		name := want["metadata"].(map[string]any)["name"].(string)
		got := find(docs, "CustomResourceDefinition", name)
		if got == nil {
			t.Errorf("the manifest has no CRD %s: run `make eksdemo-manifest` in examples/operators", name)
			continue
		}
		if !reflect.DeepEqual(got["spec"], want["spec"]) {
			t.Errorf("the CRD %s of the manifest is not the one of %s: run `make eksdemo-manifest` in examples/operators", name, path)
		}
	}

	// The role of the manager: with a rule missing, the manager runs and fails on the first object.
	raw, err := os.ReadFile(filepath.Join(source, "config/rbac/role.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	role := map[string]any{}
	if err := yaml.Unmarshal(raw, &role); err != nil {
		t.Fatal(err)
	}
	got := find(docs, "ClusterRole", "labs-operator-manager-role")
	if got == nil || !reflect.DeepEqual(got["rules"], role["rules"]) {
		t.Errorf("the ClusterRole of the manager in the manifest is not the one of config/rbac/role.yaml: run `make eksdemo-manifest`")
	}

	// The names that the wait of the install looks for.
	if find(docs, "Deployment", managerName) == nil || find(docs, "Namespace", operatorNamespace) == nil {
		t.Errorf("the manifest has no Deployment %s or no Namespace %s", managerName, operatorNamespace)
	}
}

func TestTheImageOfTheVersionIsInTheDeployment(t *testing.T) {
	if strings.Count(operatorManifest, imagePlaceholder) != 1 {
		t.Fatalf("the manifest has the placeholder %q %d times, want 1", imagePlaceholder, strings.Count(operatorManifest, imagePlaceholder))
	}

	app := NewApp()
	options := app.Options.(*Options)
	options.Version = "0.1.0"
	rendered, err := (&template.TextTemplate{Template: operatorTemplate()}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "image: ghcr.io/brunokktro/eksdemo-labs-operator:0.1.0\n") || strings.Contains(rendered, "controller:latest") {
		t.Errorf("the Deployment does not have the image of the version")
	}

	// The default version is the one that the workflow builds: the content of VERSION in the source.
	raw, err := os.ReadFile(filepath.Join(source, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	if latest := NewApp().Options.(*Options).LatestVersion(""); latest != strings.TrimSpace(string(raw)) {
		t.Errorf("the install uses the image %s, and examples/operators/VERSION says %s", latest, strings.TrimSpace(string(raw)))
	}
}

func TestTheSamples(t *testing.T) {
	options := NewApp().Options.(*Options)

	rendered, err := (&template.TextTemplate{Template: samplesTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	docs := documents(t, rendered)
	workspace := find(docs, "EphemeralWorkspace", "pr-123")
	if find(docs, "ChallengeScenario", "web-is-down") == nil || workspace == nil {
		t.Fatalf("the samples are a scenario and a workspace: %v", rendered)
	}
	// The namespace is the one of the release, which Helm created with the first one: a second owner is refused
	// ("exists and cannot be imported into the current release", seen on 2026-12-26).
	if find(docs, "Namespace", "labs") != nil || len(docs) != 2 {
		t.Errorf("the samples create no namespace: %d documents", len(docs))
	}
	if scenario := find(docs, "ChallengeScenario", "web-is-down"); scenario["metadata"].(map[string]any)["namespace"] != "labs" {
		t.Errorf("the scenario is in the namespace of the release: %v", scenario["metadata"])
	}
	spec := workspace["spec"].(map[string]any)
	if spec["ttl"] != "2h" || spec["endOfDay"] != nil || spec["timeZone"] != nil {
		t.Errorf("with no flag the workspace lives for its TTL, with no end of day: %v", spec)
	}

	options.TTL, options.EndOfDay, options.TimeZone = "30m", "19:00", "America/Sao_Paulo"
	rendered, _ = (&template.TextTemplate{Template: samplesTemplate}).Render(options)
	spec = find(documents(t, rendered), "EphemeralWorkspace", "pr-123")["spec"].(map[string]any)
	if spec["ttl"] != "30m" || spec["endOfDay"] != "19:00" || spec["timeZone"] != "America/Sao_Paulo" {
		t.Errorf("the flags reach the workspace: %v", spec)
	}
}

func TestFlagsThatAreRefused(t *testing.T) {
	cases := []struct {
		name, ttl, endOfDay, zone, want string
	}{
		{"a TTL that is not a duration", "two hours", "", "UTC", "--ttl"},
		{"an hour that does not exist", "2h", "25:00", "UTC", "--end-of-day"},
		{"a time zone that does not exist", "2h", "19:00", "Mars/Olympus", "--time-zone"},
		{"all good", "45m", "19:00", "America/Sao_Paulo", ""},
		// The time zone is read only with an end of day.
		{"no end of day", "2h", "", "Mars/Olympus", ""},
	}
	for _, c := range cases {
		o := &Options{TTL: c.ttl, EndOfDay: c.endOfDay, TimeZone: c.zone}
		err := o.PreInstall()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", c.name, err, c.want)
		}
	}
}

func object(apiVersion, kind, namespace, name, condition, status string) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": name},
		"status":   map[string]any{"conditions": []any{map[string]any{"type": condition, "status": status}}},
	}}
	if namespace != "" {
		o.SetNamespace(namespace)
	}

	return o
}

func TestTheWaitForTheOperator(t *testing.T) {
	kinds := map[schema.GroupVersionResource]string{crdsGVR: "CustomResourceDefinitionList", deploymentsGVR: "DeploymentList"}
	crd := func(name, status string) *unstructured.Unstructured {
		return object("apiextensions.k8s.io/v1", "CustomResourceDefinition", "", name, "Established", status)
	}
	manager := func(status string) *unstructured.Unstructured {
		return object("apps/v1", "Deployment", operatorNamespace, managerName, "Available", status)
	}

	cases := []struct {
		name    string
		objects []runtime.Object
		want    string // what it waits for, "" when the operator is running
	}{
		{"all there", []runtime.Object{crd(crdNames[0], "True"), crd(crdNames[1], "True"), manager("True")}, ""},
		{"a CRD that the API server does not serve yet", []runtime.Object{crd(crdNames[0], "True"), crd(crdNames[1], "False"), manager("True")}, crdNames[1]},
		{"a manager with no Pod available", []runtime.Object{crd(crdNames[0], "True"), crd(crdNames[1], "True"), manager("False")}, "no Pod available"},
	}
	for _, c := range cases {
		client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, c.objects...)
		waiting, err := notRunning(client)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if (c.want == "") != (waiting == "") || !strings.Contains(waiting, c.want) {
			t.Errorf("%s: waits for %q, want %q", c.name, waiting, c.want)
		}
	}

	// When the time is over, the error says what it waited for and where to look.
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, crd(crdNames[0], "True"), crd(crdNames[1], "True"), manager("False"))
	err := waitUntilRunning(client, 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no Pod available") || !strings.Contains(err.Error(), "kubectl -n "+operatorNamespace) {
		t.Errorf("the error of a wait that ended: %v", err)
	}
	// A CRD that is not there is an error at once, not something to wait for: the first release did not create it.
	client = fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, manager("True"))
	if err := waitUntilRunning(client, time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), "failed to get the CRD") {
		t.Errorf("a CRD that is missing: %v", err)
	}
}
