package subnet

import (
	"fmt"
	"os"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Getter struct {
	ec2Client *aws.EC2Client
}

func NewGetter(ec2Client *aws.EC2Client) *Getter {
	return &Getter{ec2Client}
}

func (g *Getter) Init() {
	if g.ec2Client == nil {
		g.ec2Client = aws.NewEC2Client()
	}
}

func (g *Getter) Get(id string, output printer.Output, options resource.Options) error {
	cluster := options.Common().Cluster
	filters := []types.Filter{}

	if id != "" {
		filters = append(filters, aws.NewEC2SubnetFilter(id))
	}

	if cluster != nil {
		filters = append(filters, aws.NewEC2VpcFilter(awssdk.ToString(cluster.ResourcesVpcConfig.VpcId)))
	}

	subnets, err := g.ec2Client.DescribeSubnets(filters)
	if err != nil {
		return err
	}

	subnetOptions, ok := options.(*Options)
	if !ok || !subnetOptions.ShowPrefixCount {
		return output.Print(os.Stdout, NewPrinter(subnets))
	}

	// The same filters: the network interfaces of one subnet, of the VPC of the cluster, or of the Region.
	enis, err := g.ec2Client.DescribeNetworkInterfaces(filters)
	if err != nil {
		return fmt.Errorf("listing the network interfaces to count the prefixes failed: %w", err)
	}

	counts, err := countAll(subnets, enis)
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, NewPrefixPrinter(subnets, counts))
}

// countAll counts the /28 blocks of each subnet, with the network interfaces that are in it.
func countAll(subnets []types.Subnet, enis []types.NetworkInterface) (map[string]PrefixCount, error) {
	bySubnet := map[string][]types.NetworkInterface{}
	for _, eni := range enis {
		id := awssdk.ToString(eni.SubnetId)
		bySubnet[id] = append(bySubnet[id], eni)
	}

	counts := map[string]PrefixCount{}
	for _, subnet := range subnets {
		id := awssdk.ToString(subnet.SubnetId)
		count, err := countPrefixes(awssdk.ToString(subnet.CidrBlock), bySubnet[id])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		counts[id] = count
	}

	return counts, nil
}

func (g *Getter) GetPrivateSubnetsForCluster(cluster *ekstypes.Cluster) ([]types.Subnet, error) {
	// Note: this is a short cut, must query route tables looking for no IG to truly find all private subnets
	filters := []types.Filter{
		aws.NewEC2VpcFilter(awssdk.ToString(cluster.ResourcesVpcConfig.VpcId)),
		aws.NewEC2TagKeyFilter("kubernetes.io/role/internal-elb"),
	}

	subnets, err := g.ec2Client.DescribeSubnets(filters)
	if err != nil {
		return []types.Subnet{}, err
	}

	return subnets, nil
}
