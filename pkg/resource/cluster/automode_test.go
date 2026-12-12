package cluster

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/eksctl"
)

func render(t *testing.T, change func(*ClusterOptions)) string {
	t.Helper()
	res := NewResource()
	options := res.Options.(*ClusterOptions)
	options.ClusterName = "demo"
	change(options)

	out, err := res.Manager.(*eksctl.ResourceManager).ConfigTemplate.Render(options)
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	return out
}

func TestEksctlConfigAutoMode(t *testing.T) {
	out := render(t, func(o *ClusterOptions) { o.AutoMode = true })

	for _, want := range []string{"autoModeConfig:\n  enabled: true", "withOIDC: true", "cloudWatch:"} {
		if !strings.Contains(out, want) {
			t.Errorf("Auto Mode config lacks %q:\n%s", want, out)
		}
	}
	// Auto Mode runs the network plugin and the nodes: the config must not ask for either
	for _, unwanted := range []string{"managedNodeGroups", "vpc-cni", "addons:"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("Auto Mode config has %q:\n%s", unwanted, out)
		}
	}
}

func TestEksctlConfigAutoModeKeepsRequestedAddons(t *testing.T) {
	out := render(t, func(o *ClusterOptions) { o.AutoMode = true; o.Addons = []string{"metrics-server"} })

	if !strings.Contains(out, "addons:\n- name: metrics-server") {
		t.Errorf("Auto Mode config lost the add-on asked for with --addons:\n%s", out)
	}
}

func TestEksctlConfigDefaultIsUnchanged(t *testing.T) {
	out := render(t, func(o *ClusterOptions) {})

	for _, want := range []string{"\naddons:\n- name: vpc-cni", "managedNodeGroups:\n- name: main"} {
		if !strings.Contains(out, want) {
			t.Errorf("default config lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "autoModeConfig") {
		t.Errorf("default config has autoModeConfig:\n%s", out)
	}
}
