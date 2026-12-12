package rancher

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

func TestValues(t *testing.T) {
	options := NewApp().Options.(*Options)
	options.Hostname = "lb-123.elb.us-east-1.amazonaws.com"
	options.BootstrapPassword = `pa"ss: word`
	options.Version = "v2.16.0"

	out, err := (&template.TextTemplate{Template: valuesTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}

	var values struct {
		Hostname          string `json:"hostname"`
		RancherImageTag   string `json:"rancherImageTag"`
		Replicas          int    `json:"replicas"`
		BootstrapPassword string `json:"bootstrapPassword"`
		Ingress           struct {
			IngressClassName string `json:"ingressClassName"`
			TLS              struct {
				Source string `json:"source"`
			} `json:"tls"`
		} `json:"ingress"`
	}
	if err := yaml.Unmarshal([]byte(out), &values); err != nil {
		t.Fatalf("values are not valid YAML: %v\n%s", err, out)
	}

	if values.Hostname != options.Hostname || values.RancherImageTag != "v2.16.0" || values.Replicas != 1 {
		t.Errorf("values: %+v", values)
	}
	// A password with quotes and a colon must reach the chart unchanged.
	if values.BootstrapPassword != options.BootstrapPassword {
		t.Errorf("password = %q, want %q", values.BootstrapPassword, options.BootstrapPassword)
	}
	if values.Ingress.IngressClassName != "nginx" || values.Ingress.TLS.Source != "rancher" {
		t.Errorf("ingress: %+v", values.Ingress)
	}
}

func TestDryRunWithoutACluster(t *testing.T) {
	options := NewApp().Options.(*Options)
	options.DryRun = true
	options.LoadBalancer = "not-a-namespace-and-name"

	if err := options.PreInstall(); err != nil {
		t.Fatal(err)
	}
	if options.Hostname != hostnamePlaceholder {
		t.Errorf("host name = %q, want the placeholder", options.Hostname)
	}

	options.Hostname = "rancher.example.com"
	if err := options.PreInstall(); err != nil || options.Hostname != "rancher.example.com" {
		t.Errorf("a host name given by the user was changed: %q %v", options.Hostname, err)
	}
	if !strings.Contains(hostnamePlaceholder, "load-balancer") {
		t.Error("the placeholder does not say what it stands for")
	}
}
