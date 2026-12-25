package longhorn

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

var (
	longhornNodesGVR = schema.GroupVersionResource{Group: "longhorn.io", Version: "v1beta2", Resource: "nodes"}
	nodesGVR         = schema.GroupVersionResource{Version: "v1", Resource: "nodes"}
)

// PreDependencies on uninstall removes the Longhorn nodes whose Kubernetes node is gone. The demo of this
// application terminates an instance, and Longhorn keeps its node object after that. The uninstall job of the chart
// cannot delete it: Longhorn refuses to delete a node that is down while it may still be given replicas. The job
// then runs until its deadline, 15 minutes, and fails with everything else already removed.
func (o *Options) PreDependencies(action application.Action) error {
	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	removed, err := removeGoneNodes(context.Background(), client, o.Namespace)
	for _, name := range removed {
		fmt.Printf("Removed the Longhorn node %q: its Kubernetes node is no longer in the cluster\n", name)
	}

	return err
}

// removeGoneNodes stops the scheduling of replicas on every Longhorn node that has no Kubernetes node of the same
// name, which is what Longhorn asks for before it accepts the delete, and deletes it. It returns the names.
func removeGoneNodes(ctx context.Context, client dynamic.Interface, namespace string) ([]string, error) {
	longhornNodes, err := client.Resource(longhornNodesGVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
	// No Longhorn in the cluster, or one that was already uninstalled: nothing to do, and Helm says the rest.
	if api_errors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to list the Longhorn nodes: %w", err)
	}
	if len(longhornNodes.Items) == 0 {
		return nil, nil
	}

	nodes, err := client.Resource(nodesGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the nodes of the cluster: %w", err)
	}
	inCluster := make(map[string]bool, len(nodes.Items))
	for _, node := range nodes.Items {
		inCluster[node.GetName()] = true
	}

	var removed []string
	nodeClient := client.Resource(longhornNodesGVR).Namespace(namespace)
	for _, node := range longhornNodes.Items {
		name := node.GetName()
		if inCluster[name] {
			continue
		}

		patch := []byte(`{"spec":{"allowScheduling":false}}`)
		_, err := nodeClient.Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{})
		if api_errors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return removed, fmt.Errorf("failed to stop scheduling on the Longhorn node %q: %w", name, err)
		}

		// Longhorn may remove the node by itself as soon as scheduling is off.
		err = nodeClient.Delete(ctx, name, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return removed, fmt.Errorf("failed to delete the Longhorn node %q, whose Kubernetes node is gone: %w", name, err)
		}
		removed = append(removed, name)
	}

	return removed, nil
}
