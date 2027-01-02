package application

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

func addonApp() *Application {
	return &Application{
		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{CommonOptions: resource.CommonOptions{Name: "one"}}),
		},
		Options: &ApplicationOptions{
			Account: "123456789012", ClusterName: "blue", Namespace: "kube-system", Partition: "aws", Region: "us-east-2",
			ServiceAccount: "ebs-csi-controller-sa", EksAddonName: "aws-ebs-csi-driver",
		},
	}
}

func TestAddonRoleARN(t *testing.T) {
	a := addonApp()
	a.AssignCommonResourceOptions(a.Dependencies[0])

	want := "arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.kube-system.ebs-csi-controller-sa"
	if got := a.addonRoleARN(); got != want {
		t.Errorf("role = %q, want %q", got, want)
	}

	// With EKS Pod Identity the association gives the role, and the add-on is not told of one.
	a.Common().PodIdentity = true
	if got := a.addonRoleARN(); got != "" {
		t.Errorf("role with Pod Identity = %q, want none", got)
	}

	// The role of another service account of the application is not the role of the add-on.
	a = addonApp()
	a.Dependencies[0].Options.(*irsa.IrsaOptions).ServiceAccount = "efs-csi-node-sa"
	a.AssignCommonResourceOptions(a.Dependencies[0])
	if got := a.addonRoleARN(); got != "" {
		t.Errorf("role of another service account = %q, want none", got)
	}

	// An application with no IAM role.
	a = addonApp()
	a.Dependencies = nil
	if got := a.addonRoleARN(); got != "" {
		t.Errorf("role with no dependency = %q, want none", got)
	}
}

func TestAddonConfig(t *testing.T) {
	a := addonApp()
	if got, err := a.addonConfig(); err != nil || got != "" {
		t.Errorf("no template and no flag: %q, %v", got, err)
	}

	a.AddonConfigTemplate = &template.TextTemplate{Template: "\n{\"namespace\":\"{{ .Namespace }}\"}\n"}
	if got, err := a.addonConfig(); err != nil || got != `{"namespace":"kube-system"}` {
		t.Errorf("from the template: %q, %v", got, err)
	}

	a.Common().AddonConfig = `{"replicaCount":3}`
	if got, err := a.addonConfig(); err != nil || got != `{"replicaCount":3}` {
		t.Errorf("the flag does not win over the template: %q, %v", got, err)
	}
}

func TestAddonFlags(t *testing.T) {
	flags := func(o *ApplicationOptions) string {
		c := &cobra.Command{}
		o.DisableVersionFlag = true
		o.AddInstallFlags(c, nil, ManifestInstaller)
		return c.Flags().FlagUsages()
	}

	with := flags(&ApplicationOptions{EksAddonName: "metrics-server"})
	if !strings.Contains(with, "--addon ") || !strings.Contains(with, "--addon-config") || !strings.Contains(with, `"metrics-server"`) {
		t.Errorf("an application with an add-on has no add-on flags:\n%s", with)
	}

	without := flags(&ApplicationOptions{})
	if strings.Contains(without, "--addon") {
		t.Errorf("an application with no add-on has add-on flags:\n%s", without)
	}
	if strings.Contains(without, "--pod-identity") {
		t.Errorf("an application that was not run with Pod Identity has the flag:\n%s", without)
	}
	if !strings.Contains(flags(&ApplicationOptions{PodIdentitySupported: true}), "--pod-identity") {
		t.Error("an application that supports Pod Identity has no flag")
	}
}

func TestAddonConfigNeedsAddon(t *testing.T) {
	o := &ApplicationOptions{EksAddonName: "metrics-server", AddonConfig: "{}"}
	var failed error
	for _, f := range o.newAddonFlags() {
		if err := f.ValidateFlag(nil, nil); err != nil {
			failed = err
		}
	}
	if failed == nil || !strings.Contains(failed.Error(), `"addon"`) {
		t.Errorf("--addon-config without --addon: %v", failed)
	}

	o.Addon = true
	for _, f := range o.newAddonFlags() {
		if err := f.ValidateFlag(nil, nil); err != nil {
			t.Errorf("--addon-config with --addon: %v", err)
		}
	}
}
