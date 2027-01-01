package cloud_map_mcs

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kustomize"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type object struct {
	Kind     string
	Metadata struct {
		Name        string
		Namespace   string
		Annotations map[string]string
	}
	Data map[string]string
	Spec struct {
		Value    string
		Template struct {
			Spec struct {
				NodeSelector map[string]string
				Containers   []struct{ Image string }
			}
		}
	}
}

// rendered returns the objects of one step of the install, by "Kind/name", on cluster "blue" of us-east-2.
func rendered(t *testing.T, step int) map[string]object {
	t.Helper()
	app := NewApp()
	options := app.Options.(*Options)
	options.Account, options.Partition, options.Region, options.ClusterName = "123456789012", "aws", "us-east-2", "blue"

	manifest := app.Installer.(*installer.Sequence).Installers[step].(*installer.ManifestInstaller)
	out, err := manifest.ResourceTemplate.Render(options)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.KustomizeTemplate != nil {
		k, err := manifest.KustomizeTemplate.Render(options)
		if err != nil {
			t.Fatal(err)
		}
		if out, err = kustomize.Kustomize(out, k); err != nil {
			t.Fatal(err)
		}
	}

	objects := map[string]object{}
	for _, doc := range strings.Split(out, "\n---\n") {
		if strings.TrimSpace(strings.TrimPrefix(doc, "---")) == "" {
			continue
		}
		var o object
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("%v\n%s", err, doc)
		}
		objects[o.Kind+"/"+o.Metadata.Name] = o
	}

	return objects
}

// What the release of the project needs on an EKS cluster, and what it must keep.
func TestTheControllerOnEKS(t *testing.T) {
	objects := rendered(t, 0)

	if _, found := objects["Namespace/cloud-map-mcs-system"]; found {
		t.Error("the manifest has the Namespace, which Helm creates: the install would fail on it")
	}
	if region := objects["ConfigMap/cloud-map-mcs-aws-config"].Data["AWS_REGION"]; region != "us-east-2" {
		t.Errorf("the controller is told the Region %q", region)
	}
	role := objects["ServiceAccount/cloud-map-mcs-controller-manager"].Metadata.Annotations["eks.amazonaws.com/role-arn"]
	// The name of a role has at most 64 characters, so the end of this one is cut and gets a hash.
	if name := strings.TrimPrefix(role, "arn:aws:iam::123456789012:role/"); !strings.HasPrefix(name, "eksdemo.us-east-2.blue.cloud-map-mcs-system.cloud-map-m") || len(name) > 64 {
		t.Errorf("the role of the controller is %q", role)
	}
	controller := objects["Deployment/cloud-map-mcs-controller-manager"].Spec.Template.Spec
	if controller.NodeSelector["kubernetes.io/arch"] != "amd64" {
		t.Errorf("the controller, whose image is amd64 only, may run on %v", controller.NodeSelector)
	}
	images := []string{}
	for _, c := range controller.Containers {
		images = append(images, c.Image)
	}
	if !strings.Contains(strings.Join(images, " "), "ghcr.io/aws/aws-cloud-map-mcs-controller-for-k8s:"+Version) {
		t.Errorf("the images of the controller are %v, and Version is %s", images, Version)
	}

	for _, name := range []string{
		"CustomResourceDefinition/serviceexports.multicluster.x-k8s.io", "CustomResourceDefinition/serviceimports.multicluster.x-k8s.io",
		"CustomResourceDefinition/clusterproperties.about.k8s.io", "ClusterRole/cloud-map-mcs-manager-role",
		"Deployment/coredns-multicluster", "Service/coredns-multicluster", "ClusterRoleBinding/cloud-map-mcs-coredns-multicluster",
	} {
		if _, found := objects[name]; !found {
			t.Errorf("the manifest has no %s", name)
		}
	}
	if len(objects) != 21 {
		t.Errorf("the manifest has %d objects, want the 15 of the release without its Namespace and the 6 of the DNS", len(objects))
	}
}

// The CoreDNS for the cluster set answers for that zone only, and gives the addresses of an imported Service
// in another order each time.
func TestTheCorefileOfTheClusterSet(t *testing.T) {
	corefile := rendered(t, 0)["ConfigMap/coredns-multicluster"].Data["Corefile"]
	for _, want := range []string{"clusterset.local:53 {", "multicluster clusterset.local", "loadbalance"} {
		if !strings.Contains(corefile, want) {
			t.Errorf("the Corefile has no %q:\n%s", want, corefile)
		}
	}
	if strings.Contains(corefile, ".:53") || strings.Contains(corefile, "forward") {
		t.Errorf("the CoreDNS of the cluster set answers for more than its zone:\n%s", corefile)
	}
	if dns := rendered(t, 0)["Service/coredns-multicluster"]; dns.Metadata.Name != dnsService || dns.Metadata.Namespace != "cloud-map-mcs-system" {
		t.Errorf("the DNS step looks for the Service %q, and the manifest has %q in %q", dnsService, dns.Metadata.Name, dns.Metadata.Namespace)
	}
}

func TestTheClusterAndItsSet(t *testing.T) {
	objects := rendered(t, 1)
	if got := objects["ClusterProperty/cluster.clusterset.k8s.io"].Spec.Value; got != "blue" {
		t.Errorf("the cluster says its name is %q", got)
	}
	if got := objects["ClusterProperty/clusterset.k8s.io"].Spec.Value; got != "eksdemo" {
		t.Errorf("the cluster says its set is %q", got)
	}
}

// The policy of the role has the nine calls of the controller, and none that deletes or that is of another service.
func TestThePolicyOfTheController(t *testing.T) {
	var policy struct {
		Statement []struct {
			Effect string
			Action []string
		}
	}
	out, err := (&template.TextTemplate{Template: policyDocument}).Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(out), &policy); err != nil {
		t.Fatal(err)
	}
	if len(policy.Statement) != 1 || policy.Statement[0].Effect != "Allow" || len(policy.Statement[0].Action) != 9 {
		t.Fatalf("the policy is %+v", policy)
	}
	for _, action := range policy.Statement[0].Action {
		if !strings.HasPrefix(action, "servicediscovery:") || strings.Contains(action, "*") || strings.Contains(action, "Delete") {
			t.Errorf("the controller may %s", action)
		}
	}
}

func TestTheFlagsOfTheInstall(t *testing.T) {
	for _, name := range []string{"", "Blue", "a_b", "-a", strings.Repeat("a", 64)} {
		o := &Options{ClusterSet: name}
		// A cluster that is not there fails before the name is looked at, so the check is the pattern itself.
		if dnsLabel.MatchString(o.ClusterSet) {
			t.Errorf("%q is taken as the name of a cluster set", name)
		}
	}
	for _, name := range []string{"eksdemo", "a", "team-1", strings.Repeat("a", 63)} {
		if !dnsLabel.MatchString(name) {
			t.Errorf("%q is refused as the name of a cluster set", name)
		}
	}
}

// An uninstall is refused while a Service is exported, and the message names what to delete.
func TestAnUninstallWithExports(t *testing.T) {
	if err := stillExported(nil); err != nil {
		t.Errorf("a cluster that exports nothing is refused: %v", err)
	}
	err := stillExported([]string{"mcs-demo/hello", "shop/cart"})
	if err == nil || !strings.Contains(err.Error(), "mcs-demo/hello, shop/cart") || !strings.Contains(err.Error(), "ServiceExport") {
		t.Errorf("the error is %v", err)
	}
}

var _ application.Installer = &clusterDNS{}
