package vpc_peering

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/template"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

func blue() side {
	return side{Cluster: "blue", VPC: "vpc-blue", CIDRs: []string{"192.168.0.0/16"}, RouteTables: []string{"rtb-b1", "rtb-b2"}, SecurityGroup: "sg-blue"}
}

func green() side {
	return side{Cluster: "green", VPC: "vpc-green", CIDRs: []string{"10.80.0.0/16", "100.64.0.0/16"}, RouteTables: []string{"rtb-g1"}, SecurityGroup: "sg-green"}
}

// Every route table of each VPC gets a route to every address range of the other, and to none of its own.
func TestTheRoutesOfAPeering(t *testing.T) {
	routes, err := plan(blue(), green())
	if err != nil {
		t.Fatal(err)
	}

	want := map[route]bool{
		{"rtb-b1", "10.80.0.0/16"}: true, {"rtb-b1", "100.64.0.0/16"}: true,
		{"rtb-b2", "10.80.0.0/16"}: true, {"rtb-b2", "100.64.0.0/16"}: true,
		{"rtb-g1", "192.168.0.0/16"}: true,
	}
	if len(routes) != len(want) {
		t.Errorf("%d routes, want %d: %v", len(routes), len(want), routes)
	}
	for _, r := range routes {
		if !want[r] {
			t.Errorf("a route that no Pod needs: %v", r)
		}
	}
}

func TestTwoVPCsThatCannotBePeered(t *testing.T) {
	same := green()
	same.VPC = "vpc-blue"
	overlap := green()
	overlap.CIDRs = []string{"10.80.0.0/16", "192.168.128.0/17"}
	// The two clusters that `eksdemo create cluster` makes with no flag: the same range in both.
	twin := blue()
	twin.Cluster, twin.VPC = "green", "vpc-green"
	noTables := green()
	noTables.RouteTables = nil
	noGroup := green()
	noGroup.SecurityGroup = ""
	bad := green()
	bad.CIDRs = []string{"10.80.0.0"}

	cases := []struct {
		name    string
		peer    side
		wantErr string
	}{
		{"the same VPC", same, "are in the same VPC, vpc-blue"},
		{"ranges that overlap", overlap, `192.168.0.0/16 in "blue" and 192.168.128.0/17 in "green"`},
		{"the default range in both", twin, "eksdemo create cluster <name> --vpc-cidr 10.80.0.0/16"},
		{"no route table", noTables, "a peering needs all three"},
		{"no security group", noGroup, "a peering needs all three"},
		{"a range that is not one", bad, `the address range "10.80.0.0"`},
	}
	for _, c := range cases {
		routes, err := plan(blue(), c.peer)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) || routes != nil {
			t.Errorf("%s: %d routes and the error %v, want one with %q", c.name, len(routes), err, c.wantErr)
		}
	}
}

func stack(t *testing.T) map[string]any {
	t.Helper()
	options := &Options{Sides: [2]side{blue(), green()}}
	options.ClusterName = "blue"
	options.SetName("green")
	var err error
	if options.Routes, err = plan(options.Sides[0], options.Sides[1]); err != nil {
		t.Fatal(err)
	}

	out, err := (&template.TextTemplate{Template: stackTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	// The YAML library does not know the short form of a CloudFormation function.
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(strings.ReplaceAll(out, "!Ref Peering", "ref-peering")), &doc); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, out)
	}

	return doc
}

// The stack is the whole peering: one connection between the two VPCs, the routes, and for each cluster one
// rule for each address range of the other. Nothing else opens a security group.
func TestTheStackOfAPeering(t *testing.T) {
	doc := stack(t)
	resources, _, _ := unstructured.NestedMap(doc, "Resources")

	count := map[string]int{}
	for name, r := range resources {
		res := r.(map[string]any)
		kind := res["Type"].(string)
		count[kind]++
		props := res["Properties"].(map[string]any)

		switch kind {
		case "AWS::EC2::VPCPeeringConnection":
			if props["VpcId"] != "vpc-blue" || props["PeerVpcId"] != "vpc-green" {
				t.Errorf("the connection is between %v and %v", props["VpcId"], props["PeerVpcId"])
			}
			tags := map[string]string{}
			for _, tag := range props["Tags"].([]any) {
				tags[tag.(map[string]any)["Key"].(string)] = tag.(map[string]any)["Value"].(string)
			}
			if tags[ClusterTag] != "blue" || tags[PeerTag] != "green" {
				t.Errorf("`eksdemo get vpc-peering green -c blue` would not find it: %v", tags)
			}
		case "AWS::EC2::Route":
			if props["VpcPeeringConnectionId"] != "ref-peering" {
				t.Errorf("%s does not go through the connection: %v", name, props)
			}
		case "AWS::EC2::SecurityGroupIngress":
			group, cidr := props["GroupId"], props["CidrIp"].(string)
			own := map[any][]string{"sg-blue": blue().CIDRs, "sg-green": green().CIDRs}[group]
			for _, c := range own {
				if c == cidr {
					t.Errorf("%s lets the VPC of a cluster into its own security group: %v", name, props)
				}
			}
			if own == nil || props["IpProtocol"] != "-1" {
				t.Errorf("%s: %v", name, props)
			}
		default:
			t.Errorf("%s is a %s, which a peering does not need", name, kind)
		}
	}

	want := map[string]int{"AWS::EC2::VPCPeeringConnection": 1, "AWS::EC2::Route": 5, "AWS::EC2::SecurityGroupIngress": 3}
	for kind, n := range want {
		if count[kind] != n {
			t.Errorf("%d resources of %s, want %d", count[kind], kind, n)
		}
	}
}

// The name of the other cluster is the argument of create and of delete, and the stack is named after both:
// eksdemo-<cluster>-vpc-peering-<peer>, which `eksdemo delete cluster` finds by its prefix.
func TestTheNameOfThePeering(t *testing.T) {
	options := &Options{}
	options.SetName("green")
	if options.PeerCluster != "green" || options.Name != "vpc-peering-green" {
		t.Errorf("peer %q, name %q", options.PeerCluster, options.Name)
	}

	options.ClusterName = "green"
	if err := options.PreCreate(); err == nil || !strings.Contains(err.Error(), "was given twice") {
		t.Errorf("a cluster peered with itself: %v", err)
	}
}

func connection(id, cluster, peer string, status ec2types.VpcPeeringConnectionStateReasonCode) ec2types.VpcPeeringConnection {
	return ec2types.VpcPeeringConnection{
		VpcPeeringConnectionId: awssdk.String(id),
		Status:                 &ec2types.VpcPeeringConnectionStateReason{Code: status},
		Tags: []ec2types.Tag{
			{Key: awssdk.String(ClusterTag), Value: awssdk.String(cluster)},
			{Key: awssdk.String(PeerTag), Value: awssdk.String(peer)},
		},
	}
}

// get lists the connections of the cluster in either direction, and not the ones that were deleted, which EC2
// keeps listing for a while.
func TestTheConnectionsThatGetShows(t *testing.T) {
	active, deleted := ec2types.VpcPeeringConnectionStateReasonCodeActive, ec2types.VpcPeeringConnectionStateReasonCodeDeleted
	all := []ec2types.VpcPeeringConnection{
		connection("pcx-1", "blue", "green", active),
		connection("pcx-2", "red", "blue", active),
		connection("pcx-3", "blue", "green", deleted),
		{VpcPeeringConnectionId: awssdk.String("pcx-4"), Status: &ec2types.VpcPeeringConnectionStateReason{Code: active}},
	}
	ids := func(connections []ec2types.VpcPeeringConnection) string {
		var out []string
		for _, c := range connections {
			out = append(out, awssdk.ToString(c.VpcPeeringConnectionId))
		}

		return strings.Join(out, " ")
	}

	// Every connection of the VPC that is alive, also one that somebody made by hand.
	if got := ids(ofPeer(all, "blue", "")); got != "pcx-1 pcx-2 pcx-4" {
		t.Errorf("with no peer named: %s", got)
	}
	if got := ids(ofPeer(all, "blue", "green")); got != "pcx-1" {
		t.Errorf("the peering with green: %s", got)
	}
	// Created from the other cluster: it is the same peering.
	if got := ids(ofPeer(all, "blue", "red")); got != "pcx-2" {
		t.Errorf("the peering that red created with blue: %s", got)
	}
	if got := ids(ofPeer(all, "blue", "yellow")); got != "" {
		t.Errorf("a cluster with no peering: %s", got)
	}
}
