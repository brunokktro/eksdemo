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

// The defect: after "delete cluster" the account still had /aws/fluentbit/<cluster>/application and .../dataplane,
// which aws-fluent-bit had created.
func TestDeleteLogGroupsOfTheClusterOnly(t *testing.T) {
	account := map[string]bool{
		"/aws/fluentbit/demo/application":         true,
		"/aws/fluentbit/demo/dataplane":           true,
		"/aws/containerinsights/demo/performance": true,
		"/aws/fluentbit/demo2/application":        true, // another cluster, whose name starts the same way
		"/aws/eks/demo/cluster":                   true, // the control plane, deleted by its own step
		"/aws/lambda/of-the-user":                 true,
	}
	// Like the API with a prefix, and also like a careless caller: it returns more than the prefix asked for.
	list := func(prefix string) ([]string, error) {
		names := []string{}
		for name := range account {
			if strings.HasPrefix(name, strings.TrimSuffix(prefix, "/")) {
				names = append(names, name)
			}
		}
		return names, nil
	}
	del := func(name string) error { delete(account, name); return nil }

	deleted, err := deleteLogGroups(applicationLogGroupPrefixes("demo"), list, del)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(deleted) != 3 {
		t.Errorf("deleted %v, want the 3 groups of the cluster demo", deleted)
	}
	for _, kept := range []string{"/aws/fluentbit/demo2/application", "/aws/eks/demo/cluster", "/aws/lambda/of-the-user"} {
		if !account[kept] {
			t.Errorf("%s was deleted", kept)
		}
	}

	// A failure of one prefix does not stop the other one, and is reported.
	denied := errors.New("access denied")
	failing := func(prefix string) ([]string, error) {
		if strings.Contains(prefix, "fluentbit") {
			return nil, denied
		}
		return []string{"/aws/containerinsights/demo/host"}, nil
	}
	deleted, err = deleteLogGroups(applicationLogGroupPrefixes("demo"), failing, func(string) error { return nil })
	if !errors.Is(err, denied) || len(deleted) != 1 {
		t.Errorf("deleted %v with error %v, want 1 group and the error of the list", deleted, err)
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

// The stacks that go with a cluster are the ones eksdemo named after it, and a VPC peering that another
// cluster has with it. The stacks of eksctl are for eksctl to delete, and a cluster whose name starts with the
// name of this one is another cluster.
func TestStacksOfCluster(t *testing.T) {
	names := []string{
		"eksdemo-blue-zone-outage-experiments",
		"eksdemo-blue-vpc-peering-green",
		"eksdemo-green-vpc-peering-blue",
		"eksdemo-green-vpc-peering-red",
		"eksdemo-blue2-vpc-peering-green",
		"eksdemo-green-vpc-peering-blue2",
		"eksctl-blue-cluster",
		"eksctl-blue-nodegroup-main",
		"other-vpc-peering-blue",
		"eksdemo-kubecost-cur-access",
	}
	got := strings.Join(stacksOfCluster(names, "blue"), " ")
	if want := "eksdemo-blue-zone-outage-experiments eksdemo-blue-vpc-peering-green eksdemo-green-vpc-peering-blue"; got != want {
		t.Errorf("stacks of blue:\n got  %s\n want %s", got, want)
	}
	if got := stacksOfCluster(names, "yellow"); len(got) != 0 {
		t.Errorf("stacks of a cluster that has none: %v", got)
	}
}
