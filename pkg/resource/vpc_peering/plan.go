package vpc_peering

import (
	"fmt"
	"net/netip"
)

// side is one of the two clusters of a peering, with what the peering needs of it.
type side struct {
	Cluster       string
	VPC           string
	CIDRs         []string
	RouteTables   []string
	SecurityGroup string
}

// route is one route of the peering: in this route table, to this address range of the other VPC.
type route struct {
	Table string
	CIDR  string
}

// plan returns the routes of a peering between two clusters: in every route table of each VPC, one to each
// address range of the other. It stops when the two clusters share a VPC, which needs no peering, and when
// their address ranges overlap, which no route can tell apart.
func plan(a, b side) ([]route, error) {
	if a.VPC == b.VPC {
		return nil, fmt.Errorf("the clusters %q and %q are in the same VPC, %s: their Pods reach each other with no peering",
			a.Cluster, b.Cluster, a.VPC)
	}

	for _, s := range []side{a, b} {
		if len(s.CIDRs) == 0 || len(s.RouteTables) == 0 || s.SecurityGroup == "" {
			return nil, fmt.Errorf("cluster %s has %d address ranges, %d route tables and the security group %q: "+
				"a peering needs all three", s, len(s.CIDRs), len(s.RouteTables), s.SecurityGroup)
		}
	}

	for _, x := range a.CIDRs {
		for _, y := range b.CIDRs {
			px, err := netip.ParsePrefix(x)
			if err != nil {
				return nil, fmt.Errorf("the VPC of cluster %q has the address range %q: %w", a.Cluster, x, err)
			}
			py, err := netip.ParsePrefix(y)
			if err != nil {
				return nil, fmt.Errorf("the VPC of cluster %q has the address range %q: %w", b.Cluster, y, err)
			}
			if px.Overlaps(py) {
				return nil, fmt.Errorf("the VPCs of the two clusters use the same addresses, %s in %q and %s in %q, and "+
					"two VPCs that overlap cannot be peered. Create one of the clusters with another range, for example: "+
					"eksdemo create cluster <name> --vpc-cidr 10.80.0.0/16", x, a.Cluster, y, b.Cluster)
			}
		}
	}

	var routes []route
	for _, pair := range [][2]side{{a, b}, {b, a}} {
		for _, table := range pair[0].RouteTables {
			for _, cidr := range pair[1].CIDRs {
				routes = append(routes, route{Table: table, CIDR: cidr})
			}
		}
	}

	return routes, nil
}
