package certmanager

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"
)

// cert-manager writes two Secrets in its namespace while it runs, and the uninstall of the chart does not know
// them. Seen with 1.22.0 on 2026-12-25, they were what was left in the namespace:
//
//   - cert-manager-webhook-ca, the certificate authority that the webhook creates for itself;
//   - letsencrypt-prod, the key of the ACME account of the ClusterIssuer that this install creates.
//
// Both carry a label that says which component of cert-manager wrote them. They are deleted by that label, in the
// namespace of the install only: the Secret of a Certificate, anywhere in the cluster, is not touched.
const writtenByCertManager = "app.kubernetes.io/managed-by in (cert-manager, cert-manager-webhook)"

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	if err := deleteOwnSecrets(client, options.Common().Namespace); err != nil {
		return err
	}

	dynamicClient, err := kubernetes.DynamicClient(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return deleteClusterIssuer(dynamicClient)
}

var clusterIssuersGVR = schema.GroupVersionResource{Group: "cert-manager.io", Version: "v1", Resource: "clusterissuers"}

// The ClusterIssuer that this install creates after the chart. The chart keeps its custom resource definitions on
// uninstall, and with them this object, which belongs to no namespace: seen on 2026-12-25, the next install said
// that it already existed.
const issuerName = "letsencrypt-prod"

func deleteClusterIssuer(client dynamic.Interface) error {
	err := client.Resource(clusterIssuersGVR).Delete(context.Background(), issuerName, metav1.DeleteOptions{})
	// No such issuer, or no such kind: the definitions were removed by hand.
	if err == nil {
		fmt.Printf("Deleted ClusterIssuer %q, which this install created\n", issuerName)
		return nil
	}
	if api_errors.IsNotFound(err) || meta.IsNoMatchError(err) {
		return nil
	}

	return fmt.Errorf("failed to delete ClusterIssuer %q: %w", issuerName, err)
}

func deleteOwnSecrets(client k8s.Interface, namespace string) error {
	ctx := context.Background()
	secrets := client.CoreV1().Secrets(namespace)

	list, err := secrets.List(ctx, metav1.ListOptions{LabelSelector: writtenByCertManager})
	if err != nil {
		return fmt.Errorf("failed to list the Secrets of cert-manager in namespace %q: %w", namespace, err)
	}

	for _, secret := range list.Items {
		if err := secrets.Delete(ctx, secret.Name, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", secret.Name, namespace, err)
		}
		fmt.Printf("Deleted Secret %q in namespace %q, which cert-manager wrote for itself\n", secret.Name, namespace)
	}

	return nil
}
