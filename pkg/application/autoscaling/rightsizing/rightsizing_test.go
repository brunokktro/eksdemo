package rightsizing

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/template"
)

func cluster(version string, autoMode bool) *types.Cluster {
	c := &types.Cluster{Name: awssdk.String("demo"), Version: awssdk.String(version)}
	if autoMode {
		c.ComputeConfig = &types.ComputeConfigResponse{Enabled: awssdk.Bool(true)}
	}
	return c
}

func TestSupported(t *testing.T) {
	tests := []struct {
		name    string
		cluster *types.Cluster
		wantErr string
	}{
		{name: "Auto Mode on the minimum version", cluster: cluster("1.36", true)},
		{name: "Auto Mode on a later version", cluster: cluster("1.37", true)},
		{name: "Auto Mode on an older version", cluster: cluster("1.35", true), wantErr: "needs 1.36 or later"},
		{name: "cluster with node groups", cluster: cluster("1.36", false), wantErr: "does not run EKS Auto Mode"},
		{name: "no cluster looked up"},
	}

	for _, tt := range tests {
		err := supported(tt.cluster)
		if (err == nil) != (tt.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
			t.Errorf("%s: error = %v, want %q", tt.name, err, tt.wantErr)
		}
	}
}

func TestManifest(t *testing.T) {
	render := func(o *Options) string {
		out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(o)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	everywhere := render(&Options{Mode: "Recommend"})
	if !strings.Contains(everywhere, "mode: Recommend") || strings.Contains(everywhere, "namespaceSelector") {
		t.Errorf("policy for every namespace:\n%s", everywhere)
	}

	oneNamespace := render(&Options{Mode: "Apply", TargetNamespace: "inflate"})
	for _, want := range []string{"mode: Apply", "namespaceSelector:", "kubernetes.io/metadata.name: inflate"} {
		if !strings.Contains(oneNamespace, want) {
			t.Errorf("policy for one namespace lacks %q:\n%s", want, oneNamespace)
		}
	}
}
