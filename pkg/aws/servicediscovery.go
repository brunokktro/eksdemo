package aws

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"
)

// ServiceDiscoveryClient talks to AWS Cloud Map.
type ServiceDiscoveryClient struct {
	*servicediscovery.Client
}

func NewServiceDiscoveryClient() *ServiceDiscoveryClient {
	return &ServiceDiscoveryClient{servicediscovery.NewFromConfig(GetConfig())}
}

// ListNamespaces returns the Cloud Map namespaces of the Region.
func (c *ServiceDiscoveryClient) ListNamespaces() ([]types.NamespaceSummary, error) {
	namespaces := []types.NamespaceSummary{}
	pageNum := 0

	paginator := servicediscovery.NewListNamespacesPaginator(c.Client, &servicediscovery.ListNamespacesInput{})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		namespaces = append(namespaces, out.Namespaces...)
		pageNum++
	}

	return namespaces, nil
}

// ListServices returns the services of a namespace.
func (c *ServiceDiscoveryClient) ListServices(namespaceID string) ([]types.ServiceSummary, error) {
	services := []types.ServiceSummary{}
	pageNum := 0

	paginator := servicediscovery.NewListServicesPaginator(c.Client, &servicediscovery.ListServicesInput{
		Filters: []types.ServiceFilter{{Name: types.ServiceFilterNameNamespaceId, Values: []string{namespaceID}}},
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		services = append(services, out.Services...)
		pageNum++
	}

	return services, nil
}

// ListInstances returns the instances that are registered in a service.
func (c *ServiceDiscoveryClient) ListInstances(serviceID string) ([]types.InstanceSummary, error) {
	instances := []types.InstanceSummary{}
	pageNum := 0

	paginator := servicediscovery.NewListInstancesPaginator(c.Client, &servicediscovery.ListInstancesInput{
		ServiceId: aws.String(serviceID),
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		instances = append(instances, out.Instances...)
		pageNum++
	}

	return instances, nil
}

// DeleteService deletes a service, which must have no instance.
func (c *ServiceDiscoveryClient) DeleteService(id string) error {
	_, err := c.Client.DeleteService(context.Background(), &servicediscovery.DeleteServiceInput{Id: aws.String(id)})

	return err
}

// DeleteNamespace asks for a namespace, which must have no service, to be deleted. Cloud Map does it a moment later.
func (c *ServiceDiscoveryClient) DeleteNamespace(id string) error {
	_, err := c.Client.DeleteNamespace(context.Background(), &servicediscovery.DeleteNamespaceInput{Id: aws.String(id)})

	return err
}
