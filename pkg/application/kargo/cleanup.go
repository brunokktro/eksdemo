package kargo

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// What the uninstall of the chart left in the namespace, seen with 1.12.10 on 2026-12-25:
//
//   - The service account of the controller, in deletion for ever. Kargo puts its finalizer on it, and the
//     component that takes the finalizer away is removed by the same uninstall.
//   - The Secret with the certificate of the webhooks. cert-manager writes it for the Certificate of the chart,
//     and does not delete the Secret of a Certificate that is deleted.
const (
	finalizer         = "kargo.akuity.io/finalizer"
	releaseSelector   = "app.kubernetes.io/instance=kargo"
	webhookSecret     = "kargo-webhooks-server-cert"
	webhookCert       = "kargo-webhooks-server"
	certificateNameAt = "cert-manager.io/certificate-name"
)

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return removeLeftovers(client, options.Common().Namespace)
}

func removeLeftovers(client k8s.Interface, namespace string) error {
	if err := releaseServiceAccounts(client, namespace); err != nil {
		return err
	}
	return deleteWebhookSecret(client, namespace)
}

// releaseServiceAccounts takes the finalizer of Kargo away from the service accounts of the release that are in
// deletion. One that is not in deletion is not touched: it is not a leftover of an uninstall.
func releaseServiceAccounts(client k8s.Interface, namespace string) error {
	ctx := context.Background()
	accounts := client.CoreV1().ServiceAccounts(namespace)

	list, err := accounts.List(ctx, metav1.ListOptions{LabelSelector: releaseSelector})
	if err != nil {
		return fmt.Errorf("failed to list the service accounts of Kargo in namespace %q: %w", namespace, err)
	}

	for i := range list.Items {
		account := &list.Items[i]
		if account.DeletionTimestamp == nil {
			continue
		}
		kept := make([]string, 0, len(account.Finalizers))
		for _, f := range account.Finalizers {
			if f != finalizer {
				kept = append(kept, f)
			}
		}
		if len(kept) == len(account.Finalizers) {
			continue
		}
		account.Finalizers = kept
		if _, err := accounts.Update(ctx, account, metav1.UpdateOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to release ServiceAccount %q in namespace %q: %w", account.Name, namespace, err)
		}
		fmt.Printf("Released ServiceAccount %q in namespace %q, which waited for a Kargo that is gone\n", account.Name, namespace)
	}

	return nil
}

// deleteWebhookSecret deletes the Secret by its name and by the Certificate it was written for, so that a Secret
// of somebody else with the same name stays.
func deleteWebhookSecret(client k8s.Interface, namespace string) error {
	ctx := context.Background()
	secrets := client.CoreV1().Secrets(namespace)

	secret, err := secrets.Get(ctx, webhookSecret, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read Secret %q in namespace %q: %w", webhookSecret, namespace, err)
	}
	if secret.Annotations[certificateNameAt] != webhookCert {
		return nil
	}

	if err := secrets.Delete(ctx, webhookSecret, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", webhookSecret, namespace, err)
	}
	fmt.Printf("Deleted Secret %q in namespace %q, which cert-manager keeps when its Certificate is deleted\n", webhookSecret, namespace)

	return nil
}
