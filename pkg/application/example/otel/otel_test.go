package otel

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// render returns the objects of one of the two templates, by kind and name.
func render(t *testing.T, tmpl string) map[string]map[string]any {
	t.Helper()
	options := NewApp().Options.(*Options)
	options.Version = options.LatestVersion("") // what the install command does before it renders
	out, err := (&template.TextTemplate{Template: tmpl}).Render(options)
	if err != nil {
		t.Fatal(err)
	}

	objects := map[string]map[string]any{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var o map[string]any
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("not valid YAML: %v\n%s", err, doc)
		}
		if o == nil {
			continue
		}
		name, _, _ := unstructured.NestedString(o, "metadata", "name")
		objects[o["kind"].(string)+"/"+name] = o
	}

	return objects
}

func podSpec(t *testing.T, objects map[string]map[string]any, name string) (annotations map[string]string, container map[string]any) {
	t.Helper()
	deployment, ok := objects["Deployment/"+name]
	if !ok {
		t.Fatalf("no Deployment %s", name)
	}
	annotations, _, _ = unstructured.NestedStringMap(deployment, "spec", "template", "metadata", "annotations")
	containers, _, _ := unstructured.NestedSlice(deployment, "spec", "template", "spec", "containers")
	if len(containers) != 1 {
		t.Fatalf("%s has %d containers", name, len(containers))
	}

	return annotations, containers[0].(map[string]any)
}

// One service for each language, each with the annotation that names the agent of its language, and nothing
// else: the agent of another language in a Pod does nothing, and the service would send no trace.
func TestEachServiceGetsTheAgentOfItsLanguage(t *testing.T) {
	objects := render(t, servicesTemplate)

	cases := []struct{ name, agent, image string }{
		{"frontend", "nodejs", "public.ecr.aws/docker/library/node:22-alpine"},
		{"catalog", "java", "public.ecr.aws/docker/library/eclipse-temurin:21-jdk"},
		{"pricing", "python", "public.ecr.aws/docker/library/python:3.12-slim"},
		{"stock", "dotnet", "mcr.microsoft.com/dotnet/samples:aspnetapp-10.0"},
	}
	for _, c := range cases {
		annotations, container := podSpec(t, objects, c.name)
		if annotations["instrumentation.opentelemetry.io/inject-"+c.agent] != "true" {
			t.Errorf("%s: no annotation for the %s agent: %v", c.name, c.agent, annotations)
		}
		for key := range annotations {
			if strings.HasPrefix(key, "instrumentation.opentelemetry.io/inject-") && !strings.HasSuffix(key, "-"+c.agent) {
				t.Errorf("%s: it also asks for another agent: %s", c.name, key)
			}
		}
		if container["image"] != c.image {
			t.Errorf("%s: the image is %v, want %s", c.name, container["image"], c.image)
		}
		if _, ok := objects["Service/"+c.name]; !ok {
			t.Errorf("%s has no Service, and the service before it in the chain calls it by name", c.name)
		}
	}

	// The image of the .NET sample is Alpine. With the agent built for glibc the runtime does not load it, and
	// the service runs with no trace and no error.
	annotations, stock := podSpec(t, objects, "stock")
	if annotations["instrumentation.opentelemetry.io/otel-dotnet-auto-runtime"] != "linux-musl-x64" {
		t.Errorf("the .NET service does not ask for the musl agent: %v", annotations)
	}
	// It is someone else's image: its own command, and nothing mounted over its /app.
	if _, found := stock["command"]; found || stock["volumeMounts"] != nil {
		t.Errorf("the .NET service runs the image as it is: %v", stock)
	}

	// Flask is installed at the version that was run, and then the service takes the place of the shell.
	_, pricing := podSpec(t, objects, "pricing")
	command := pricing["command"].([]any)
	if len(command) != 3 || !strings.Contains(command[2].(string), "flask==3.1.0 && exec python /app/pricing.py") {
		t.Errorf("the command of the Python service: %v", command)
	}
}

// The chain: each service calls the next one by the name of its Service, and the last one is the .NET sample.
// A name that changes on one side only gives a demo with half a trace.
func TestTheChainOfTheServices(t *testing.T) {
	services := render(t, servicesTemplate)
	pipeline := render(t, pipelineTemplate)

	files, _, _ := unstructured.NestedStringMap(pipeline["ConfigMap/app"], "data")
	calls := []struct{ file, calls, target string }{
		{"frontend.js", "http://catalog:8080/item", "catalog"},
		{"Catalog.java", "http://pricing:8080/price", "pricing"},
		{"pricing.py", "http://stock:8080/Environment", "stock"},
	}
	for _, c := range calls {
		if !strings.Contains(files[c.file], c.calls) {
			t.Errorf("%s does not call %s", c.file, c.calls)
		}
		if _, ok := services["Service/"+c.target]; !ok {
			t.Errorf("%s calls %s, and there is no Service with that name", c.file, c.target)
		}
	}
	for file, source := range files {
		if strings.Contains(strings.ToLower(source), "opentelemetry") || strings.Contains(strings.ToLower(source), "otel") {
			t.Errorf("%s has tracing code, and the demo is that it has none", file)
		}
	}

	// The three files are run by the three services that mount the ConfigMap.
	for name, file := range map[string]string{"frontend": "/app/frontend.js", "catalog": "/app/Catalog.java", "pricing": "/app/pricing.py"} {
		_, container := podSpec(t, services, name)
		if command := container["command"].([]any); !strings.Contains(command[2].(string), file) {
			t.Errorf("%s does not run %s: %v", name, file, command)
		}
	}
}

// The Instrumentation has a section for each of the four languages, or the operator puts an agent into the Pod
// with no settings of the demo. Java is told to use HTTP: the exporter is the HTTP port of the collector.
func TestTheInstrumentationHasTheFourLanguages(t *testing.T) {
	instrumentation := render(t, pipelineTemplate)["Instrumentation/demo"]
	if instrumentation == nil {
		t.Fatal("no Instrumentation")
	}
	endpoint, _, _ := unstructured.NestedString(instrumentation, "spec", "exporter", "endpoint")
	if !strings.HasSuffix(endpoint, ":4318") {
		t.Fatalf("the exporter is not the HTTP port of the collector: %s", endpoint)
	}

	for _, language := range []string{"nodejs", "java", "python", "dotnet"} {
		env, found, _ := unstructured.NestedSlice(instrumentation, "spec", language, "env")
		if !found {
			t.Errorf("no section for %s", language)
			continue
		}
		values := map[string]string{}
		for _, e := range env {
			values[e.(map[string]any)["name"].(string)] = e.(map[string]any)["value"].(string)
		}
		if values["OTEL_METRICS_EXPORTER"] != "none" || values["OTEL_LOGS_EXPORTER"] != "none" {
			t.Errorf("%s: traces only: %v", language, values)
		}
		if protocol, set := values["OTEL_EXPORTER_OTLP_PROTOCOL"]; (language == "java") != set || (set && protocol != "http/protobuf") {
			t.Errorf("%s: OTEL_EXPORTER_OTLP_PROTOCOL is %q (set: %v)", language, protocol, set)
		}
	}
}
