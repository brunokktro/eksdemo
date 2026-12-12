package network_interface

import (
	"fmt"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/spf13/cobra"
)

// ClusterTagKey is the tag the Amazon VPC CNI plugin puts on every network interface it creates.
const ClusterTagKey = "cluster.k8s.amazonaws.com/name"

type Manager struct {
	DryRun    bool
	ec2Client *aws.EC2Client
}

func (m *Manager) Init() {
	if m.ec2Client == nil {
		m.ec2Client = aws.NewEC2Client()
	}
}

func (m *Manager) Create(options resource.Options) error {
	return fmt.Errorf("feature not supported")
}

func (m *Manager) Delete(options resource.Options) error {
	id := options.Common().Name

	eni, err := NewGetter(m.ec2Client).GetNetworkInterfaceById(id)
	if err != nil {
		return err
	}

	if err := checkDetached(eni); err != nil {
		return err
	}

	if err := m.ec2Client.DeleteNetworkInterface(id); err != nil {
		return err
	}
	fmt.Println("Network Interface deleted successfully")

	return nil
}

func (m *Manager) SetDryRun() {
	m.DryRun = true
}

func (m *Manager) Update(options resource.Options, cmd *cobra.Command) error {
	return fmt.Errorf("feature not supported")
}

// checkDetached refuses a network interface that something still uses: only a detached one can be deleted,
// and an attached one belongs to an instance, a load balancer or another service that is still running.
func checkDetached(eni types.NetworkInterface) error {
	if eni.Status == types.NetworkInterfaceStatusAvailable {
		return nil
	}

	id := awssdk.ToString(eni.NetworkInterfaceId)
	owner := awssdk.ToString(eni.Description)
	if eni.Attachment != nil && eni.Attachment.InstanceId != nil {
		owner = "instance " + awssdk.ToString(eni.Attachment.InstanceId)
	}
	if owner == "" {
		owner = "another resource"
	}

	return fmt.Errorf("network-interface %q is %q, in use by %s: delete or detach what uses it first", id, eni.Status, owner)
}

// DeleteLeftByCluster deletes the detached network interfaces that the VPC CNI plugin of a cluster left behind.
// The plugin creates an interface before it attaches it, so a node terminated in between leaves one that
// nothing owns. It keeps its subnet and the cluster security group in use, which makes the deletion of the
// cluster stack fail. Interfaces still attached are never touched. Returns the ids it deleted.
func DeleteLeftByCluster(ec2Client *aws.EC2Client, clusterName string) ([]string, error) {
	enis, err := ec2Client.DescribeNetworkInterfaces([]types.Filter{
		aws.NewEC2TagFilter(ClusterTagKey, clusterName),
		aws.NewEC2NetworkInterfaceStatusFilter(string(types.NetworkInterfaceStatusAvailable)),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list the network interfaces of cluster %q: %w", clusterName, err)
	}

	deleted := []string{}
	for _, eni := range enis {
		id := awssdk.ToString(eni.NetworkInterfaceId)
		if err := ec2Client.DeleteNetworkInterface(id); err != nil {
			return deleted, fmt.Errorf("failed to delete network interface %q left by the VPC CNI: %w", id, err)
		}
		deleted = append(deleted, id)
	}

	return deleted, nil
}
