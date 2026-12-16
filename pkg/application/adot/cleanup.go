package adot

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The Secret in which Helm keeps the certificate that it generates for the webhook of the operator. It is created
// by a Helm hook, and Helm does not remove what a hook created.
const webhookCertSecret = "adot-operator-controller-manager-service-cert"

func cleanup(o *AdotOperatorOptions) error {
	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteLeftovers(client, o.Namespace, o.CollectorServiceAccount)
}

// deleteLeftovers removes the webhook certificate and the service account of the collectors, which eksdemo creates
// after the install of the chart and is therefore not part of the release.
func deleteLeftovers(client k8s.Interface, namespace, collectorServiceAccount string) error {
	ctx, opts := context.Background(), metav1.DeleteOptions{}

	err := client.CoreV1().Secrets(namespace).Delete(ctx, webhookCertSecret, opts)
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", webhookCertSecret, namespace, err)
	}

	err = client.CoreV1().ServiceAccounts(namespace).Delete(ctx, collectorServiceAccount, opts)
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete service account %q in namespace %q: %w", collectorServiceAccount, namespace, err)
	}

	return nil
}
