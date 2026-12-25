package karpenter

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// RequireController returns an error, with the command that installs Karpenter, unless a Karpenter is running in
// the cluster. It is for an example whose nodes are added by Karpenter: without one its Pods stay Pending, and
// nothing says why.
//
// It looks for the controller and not for the custom resource definitions. An uninstall of Karpenter leaves the
// definitions, as Helm does: seen on 2026-12-25, an example that looked for the NodePool definition installed on
// a cluster where Karpenter had been uninstalled, and its Pods waited for nodes that nobody would add.
//
// whose is what the nodes are for, to start the sentence: "the GPU nodes of the job are".
func RequireController(client k8s.Interface, cluster, whose string) error {
	deployments, err := client.AppsV1().Deployments(metav1.NamespaceAll).List(context.Background(),
		metav1.ListOptions{LabelSelector: controllerSelector})
	if err != nil {
		return fmt.Errorf("failed to look for Karpenter in the cluster: %w", err)
	}

	for _, deployment := range deployments.Items {
		if deployment.Status.AvailableReplicas > 0 {
			return nil
		}
	}

	if len(deployments.Items) > 0 {
		d := deployments.Items[0]
		return fmt.Errorf("%s added by Karpenter, which is installed and has no Pod ready. "+
			"Look at: kubectl -n %s get pods", whose, d.Namespace)
	}

	return fmt.Errorf("%s added by Karpenter, which is not installed. "+
		"Install it with: eksdemo install karpenter -c %s", whose, cluster)
}
