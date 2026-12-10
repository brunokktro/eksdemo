package cluster

import (
	"strings"
	"testing"
)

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
