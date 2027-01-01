package installer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
)

const rendered = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: one\ndata:\n  b: \"2\"\n  a: \"1\"\n"

// A kustomization that renders to nothing is no post-render: the manifests go to the cluster as the chart
// rendered them, byte for byte.
func TestAnEmptyKustomizationLeavesTheChartAsItIs(t *testing.T) {
	for _, kustomization := range []string{"", "\n", "{{- if false }}resources: [manifest.yaml]{{ end }}\n"} {
		i := &HelmInstaller{PostRenderKustomize: &template.TextTemplate{Template: kustomization}}
		out, err := i.Run(bytes.NewBufferString(rendered))
		if err != nil {
			t.Fatal(err)
		}
		if out.String() != rendered {
			t.Errorf("with the kustomization %q the manifests changed:\n%s", kustomization, out)
		}
	}
}

// One that renders to something is applied.
func TestAKustomizationIsApplied(t *testing.T) {
	i := &HelmInstaller{PostRenderKustomize: &template.TextTemplate{Template: "resources:\n- manifest.yaml\nnamePrefix: x-\n"}}
	out, err := i.Run(bytes.NewBufferString(rendered))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "name: x-one") {
		t.Errorf("the kustomization was not applied:\n%s", out)
	}
}
