package subnet

import (
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func eni(ips []string, prefixes []string) types.NetworkInterface {
	out := types.NetworkInterface{}
	for _, ip := range ips {
		out.PrivateIpAddresses = append(out.PrivateIpAddresses,
			types.NetworkInterfacePrivateIpAddress{PrivateIpAddress: awssdk.String(ip)})
	}
	for _, p := range prefixes {
		out.Ipv4Prefixes = append(out.Ipv4Prefixes, types.Ipv4PrefixSpecification{Ipv4Prefix: awssdk.String(p)})
	}
	return out
}

func TestCountPrefixes(t *testing.T) {
	cases := []struct {
		name     string
		cidr     string
		enis     []types.NetworkInterface
		free     int
		assigned int
	}{
		// The first block has the four addresses that AWS keeps, the last one has the fifth.
		{name: "an empty /24", cidr: "10.0.0.0/24", free: 14},
		{name: "an empty /26", cidr: "10.1.255.192/26", free: 2},
		{name: "an empty /27 has two blocks, both with an address of AWS", cidr: "10.0.0.0/27", free: 0},
		{name: "an empty /28 is one block", cidr: "10.0.0.0/28", free: 0},
		{name: "an empty /19, the subnet of an eksdemo cluster", cidr: "192.168.96.0/19", free: 510},
		{name: "an empty /16", cidr: "10.0.0.0/16", free: 4094},

		{name: "an address in a block that AWS already took changes nothing", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.0.5", "10.0.0.250"}, nil)}, free: 14},
		{name: "one address takes its block", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.0.20"}, nil)}, free: 13},
		{name: "two addresses of one block take one block", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.0.17", "10.0.0.30"}, nil)}, free: 13},
		{name: "the first and the last address of a block are of that block", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.0.16"}, nil), eni([]string{"10.0.0.47"}, nil)}, free: 12},

		// The case of the count: 14 addresses in use out of 251, and no block left.
		{name: "a fragmented subnet has free addresses and no free block", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{
				"10.0.0.16", "10.0.0.32", "10.0.0.48", "10.0.0.64", "10.0.0.80", "10.0.0.96", "10.0.0.112",
				"10.0.0.128", "10.0.0.144", "10.0.0.160", "10.0.0.176", "10.0.0.192", "10.0.0.208", "10.0.0.224",
			}, nil)}, free: 0},
		// The same 14 addresses next to each other take one block.
		{name: "the same number of addresses, contiguous", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{
				"10.0.0.16", "10.0.0.17", "10.0.0.18", "10.0.0.19", "10.0.0.20", "10.0.0.21", "10.0.0.22",
				"10.0.0.23", "10.0.0.24", "10.0.0.25", "10.0.0.26", "10.0.0.27", "10.0.0.28", "10.0.0.29",
			}, nil)}, free: 13},

		{name: "a prefix takes its block and is counted", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.0.20"}, []string{"10.0.0.32/28", "10.0.0.64/28"})},
			free: 11, assigned: 2},
		{name: "prefixes of two interfaces", cidr: "192.168.96.0/19",
			enis: []types.NetworkInterface{
				eni([]string{"192.168.100.7"}, []string{"192.168.101.16/28"}),
				eni([]string{"192.168.100.8"}, []string{"192.168.127.224/28"}),
			}, free: 507, assigned: 2},
		{name: "an interface of another subnet is not counted", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.1.20"}, []string{"10.0.1.32/28"})}, free: 14},
		{name: "an address that cannot be read is skipped", cidr: "10.0.0.0/24",
			enis: []types.NetworkInterface{eni([]string{"", "not an address"}, []string{"", "10.0.0.32"})}, free: 14},
		{name: "a CIDR with host bits set is read as its network", cidr: "10.0.0.7/24",
			enis: []types.NetworkInterface{eni([]string{"10.0.0.20"}, nil)}, free: 13},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := countPrefixes(c.cidr, c.enis)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if got.Free != c.free {
				t.Errorf("free = %d, want %d", got.Free, c.free)
			}
			if got.Assigned != c.assigned {
				t.Errorf("assigned = %d, want %d", got.Assigned, c.assigned)
			}
		})
	}
}

func TestCountPrefixesRefuses(t *testing.T) {
	for _, cidr := range []string{"", "10.0.0.0", "2600:1f16::/56", "10.0.0.0/33"} {
		if _, err := countPrefixes(cidr, nil); err == nil {
			t.Errorf("%q was counted", cidr)
		}
	}
}
