package cluster

import (
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	logstypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	awslbc "github.com/brunokktro/eksdemo/pkg/application/aws/lbc"
	"github.com/brunokktro/eksdemo/pkg/application/externaldns"
	"github.com/brunokktro/eksdemo/pkg/application/karpenter"
	"github.com/brunokktro/eksdemo/pkg/application/storage/ebs_csi"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/amp_scraper"
	"github.com/brunokktro/eksdemo/pkg/resource/cloudformation_stack"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/resource/kms/key"
	"github.com/brunokktro/eksdemo/pkg/resource/network_interface"
	"github.com/brunokktro/eksdemo/pkg/resource/nodegroup"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

type ClusterOptions struct {
	resource.CommonOptions
	*nodegroup.NodegroupOptions

	Addons               []string
	AutoMode             bool
	DisableNetworkPolicy bool
	Fargate              bool
	HostnameType         string
	KeepLogs             bool
	KeepVolumes          bool
	HybridGatewayID      string
	HybridNodeCIDRs      []string
	PublicAccessCIDRs    []string
	HybridPodCIDRs       []string
	IPv6                 bool
	KMSKeyAlias          string
	KMSKeyArn            string
	Kubeconfig           string
	NoRoles              bool
	PrefixAssignment     bool
	Private              bool
	RegionalNAT          bool
	VpcCidr              string
	Zones                []string

	appsForIrsa  []*application.Application
	IrsaTemplate *template.TextTemplate
	IrsaRoles    []*resource.Resource
	Timeout      time.Duration

	// The EBS volumes of the claims of the cluster, read before the delete and deleted after it.
	volumes []clusterVolume
}

func addOptions(res *resource.Resource, resMgr *eksctl.ResourceManager) *resource.Resource {
	ngOptions, ngFlags, _ := nodegroup.NewOptions()

	options := &ClusterOptions{
		CommonOptions: resource.CommonOptions{
			ClusterFlagDisabled: true,
			KubernetesVersion:   "1.37",
		},

		HostnameType:     string(types.HostnameTypeResourceName),
		Kubeconfig:       kubernetes.KubeconfigDefaultPath(),
		NodegroupOptions: ngOptions,
		NoRoles:          false,
		VpcCidr:          "192.168.0.0/16",

		appsForIrsa: []*application.Application{
			awslbc.NewApp(),
			ebs_csi.NewApp(),
			externaldns.New(),
			karpenter.NewApp(),
		},
		IrsaTemplate: &template.TextTemplate{
			Template: irsa.EksctlTemplate,
		},
	}

	ngOptions.CommonOptions = options.Common()
	ngOptions.DesiredCapacity = 2
	ngOptions.NodegroupName = "main"

	res.Options = options

	// Flags of the managed node group. They do not apply to an Auto Mode cluster, which has no node group.
	nodegroupFlagNames := []string{}
	for _, f := range ngFlags {
		nodegroupFlagNames = append(nodegroupFlagNames, f.GetName())
	}

	flags := cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "auto-mode",
				Description: "create an EKS Auto Mode cluster: no node group, AWS runs compute, load balancing and block storage",
				Validate: func(cmd *cobra.Command, args []string) error {
					if !options.AutoMode {
						return nil
					}
					for _, name := range append(nodegroupFlagNames, "prefix-assignment", "disable-network-policy") {
						if cmd.Flags().Changed(name) {
							return fmt.Errorf("%q flag does not apply with %q: EKS Auto Mode chooses the nodes and runs the network plugin. "+
								"To choose instance types, create a NodePool after the cluster is up", name, "auto-mode")
						}
					}
					return nil
				},
			},
			Option: &options.AutoMode,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "version",
				Description: "Kubernetes version",
				Shorthand:   "v",
			},
			Choices: []string{"1.37", "1.36", "1.35", "1.34", "1.33", "1.32"},
			Option:  &options.KubernetesVersion,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "disable-network-policy",
				Description: "don't enable network policy for Amazon VPC CNI",
			},
			Option: &options.DisableNetworkPolicy,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "encrypt-secrets",
				Description: "alias of KMS key to encrypt secrets",
				Validate: func(_ *cobra.Command, _ []string) error {
					if options.KMSKeyAlias == "" {
						return nil
					}
					key, err := key.NewGetter(aws.NewKMSClient()).GetByAlias(options.KMSKeyAlias)
					if err != nil {
						return err
					}
					options.KMSKeyArn = awssdk.ToString(key.Key.Arn)
					return nil
				},
			},
			Option: &options.KMSKeyAlias,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "fargate",
				Description: "create a Fargate profile",
			},
			Option: &options.Fargate,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "hostname-type",
				Description: "type of hostname to use for EC2 instances",
				Shorthand:   "H",
			},
			Choices: []string{string(types.HostnameTypeIpName), string(types.HostnameTypeResourceName)},
			Option:  &options.HostnameType,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "ipv6",
				Description: "use IPv6 networking",
			},
			Option: &options.IPv6,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "kubeconfig",
				Description: "path to write kubeconfig",
				Validate: func(_ *cobra.Command, _ []string) error {
					// Set the KUBECONFIG environment variable to configure eksctl
					_ = os.Setenv("KUBECONFIG", options.Kubeconfig)
					return nil
				},
			},
			Option: &options.Kubeconfig,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "no-roles",
				Description: "don't create IAM roles",
			},
			Option: &options.NoRoles,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "prefix-assignment",
				Description: "configure VPC CNI for prefix assignment",
			},
			Option: &options.PrefixAssignment,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "private",
				Description: "private cluster (includes ECR, S3, and other VPC endpoints)",
			},
			Option: &options.Private,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "regional-nat",
				Description: "one regional NAT gateway for the VPC and no zonal one: no zone is the way out of the others " +
					"(billed for each zone it is active in)",
			},
			Option: &options.RegionalNAT,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "vpc-cidr",
				Description: "CIDR to use for EKS Cluster VPC",
				Validate: func(_ *cobra.Command, _ []string) error {
					_, _, err := net.ParseCIDR(options.VpcCidr)
					if err != nil {
						return fmt.Errorf("failed parsing --vpc-cidr, %w", err)
					}
					return nil
				},
			},
			Option: &options.VpcCidr,
		},
		&cmd.StringSliceFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "zones",
				Description: "list of AZs to use. ie. us-east-1a,us-east-1b,us-east-1c",
			},
			Option: &options.Zones,
		},
		&cmd.StringSliceFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "public-access-cidrs",
				Description: "CIDRs allowed to reach the public API endpoint, for example your own address with /32 " +
					"(default is open to the internet). Also turns on private access for the nodes",
				Validate: func(_ *cobra.Command, _ []string) error {
					for _, cidr := range options.PublicAccessCIDRs {
						if _, _, err := net.ParseCIDR(cidr); err != nil {
							return fmt.Errorf("%q in --public-access-cidrs is not a CIDR such as 203.0.113.10/32", cidr)
						}
					}
					return nil
				},
			},
			Option: &options.PublicAccessCIDRs,
		},
		&cmd.StringSliceFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "hybrid-node-cidrs",
				Description: "on-premises node CIDRs; enables EKS Hybrid Nodes (remoteNetworkConfig)",
			},
			Option: &options.HybridNodeCIDRs,
		},
		&cmd.StringSliceFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "hybrid-pod-cidrs",
				Description: "on-premises pod CIDRs for EKS Hybrid Nodes (requires --hybrid-node-cidrs)",
			},
			Option: &options.HybridPodCIDRs,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "hybrid-gateway",
				Description: "transit gateway (tgw-...) or virtual private gateway (vgw-...) to attach to the VPC for EKS Hybrid Nodes",
			},
			Option: &options.HybridGatewayID,
		},
		&cmd.StringSliceFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "addons",
				Description: "list of addons to use. examples: metrics-server,eks-pod-identity-agent,aws-ebs-csi-driver",
			},
			Option: &options.Addons,
		},
		&cmd.DurationFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "timeout",
				Description: "maximum waiting time for any long-running operation",
				Validate: func(_ *cobra.Command, _ []string) error {
					if options.Timeout.Seconds() > 0 {
						resMgr.CreateFlags = append(resMgr.CreateFlags,
							fmt.Sprintf("--timeout=%s", options.Timeout.String()))
					}
					return nil
				},
			},
			Option: &options.Timeout,
		},
	}

	res.CreateFlags = append(ngFlags, flags...)

	res.DeleteFlags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "keep-logs",
				Description: "keep the CloudWatch log groups of the cluster: the control plane and what Fluent Bit or Container Insights wrote",
			},
			Option: &options.KeepLogs,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "keep-volumes",
				Description: "keep the EBS volumes of the claims of the cluster, which nothing deletes once the cluster is gone",
			},
			Option: &options.KeepVolumes,
		},
	}

	return res
}

func (o *ClusterOptions) PreCreate() error {
	o.Account = aws.AccountId()
	o.Partition = aws.Partition()
	o.Region = aws.Region()

	o.NodegroupOptions.IsClusterPrivate = o.Private
	o.NodegroupOptions.KubernetesVersion = o.KubernetesVersion

	if !o.AutoMode && o.NodegroupOptions.IsWindows() {
		return fmt.Errorf("a cluster needs Linux nodes to run CoreDNS; create it with a Linux --os, then add Windows nodes with: "+
			"eksdemo create nodegroup windows -c %s --os %s", o.ClusterName, o.NodegroupOptions.OperatingSystem)
	}

	if err := o.validateHybrid(); err != nil {
		return err
	}

	if err := o.validateRegionalNAT(); err != nil {
		return err
	}

	// For apps we want to pre-create IRSA for, find the IRSA dependency
	for _, app := range o.appsForIrsa {
		// An Auto Mode cluster does the job of these applications itself: they are never installed, so no IAM role
		if o.AutoMode && app.Common().BuiltIntoAutoMode != "" {
			continue
		}
		for _, res := range app.Dependencies {
			if res.Name != "irsa" {
				continue
			}
			// Populate the IRSA Resource with Account, Cluster, Namespace, Partition, Region, ServiceAccount
			app.Common().Account = o.Account
			app.Common().ClusterName = o.ClusterName
			app.Common().Region = o.Region
			app.Common().Partition = o.Partition
			app.AssignCommonResourceOptions(res)
			res.SetName(app.Common().ServiceAccount)

			o.IrsaRoles = append(o.IrsaRoles, res)
		}
	}

	if o.AutoMode {
		return nil // no node group: nothing to look up for it
	}

	return o.NodegroupOptions.PreCreate()
}

func (o *ClusterOptions) PreDelete() error {
	o.Region = aws.Region()

	cluster, err := aws.NewEKSClient().DescribeCluster(o.ClusterName)
	if err != nil {
		var notFound *ekstypes.ResourceNotFoundException
		if !errors.As(err, &notFound) {
			return fmt.Errorf("failed to describe cluster %q: %w", o.ClusterName, err)
		}
		cluster = nil
	}

	if !o.KeepVolumes {
		o.volumes = readVolumes(o.ClusterName, cluster)
	}

	kubeContext, skip := karpenterCleanupContext(o.ClusterName, cluster, kubernetes.KubeContextForCluster)
	if skip != "" {
		fmt.Println(skip)
	} else if err := karpenter.DeleteCustomResources(kubeContext); err != nil {
		return err
	}

	if err := removeHybridAccessPolicy(o.ClusterName); err != nil {
		return err
	}

	// A managed collector of Amazon Managed Service for Prometheus has network interfaces in the subnets of the
	// cluster. It is deleted, and waited for, before the VPC goes. Its workspace stays.
	if cluster != nil {
		if err := amp_scraper.DeleteScrapersOfCluster(aws.NewAMPClient(), cluster, o.ClusterName); err != nil {
			return err
		}
	}

	cloudformationClient := aws.NewCloudformationClient()
	stacks, err := cloudformation_stack.NewGetter(cloudformationClient).GetStacksByCluster("", "")
	if err != nil {
		return err
	}

	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, awssdk.ToString(stack.StackName))
	}

	for _, stackName := range stacksOfCluster(names, o.ClusterName) {
		fmt.Printf("Deleting Cloudformation stack %q\n", stackName)
		err := cloudformationClient.DeleteStack(stackName)
		if err != nil {
			return err
		}
	}

	// The other stacks are deleted while eksctl deletes the node groups. The regional NAT gateway is in the VPC,
	// which eksctl deletes, so it has to be gone first.
	if natStack := regionalNATStack(o.ClusterName); slices.Contains(names, natStack) {
		fmt.Printf("Waiting for the regional NAT gateway of the cluster to be deleted (stack %q)...", natStack)
		if err := waitForRegionalNATGone(cloudformationClient, natStack, regionalNATTimeout, 10*time.Second); err != nil {
			fmt.Println()
			return err
		}
		fmt.Println("done")
	}

	return nil
}

// stacksOfCluster returns, of the stacks of the Region, the ones that eksdemo created and that go with the
// cluster. They are the stacks named after it, eksdemo-<cluster>-..., and a VPC peering that another cluster
// has with this one: that stack is named after the other cluster, and it has routes and security group rules
// in the VPC of this one, which is about to be deleted.
func stacksOfCluster(names []string, cluster string) []string {
	out := []string{}
	for _, name := range names {
		if !strings.HasPrefix(name, "eksdemo-") {
			continue
		}
		if strings.Contains(name, "eksdemo-"+cluster+"-") || strings.HasSuffix(name, "-vpc-peering-"+cluster) {
			out = append(out, name)
		}
	}

	return out
}

// PostDelete runs after `eksctl delete cluster` returned: the node groups are gone and CloudFormation has
// started to delete the cluster stack, but has not reached the subnets yet.
func (o *ClusterOptions) PostDelete() error {
	deleted, err := network_interface.DeleteLeftByCluster(aws.NewEC2Client(), o.ClusterName)
	for _, id := range deleted {
		fmt.Printf("Deleted network interface %q, left detached by the VPC CNI\n", id)
	}
	if err != nil {
		return fmt.Errorf("%w\nthe cluster stack cannot delete its subnets while the interface exists: "+
			"run `eksdemo delete network-interface <id>` and delete the stack %q again", err, "eksctl-"+o.ClusterName+"-cluster")
	}

	// It waits for the control plane to be gone, and by then EKS Auto Mode has terminated its nodes.
	if !o.KeepLogs {
		o.deleteControlPlaneLogs()
	}

	// Last: a volume can be deleted only when the node it was attached to is gone.
	volumes, err := deleteVolumes(aws.NewEC2Client(), o.volumes, volumeDetachTimeout, 10*time.Second)
	for _, line := range volumes {
		fmt.Printf("Deleted EBS volume %s, which nothing would delete with the cluster gone\n", line)
	}

	return err
}

// readVolumes lists the EBS volumes of the claims of the cluster before it is deleted. A cluster that cannot be
// read does not stop the delete: it says what is not looked at, and how to look.
func readVolumes(name string, cluster *ekstypes.Cluster) []clusterVolume {
	if cluster == nil {
		return nil
	}
	byHand := "list them after the delete with `eksdemo get volume` and look for the ones that are available"

	kubeContext, err := kubernetes.KubeContextForCluster(cluster)
	if err != nil || kubeContext == "" {
		fmt.Printf("Warning: no kubeconfig context points to cluster %q, so the EBS volumes of its claims, if any, are "+
			"not deleted with it: %s\n", name, byHand)
		return nil
	}
	client, err := kubernetes.Client(kubeContext)
	if err != nil {
		fmt.Printf("Warning: failed to create a Kubernetes client, so the EBS volumes of the claims are not deleted: %s\n", byHand)
		return nil
	}
	volumes, err := volumesOfClaims(client)
	if err != nil {
		fmt.Printf("Warning: %s, so the EBS volumes of the claims are not deleted: %s\n", err, byHand)
		return nil
	}
	if len(volumes) > 0 {
		fmt.Printf("The claims of the cluster have %d EBS volume(s), deleted after the cluster (keep them with --keep-volumes)\n", len(volumes))
	}

	return volumes
}

// controlPlaneLogGroup is the CloudWatch log group that EKS creates for the control plane logs of a cluster.
// It belongs to no CloudFormation stack, so deleting the stacks of the cluster leaves it.
func controlPlaneLogGroup(clusterName string) string {
	return "/aws/eks/" + clusterName + "/cluster"
}

// How long to wait for EKS to delete the control plane before its log group is deleted.
const controlPlaneGoneTimeout = 20 * time.Minute

// deleteControlPlaneLogs deletes the log group of the control plane, after the control plane is gone, and then
// the log groups that applications of the catalog wrote for the cluster. A control plane that is still being
// deleted keeps writing logs, and EKS creates the log group again on the next write: deleting it earlier leaves
// it in the account. A failure does not fail the deletion of the cluster, it is reported with the command that
// removes the log group.
func (o *ClusterOptions) deleteControlPlaneLogs() {
	name := controlPlaneLogGroup(o.ClusterName)
	byHand := fmt.Sprintf("Remove it when the cluster is gone with: eksdemo delete log-group %s", name)

	fmt.Printf("Waiting for EKS to delete the control plane, then deleting its log group %q (skip with --keep-logs)\n", name)

	eksClient := aws.NewEKSClient()
	exists := func() (bool, error) {
		_, err := eksClient.DescribeCluster(o.ClusterName)
		var notFound *ekstypes.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return false, nil
		}
		return true, err
	}

	if err := waitUntilGone(exists, controlPlaneGoneTimeout, 15*time.Second); err != nil {
		fmt.Printf("Warning: the log group %q was not deleted: %s\n%s\n", name, err, byHand)
		return
	}

	logs := aws.NewCloudwatchlogsClient()

	err := logs.DeleteLogGroup(name)
	var notFound *logstypes.ResourceNotFoundException
	switch {
	case err == nil:
		fmt.Printf("Deleted log group %q of the control plane\n", name)
	case !errors.As(err, &notFound):
		fmt.Printf("Warning: failed to delete log group %q: %s\n%s\n", name, err, byHand)
	}

	// The nodes are gone with the control plane, so nothing writes to these any more.
	list := func(prefix string) ([]string, error) {
		groups, err := logs.DescribeLogGroups(prefix)
		names := make([]string, 0, len(groups))
		for _, g := range groups {
			names = append(names, awssdk.ToString(g.LogGroupName))
		}
		return names, err
	}
	deleted, err := deleteLogGroups(applicationLogGroupPrefixes(o.ClusterName), list, logs.DeleteLogGroup)
	for _, group := range deleted {
		fmt.Printf("Deleted log group %q, written by an application of the cluster\n", group)
	}
	if err != nil {
		fmt.Printf("Warning: %s\nList what is left with: eksdemo get log-group\n", err)
	}
}

// applicationLogGroupPrefixes are the log groups that applications of the catalog write for a cluster: Fluent Bit
// (aws-fluent-bit) and CloudWatch Container Insights create them when the first log arrives, so they belong to no
// stack and no Helm release. The slash at the end keeps the cluster "demo" away from the groups of "demo2".
func applicationLogGroupPrefixes(clusterName string) []string {
	return []string{
		"/aws/fluentbit/" + clusterName + "/",
		"/aws/containerinsights/" + clusterName + "/",
	}
}

// deleteLogGroups deletes every log group that starts with one of the prefixes, and returns the ones it deleted.
// It goes on after a failure, and returns the first one.
func deleteLogGroups(prefixes []string, list func(prefix string) ([]string, error), del func(name string) error) ([]string, error) {
	var deleted []string
	var first error

	for _, prefix := range prefixes {
		names, err := list(prefix)
		if err != nil {
			if first == nil {
				first = fmt.Errorf("failed to list the log groups under %q: %w", prefix, err)
			}
			continue
		}
		for _, name := range names {
			// The API matches by prefix too, but a caller that passed another list must not delete outside it
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			if err := del(name); err != nil {
				if first == nil {
					first = fmt.Errorf("failed to delete log group %q: %w", name, err)
				}
				continue
			}
			deleted = append(deleted, name)
		}
	}

	return deleted, first
}

// waitUntilGone polls exists until it reports false. It gives up on the first error and after the timeout.
func waitUntilGone(exists func() (bool, error), timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		found, err := exists()
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		if time.Now().Add(interval).After(deadline) {
			return fmt.Errorf("the control plane still exists after %s", timeout)
		}
		time.Sleep(interval)
	}
}

// karpenterCleanupContext returns the kubeconfig context in which to remove the nodes that Karpenter launched,
// or the reason why there is nothing to remove. The context is the one of the cluster that is being deleted,
// never the current context: the current context may point to another cluster.
func karpenterCleanupContext(name string, cluster *ekstypes.Cluster, contextFor func(*ekstypes.Cluster) (string, error)) (kubeContext, skip string) {
	if cluster == nil {
		return "", fmt.Sprintf("Cluster %q is not in EKS: nothing to clean up in Kubernetes", name)
	}

	if application.IsAutoMode(cluster) {
		return "", "EKS Auto Mode removes its own nodes with the cluster"
	}

	kubeContext, err := contextFor(cluster)
	if err != nil || kubeContext == "" {
		return "", fmt.Sprintf("Warning: no kubeconfig context points to cluster %q, so the nodes that Karpenter launched, if any, "+
			"are not removed first and would keep the VPC from being deleted. To remove them first, stop now, run "+
			"`eksdemo use-cluster %s` and delete the cluster again", name, name)
	}

	return kubeContext, ""
}

func (o *ClusterOptions) SetName(name string) {
	o.ClusterName = name
}

// validateHybrid checks the EKS Hybrid Nodes flags before eksctl is invoked.
// EKS requires the remote node and pod networks to be IPv4 CIDRs that do not overlap the VPC CIDR.
func (o *ClusterOptions) validateHybrid() error {
	if len(o.HybridNodeCIDRs) == 0 {
		if len(o.HybridPodCIDRs) > 0 || o.HybridGatewayID != "" {
			return fmt.Errorf("--hybrid-pod-cidrs and --hybrid-gateway require --hybrid-node-cidrs")
		}
		return nil
	}

	if o.IPv6 || o.Private {
		return fmt.Errorf("EKS Hybrid Nodes can't be combined with --ipv6 or --private")
	}

	if o.HybridGatewayID != "" && !strings.HasPrefix(o.HybridGatewayID, "tgw-") && !strings.HasPrefix(o.HybridGatewayID, "vgw-") {
		return fmt.Errorf("--hybrid-gateway must be a transit gateway (tgw-...) or virtual private gateway (vgw-...) ID")
	}

	_, vpcNet, err := net.ParseCIDR(o.VpcCidr)
	if err != nil {
		return fmt.Errorf("invalid VPC CIDR %q: %w", o.VpcCidr, err)
	}

	var remote []*net.IPNet
	for _, cidr := range append(append([]string{}, o.HybridNodeCIDRs...), o.HybridPodCIDRs...) {
		ip, ipNet, err := net.ParseCIDR(cidr)
		if err != nil || ip.To4() == nil {
			return fmt.Errorf("%q is not a valid IPv4 CIDR", cidr)
		}
		if vpcNet.Contains(ipNet.IP) || ipNet.Contains(vpcNet.IP) {
			return fmt.Errorf("hybrid CIDR %s overlaps the VPC CIDR %s", cidr, o.VpcCidr)
		}
		for _, other := range remote {
			if other.Contains(ipNet.IP) || ipNet.Contains(other.IP) {
				return fmt.Errorf("hybrid CIDR %s overlaps %s", cidr, other.String())
			}
		}
		remote = append(remote, ipNet)
	}

	return nil
}
