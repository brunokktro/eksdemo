package consul

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// What the uninstall of the chart leaves, and what breaks the next install in the same namespace:
//   - The Secrets that consul-k8s creates at run time, among them the token of the ACL bootstrap. Helm does not know
//     them. A new install finds the token, skips the bootstrap, and the new servers never get bootstrapped, so the
//     acl-init Job retries for ever ("ACL system must be bootstrapped").
//   - The service account of the tls-init hook Job, which Helm does not remove either.
//   - The volumes of the servers. They keep the ACL data of the old install, and the old token is gone with the Secret.
const (
	tlsInitAccount = "consul-consul-tls-init"
	managedSecrets = "managed-by=consul-k8s"
	serverVolumes  = "app=consul,component=server,release=consul"
)

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteLeftovers(client, options.Common().Namespace)
}

func deleteLeftovers(client k8s.Interface, namespace string) error {
	ctx := context.Background()

	secrets, err := client.CoreV1().Secrets(namespace).List(ctx, metav1.ListOptions{LabelSelector: managedSecrets})
	if err != nil {
		return fmt.Errorf("failed to list the Secrets of consul-k8s in namespace %q: %w", namespace, err)
	}
	for _, s := range secrets.Items {
		if err := client.CoreV1().Secrets(namespace).Delete(ctx, s.Name, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", s.Name, namespace, err)
		}
	}

	if err := client.CoreV1().ServiceAccounts(namespace).Delete(ctx, tlsInitAccount, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete ServiceAccount %q in namespace %q: %w", tlsInitAccount, namespace, err)
	}

	volumes, err := client.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{LabelSelector: serverVolumes})
	if err != nil {
		return fmt.Errorf("failed to list the volumes of the Consul servers in namespace %q: %w", namespace, err)
	}
	for _, v := range volumes.Items {
		if err := client.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, v.Name, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete PersistentVolumeClaim %q in namespace %q: %w", v.Name, namespace, err)
		}
	}
	return nil
}
