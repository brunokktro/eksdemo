package kubecost_eks_amp

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

func values(t *testing.T, networkCosts bool) map[string]any {
	t.Helper()
	options, _ := newOptions()
	options.NetworkCosts = networkCosts

	out, err := (&template.TextTemplate{Template: valuesTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := yaml.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, out)
	}

	return v
}

// The agent of the network costs is a privileged Pod on every node, so it runs only when it was asked for.
func TestNetworkCostsAreOffUnlessAskedFor(t *testing.T) {
	for _, asked := range []bool{false, true} {
		enabled, found, _ := unstructured.NestedBool(values(t, asked), "networkCosts", "enabled")
		if !found || enabled != asked {
			t.Errorf("--network-costs=%v: networkCosts.enabled is %v (set: %v)", asked, enabled, found)
		}
	}

	// The image stays the one of public.ecr.aws, as every other image of this application.
	image, _, _ := unstructured.NestedString(values(t, true), "networkCosts", "image", "repository")
	if !strings.HasPrefix(image, "public.ecr.aws/kubecost/") {
		t.Errorf("the image of the agent is %q", image)
	}
}

// Traffic to an AWS service is named as that service, and the ranges of the other clouds are not loaded.
func TestNetworkCostsKnowTheAddressesOfAWS(t *testing.T) {
	services, _, _ := unstructured.NestedMap(values(t, true), "networkCosts", "config", "services")
	want := map[string]bool{"amazon-web-services": true, "google-cloud-services": false, "azure-cloud-services": false}
	for name, on := range want {
		if got, ok := services[name].(bool); !ok || got != on {
			t.Errorf("%s is %v, want %v", name, services[name], on)
		}
	}
}

func TestNetworkCostsNeedThePrometheusOfTheChart(t *testing.T) {
	if err := networkCostsNeedPrometheus(true, true); err == nil || !strings.Contains(err.Error(), "--no-prometheus") {
		t.Errorf("the two flags together: %v", err)
	}
	for _, c := range [][2]bool{{true, false}, {false, true}, {false, false}} {
		if err := networkCostsNeedPrometheus(c[0], c[1]); err != nil {
			t.Errorf("--network-costs=%v --no-prometheus=%v: %v", c[0], c[1], err)
		}
	}
}
