package kubecost

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

const defaultClassAnnotation = "storageclass.kubernetes.io/is-default-class"

// RequireDefaultStorageClass stops the install on a cluster with no default StorageClass. Kubecost 3 keeps its data
// on volumes that ask for the default one. Without it the install ends with no error, the volumes stay Pending and
// so do the Pods: seen on 2026-12-25 on a cluster with node groups, which has the StorageClass "gp2" of the old
// in-tree driver, not marked as default and with nothing to provision it. EKS Auto Mode has a default one.
func RequireDefaultStorageClass(o *application.ApplicationOptions) error {
	if o.DryRun {
		return nil
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return requireDefaultStorageClass(client, o.ClusterName)
}

func requireDefaultStorageClass(client k8s.Interface, cluster string) error {
	classes, err := client.StorageV1().StorageClasses().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list the StorageClasses: %w", err)
	}
	for _, class := range classes.Items {
		if class.Annotations[defaultClassAnnotation] == "true" {
			return nil
		}
	}

	return fmt.Errorf("the cluster has no default StorageClass, and Kubecost keeps its data on volumes. "+
		"Install one with: eksdemo install storage-ebs-csi -c %s", cluster)
}
