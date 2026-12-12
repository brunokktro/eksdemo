package retail_store

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type object struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name        string            `json:"name"`
		Namespace   string            `json:"namespace"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		Type             string `json:"type"`
		IngressClassName string `json:"ingressClassName"`
		Template         struct {
			Spec struct {
				NodeSelector map[string]string `json:"nodeSelector"`
			} `json:"spec"`
		} `json:"template"`
		Rules []struct {
			Host string `json:"host"`
		} `json:"rules"`
	} `json:"spec"`
}

func render(t *testing.T, change func(*application.ApplicationOptions)) (string, map[string]object) {
	t.Helper()
	app := NewApp()
	options := app.Options.(*application.ApplicationOptions)
	// The install command does this when it builds the flags.
	options.IngressOptions = application.NewIngressOptions(false)
	change(options)

	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}

	objects := map[string]object{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var o object
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("not valid YAML: %v\n%s", err, doc)
		}
		if o.Kind == "" {
			continue
		}
		objects[o.Kind+"/"+o.Metadata.Name] = o
	}

	return out, objects
}

func TestDefaultIsPrivate(t *testing.T) {
	out, objects := render(t, func(*application.ApplicationOptions) {})

	if len(objects) != 33 {
		t.Errorf("got %d objects, want the 33 of release %s", len(objects), Version)
	}
	if got := objects["Service/ui"].Spec.Type; got != "ClusterIP" {
		t.Errorf("ui Service type = %q, want ClusterIP", got)
	}
	if strings.Contains(out, "LoadBalancer") {
		t.Error("no load balancer is expected without --public, --nlb or --ingress-host")
	}
	if _, found := objects["Ingress/ui"]; found {
		t.Error("no Ingress is expected without --ingress-host")
	}
	// Helm puts every object in the namespace of the release, so the manifest must not set one.
	for name, o := range objects {
		if o.Metadata.Namespace != "" {
			t.Errorf("%s sets namespace %q", name, o.Metadata.Namespace)
		}
	}
}

func TestImages(t *testing.T) {
	out, _ := render(t, func(*application.ApplicationOptions) {})

	images := 0
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "image:") {
			continue
		}
		images++
		if !strings.Contains(line, `"public.ecr.aws/`) {
			t.Errorf("image not pulled from Amazon ECR Public: %s", line)
		}
		if strings.Contains(line, "retail-store-sample-") && !strings.HasSuffix(line, ":"+Version+`"`) {
			t.Errorf("image is not from release %s: %s", Version, line)
		}
	}
	if images != 10 {
		t.Errorf("got %d images, want 10", images)
	}
}

// Found on a real cluster with a Windows node group: 5 of the 10 Pods went to the Windows node.
func TestEveryPodSelectsLinuxNodes(t *testing.T) {
	_, objects := render(t, func(*application.ApplicationOptions) {})

	workloads := 0
	for name, o := range objects {
		if o.Kind != "Deployment" && o.Kind != "StatefulSet" {
			continue
		}
		workloads++
		if got := o.Spec.Template.Spec.NodeSelector["kubernetes.io/os"]; got != "linux" {
			t.Errorf("%s: nodeSelector kubernetes.io/os = %q, want linux", name, got)
		}
	}
	if workloads != 10 {
		t.Errorf("got %d Deployments and StatefulSets, want 10", workloads)
	}
}

func TestPublic(t *testing.T) {
	_, objects := render(t, func(o *application.ApplicationOptions) { o.Public = true })

	ui := objects["Service/ui"]
	if ui.Spec.Type != "LoadBalancer" {
		t.Errorf("ui Service type = %q, want LoadBalancer", ui.Spec.Type)
	}
}

func TestNLB(t *testing.T) {
	_, objects := render(t, func(o *application.ApplicationOptions) { o.NLB = true })

	ui := objects["Service/ui"]
	if ui.Spec.Type != "LoadBalancer" {
		t.Errorf("ui Service type = %q, want LoadBalancer", ui.Spec.Type)
	}
	if len(ui.Metadata.Annotations) == 0 {
		t.Error("ui Service has no load balancer annotations")
	}
}

func TestIngress(t *testing.T) {
	_, objects := render(t, func(o *application.ApplicationOptions) { o.IngressHost = "store.example.com" })

	if got := objects["Service/ui"].Spec.Type; got != "ClusterIP" {
		t.Errorf("ui Service type = %q, want ClusterIP behind the Ingress", got)
	}
	ingress, found := objects["Ingress/ui"]
	if !found {
		t.Fatal("no Ingress")
	}
	if ingress.Spec.IngressClassName != "alb" {
		t.Errorf("ingressClassName = %q, want alb", ingress.Spec.IngressClassName)
	}
	if len(ingress.Spec.Rules) != 1 || ingress.Spec.Rules[0].Host != "store.example.com" {
		t.Errorf("unexpected rules: %+v", ingress.Spec.Rules)
	}
}
