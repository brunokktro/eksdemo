package application

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
)

func TestAutoModeConflict(t *testing.T) {
	autoMode := &types.Cluster{Name: awssdk.String("demo"), ComputeConfig: &types.ComputeConfigResponse{Enabled: awssdk.Bool(true)}}
	autoModeOff := &types.Cluster{Name: awssdk.String("demo"), ComputeConfig: &types.ComputeConfigResponse{Enabled: awssdk.Bool(false)}}
	nodeGroups := &types.Cluster{Name: awssdk.String("demo")}
	hint := "Use the built-in one"

	tests := []struct {
		name       string
		insteadUse string
		cluster    *types.Cluster
		wantErr    bool
	}{
		{name: "built-in application on an Auto Mode cluster", insteadUse: hint, cluster: autoMode, wantErr: true},
		{name: "other application on an Auto Mode cluster", cluster: autoMode},
		{name: "built-in application, Auto Mode turned off", insteadUse: hint, cluster: autoModeOff},
		{name: "built-in application on a cluster with node groups", insteadUse: hint, cluster: nodeGroups},
		{name: "cluster not looked up", insteadUse: hint},
	}

	for _, tt := range tests {
		err := autoModeConflict(tt.insteadUse, tt.cluster)
		if (err != nil) != tt.wantErr {
			t.Errorf("%s: error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
		if err != nil && !(strings.Contains(err.Error(), `"demo"`) && strings.Contains(err.Error(), hint)) {
			t.Errorf("%s: the error does not name the cluster and what to use instead: %v", tt.name, err)
		}
	}
}

func TestPreDependenciesOnAutoMode(t *testing.T) {
	o := &ApplicationOptions{
		ClusterName:       "demo",
		BuiltIntoAutoMode: "Use the built-in one",
		Cluster:           &types.Cluster{Name: awssdk.String("demo"), ComputeConfig: &types.ComputeConfigResponse{Enabled: awssdk.Bool(true)}},
	}
	if err := o.PreDependencies(Install); err == nil {
		t.Error("install: expected the install to stop on an Auto Mode cluster")
	}
	// Uninstall must keep working: the application may have been installed before Auto Mode was turned on.
	if err := o.PreDependencies(Uninstall); err != nil {
		t.Errorf("uninstall: unexpected error %v", err)
	}
}

func TestAddonConflict(t *testing.T) {
	installed := []string{"coredns", "kube-proxy", "metrics-server", "vpc-cni"}

	tests := []struct {
		name      string
		addon     string
		installed []string
		wantErr   bool
	}{
		{name: "add-on is on the cluster", addon: "metrics-server", installed: installed, wantErr: true},
		{name: "add-on is not on the cluster", addon: "aws-ebs-csi-driver", installed: installed},
		{name: "name that is only a prefix of an add-on", addon: "metrics", installed: installed},
		{name: "cluster without add-ons", addon: "metrics-server"},
	}

	for _, tt := range tests {
		err := addonConflict(tt.addon, "demo", tt.installed)
		if (err != nil) != tt.wantErr {
			t.Errorf("%s: error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
		if err != nil && !strings.Contains(err.Error(), `add-on "`+tt.addon+`"`) {
			t.Errorf("%s: the error does not name the add-on: %v", tt.name, err)
		}
	}
}

func TestPreDependenciesWithoutAddonName(t *testing.T) {
	// An application without an add-on equivalent must not call AWS at all.
	o := &ApplicationOptions{ClusterName: "demo"}
	if err := o.PreDependencies(Install); err != nil {
		t.Errorf("install: unexpected error %v", err)
	}

	// Uninstall never checks the add-on, even when the application has one.
	o.EksAddonName = "metrics-server"
	if err := o.PreDependencies(Uninstall); err != nil {
		t.Errorf("uninstall: unexpected error %v", err)
	}
}

// The defect this guards against: a locked version was refused even when the flag was not used, so the only
// application with a locked version, flux-controllers, could not be installed at all.
func TestLockedVersionFlag(t *testing.T) {
	kubernetesVersion := "1.35"
	o := &ApplicationOptions{
		Cluster:         &types.Cluster{Version: &kubernetesVersion},
		DefaultVersion:  &LatestPrevious{LatestChart: "2.20.0", Latest: "v2.10.0", PreviousChart: "1.0.0", Previous: "v0.31.3"},
		LockVersionFlag: true,
	}
	flag := o.NewVersionFlag()

	if err := flag.Validate(nil, nil); err != nil {
		t.Fatalf("without the flag: unexpected error: %v", err)
	}
	if o.Version != "v2.10.0" {
		t.Errorf("without the flag: version = %q, want the default v2.10.0", o.Version)
	}

	o.Version = "v9.9.9"
	if err := flag.Validate(nil, nil); err == nil {
		t.Error("with the flag: a locked version was changed")
	}
}

func TestPodIdentityAnnotationAndDependency(t *testing.T) {
	o := &ApplicationOptions{Account: "123456789012", ClusterName: "blue", Namespace: "awslb", Partition: "aws",
		Region: "us-east-2", ServiceAccount: "controller"}
	dependency := irsa.NewResourceWithOptions(&irsa.IrsaOptions{})

	if got := o.IrsaAnnotation(); !strings.HasPrefix(got, "eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/") {
		t.Errorf("default annotation = %q", got)
	}
	o.AssignCommonResourceOptions(dependency)
	if dependency.Options.(*irsa.IrsaOptions).PodIdentity {
		t.Error("the dependency is of Pod Identity without the flag")
	}

	o.PodIdentity = true
	for _, got := range []string{o.IrsaAnnotation(), o.IrsaAnnotationFor("other")} {
		if strings.Contains(got, "role-arn") || !strings.HasPrefix(got, "eksdemo.io/pod-identity-role: ") {
			t.Errorf("annotation with Pod Identity = %q", got)
		}
	}
	if o.IrsaAnnotation() == o.IrsaAnnotationFor("other") {
		t.Error("two service accounts got the note of one role")
	}
	o.AssignCommonResourceOptions(dependency)
	if !dependency.Options.(*irsa.IrsaOptions).PodIdentity {
		t.Error("the flag did not reach the dependency")
	}
}
