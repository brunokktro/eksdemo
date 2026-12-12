package cluster

import (
	"errors"
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

func TestKarpenterCleanupContext(t *testing.T) {
	withNodeGroups := &ekstypes.Cluster{Name: awssdk.String("demo")}
	autoMode := &ekstypes.Cluster{Name: awssdk.String("demo"), ComputeConfig: &ekstypes.ComputeConfigResponse{Enabled: awssdk.Bool(true)}}

	found := func(*ekstypes.Cluster) (string, error) { return "demo-context", nil }
	missing := func(*ekstypes.Cluster) (string, error) { return "", nil }
	broken := func(*ekstypes.Cluster) (string, error) { return "", errors.New("no kubeconfig") }
	mustNotLookUp := func(*ekstypes.Cluster) (string, error) {
		t.Error("the kubeconfig was read for a cluster that needs no cleanup")
		return "other-cluster", nil
	}

	tests := []struct {
		name        string
		cluster     *ekstypes.Cluster
		contextFor  func(*ekstypes.Cluster) (string, error)
		wantContext string
		wantSkip    string
	}{
		{name: "cluster with a kubeconfig context", cluster: withNodeGroups, contextFor: found, wantContext: "demo-context"},
		{name: "cluster without a kubeconfig context", cluster: withNodeGroups, contextFor: missing, wantSkip: "no kubeconfig context"},
		{name: "kubeconfig cannot be read", cluster: withNodeGroups, contextFor: broken, wantSkip: "no kubeconfig context"},
		{name: "Auto Mode cluster", cluster: autoMode, contextFor: mustNotLookUp, wantSkip: "Auto Mode"},
		{name: "cluster that is not in EKS", contextFor: mustNotLookUp, wantSkip: "not in EKS"},
	}

	for _, tt := range tests {
		kubeContext, skip := karpenterCleanupContext("demo", tt.cluster, tt.contextFor)
		if kubeContext != tt.wantContext {
			t.Errorf("%s: context = %q, want %q", tt.name, kubeContext, tt.wantContext)
		}
		if (tt.wantSkip == "") != (skip == "") || !strings.Contains(skip, tt.wantSkip) {
			t.Errorf("%s: skip = %q, want it to contain %q", tt.name, skip, tt.wantSkip)
		}
		// The cleanup must never fall back to the current context, which is what an empty context means.
		if skip == "" && kubeContext == "" {
			t.Errorf("%s: cleanup would run in the current kubeconfig context", tt.name)
		}
	}
}

func TestWaitUntilGone(t *testing.T) {
	calls := 0
	goneOnThirdCall := func() (bool, error) { calls++; return calls < 3, nil }
	if err := waitUntilGone(goneOnThirdCall, time.Second, time.Millisecond); err != nil || calls != 3 {
		t.Errorf("gone on the third call: err = %v, calls = %d", err, calls)
	}

	never := func() (bool, error) { return true, nil }
	if err := waitUntilGone(never, 20*time.Millisecond, 5*time.Millisecond); err == nil || !strings.Contains(err.Error(), "still exists") {
		t.Errorf("never gone: err = %v, want a timeout", err)
	}

	denied := errors.New("access denied")
	if err := waitUntilGone(func() (bool, error) { return true, denied }, time.Second, time.Millisecond); !errors.Is(err, denied) {
		t.Errorf("describe fails: err = %v, want the error of the call", err)
	}
}

func TestControlPlaneLogGroup(t *testing.T) {
	if got := controlPlaneLogGroup("demo"); got != "/aws/eks/demo/cluster" {
		t.Errorf("log group = %q", got)
	}
}

func TestValidateHybrid(t *testing.T) {
	tests := []struct {
		name    string
		options ClusterOptions
		wantErr string
	}{
		{name: "no hybrid flags", options: ClusterOptions{VpcCidr: "192.168.0.0/16"}},
		{
			name:    "node and pod networks with a transit gateway",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}, HybridPodCIDRs: []string{"10.85.0.0/16", "10.86.0.0/16"}, HybridGatewayID: "tgw-0123456789abcdef0"},
		},
		{
			name:    "virtual private gateway",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}, HybridGatewayID: "vgw-0123456789abcdef0"},
		},
		{
			name:    "node network without a gateway",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}},
		},
		{
			name:    "pod network without node network",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridPodCIDRs: []string{"10.85.0.0/16"}},
			wantErr: "require --hybrid-node-cidrs",
		},
		{
			name:    "gateway without node network",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridGatewayID: "tgw-0123456789abcdef0"},
			wantErr: "require --hybrid-node-cidrs",
		},
		{
			name:    "internet gateway is not a hybrid gateway",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}, HybridGatewayID: "igw-123"},
			wantErr: "must be a transit gateway",
		},
		{
			name:    "node network inside the VPC CIDR",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"192.168.10.0/24"}},
			wantErr: "overlaps the VPC CIDR",
		},
		{
			name:    "node network containing the VPC CIDR",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"192.0.0.0/8"}},
			wantErr: "overlaps the VPC CIDR",
		},
		{
			name:    "pod network inside the node network",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}, HybridPodCIDRs: []string{"10.80.4.0/24"}},
			wantErr: "overlaps 10.80.0.0/16",
		},
		{
			name:    "IPv6 network",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"fd00::/64"}},
			wantErr: "not a valid IPv4 CIDR",
		},
		{
			name:    "not a CIDR",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0"}},
			wantErr: "not a valid IPv4 CIDR",
		},
		{
			name:    "IPv6 cluster",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}, IPv6: true},
			wantErr: "can't be combined",
		},
		{
			name:    "private cluster",
			options: ClusterOptions{VpcCidr: "192.168.0.0/16", HybridNodeCIDRs: []string{"10.80.0.0/16"}, Private: true},
			wantErr: "can't be combined",
		},
	}

	for _, tt := range tests {
		err := tt.options.validateHybrid()
		switch {
		case tt.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error: %v", tt.name, err)
		case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
			t.Errorf("%s: error = %v, want it to contain %q", tt.name, err, tt.wantErr)
		}
	}
}
