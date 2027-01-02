package aws

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
)

type EKSClient struct {
	*eks.Client
}

func NewEKSClient() *EKSClient {
	return &EKSClient{eks.NewFromConfig(GetConfig())}
}

func (c *EKSClient) DescribeAccessEntry(clusterName, principalArn string) (*types.AccessEntry, error) {
	result, err := c.Client.DescribeAccessEntry(context.Background(), &eks.DescribeAccessEntryInput{
		ClusterName:  aws.String(clusterName),
		PrincipalArn: aws.String(principalArn),
	})

	if err != nil {
		return nil, err
	}

	return result.AccessEntry, nil
}

func (c *EKSClient) DescribeAddon(clusterName, addonName string) (*types.Addon, error) {
	result, err := c.Client.DescribeAddon(context.Background(), &eks.DescribeAddonInput{
		AddonName:   aws.String(addonName),
		ClusterName: aws.String(clusterName),
	})

	if err != nil {
		return nil, err
	}

	return result.Addon, nil
}

func (c *EKSClient) DescribeAddonVersions(addonName, version string) ([]types.AddonInfo, error) {
	addons := []types.AddonInfo{}
	pageNum := 0

	input := eks.DescribeAddonVersionsInput{
		KubernetesVersion: aws.String(version),
	}

	if addonName != "" {
		input.AddonName = aws.String(addonName)
	}

	paginator := eks.NewDescribeAddonVersionsPaginator(c.Client, &input)

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		addons = append(addons, out.Addons...)
		pageNum++
	}

	return addons, nil
}

func (c *EKSClient) DescribeCluster(clusterName string) (*types.Cluster, error) {
	result, err := c.Client.DescribeCluster(context.Background(), &eks.DescribeClusterInput{
		Name: aws.String(clusterName),
	})

	if err != nil {
		return nil, err
	}

	return result.Cluster, nil
}

func (c *EKSClient) DescribeFargateProfile(clusterName, profileName string) (*types.FargateProfile, error) {
	result, err := c.Client.DescribeFargateProfile(context.Background(), &eks.DescribeFargateProfileInput{
		ClusterName:        aws.String(clusterName),
		FargateProfileName: aws.String(profileName),
	})

	if err != nil {
		return nil, err
	}

	return result.FargateProfile, nil
}

func (c *EKSClient) DescribeNodegroup(clusterName, nodegroupName string) (*types.Nodegroup, error) {
	result, err := c.Client.DescribeNodegroup(context.Background(), &eks.DescribeNodegroupInput{
		ClusterName:   aws.String(clusterName),
		NodegroupName: aws.String(nodegroupName),
	})

	if err != nil {
		return nil, err
	}

	return result.Nodegroup, nil
}

func (c *EKSClient) ListAccessEntries(clusterName string) ([]string, error) {
	accessEntries := []string{}
	pageNum := 0

	paginator := eks.NewListAccessEntriesPaginator(c.Client, &eks.ListAccessEntriesInput{
		ClusterName: aws.String(clusterName),
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		accessEntries = append(accessEntries, out.AccessEntries...)
		pageNum++
	}

	return accessEntries, nil
}

func (c *EKSClient) ListAddons(clusterName string) ([]string, error) {
	addons := []string{}
	pageNum := 0

	paginator := eks.NewListAddonsPaginator(c.Client, &eks.ListAddonsInput{
		ClusterName: aws.String(clusterName),
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		addons = append(addons, out.Addons...)
		pageNum++
	}

	return addons, nil
}

func (c *EKSClient) ListClusters() ([]string, error) {
	clusters := []string{}
	pageNum := 0

	paginator := eks.NewListClustersPaginator(c.Client, &eks.ListClustersInput{})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		clusters = append(clusters, out.Clusters...)
		pageNum++
	}

	return clusters, nil
}

func (c *EKSClient) ListFargateProfiles(clusterName string) ([]string, error) {
	profileNames := []string{}
	pageNum := 0

	paginator := eks.NewListFargateProfilesPaginator(c.Client, &eks.ListFargateProfilesInput{
		ClusterName: aws.String(clusterName),
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		profileNames = append(profileNames, out.FargateProfileNames...)
		pageNum++
	}

	return profileNames, nil
}

func (c *EKSClient) ListNodegroups(clusterName string) ([]string, error) {
	nodegroupNames := []string{}
	pageNum := 0

	paginator := eks.NewListNodegroupsPaginator(c.Client, &eks.ListNodegroupsInput{
		ClusterName: aws.String(clusterName),
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		nodegroupNames = append(nodegroupNames, out.Nodegroups...)
		pageNum++
	}

	return nodegroupNames, nil
}

func (c *EKSClient) UpdateNodegroupConfig(clusterName, nodegroupName string, desired, min, max int) error {
	_, err := c.Client.UpdateNodegroupConfig(context.Background(), &eks.UpdateNodegroupConfigInput{
		ClusterName:   aws.String(clusterName),
		NodegroupName: aws.String(nodegroupName),
		ScalingConfig: &types.NodegroupScalingConfig{
			DesiredSize: aws.Int32(int32(desired)),
			MinSize:     aws.Int32(int32(min)),
			MaxSize:     aws.Int32(int32(max)),
		},
	})

	return err
}

// UpdateAddonConfiguration replaces the configuration values of an EKS managed add-on.
// It returns the ID of the update, to follow with DescribeAddonUpdate.
func (c *EKSClient) UpdateAddonConfiguration(clusterName, addonName, configurationValues string) (string, error) {
	out, err := c.Client.UpdateAddon(context.Background(), &eks.UpdateAddonInput{
		AddonName:           aws.String(addonName),
		ClusterName:         aws.String(clusterName),
		ConfigurationValues: aws.String(configurationValues),
		ResolveConflicts:    types.ResolveConflictsOverwrite,
	})
	if err != nil {
		return "", err
	}
	if out.Update == nil {
		return "", fmt.Errorf("the update of add-on %q returned no update ID", addonName)
	}

	return aws.ToString(out.Update.Id), nil
}

// DescribeAddonUpdate returns one update of an EKS managed add-on.
func (c *EKSClient) DescribeAddonUpdate(clusterName, addonName, updateID string) (*types.Update, error) {
	out, err := c.Client.DescribeUpdate(context.Background(), &eks.DescribeUpdateInput{
		AddonName: aws.String(addonName),
		Name:      aws.String(clusterName),
		UpdateId:  aws.String(updateID),
	})
	if err != nil {
		return nil, err
	}

	return out.Update, nil
}

// Creates an Amazon EKS add-on with its default version and configuration.
func (c *EKSClient) CreateAddon(clusterName, addonName string) error {
	_, err := c.Client.CreateAddon(context.Background(), &eks.CreateAddonInput{
		AddonName:   aws.String(addonName),
		ClusterName: aws.String(clusterName),
	})

	return err
}

// Creates an EKS Pod Identity association between a service account in an Amazon EKS cluster and an IAM role.
func (c *EKSClient) CreatePodIdentityAssociation(clusterName, namespace, serviceAccount, roleArn string) error {
	_, err := c.Client.CreatePodIdentityAssociation(context.Background(), &eks.CreatePodIdentityAssociationInput{
		ClusterName:    aws.String(clusterName),
		Namespace:      aws.String(namespace),
		ServiceAccount: aws.String(serviceAccount),
		RoleArn:        aws.String(roleArn),
	})

	return err
}

// Deletes an EKS Pod Identity association.
func (c *EKSClient) DeletePodIdentityAssociation(clusterName, associationID string) error {
	_, err := c.Client.DeletePodIdentityAssociation(context.Background(), &eks.DeletePodIdentityAssociationInput{
		AssociationId: aws.String(associationID),
		ClusterName:   aws.String(clusterName),
	})

	return err
}

// Lists the EKS Pod Identity associations of a service account in a cluster.
func (c *EKSClient) ListPodIdentityAssociations(clusterName, namespace, serviceAccount string) ([]types.PodIdentityAssociationSummary, error) {
	associations := []types.PodIdentityAssociationSummary{}

	paginator := eks.NewListPodIdentityAssociationsPaginator(c.Client, &eks.ListPodIdentityAssociationsInput{
		ClusterName:    aws.String(clusterName),
		Namespace:      aws.String(namespace),
		ServiceAccount: aws.String(serviceAccount),
	})

	for paginator.HasMorePages() {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		associations = append(associations, out.Associations...)
	}

	return associations, nil
}

// Creates an Amazon EKS add-on from a full request: version, IAM role and configuration values.
func (c *EKSClient) CreateAddonWithInput(input *eks.CreateAddonInput) error {
	_, err := c.Client.CreateAddon(context.Background(), input)

	return err
}

// Deletes an Amazon EKS add-on. With preserve false, EKS also removes the Kubernetes objects of the add-on.
func (c *EKSClient) DeleteAddon(clusterName, addonName string, preserve bool) error {
	_, err := c.Client.DeleteAddon(context.Background(), &eks.DeleteAddonInput{
		AddonName:   aws.String(addonName),
		ClusterName: aws.String(clusterName),
		Preserve:    preserve,
	})

	return err
}

// Turns on the private endpoint of the API server of a cluster, and leaves the public one as it is. Returns
// the id of the update.
func (c *EKSClient) EnablePrivateEndpoint(clusterName string) (string, error) {
	out, err := c.UpdateClusterConfig(context.Background(), &eks.UpdateClusterConfigInput{
		Name:               aws.String(clusterName),
		ResourcesVpcConfig: &types.VpcConfigRequest{EndpointPrivateAccess: aws.Bool(true)},
	})
	if err != nil {
		return "", err
	}

	return aws.ToString(out.Update.Id), nil
}

// Returns an update of the configuration of a cluster.
func (c *EKSClient) DescribeClusterUpdate(clusterName, updateID string) (*types.Update, error) {
	out, err := c.DescribeUpdate(context.Background(), &eks.DescribeUpdateInput{
		Name:     aws.String(clusterName),
		UpdateId: aws.String(updateID),
	})
	if err != nil {
		return nil, err
	}

	return out.Update, nil
}
