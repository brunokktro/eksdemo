package kube_prometheus

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"
)

// AdmissionSecret is the certificate of the admission webhook of the Prometheus operator. A Job that runs as a
// Helm hook creates it, and Helm does not remove what a hook created. The name comes from the
// "fullnameOverride: prometheus" of both applications.
const AdmissionSecret = "prometheus-admission"

// StatusCleanupFinalizer is the finalizer that the Prometheus operator puts on the objects it runs. The uninstall of
// the chart deletes those objects and the operator at the same time. When the operator is gone first, nothing
// removes the finalizer: the objects stay in "Terminating" and their Pods keep running.
const StatusCleanupFinalizer = "monitoring.coreos.com/status-cleanup"

var operatorObjects = []schema.GroupVersionResource{
	{Group: "monitoring.coreos.com", Version: "v1", Resource: "prometheuses"},
	{Group: "monitoring.coreos.com", Version: "v1", Resource: "alertmanagers"},
	{Group: "monitoring.coreos.com", Version: "v1", Resource: "thanosrulers"},
	{Group: "monitoring.coreos.com", Version: "v1alpha1", Resource: "prometheusagents"},
}

// Cleanup is the step that runs after the uninstall of a kube-prometheus-stack chart.
func Cleanup(options application.Options) error {
	kubeContext, namespace := options.Common().KubeContext(), options.Common().Namespace

	dynamicClient, err := kubernetes.DynamicClient(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}
	if err := releaseDeletedObjects(dynamicClient, namespace); err != nil {
		return err
	}

	client, err := kubernetes.Client(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteAdmissionSecret(client, namespace)
}

// releaseDeletedObjects removes the finalizer of the operator from the objects of the namespace that are already
// being deleted. An object that is not being deleted is not touched: it belongs to something else.
func releaseDeletedObjects(client dynamic.Interface, namespace string) error {
	ctx := context.Background()

	for _, gvr := range operatorObjects {
		list, err := client.Resource(gvr).Namespace(namespace).List(ctx, metav1.ListOptions{})
		if api_errors.IsNotFound(err) {
			continue // the cluster does not have this kind
		}
		if err != nil {
			return fmt.Errorf("failed to list %s in namespace %q: %w", gvr.Resource, namespace, err)
		}

		for i := range list.Items {
			item := &list.Items[i]
			if item.GetDeletionTimestamp() == nil {
				continue
			}

			kept, found := []string{}, false
			for _, f := range item.GetFinalizers() {
				if f == StatusCleanupFinalizer {
					found = true
					continue
				}
				kept = append(kept, f)
			}
			if !found {
				continue
			}

			item.SetFinalizers(kept)
			_, err := client.Resource(gvr).Namespace(namespace).Update(ctx, item, metav1.UpdateOptions{})
			if err != nil && !api_errors.IsNotFound(err) {
				return fmt.Errorf("failed to release %s %q in namespace %q: %w", item.GetKind(), item.GetName(), namespace, err)
			}
			if err == nil {
				fmt.Printf("Released the %s %q, which the operator left in Terminating\n", item.GetKind(), item.GetName())
			}
		}
	}

	return nil
}

func deleteAdmissionSecret(client k8s.Interface, namespace string) error {
	err := client.CoreV1().Secrets(namespace).Delete(context.Background(), AdmissionSecret, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", AdmissionSecret, namespace, err)
	}
	return nil
}
