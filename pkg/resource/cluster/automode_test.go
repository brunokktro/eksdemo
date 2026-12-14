package cluster

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"sigs.k8s.io/yaml"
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

func TestAutoModeClasses(t *testing.T) {
	docs := strings.Split(strings.TrimPrefix(autoModeClasses, "---\n"), "\n---\n")
	if len(docs) != 2 {
		t.Fatalf("got %d documents, want 2", len(docs))
	}

	type object struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name        string            `json:"name"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
		Spec struct {
			Controller string `json:"controller"`
		} `json:"spec"`
		Provisioner string `json:"provisioner"`
	}

	var ingressClass, storageClass object
	if err := yaml.Unmarshal([]byte(docs[0]), &ingressClass); err != nil {
		t.Fatalf("IngressClass is not valid YAML: %v", err)
	}
	if err := yaml.Unmarshal([]byte(docs[1]), &storageClass); err != nil {
		t.Fatalf("StorageClass is not valid YAML: %v", err)
	}

	// The names are what the applications of the catalog use by default on a cluster with node groups.
	if ingressClass.Kind != "IngressClass" || ingressClass.Metadata.Name != "alb" || ingressClass.Spec.Controller != "eks.amazonaws.com/alb" {
		t.Errorf("unexpected IngressClass: %+v", ingressClass)
	}
	if storageClass.Kind != "StorageClass" || storageClass.Metadata.Name != "gp3" || storageClass.Provisioner != "ebs.csi.eks.amazonaws.com" {
		t.Errorf("unexpected StorageClass: %+v", storageClass)
	}
	if storageClass.Metadata.Annotations["storageclass.kubernetes.io/is-default-class"] != "true" {
		t.Error("the StorageClass is not the default class")
	}
}

// A restricted public endpoint needs private access too: the nodes are in private subnets and reach the public
// endpoint through the NAT gateway, whose address is not in the list, so they would never join.
func TestEksctlConfigPublicAccessCIDRs(t *testing.T) {
	out := render(t, func(o *ClusterOptions) { o.PublicAccessCIDRs = []string{"203.0.113.10/32", "198.51.100.0/24"} })

	var config struct {
		VPC struct {
			ClusterEndpoints  map[string]bool `json:"clusterEndpoints"`
			PublicAccessCIDRs []string        `json:"publicAccessCIDRs"`
		} `json:"vpc"`
	}
	if err := yaml.Unmarshal([]byte(out), &config); err != nil {
		t.Fatalf("config is not YAML: %v\n%s", err, out)
	}
	if len(config.VPC.PublicAccessCIDRs) != 2 || config.VPC.PublicAccessCIDRs[0] != "203.0.113.10/32" {
		t.Errorf("publicAccessCIDRs = %v, want the two CIDRs", config.VPC.PublicAccessCIDRs)
	}
	if !config.VPC.ClusterEndpoints["publicAccess"] || !config.VPC.ClusterEndpoints["privateAccess"] {
		t.Errorf("clusterEndpoints = %v, want public and private access", config.VPC.ClusterEndpoints)
	}

	if def := render(t, func(o *ClusterOptions) {}); strings.Contains(def, "clusterEndpoints") || strings.Contains(def, "publicAccessCIDRs") {
		t.Errorf("default config restricts the endpoint:\n%s", def)
	}
}
