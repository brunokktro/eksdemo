package nodegroup

import (
	"encoding/json"
	"testing"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

func TestKubernetesMinorAtLeast(t *testing.T) {
	tests := []struct {
		version string
		minor   int
		want    bool
	}{
		// Amazon Linux 2 has no EKS optimized AMI from 1.33 on: 1.32 is the last allowed version.
		{version: "1.32", minor: 33, want: false},
		{version: "1.33", minor: 33, want: true},
		{version: "1.35", minor: 33, want: true},
		{version: "1.9", minor: 33, want: false},
		{version: "1.100", minor: 33, want: true},
		{version: "1.33.2", minor: 33, want: true},
		{version: "", minor: 33, want: false},
		{version: "1", minor: 33, want: false},
		{version: "1.x", minor: 33, want: false},
	}

	for _, tt := range tests {
		if got := kubernetesMinorAtLeast(tt.version, tt.minor); got != tt.want {
			t.Errorf("kubernetesMinorAtLeast(%q, %d) = %v, want %v", tt.version, tt.minor, got, tt.want)
		}
	}
}

func TestWindowsIPAMConfig(t *testing.T) {
	tests := []struct {
		name        string
		current     string
		wantEnabled bool
		wantErr     bool
		// Keys expected in the returned values when a change is needed.
		wantKeys map[string]interface{}
	}{
		{
			name:     "no configuration yet",
			wantKeys: map[string]interface{}{"enableWindowsIpam": "true"},
		},
		{
			name:     "blank configuration",
			current:  "  \n",
			wantKeys: map[string]interface{}{"enableWindowsIpam": "true"},
		},
		{
			name:    "JSON with other values, which must be kept",
			current: `{"enableNetworkPolicy":"true","env":{"ENABLE_PREFIX_DELEGATION":"true"}}`,
			wantKeys: map[string]interface{}{
				"enableWindowsIpam":   "true",
				"enableNetworkPolicy": "true",
				"env":                 map[string]interface{}{"ENABLE_PREFIX_DELEGATION": "true"},
			},
		},
		{
			name:     "YAML configuration",
			current:  "enableNetworkPolicy: \"true\"\n",
			wantKeys: map[string]interface{}{"enableWindowsIpam": "true", "enableNetworkPolicy": "true"},
		},
		{
			name:     "explicitly disabled",
			current:  `{"enableWindowsIpam":"false"}`,
			wantKeys: map[string]interface{}{"enableWindowsIpam": "true"},
		},
		{name: "already enabled as a string", current: `{"enableWindowsIpam":"true"}`, wantEnabled: true},
		{name: "already enabled as a boolean", current: "enableWindowsIpam: true\n", wantEnabled: true},
		{name: "not a mapping", current: "- a\n- b\n", wantErr: true},
	}

	for _, tt := range tests {
		values, enabled, err := windowsIPAMConfig(tt.current)
		if (err != nil) != tt.wantErr {
			t.Errorf("%s: error = %v, wantErr %v", tt.name, err, tt.wantErr)
			continue
		}
		if enabled != tt.wantEnabled {
			t.Errorf("%s: enabled = %v, want %v", tt.name, enabled, tt.wantEnabled)
		}
		if tt.wantKeys == nil {
			continue
		}

		got := map[string]interface{}{}
		if err := json.Unmarshal([]byte(values), &got); err != nil {
			t.Errorf("%s: returned values are not JSON: %v", tt.name, err)
			continue
		}
		want, _ := json.Marshal(tt.wantKeys)
		have, _ := json.Marshal(got)
		if string(want) != string(have) {
			t.Errorf("%s: values = %s, want %s", tt.name, have, want)
		}
	}
}

func TestUpdateErrors(t *testing.T) {
	if got := updateErrors(nil); got != "" {
		t.Errorf("updateErrors(nil) = %q, want empty", got)
	}

	msg := "conflict on ConfigMap"
	got := updateErrors([]ekstypes.ErrorDetail{{ErrorCode: ekstypes.ErrorCodeConfigurationConflict, ErrorMessage: &msg}})
	if want := ": ConfigurationConflict: conflict on ConfigMap"; got != want {
		t.Errorf("updateErrors() = %q, want %q", got, want)
	}
}

// Fork issue 39: Linux Pods were scheduled on Windows nodes, where they never start, and a Classic Load Balancer
// sent requests through them. A Windows node group is tainted and left out of the load balancers by default.
func TestKeepLinuxPodsOffWindows(t *testing.T) {
	for _, tt := range []struct {
		name     string
		os       string
		noTaints bool
		want     bool
	}{
		{"Windows Server 2025", "WindowsServer2025CoreContainer", false, true},
		{"Windows Server 2022", "WindowsServer2022FullContainer", false, true},
		{"Windows with --no-taints", "WindowsServer2025CoreContainer", true, false},
		{"Amazon Linux 2023", "AmazonLinux2023", false, false},
		{"Bottlerocket", "Bottlerocket", false, false},
	} {
		o := &NodegroupOptions{OperatingSystem: tt.os, NoTaints: tt.noTaints}
		o.keepLinuxPodsOffWindows()

		tainted := len(o.Taints) == 1 && o.Taints[0] == WindowsTaint
		if tainted != tt.want || o.NoExternalLoadBalancers != tt.want {
			t.Errorf("%s: taints = %v, left out of load balancers = %v, want both %v", tt.name, o.Taints, o.NoExternalLoadBalancers, tt.want)
		}
	}
}
