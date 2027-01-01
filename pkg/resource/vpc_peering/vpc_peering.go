package vpc_peering

import (
	"fmt"
	"os"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cloudformation"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://docs.aws.amazon.com/vpc/latest/peering/what-is-vpc-peering.html

// The tags of a peering connection that this resource created: the cluster it was created from and the other one.
const (
	ClusterTag = "eksdemo.io/cluster"
	PeerTag    = "eksdemo.io/peer-cluster"
)

// NewResource is a VPC peering connection between two clusters, with what the Pods of each need to reach the
// Pods of the other: a route to the other VPC in every route table, and a rule in the security group of each
// cluster that lets the other VPC in.
//
// `eksdemo create vpc-peering green -c blue` peers the VPC of blue with the one of green. It is one
// CloudFormation stack, named after blue, so `eksdemo delete vpc-peering green -c blue` removes all of it, and
// so does `eksdemo delete cluster` of either of the two. Both clusters are in the account and the Region of the command.
func NewResource() *resource.Resource {
	return &resource.Resource{
		Command: cmd.Command{
			Name:        "vpc-peering",
			Description: "VPC Peering between two clusters, with routes and security group rules",
			Aliases:     []string{"vpc-peerings", "peering", "peerings"},
			CreateArgs:  []string{"PEER_CLUSTER"},
			Args:        []string{"PEER_CLUSTER"},
		},

		Getter: &Getter{},

		Manager: &cloudformation.ResourceManager{
			Template: &template.TextTemplate{
				Template: stackTemplate,
			},
		},

		Options: &Options{},
	}
}

type Options struct {
	resource.CommonOptions

	PeerCluster string

	// Read from the two clusters before the stack is created.
	Sides  [2]side
	Routes []route
}

// SetName takes the name of the other cluster. The name of the resource, which names the stack, has it.
func (o *Options) SetName(peer string) {
	o.PeerCluster = peer
	o.Name = "vpc-peering-" + peer
}

// PreCreate reads the network of the two clusters and stops when their VPCs cannot be peered.
func (o *Options) PreCreate() error {
	if o.PeerCluster == o.ClusterName {
		return fmt.Errorf("a peering is between two clusters: %q was given twice", o.ClusterName)
	}

	peer, err := aws.NewEKSClient().DescribeCluster(o.PeerCluster)
	if err != nil {
		return fmt.Errorf("failed to describe the cluster %q, which has to be in this account and Region: %w", o.PeerCluster, err)
	}

	ec2 := aws.NewEC2Client()
	for i, cluster := range []*ekstypes.Cluster{o.Cluster, peer} {
		if o.Sides[i], err = readSide(ec2, cluster); err != nil {
			return err
		}
	}

	if o.Routes, err = plan(o.Sides[0], o.Sides[1]); err != nil {
		return err
	}

	return nil
}

// readSide reads what a peering needs of a cluster: its VPC with its address ranges, the route tables of the
// VPC, and the security group of the cluster, which its nodes use.
func readSide(ec2 *aws.EC2Client, cluster *ekstypes.Cluster) (side, error) {
	s := side{Cluster: awssdk.ToString(cluster.Name)}
	if cluster.ResourcesVpcConfig == nil {
		return s, fmt.Errorf("cluster %q has no VPC to read", s.Cluster)
	}
	s.VPC = awssdk.ToString(cluster.ResourcesVpcConfig.VpcId)
	s.SecurityGroup = awssdk.ToString(cluster.ResourcesVpcConfig.ClusterSecurityGroupId)

	vpcs, err := ec2.DescribeVpcs([]ec2types.Filter{aws.NewEC2VpcFilter(s.VPC)})
	if err != nil {
		return s, fmt.Errorf("failed to describe the VPC %s of cluster %q: %w", s.VPC, s.Cluster, err)
	}
	if len(vpcs) != 1 {
		return s, fmt.Errorf("the VPC %s of cluster %q was not found", s.VPC, s.Cluster)
	}
	for _, a := range vpcs[0].CidrBlockAssociationSet {
		if a.CidrBlockState != nil && a.CidrBlockState.State == ec2types.VpcCidrBlockStateCodeAssociated {
			s.CIDRs = append(s.CIDRs, awssdk.ToString(a.CidrBlock))
		}
	}

	tables, err := ec2.DescribeRouteTables([]ec2types.Filter{aws.NewEC2VpcFilter(s.VPC)})
	if err != nil {
		return s, fmt.Errorf("failed to list the route tables of the VPC %s of cluster %q: %w", s.VPC, s.Cluster, err)
	}
	for _, t := range tables {
		s.RouteTables = append(s.RouteTables, awssdk.ToString(t.RouteTableId))
	}

	return s, nil
}

type Getter struct {
	ec2Client *aws.EC2Client
}

func (g *Getter) Init() {
	if g.ec2Client == nil {
		g.ec2Client = aws.NewEC2Client()
	}
}

// Get prints the peering connections of the VPC of the cluster, in either direction, or the one with the
// cluster that was named.
func (g *Getter) Get(peer string, output printer.Output, options resource.Options) error {
	vpc := awssdk.ToString(options.Common().Cluster.ResourcesVpcConfig.VpcId)

	var connections []ec2types.VpcPeeringConnection
	for _, end := range []string{"requester-vpc-info.vpc-id", "accepter-vpc-info.vpc-id"} {
		found, err := g.ec2Client.DescribeVpcPeeringConnections([]ec2types.Filter{{Name: awssdk.String(end), Values: []string{vpc}}})
		if err != nil {
			return fmt.Errorf("failed to list the VPC peering connections of %s: %w", vpc, err)
		}
		connections = append(connections, found...)
	}

	connections = ofPeer(connections, options.Common().ClusterName, peer)
	if peer != "" && len(connections) == 0 {
		return resource.NotFoundError(fmt.Sprintf("no VPC peering between the clusters %q and %q",
			options.Common().ClusterName, peer))
	}

	return output.Print(os.Stdout, NewPrinter(connections))
}

// ofPeer keeps the connections that are not deleted and, when a peer is named, the ones between the two clusters.
func ofPeer(connections []ec2types.VpcPeeringConnection, cluster, peer string) []ec2types.VpcPeeringConnection {
	kept := []ec2types.VpcPeeringConnection{}
	for _, c := range connections {
		if c.Status != nil && (c.Status.Code == ec2types.VpcPeeringConnectionStateReasonCodeDeleted ||
			c.Status.Code == ec2types.VpcPeeringConnectionStateReasonCodeDeleting) {
			continue
		}
		a, b := tag(c, ClusterTag), tag(c, PeerTag)
		if peer == "" || (a == cluster && b == peer) || (a == peer && b == cluster) {
			kept = append(kept, c)
		}
	}

	return kept
}

func tag(c ec2types.VpcPeeringConnection, key string) string {
	for _, t := range c.Tags {
		if awssdk.ToString(t.Key) == key {
			return awssdk.ToString(t.Value)
		}
	}

	return ""
}

// One stack: the connection, which AWS accepts by itself between two VPCs of one account, a route to each
// address range of the other VPC in every route table, and one rule for each address range in the security
// group of each cluster. The rule lets in everything that comes from the other VPC: its Pods have addresses of
// the VPC, so this is what lets a Pod of one cluster call a Pod of the other, and it is also more than that.
// It is for demo clusters.
const stackTemplate = `AWSTemplateFormatVersion: "2010-09-09"
Description: "eksdemo: VPC peering between the clusters {{ .ClusterName }} and {{ .PeerCluster }}, with the routes and the security group rules"
Resources:
  Peering:
    Type: AWS::EC2::VPCPeeringConnection
    Properties:
      VpcId: {{ (index .Sides 0).VPC }}
      PeerVpcId: {{ (index .Sides 1).VPC }}
      Tags:
      - Key: Name
        Value: eksdemo-{{ .ClusterName }}-{{ .PeerCluster }}
      - Key: ` + ClusterTag + `
        Value: {{ .ClusterName }}
      - Key: ` + PeerTag + `
        Value: {{ .PeerCluster }}
{{- range $i, $r := .Routes }}
  Route{{ $i }}:
    Type: AWS::EC2::Route
    Properties:
      RouteTableId: {{ $r.Table }}
      DestinationCidrBlock: {{ $r.CIDR }}
      VpcPeeringConnectionId: !Ref Peering
{{- end }}
{{- range $i, $s := .Sides }}
{{- $other := index $.Sides (sub 1 $i) }}
{{- range $j, $cidr := $other.CIDRs }}
  Ingress{{ $i }}x{{ $j }}:
    Type: AWS::EC2::SecurityGroupIngress
    Properties:
      GroupId: {{ $s.SecurityGroup }}
      IpProtocol: "-1"
      CidrIp: {{ $cidr }}
      Description: "eksdemo vpc-peering: from the VPC of cluster {{ $other.Cluster }}"
{{- end }}
{{- end }}
Outputs:
  PeeringConnection:
    Value: !Ref Peering
`

// String is how a side reads in a message.
func (s side) String() string {
	return fmt.Sprintf("%s (%s, %s)", s.Cluster, s.VPC, strings.Join(s.CIDRs, ", "))
}
