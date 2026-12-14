package contour

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The certgen Job of the chart writes the TLS certificates of Contour and Envoy into these Secrets. They are not
// part of the release, so the uninstall of the chart leaves them.
var certgenSecrets = []string{"contourcert", "envoycert"}

func (o *ContourOptions) PreDependencies(action application.Action) error {
	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}
	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	return deleteCertgenSecrets(client, o.Namespace)
}

func deleteCertgenSecrets(client k8s.Interface, namespace string) error {
	for _, name := range certgenSecrets {
		err := client.CoreV1().Secrets(namespace).Delete(context.Background(), name, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", name, namespace, err)
		}
	}
	return nil
}
