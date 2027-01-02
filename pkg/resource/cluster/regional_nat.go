package cluster

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/highlight"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/cloudformation_stack"
	"github.com/brunokktro/eksdemo/pkg/resource/nodegroup"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-resource-ec2-natgateway.html
//       https://repost.aws/articles/ARTxK2GTAdQZm5zpghxfwE9A/aws-regional-vs-zonal-nat-gateways-when-to-use-each

// A cluster created with --regional-nat has one regional NAT gateway for its VPC and no zonal one.
//
// The VPC of a cluster is made by eksctl, which has three modes for the NAT gateway: one, one in each zone, or
// none (eksctl 0.234.0). It has no regional one, and its stack takes no resource from outside. So the cluster is
// created in three steps. eksctl creates the VPC and the control plane with no NAT gateway and no node group.
// Then a CloudFormation stack of eksdemo, named after the cluster, creates the regional NAT gateway and the
// default route of each private subnet. Then eksctl creates the node group, whose nodes need that route to
// join. On EKS Auto Mode there is no third step: a node comes later, when a Pod needs it.
//
// The stack goes with the cluster, as the other stacks that eksdemo names after it: `eksdemo delete cluster`
// deletes it first, and waits for the gateway to be gone before eksctl deletes the VPC it is in.
//
// It is a stack and not calls to Amazon EC2 for two reasons. A create that fails half way is rolled back by
// CloudFormation, and a delete is one call whatever the number of routes. And the EC2 module of the AWS SDK for
// Go that eksdemo is built with does not have the regional mode yet.

const (
	// The name of the stack is eksdemo-<cluster>-<this>.
	regionalNATName = "regional-nat"

	// How long the stack may take to create, and to delete. Seen: see docs/VALIDATED-DEMOS.md.
	regionalNATTimeout = 15 * time.Minute

	// The outputs of the cluster stack of eksctl with the VPC and its private subnets.
	vpcOutput            = "VPC"
	privateSubnetsOutput = "SubnetsPrivate"
)

func regionalNATStack(cluster string) string {
	return "eksdemo-" + cluster + "-" + regionalNATName
}

// regionalNAT is what the template of the stack needs.
type regionalNAT struct {
	Cluster     string
	VPC         string
	RouteTables []string
}

const regionalNATTemplate = `AWSTemplateFormatVersion: "2010-09-09"
Description: "eksdemo: the regional NAT gateway of cluster {{ .Cluster }}, and the default route of its private subnets"
Resources:
  NatGateway:
    Type: AWS::EC2::NatGateway
    Properties:
      VpcId: {{ .VPC }}
      AvailabilityMode: regional
      ConnectivityType: public
      Tags:
      - Key: Name
        Value: eksdemo-{{ .Cluster }}-regional
      - Key: eksdemo.io/cluster
        Value: {{ .Cluster }}
{{- range $i, $table := .RouteTables }}
  Route{{ $i }}:
    Type: AWS::EC2::Route
    Properties:
      RouteTableId: {{ $table }}
      DestinationCidrBlock: 0.0.0.0/0
      NatGatewayId: !Ref NatGateway
{{- end }}
Outputs:
  NatGateway:
    Value: !Ref NatGateway
`

// NodegroupWithCluster reports whether eksctl creates the node group in the same command as the cluster. It
// does not on EKS Auto Mode, which has none, and with a regional NAT gateway, where the node group waits for
// the gateway.
func (o *ClusterOptions) NodegroupWithCluster() bool {
	return !o.AutoMode && !o.RegionalNAT
}

// validateRegionalNAT refuses the flags that do not go with --regional-nat.
func (o *ClusterOptions) validateRegionalNAT() error {
	if !o.RegionalNAT {
		return nil
	}
	if o.Private {
		return fmt.Errorf("--regional-nat and --private do not go together: a private cluster has no NAT gateway, " +
			"its nodes reach AWS through VPC endpoints")
	}
	if o.IPv6 {
		return fmt.Errorf("--regional-nat with --ipv6 is refused: the two were never run together on a cluster")
	}

	return nil
}

// createRegionalNAT runs after eksctl created the cluster. It creates the regional NAT gateway and, on a
// cluster with node groups, the node group that waited for it.
func (o *ClusterOptions) createRegionalNAT() error {
	if err := o.createRegionalNATStack(); err != nil {
		return fmt.Errorf("the cluster is up, with no NAT gateway%s: %w\nDelete it with: eksdemo delete cluster %s",
			map[bool]string{true: "", false: " and no node group"}[o.AutoMode], err, o.ClusterName)
	}
	if o.AutoMode {
		return nil
	}
	if err := o.createNodegroupAfterNAT(); err != nil {
		return fmt.Errorf("the cluster and its regional NAT gateway are up, and the node group was not created: %w\n"+
			"Create it with: eksdemo create nodegroup %s -c %s", err, o.NodegroupName, o.ClusterName)
	}

	return nil
}

func (o *ClusterOptions) createRegionalNATStack() error {
	stackName := regionalNATStack(o.ClusterName)

	if o.DryRun {
		body, err := renderRegionalNAT(regionalNAT{Cluster: o.ClusterName, VPC: "<the VPC of the cluster>",
			RouteTables: []string{"<the route table of each private subnet>"}})
		if err != nil {
			return err
		}
		fmt.Printf("\nRegional NAT Gateway Dry Run:\nStack name %q, created once eksctl has created the VPC. Template:\n%s\n",
			stackName, highlight.YAML(body))

		return nil
	}

	cfn := aws.NewCloudformationClient()
	stacks, err := cfn.DescribeStacks(clusterStackName(o.ClusterName))
	if err != nil {
		return fmt.Errorf("reading the stack of the cluster failed: %w", err)
	}
	vpc, subnets := stackOutput(stacks, vpcOutput), stackOutput(stacks, privateSubnetsOutput)
	if vpc == "" || subnets == "" {
		return fmt.Errorf("the stack of the cluster has no output %q or %q", vpcOutput, privateSubnetsOutput)
	}

	tables, err := aws.NewEC2Client().DescribeRouteTables([]types.Filter{aws.NewEC2VpcFilter(vpc)})
	if err != nil {
		return fmt.Errorf("listing the route tables of %s failed: %w", vpc, err)
	}
	private, err := privateRouteTables(tables, strings.Split(subnets, ","))
	if err != nil {
		return err
	}

	body, err := renderRegionalNAT(regionalNAT{Cluster: o.ClusterName, VPC: vpc, RouteTables: private})
	if err != nil {
		return err
	}

	fmt.Printf("Creating CloudFormation stack %q: a regional NAT gateway and the default route of %d private "+
		"route tables (can take 3+ min)...", stackName, len(private))
	if err := cfn.CreateStackWithTimeout(stackName, body, nil, nil, regionalNATTimeout); err != nil {
		fmt.Println()
		return err
	}
	fmt.Println("done")

	return nil
}

func renderRegionalNAT(in regionalNAT) (string, error) {
	return (&template.TextTemplate{Template: regionalNATTemplate}).Render(in)
}

// stackOutput returns the value of an output of the first stack that has it, or "".
func stackOutput(stacks []cfntypes.Stack, key string) string {
	for _, stack := range stacks {
		for _, output := range stack.Outputs {
			if awssdk.ToString(output.OutputKey) == key {
				return awssdk.ToString(output.OutputValue)
			}
		}
	}

	return ""
}

// privateRouteTables returns the route tables of the private subnets, each one once, in order. A subnet with no
// route table of its own is refused, since a route added to the main table of the VPC would be the route of
// every subnet that has none. So is a table that has a default route already: the stack would fail on it, a
// few minutes later and with a message about a route that exists.
func privateRouteTables(tables []types.RouteTable, subnets []string) ([]string, error) {
	tableOf := map[string]types.RouteTable{}
	for _, t := range tables {
		for _, a := range t.Associations {
			if a.SubnetId != nil {
				tableOf[awssdk.ToString(a.SubnetId)] = t
			}
		}
	}

	seen := map[string]bool{}
	out := []string{}
	for _, subnet := range subnets {
		subnet = strings.TrimSpace(subnet)
		if subnet == "" {
			continue
		}
		table, found := tableOf[subnet]
		if !found {
			return nil, fmt.Errorf("the private subnet %s has no route table of its own", subnet)
		}
		id := awssdk.ToString(table.RouteTableId)
		for _, r := range table.Routes {
			if awssdk.ToString(r.DestinationCidrBlock) == "0.0.0.0/0" {
				return nil, fmt.Errorf("the route table %s of the private subnet %s has a default route already", id, subnet)
			}
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the cluster has no private subnet to give a default route to")
	}
	sort.Strings(out)

	return out, nil
}

// createNodegroupAfterNAT creates the node group of the cluster with eksctl, from the same options and with
// the same configuration as when eksctl creates it with the cluster.
func (o *ClusterOptions) createNodegroupAfterNAT() error {
	config, err := (&template.TextTemplate{Template: eksctl.EksctlHeader + nodegroup.EksctlTemplate}).Render(o)
	if err != nil {
		return err
	}

	args := []string{"create", "nodegroup", "-f", "-"}
	if o.Timeout.Seconds() > 0 {
		args = append(args, "--timeout="+o.Timeout.String())
	}

	if o.DryRun {
		fmt.Println("\nEksctl Resource Manager Dry Run, after the regional NAT gateway:")
		fmt.Println("eksctl " + strings.Join(args, " "))
		fmt.Println(highlight.YAML(config))

		return nil
	}

	return eksctl.Command(args, config)
}

// waitForRegionalNATGone waits until the stack of the regional NAT gateway is deleted. eksctl deletes the VPC
// next, and a VPC with a NAT gateway in it, or with the public addresses of one, is not deleted.
func waitForRegionalNATGone(cfn *aws.CloudformationClient, stackName string, timeout, interval time.Duration) error {
	getter := cloudformation_stack.NewGetter(cfn)
	state := func() (string, error) {
		stacks, err := getter.GetStacks(stackName)
		var notFound resource.NotFoundError
		if errors.As(err, &notFound) || (err == nil && len(stacks) == 0) {
			return "", nil
		}
		if err != nil {
			return "", err
		}

		return string(stacks[0].StackStatus), nil
	}

	return untilDeleted(state, stackName, timeout, interval)
}

// untilDeleted waits until state returns "", which is a stack that is gone. A delete that failed ends the wait.
func untilDeleted(state func() (string, error), stackName string, timeout, interval time.Duration) error {
	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		status, err := state()
		if err != nil {
			return fmt.Errorf("reading the stack %q failed: %w", stackName, err)
		}
		if status == "" {
			return nil
		}
		if status == string(cfntypes.StackStatusDeleteFailed) {
			return fmt.Errorf("the delete of the stack %q failed: see its events, delete it, and run the command again", stackName)
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("the stack %q is still %s after %s", stackName, status, timeout)
		}
	}
}
