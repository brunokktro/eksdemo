package nodegroup

import (
	"errors"
	"strings"
	"testing"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

func TestANodeGroupOnAutoModeNeedsTheAddonsOfItsNodes(t *testing.T) {
	enabled, disabled := true, false
	auto := &ekstypes.Cluster{ComputeConfig: &ekstypes.ComputeConfigResponse{Enabled: &enabled}}
	off := &ekstypes.Cluster{ComputeConfig: &ekstypes.ComputeConfigResponse{Enabled: &disabled}}
	with := func(addons ...string) func(string) ([]string, error) {
		return func(string) ([]string, error) { return addons, nil }
	}
	never := func(string) ([]string, error) { return nil, errors.New("must not be called") }

	cases := []struct {
		name    string
		cluster *ekstypes.Cluster
		addons  func(string) ([]string, error)
		want    string // "" when the node group can be created
	}{
		{"node groups", &ekstypes.Cluster{}, never, ""},
		{"Auto Mode turned off", off, never, ""},
		// `create cluster` calls the same checks before the cluster exists.
		{"no cluster yet", nil, never, ""},
		{"Auto Mode as eksdemo creates it", auto, with(), "no vpc-cni and no kube-proxy add-on"},
		{"Auto Mode with one of the two", auto, with("vpc-cni", "coredns"), "no kube-proxy add-on"},
		{"Auto Mode with both", auto, with("kube-proxy", "vpc-cni"), ""},
	}
	for _, c := range cases {
		err := checkAutoMode(c.cluster, "demo", c.addons)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "nodeSelector")):
			t.Errorf("%s: got %v, want an error with %q and what to do", c.name, err, c.want)
		}
	}

	failing := func(string) ([]string, error) { return nil, errors.New("denied") }
	if err := checkAutoMode(auto, "demo", failing); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Errorf("a list of add-ons that fails is an error, not a yes: %v", err)
	}
}
