package multi_cluster_service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"
)

// The attribute of an endpoint in AWS Cloud Map with the cluster that registered it.
const clusterAttribute = "CLUSTER_ID"

// cloudMap is what leave needs of AWS Cloud Map.
type cloudMap interface {
	ListNamespaces() ([]types.NamespaceSummary, error)
	ListServices(namespaceID string) ([]types.ServiceSummary, error)
	ListInstances(serviceID string) ([]types.InstanceSummary, error)
	DeleteService(id string) error
	DeleteNamespace(id string) error
}

// waits are how long leave waits: for the endpoints of the cluster to be out of the service, and for a namespace
// that is not there yet, and how long between two looks.
type waits struct {
	endpoints, namespace, interval time.Duration
}

// leave waits until the cluster has no endpoint of the service in AWS Cloud Map, then deletes the service when
// no cluster has one, and the namespace when that was its last service. It touches only the HTTP namespace with
// this name and the service with this name in it: another service of the namespace, or a namespace of another
// kind with the same name, is somebody else's.
//
// A namespace that is not there gets a moment to appear. AWS Cloud Map creates one in the background, in tens of
// seconds, so an example that is uninstalled right after its install can be gone before the namespace that the
// controller asked for it exists. Seen: it was left behind, empty.
func leave(api cloudMap, namespace, service, cluster string, wait waits) error {
	namespaceID := ""
	for deadline := time.Now().Add(wait.namespace); ; time.Sleep(wait.interval) {
		namespaces, err := api.ListNamespaces()
		if err != nil {
			return fmt.Errorf("failed to list the namespaces of AWS Cloud Map: %w", err)
		}
		for _, ns := range namespaces {
			if awssdk.ToString(ns.Name) == namespace && ns.Type == types.NamespaceTypeHttp {
				namespaceID = awssdk.ToString(ns.Id)
			}
		}
		if namespaceID != "" {
			break
		}
		if !time.Now().Before(deadline) {
			return nil
		}
	}

	services, err := api.ListServices(namespaceID)
	if err != nil {
		return fmt.Errorf("failed to list the services of the AWS Cloud Map namespace %q: %w", namespace, err)
	}

	serviceID := ""
	for _, s := range services {
		if awssdk.ToString(s.Name) == service {
			serviceID = awssdk.ToString(s.Id)
		}
	}

	if serviceID != "" {
		others, err := waitUntilGone(api, serviceID, cluster, wait.endpoints, wait.interval)
		if err != nil {
			return err
		}
		if len(others) > 0 {
			fmt.Printf("AWS Cloud Map keeps the service %q of the namespace %q: it has the endpoints of %s\n",
				service, namespace, strings.Join(others, ", "))

			return nil
		}

		fmt.Printf("Deleting the AWS Cloud Map service %q of the namespace %q, which has no endpoint left\n", service, namespace)
		if err := api.DeleteService(serviceID); err != nil {
			return fmt.Errorf("failed to delete the AWS Cloud Map service %q: %w", service, err)
		}
	}

	// The services of the namespace that are not the one of the example.
	others := len(services)
	if serviceID != "" {
		others--
	}
	if others > 0 {
		return nil
	}

	fmt.Printf("Deleting the AWS Cloud Map namespace %q, which has no service left\n", namespace)
	if err := api.DeleteNamespace(namespaceID); err != nil {
		return fmt.Errorf("failed to delete the AWS Cloud Map namespace %q: %w", namespace, err)
	}

	return nil
}

// waitUntilGone waits until the cluster has no endpoint in the service, and returns the clusters that have.
func waitUntilGone(api cloudMap, serviceID, cluster string, timeout, interval time.Duration) ([]string, error) {
	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		instances, err := api.ListInstances(serviceID)
		if err != nil {
			return nil, fmt.Errorf("failed to list the endpoints in AWS Cloud Map: %w", err)
		}

		mine := 0
		seen := map[string]bool{}
		for _, i := range instances {
			if owner := i.Attributes[clusterAttribute]; owner == cluster {
				mine++
			} else {
				seen[owner] = true
			}
		}

		if mine == 0 {
			others := []string{}
			for owner := range seen {
				others = append(others, fmt.Sprintf("cluster %q", owner))
			}
			sort.Strings(others)

			return others, nil
		}

		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("AWS Cloud Map still has %d endpoints of cluster %q, %s after the uninstall. The "+
				"controller takes them out when the ServiceExport is deleted: is \"cloud-map-mcs-controller\" running "+
				"on the cluster?", mine, cluster, timeout)
		}
	}
}
