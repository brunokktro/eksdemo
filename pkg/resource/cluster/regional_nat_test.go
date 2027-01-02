package cluster

import (
	"errors"
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/resource/nodegroup"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

// config is what eksdemo gives to eksctl, as much of it as these tests read.
type config struct {
	VPC struct {
		NAT *struct{ Gateway string }
	}
	ManagedNodeGroups []struct{ Name string }
	AutoModeConfig    *struct{ Enabled bool }
}

func parsed(t *testing.T, out string) config {
	t.Helper()
	var c config
	if err := yaml.Unmarshal([]byte(out), &c); err != nil {
		t.Fatalf("the config is not YAML: %v\n%s", err, out)
	}

	return c
}

// With --regional-nat eksctl creates no NAT gateway and no node group: the gateway is of eksdemo, and the node
// group comes after it. Without the flag the config says nothing about the NAT gateway, so eksctl creates its
// one, and the node group is created with the cluster, as before.
func TestEksctlConfigWithARegionalNAT(t *testing.T) {
	c := parsed(t, render(t, func(o *ClusterOptions) { o.RegionalNAT = true }))
	if c.VPC.NAT == nil || c.VPC.NAT.Gateway != "Disable" {
		t.Errorf("eksctl is not told to create no NAT gateway: %+v", c.VPC.NAT)
	}
	if len(c.ManagedNodeGroups) != 0 {
		t.Errorf("eksctl creates the node group with the cluster, before the nodes have a way out: %+v", c.ManagedNodeGroups)
	}

	c = parsed(t, render(t, func(_ *ClusterOptions) {}))
	if c.VPC.NAT != nil {
		t.Errorf("a cluster with no flag says something about the NAT gateway: %+v", c.VPC.NAT)
	}
	if len(c.ManagedNodeGroups) != 1 || c.ManagedNodeGroups[0].Name != "main" {
		t.Errorf("a cluster with no flag has the node groups %+v", c.ManagedNodeGroups)
	}

	c = parsed(t, render(t, func(o *ClusterOptions) { o.RegionalNAT, o.AutoMode = true, true }))
	if c.VPC.NAT == nil || c.VPC.NAT.Gateway != "Disable" || len(c.ManagedNodeGroups) != 0 || c.AutoModeConfig == nil {
		t.Errorf("EKS Auto Mode with a regional NAT gateway: %+v", c)
	}
}

// The node group that is created after the gateway is the one that eksctl would have created with the cluster:
// the same text, from the same options.
func TestTheNodegroupAfterTheNATIsTheSameNodegroup(t *testing.T) {
	change := func(o *ClusterOptions) { o.DesiredCapacity, o.InstanceType = 3, "m5.xlarge" }

	with := render(t, change)
	start := strings.Index(with, "managedNodeGroups:")
	if start < 0 {
		t.Fatalf("a cluster with no flag has no node group:\n%s", with)
	}

	options := NewResource().Options.(*ClusterOptions)
	options.ClusterName = "demo"
	change(options)
	after, err := (&template.TextTemplate{Template: eksctl.EksctlHeader + nodegroup.EksctlTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	if got := after[strings.Index(after, "managedNodeGroups:"):]; strings.TrimSpace(got) != strings.TrimSpace(with[start:]) {
		t.Errorf("the node group created after the gateway:\n%s\nthe one created with the cluster:\n%s", got, with[start:])
	}
	if !strings.Contains(after, "name: demo") || !strings.Contains(after, "desiredCapacity: 3") {
		t.Errorf("the config of the node group is not of this cluster:\n%s", after)
	}
}

func TestNodegroupWithCluster(t *testing.T) {
	for _, c := range []struct{ auto, regional, want bool }{
		{false, false, true}, {true, false, false}, {false, true, false}, {true, true, false},
	} {
		o := &ClusterOptions{AutoMode: c.auto, RegionalNAT: c.regional}
		if got := o.NodegroupWithCluster(); got != c.want {
			t.Errorf("Auto Mode %v, regional NAT %v: %v, want %v", c.auto, c.regional, got, c.want)
		}
	}
}

func TestFlagsThatDoNotGoWithARegionalNAT(t *testing.T) {
	cases := map[string]struct {
		options ClusterOptions
		wantErr string
	}{
		"alone":                           {options: ClusterOptions{RegionalNAT: true}},
		"with EKS Auto Mode":              {options: ClusterOptions{RegionalNAT: true, AutoMode: true}},
		"with Fargate":                    {options: ClusterOptions{RegionalNAT: true, Fargate: true}},
		"a private cluster":               {options: ClusterOptions{RegionalNAT: true, Private: true}, wantErr: "--private"},
		"IPv6":                            {options: ClusterOptions{RegionalNAT: true, IPv6: true}, wantErr: "--ipv6"},
		"a private cluster with no flag":  {options: ClusterOptions{Private: true}},
		"an IPv6 cluster with no flag":    {options: ClusterOptions{IPv6: true}},
		"a cluster with no flag of these": {},
	}
	for name, c := range cases {
		err := c.options.validateRegionalNAT()
		if (err == nil) != (c.wantErr == "") || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
			t.Errorf("%s: error %v, want %q", name, err, c.wantErr)
		}
	}
}

func table(id string, routes []string, subnets ...string) types.RouteTable {
	t := types.RouteTable{RouteTableId: awssdk.String(id)}
	for _, destination := range routes {
		t.Routes = append(t.Routes, types.Route{DestinationCidrBlock: awssdk.String(destination)})
	}
	for _, subnet := range subnets {
		t.Associations = append(t.Associations, types.RouteTableAssociation{SubnetId: awssdk.String(subnet)})
	}

	return t
}

// The VPC that eksctl makes with no NAT gateway: a main table that no subnet uses, one public table with the
// route to the internet gateway, and a private table for each zone with the local route only.
func vpcOfEksctl() []types.RouteTable {
	main := types.RouteTable{RouteTableId: awssdk.String("rtb-main"), Associations: []types.RouteTableAssociation{{Main: awssdk.Bool(true)}}}

	return []types.RouteTable{
		main,
		table("rtb-public", []string{"192.168.0.0/16", "0.0.0.0/0"}, "subnet-pub-a", "subnet-pub-b", "subnet-pub-c"),
		table("rtb-c", []string{"192.168.0.0/16"}, "subnet-c"),
		table("rtb-a", []string{"192.168.0.0/16"}, "subnet-a"),
		table("rtb-b", []string{"192.168.0.0/16"}, "subnet-b"),
	}
}

func TestPrivateRouteTables(t *testing.T) {
	cases := map[string]struct {
		tables  []types.RouteTable
		subnets []string
		want    string
		wantErr string
	}{
		"what eksctl makes: one table for each private subnet, in order, and the public one is left out": {
			tables: vpcOfEksctl(), subnets: []string{"subnet-c", "subnet-a", "subnet-b"}, want: "rtb-a rtb-b rtb-c",
		},
		"the output of the stack as it is, with a space after a comma": {
			tables: vpcOfEksctl(), subnets: strings.Split("subnet-a, subnet-b,subnet-c,", ","), want: "rtb-a rtb-b rtb-c",
		},
		"two private subnets with one table: the table once": {
			tables:  []types.RouteTable{table("rtb-shared", []string{"192.168.0.0/16"}, "subnet-a", "subnet-b")},
			subnets: []string{"subnet-a", "subnet-b"}, want: "rtb-shared",
		},
		"a private subnet on the main table of the VPC": {
			tables: vpcOfEksctl(), subnets: []string{"subnet-a", "subnet-other"}, wantErr: "subnet-other has no route table of its own",
		},
		"a private table that has a default route already": {
			tables:  append(vpcOfEksctl(), table("rtb-d", []string{"192.168.0.0/16", "0.0.0.0/0"}, "subnet-d")),
			subnets: []string{"subnet-a", "subnet-d"}, wantErr: "rtb-d of the private subnet subnet-d has a default route already",
		},
		"a public subnet given as private": {
			tables: vpcOfEksctl(), subnets: []string{"subnet-pub-a"}, wantErr: "has a default route already",
		},
		"no private subnet": {tables: vpcOfEksctl(), subnets: []string{"", " "}, wantErr: "no private subnet"},
	}
	for name, c := range cases {
		got, err := privateRouteTables(c.tables, c.subnets)
		if (err == nil) != (c.wantErr == "") || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
			t.Errorf("%s: error %v, want %q", name, err, c.wantErr)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %q", name, got, c.want)
		}
	}
}

// The stack has one regional NAT gateway, with no subnet and no address of its own, and one default route for
// each table, to that gateway. It is valid YAML for CloudFormation, with its short form of Ref.
func TestTheStackOfTheRegionalNAT(t *testing.T) {
	body, err := renderRegionalNAT(regionalNAT{Cluster: "blue", VPC: "vpc-1", RouteTables: []string{"rtb-a", "rtb-b", "rtb-c"}})
	if err != nil {
		t.Fatal(err)
	}

	var stack struct {
		Description string
		Resources   map[string]struct {
			Type       string
			Properties map[string]any
		}
		Outputs map[string]any
	}
	// sigs.k8s.io/yaml does not know the tag !Ref of CloudFormation: read it as a plain text.
	if err := yaml.Unmarshal([]byte(strings.ReplaceAll(body, "!Ref NatGateway", "REF-NatGateway")), &stack); err != nil {
		t.Fatalf("the template is not YAML: %v\n%s", err, body)
	}

	nat := stack.Resources["NatGateway"]
	if nat.Type != "AWS::EC2::NatGateway" || nat.Properties["VpcId"] != "vpc-1" || nat.Properties["AvailabilityMode"] != "regional" {
		t.Errorf("the NAT gateway is %+v", nat)
	}
	for _, zonal := range []string{"SubnetId", "AllocationId"} {
		if _, found := nat.Properties[zonal]; found {
			t.Errorf("the NAT gateway has %s, which is of a zonal one", zonal)
		}
	}

	tables := []string{}
	for name, r := range stack.Resources {
		if r.Type != "AWS::EC2::Route" {
			continue
		}
		if r.Properties["DestinationCidrBlock"] != "0.0.0.0/0" || r.Properties["NatGatewayId"] != "REF-NatGateway" {
			t.Errorf("the route %s is %+v", name, r.Properties)
		}
		tables = append(tables, r.Properties["RouteTableId"].(string))
	}
	if len(stack.Resources) != 4 || len(tables) != 3 || !strings.Contains(body, "RouteTableId: rtb-a") ||
		!strings.Contains(body, "RouteTableId: rtb-b") || !strings.Contains(body, "RouteTableId: rtb-c") {
		t.Errorf("the stack has %d resources and routes for %v:\n%s", len(stack.Resources), tables, body)
	}
	if !strings.Contains(stack.Description, "cluster blue") || stack.Outputs["NatGateway"] == nil {
		t.Errorf("description %q, outputs %v", stack.Description, stack.Outputs)
	}
	if regionalNATStack("blue") != "eksdemo-blue-regional-nat" {
		t.Errorf("the stack is named %q, which `eksdemo delete cluster blue` does not delete", regionalNATStack("blue"))
	}
	if got := stacksOfCluster([]string{regionalNATStack("blue"), regionalNATStack("blue2")}, "blue"); len(got) != 1 {
		t.Errorf("the stacks that go with the cluster blue: %v", got)
	}
}

func TestStackOutput(t *testing.T) {
	stacks := []cfntypes.Stack{{Outputs: []cfntypes.Output{
		{OutputKey: awssdk.String("VPC"), OutputValue: awssdk.String("vpc-1")},
		{OutputKey: awssdk.String("SubnetsPrivate"), OutputValue: awssdk.String("subnet-a,subnet-b")},
		{OutputKey: awssdk.String("SubnetsPublic"), OutputValue: awssdk.String("subnet-pub-a")},
	}}}
	if got := stackOutput(stacks, privateSubnetsOutput); got != "subnet-a,subnet-b" {
		t.Errorf("the private subnets are %q", got)
	}
	if got := stackOutput(stacks, vpcOutput); got != "vpc-1" {
		t.Errorf("the VPC is %q", got)
	}
	if got := stackOutput(stacks, "Other") + stackOutput(nil, vpcOutput); got != "" {
		t.Errorf("an output that is not there is %q", got)
	}
}

// The delete of the cluster waits for the stack to be gone, and stops on a delete that failed, on an error, and
// on a stack that never goes.
func TestUntilDeleted(t *testing.T) {
	states := func(sequence ...string) func() (string, error) {
		n := 0
		return func() (string, error) {
			s := sequence[min(n, len(sequence)-1)]
			n++
			return s, nil
		}
	}

	if err := untilDeleted(states("DELETE_IN_PROGRESS", "DELETE_IN_PROGRESS", ""), "s", time.Second, time.Millisecond); err != nil {
		t.Errorf("a stack that goes: %v", err)
	}
	if err := untilDeleted(states(""), "s", time.Second, time.Hour); err != nil {
		t.Errorf("a stack that is gone already: %v", err)
	}
	err := untilDeleted(states("DELETE_IN_PROGRESS", "DELETE_FAILED"), "s", time.Second, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "the delete of the stack \"s\" failed") {
		t.Errorf("a delete that failed: %v", err)
	}
	err = untilDeleted(states("DELETE_IN_PROGRESS"), "s", 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still DELETE_IN_PROGRESS after 20ms") {
		t.Errorf("a stack that never goes: %v", err)
	}
	broken := func() (string, error) { return "", errors.New("no credentials") }
	if err := untilDeleted(broken, "s", time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), "no credentials") {
		t.Errorf("a stack that cannot be read: %v", err)
	}
}
