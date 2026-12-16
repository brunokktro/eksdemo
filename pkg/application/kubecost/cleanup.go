package kubecost

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// DeleteVolumes returns the step that runs after the uninstall of Kubecost 3. The chart keeps its volumes, a
// 32 GiB one for the local store, one for the aggregator and two of 1 GiB, and each one is an EBS volume that
// goes on costing after the uninstall. Kubecost 3 has no way to read the old data back from a new install that
// has another release name, so nothing of use is lost.
func DeleteVolumes(release string) func(application.Options) error {
	return func(options application.Options) error {
		client, err := kubernetes.Client(options.Common().KubeContext())
		if err != nil {
			return fmt.Errorf("failed creating kubernetes client: %w", err)
		}

		return deleteVolumes(client, options.Common().Namespace, release)
	}
}

func deleteVolumes(client k8s.Interface, namespace, release string) error {
	ctx := context.Background()
	selector := "app.kubernetes.io/instance=" + release

	volumes, err := client.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return fmt.Errorf("failed to list the volumes of %q in namespace %q: %w", release, namespace, err)
	}
	for _, v := range volumes.Items {
		if err := client.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, v.Name, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete PersistentVolumeClaim %q in namespace %q: %w", v.Name, namespace, err)
		}
	}
	return nil
}
