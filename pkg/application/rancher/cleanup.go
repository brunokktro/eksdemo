package rancher

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The cleanup that Rancher publishes for a cluster it was uninstalled from: a Job that deletes the namespaces, the
// custom resource definitions, the webhooks and the Helm releases that Rancher created next to its own release.
// https://github.com/rancher/rancher-cleanup
const (
	cleanupURL       = "https://raw.githubusercontent.com/rancher/rancher-cleanup/v1.1.1/deploy/rancher-cleanup.yaml"
	cleanupNamespace = "kube-system"
	cleanupJob       = "cleanup-job"
)

// What the cleanup Job itself leaves, seen on 2026-12-25 with Rancher 2.16.0: namespaces whose name starts with
// "cattle-", and cluster roles and bindings that carry one of these labels. The first is of the Cluster API that
// Rancher installs, the other two are of Rancher.
const leftNamespacePrefix = "cattle-"

var leftRBACLabels = []string{
	"clusterctl.cluster.x-k8s.io",
	"objectset.rio.cattle.io/hash",
	"pod-impersonation.cattle.io/for-role",
}

// removeLeftovers removes what the uninstall of the chart of Rancher leaves in the cluster. Measured on a new
// cluster on 2026-12-25: 16 namespaces, 97 custom resource definitions, two Helm releases, two webhook
// configurations and 27 cluster roles before it, none after. A second install of Rancher over those leftovers
// did not get ready.
func removeLeftovers(kubeContext string) error {
	client, err := kubernetes.Client(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	manifest, err := download(cleanupURL)
	if err != nil {
		return err
	}

	fmt.Printf("\nRemoving what the chart of Rancher leaves in the cluster, with the cleanup Job that Rancher publishes\n(%s).\nIt takes about 8 minutes.\n", cleanupURL)
	if err := kubernetes.CreateResources(kubeContext, manifest); err != nil {
		return err
	}
	jobErr := waitForJob(client, 25*time.Minute, 10*time.Second)
	if err := kubernetes.DeleteResources(kubeContext, manifest); err != nil {
		return err
	}
	if jobErr != nil {
		return jobErr
	}

	namespaces, err := deleteLeftNamespaces(client, 5*time.Minute, 5*time.Second)
	if err != nil {
		return err
	}
	roles, err := deleteLeftRBAC(client)
	if err != nil {
		return err
	}
	fmt.Printf("Rancher is removed, with what it had created: the cleanup Job, then %d namespace(s) and %d cluster role(s) "+
		"and binding(s) that the Job leaves.\n", namespaces, roles)

	return nil
}

// waitForJob returns when the cleanup Job is complete, and fails when the Job fails or the time is over.
func waitForJob(client k8s.Interface, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		job, err := client.BatchV1().Jobs(cleanupNamespace).Get(context.Background(), cleanupJob, metav1.GetOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to read the cleanup Job of Rancher: %w", err)
		}
		if err == nil {
			for _, condition := range job.Status.Conditions {
				if condition.Status != corev1.ConditionTrue {
					continue
				}
				switch condition.Type {
				case batchv1.JobComplete:
					return nil
				case batchv1.JobFailed:
					return fmt.Errorf("the cleanup Job of Rancher failed: %s. Part of what Rancher created may be left: "+
						"see https://github.com/rancher/rancher-cleanup", condition.Message)
				}
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the cleanup Job of Rancher did not end in %s. Part of what Rancher created may be left: "+
				"see https://github.com/rancher/rancher-cleanup", timeout)
		}
		time.Sleep(interval)
	}
}

// deleteLeftNamespaces deletes the namespaces of Rancher that the cleanup Job leaves, waits until they are gone and
// returns how many there were.
func deleteLeftNamespaces(client k8s.Interface, timeout, interval time.Duration) (int, error) {
	ctx := context.Background()
	left := func() ([]string, error) {
		namespaces, err := client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("failed to list the namespaces: %w", err)
		}
		var names []string
		for _, namespace := range namespaces.Items {
			if strings.HasPrefix(namespace.Name, leftNamespacePrefix) {
				names = append(names, namespace.Name)
			}
		}
		return names, nil
	}

	names, err := left()
	if err != nil {
		return 0, err
	}
	for _, name := range names {
		err := client.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return 0, fmt.Errorf("failed to delete the namespace %q: %w", name, err)
		}
	}

	deadline := time.Now().Add(timeout)
	for {
		still, err := left()
		if err != nil {
			return 0, err
		}
		if len(still) == 0 {
			return len(names), nil
		}
		if time.Now().After(deadline) {
			return 0, fmt.Errorf("after %s these namespaces of Rancher are still being deleted: %s", timeout, strings.Join(still, ", "))
		}
		time.Sleep(interval)
	}
}

// deleteLeftRBAC deletes the cluster roles and bindings that carry a label of Rancher or of its Cluster API, and
// returns how many there were. A role of anybody else has none of those labels.
func deleteLeftRBAC(client k8s.Interface) (int, error) {
	ctx, deleted := context.Background(), 0
	for _, label := range leftRBACLabels {
		selector := metav1.ListOptions{LabelSelector: label}

		bindings, err := client.RbacV1().ClusterRoleBindings().List(ctx, selector)
		if err != nil {
			return deleted, fmt.Errorf("failed to list the cluster role bindings: %w", err)
		}
		for _, binding := range bindings.Items {
			err := client.RbacV1().ClusterRoleBindings().Delete(ctx, binding.Name, metav1.DeleteOptions{})
			if err != nil && !api_errors.IsNotFound(err) {
				return deleted, fmt.Errorf("failed to delete the cluster role binding %q: %w", binding.Name, err)
			}
			deleted++
		}

		roles, err := client.RbacV1().ClusterRoles().List(ctx, selector)
		if err != nil {
			return deleted, fmt.Errorf("failed to list the cluster roles: %w", err)
		}
		for _, role := range roles.Items {
			err := client.RbacV1().ClusterRoles().Delete(ctx, role.Name, metav1.DeleteOptions{})
			if err != nil && !api_errors.IsNotFound(err) {
				return deleted, fmt.Errorf("failed to delete the cluster role %q: %w", role.Name, err)
			}
			deleted++
		}
	}

	return deleted, nil
}

func download(url string) (string, error) {
	client := &http.Client{Timeout: 60 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to download %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to download %s: %s", url, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", url, err)
	}

	return string(body), nil
}
