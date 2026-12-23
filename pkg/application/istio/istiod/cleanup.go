package istiod

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// istiod writes its root certificate and its revocation list to a ConfigMap in every namespace of the cluster.
// They are not in the chart, so its uninstall leaves one or two of them in each namespace.
const configLabel = "istio.io/config=true"

var caConfigMaps = map[string]bool{"istio-ca-root-cert": true, "istio-ca-crl": true}

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	// More than once: istiod is still shutting down when the uninstall returns, and may write them again.
	for round := 0; round < 3; round++ {
		if round > 0 {
			time.Sleep(3 * time.Second)
		}
		if err := deleteCAConfigMaps(client); err != nil {
			return err
		}
	}

	return nil
}

// deleteCAConfigMaps deletes the two ConfigMaps that carry the label of Istio, in every namespace. A ConfigMap
// with one of those names and no label is not of istiod, and stays.
func deleteCAConfigMaps(client k8s.Interface) error {
	ctx := context.Background()

	list, err := client.CoreV1().ConfigMaps(metav1.NamespaceAll).List(ctx, metav1.ListOptions{LabelSelector: configLabel})
	if err != nil {
		return fmt.Errorf("failed to list the ConfigMaps of Istio: %w", err)
	}

	deleted := 0
	for _, cm := range list.Items {
		if !caConfigMaps[cm.Name] {
			continue
		}
		err := client.CoreV1().ConfigMaps(cm.Namespace).Delete(ctx, cm.Name, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete ConfigMap %q in namespace %q: %w", cm.Name, cm.Namespace, err)
		}
		if err == nil {
			deleted++
		}
	}
	if deleted > 0 {
		fmt.Printf("Deleted %d ConfigMap(s) with the certificates of istiod, which it had written to the namespaces\n", deleted)
	}

	return nil
}
