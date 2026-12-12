package nitro_sandbox

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type pod struct {
	Metadata struct {
		Name        string            `json:"name"`
		Namespace   string            `json:"namespace"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		RuntimeClassName string `json:"runtimeClassName"`
		Containers       []struct {
			Args      []string `json:"args"`
			Resources struct {
				Requests map[string]string `json:"requests"`
				Limits   map[string]string `json:"limits"`
			} `json:"resources"`
		} `json:"containers"`
	} `json:"spec"`
}

func render(t *testing.T, change func(*Options)) map[string]pod {
	t.Helper()
	options := NewApp().Options.(*Options)
	change(options)

	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}

	pods := map[string]pod{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var p pod
		if err := yaml.Unmarshal([]byte(doc), &p); err != nil {
			t.Fatalf("not valid YAML: %v\n%s", err, doc)
		}
		pods[p.Metadata.Name] = p
	}

	return pods
}

func TestManifest(t *testing.T) {
	pods := render(t, func(*Options) {})
	if len(pods) != 3 {
		t.Fatalf("got %d pods, want 3", len(pods))
	}

	regular, sandboxed, noNetwork := pods["regular"], pods["sandboxed"], pods["sandboxed-no-network"]

	// The only differences between the three are the runtime class and one annotation.
	if regular.Spec.RuntimeClassName != "" || sandboxed.Spec.RuntimeClassName != "isolated-sandbox" || noNetwork.Spec.RuntimeClassName != "isolated-sandbox" {
		t.Errorf("runtime classes: %q %q %q", regular.Spec.RuntimeClassName, sandboxed.Spec.RuntimeClassName, noNetwork.Spec.RuntimeClassName)
	}
	if noNetwork.Metadata.Annotations["sandbox.amazonaws.com/network-isolated"] != "true" || len(sandboxed.Metadata.Annotations) != 0 {
		t.Errorf("annotations: %v %v", sandboxed.Metadata.Annotations, noNetwork.Metadata.Annotations)
	}
	// The documents are split by hand above, which leaves the last line of the first two without its newline.
	command := func(p pod) string { return strings.TrimSpace(p.Spec.Containers[0].Args[0]) }
	script := command(regular)
	if script != command(sandboxed) || script != command(noNetwork) {
		t.Error("the three pods do not run the same command")
	}
	for _, want := range []string{"/sys/class/dmi/id/product_name", "/proc/uptime", "nproc", "sleep infinity"} {
		if !strings.Contains(script, want) {
			t.Errorf("the command lacks %q:\n%s", want, script)
		}
	}
	if len(regular.Spec.Containers[0].Resources.Requests) != 0 {
		t.Errorf("resources without the flags: %+v", regular.Spec.Containers[0].Resources)
	}
	if regular.Metadata.Namespace != "nitro-sandbox" {
		t.Errorf("namespace: %q", regular.Metadata.Namespace)
	}
}

func TestManifestSize(t *testing.T) {
	pods := render(t, func(o *Options) { o.CPU, o.Memory, o.RuntimeClass = "2", "1Gi", "confidential-sandbox" })

	for name, p := range pods {
		r := p.Spec.Containers[0].Resources
		if r.Requests["cpu"] != "2" || r.Limits["cpu"] != "2" || r.Requests["memory"] != "1Gi" || r.Limits["memory"] != "1Gi" {
			t.Errorf("%s resources: %+v", name, r)
		}
	}
	if pods["sandboxed"].Spec.RuntimeClassName != "confidential-sandbox" {
		t.Errorf("runtime class: %q", pods["sandboxed"].Spec.RuntimeClassName)
	}

	onlyMemory := render(t, func(o *Options) { o.Memory = "512Mi" })["sandboxed"].Spec.Containers[0].Resources
	if onlyMemory.Requests["memory"] != "512Mi" || onlyMemory.Requests["cpu"] != "" {
		t.Errorf("only memory: %+v", onlyMemory)
	}
}

func TestWarmPool(t *testing.T) {
	render := func(o *Options) string {
		out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(o)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	options := NewApp().Options.(*Options)

	if out := render(options); strings.Contains(out, "SandboxWarmPool") || strings.Count(out, "kind: Pod") != 3 {
		t.Errorf("without the flag:\n%s", out)
	}

	options.WarmPool = 5
	out := render(options)
	for _, want := range []string{"kind: SandboxTemplate", "kind: SandboxWarmPool", "replicas: 5", "name: nitro-sandbox-pool",
		"runtimeClassName: isolated-sandbox", `sandbox.amazonaws.com/network-isolated: "true"`} {
		if !strings.Contains(out, want) {
			t.Errorf("the warm pool lacks %q", want)
		}
	}
	for _, doc := range strings.Split(out, "\n---\n") {
		var object map[string]any
		if err := yaml.Unmarshal([]byte(doc), &object); err != nil || object["kind"] == nil {
			t.Errorf("not a valid object: %v\n%s", err, doc)
		}
	}
}

func TestSupported(t *testing.T) {
	old := &types.Cluster{Name: awssdk.String("demo"), Version: awssdk.String("1.35")}
	if err := supported(old); err == nil || !strings.Contains(err.Error(), "need 1.36 or later") {
		t.Errorf("1.35: %v", err)
	}
	for _, v := range []string{"1.36", "1.37"} {
		if err := supported(&types.Cluster{Name: awssdk.String("demo"), Version: awssdk.String(v)}); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	if err := supported(nil); err != nil {
		t.Errorf("no cluster: %v", err)
	}
}
