package kubescape

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The chart marks the Secret with the certificate authority of its storage component as kept
// ("helm.sh/resource-policy: keep"), so that an upgrade does not change the certificates. An uninstall leaves it
// for the same reason: seen with 1.43.0, it was the one object left in the namespace. A demo cluster has no next
// install to keep it for.
const keptSecretName = "storage-tls-ca"

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteKeptSecret(client, options.Common().Namespace)
}

// deleteKeptSecret deletes the Secret by its name and its type, so that a Secret of somebody else with the same
// name stays.
func deleteKeptSecret(client k8s.Interface, namespace string) error {
	ctx := context.Background()

	secret, err := client.CoreV1().Secrets(namespace).Get(ctx, keptSecretName, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read Secret %q in namespace %q: %w", keptSecretName, namespace, err)
	}
	if secret.Type != corev1.SecretTypeTLS {
		return nil
	}

	err = client.CoreV1().Secrets(namespace).Delete(ctx, keptSecretName, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", keptSecretName, namespace, err)
	}
	fmt.Printf("Deleted Secret %q in namespace %q, which the chart keeps on uninstall\n", keptSecretName, namespace)

	return nil
}
