package application

import (
	"strings"
	"testing"
)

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
