package zone_outage

import (
	"fmt"
	"sort"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// layout is what the choice of a zone needs to know of a cluster, by zone.
type layout struct {
	subnets map[string][]string // the ARNs of the subnets of the VPC
	nodes   map[string]int      // the nodes of the cluster
	nat     map[string]int      // the zonal NAT gateways that the VPC goes out through
	cluster map[string]bool     // the zones of the subnets that the cluster was created with
	// EKS Auto Mode brings a node to a Pod that asks for a zone, so a zone with no node yet is as good as any.
	autoMode bool
}

// usable returns the zones where the demo can run Pods, in order: the ones that have nodes, or on EKS Auto
// Mode the ones of the subnets of the cluster.
func (l layout) usable() []string {
	return keep(l.zones(), func(z string) bool {
		if l.autoMode {
			return l.cluster[z]
		}

		return l.nodes[z] > 0
	})
}

// zones returns the zones where the VPC has a subnet, in order.
func (l layout) zones() []string {
	zones := make([]string, 0, len(l.subnets))
	for z := range l.subnets {
		zones = append(zones, z)
	}
	sort.Strings(zones)

	return zones
}

// natZones returns how many NAT gateways each zone has that the VPC goes out through: the ones that are
// available, that a route of the VPC sends traffic to, and that live in a subnet. A gateway that no route points
// to carries nothing, so a zone that has only that one is a zone like the others. And a regional NAT gateway
// lives in no subnet: it has an address in every zone that uses it, and no zone takes the others down with it.
func natZones(gateways []ec2types.NatGateway, tables []ec2types.RouteTable, zoneOf map[string]string) map[string]int {
	used := map[string]bool{}
	for _, t := range tables {
		for _, r := range t.Routes {
			if r.State == ec2types.RouteStateActive {
				used[awssdk.ToString(r.NatGatewayId)] = true
			}
		}
	}

	nat := map[string]int{}
	for _, g := range gateways {
		subnet := awssdk.ToString(g.SubnetId)
		if g.State == ec2types.NatGatewayStateAvailable && used[awssdk.ToString(g.NatGatewayId)] && subnet != "" {
			nat[zoneOf[subnet]]++
		}
	}

	return nat
}

// sharedNAT reports whether the zone has a NAT gateway that other zones go out through: the VPC goes out
// through a NAT gateway there and not through one in every zone. `eksdemo create cluster` makes a VPC with one
// NAT gateway, as eksctl does.
func (l layout) sharedNAT(zone string) bool {
	return l.nat[zone] > 0 && len(l.nat) < len(l.subnets)
}

// chooseZone returns the zone that goes down. It is one of the zones where the demo can run Pods, and there
// have to be two of those: the one that goes down, and one that stays up for the users to call from.
//
// The experiments that exist were created for a zone, and that one stays. Else the zone that was asked for.
// Else the first one that the other zones do not go out through: an outage of the zone with the only NAT
// gateway takes every node of the cluster off the internet, which is a lesson of its own and not the one that
// a first run should give.
func chooseZone(l layout, asked, created, cluster string) (string, error) {
	usable := l.usable()
	if len(usable) < 2 {
		return "", fmt.Errorf("the demo needs two zones with nodes, one that goes down and one that stays up. "+
			"Cluster %q has nodes in: %s", cluster, strings.Join(usable, ", "))
	}
	can := func(zone string) bool { return len(keep(usable, func(z string) bool { return z == zone })) == 1 }

	if created != "" {
		if asked != "" && asked != created {
			return "", fmt.Errorf("the experiments of cluster %q were created for zone %s, not %s. To change the zone: "+
				"eksdemo uninstall example-zone-outage -c %s --delete-dependencies, then install again",
				cluster, created, asked, cluster)
		}
		asked = created
	}

	if asked != "" {
		if !can(asked) {
			return "", fmt.Errorf("cluster %q cannot run Pods in zone %q. The zones where it can: %s",
				cluster, asked, strings.Join(usable, ", "))
		}

		return asked, nil
	}

	if own := keep(usable, func(z string) bool { return !l.sharedNAT(z) }); len(own) > 0 {
		return own[0], nil
	}

	return usable[0], nil
}

// natNote returns what to tell the person about the NAT gateway and the zone that goes down. When the zone was
// their choice and has the gateway that the others go out through: what that does. When the zone was chosen for
// them: which zone was left out, and how to see that case.
func natNote(l layout, zone string, chosenByPerson bool) string {
	if l.sharedNAT(zone) {
		return fmt.Sprintf("Zone %s has the NAT gateway that the other zones go out through. With it down, the nodes "+
			"of every zone lose the internet, and the API server too when its endpoint is public only: all of them go "+
			"NotReady, not only the ones of %s", zone, zone)
	}
	if chosenByPerson {
		return ""
	}

	for _, z := range l.zones() {
		if l.sharedNAT(z) {
			return fmt.Sprintf("Not %s: it has the NAT gateway that the other zones go out through, and with it down "+
				"every node of the cluster loses the internet. To see that case, install with --zone %s", z, z)
		}
	}

	return ""
}

// fisDuration returns a duration as AWS Fault Injection Service wants it: ISO 8601, from one minute to twelve hours.
func fisDuration(d time.Duration) (string, error) {
	if d < time.Minute || d > 12*time.Hour || d%time.Minute != 0 {
		return "", fmt.Errorf("--duration is whole minutes, from 1m to 12h: got %s", d)
	}

	return fmt.Sprintf("PT%dM", int(d/time.Minute)), nil
}

func keep(items []string, want func(string) bool) []string {
	var kept []string
	for _, i := range items {
		if want(i) {
			kept = append(kept, i)
		}
	}

	return kept
}
