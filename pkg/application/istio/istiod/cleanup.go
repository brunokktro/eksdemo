package istiod

import (
	"context"
	"fmt"
	"strings"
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

// Cleanup is the cleanup of istiod for an application that installs it as one of several charts (ambient mode).
func Cleanup(options application.Options) error {
	return cleanup(options)
}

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
		if err := deleteControlPlaneState(client, options.Common().Namespace); err != nil {
			return err
		}
	}

	return nil
}

// In its own namespace istiod creates, at run time, the Secret with the key of its certificate authority and one
// ConfigMap for each leader election. None of them is in a chart, so the uninstall leaves them: seen with 1.32.2,
// one Secret and three ConfigMaps. The Secret is found by its name and its type, a ConfigMap by its prefix and
// the annotation of a leader election, so that an object of somebody else with a similar name stays.
const (
	caSecretName     = "istio-ca-secret"
	caSecretType     = "istio.io/ca-root"
	leaderAnnotation = "control-plane.alpha.kubernetes.io/leader"
)

func deleteControlPlaneState(client k8s.Interface, namespace string) error {
	ctx := context.Background()
	deleted := 0

	secret, err := client.CoreV1().Secrets(namespace).Get(ctx, caSecretName, metav1.GetOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to read Secret %q in namespace %q: %w", caSecretName, namespace, err)
	}
	if err == nil && string(secret.Type) == caSecretType {
		err := client.CoreV1().Secrets(namespace).Delete(ctx, caSecretName, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", caSecretName, namespace, err)
		}
		if err == nil {
			deleted++
		}
	}

	list, err := client.CoreV1().ConfigMaps(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list the ConfigMaps of namespace %q: %w", namespace, err)
	}
	for _, cm := range list.Items {
		if _, election := cm.Annotations[leaderAnnotation]; !election || !strings.HasPrefix(cm.Name, "istio-") {
			continue
		}
		err := client.CoreV1().ConfigMaps(namespace).Delete(ctx, cm.Name, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete ConfigMap %q in namespace %q: %w", cm.Name, namespace, err)
		}
		if err == nil {
			deleted++
		}
	}
	if deleted > 0 {
		fmt.Printf("Deleted %d object(s) that istiod had created in namespace %q: the key of its certificate authority and its leader elections\n", deleted, namespace)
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
