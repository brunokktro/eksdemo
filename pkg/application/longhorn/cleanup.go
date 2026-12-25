package longhorn

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// Longhorn creates the StorageClass "longhorn-static" when it starts. It is not in the chart, so the uninstall
// leaves it: a StorageClass of a driver that is no longer in the cluster.
const (
	staticStorageClass = "longhorn-static"
	provisioner        = "driver.longhorn.io"
)

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteStaticStorageClass(client)
}

// deleteStaticStorageClass deletes the StorageClass by its name and its provisioner, so that a StorageClass of
// somebody else with the same name stays.
func deleteStaticStorageClass(client k8s.Interface) error {
	ctx := context.Background()

	class, err := client.StorageV1().StorageClasses().Get(ctx, staticStorageClass, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read StorageClass %q: %w", staticStorageClass, err)
	}
	if class.Provisioner != provisioner {
		return nil
	}

	err = client.StorageV1().StorageClasses().Delete(ctx, staticStorageClass, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete StorageClass %q: %w", staticStorageClass, err)
	}
	fmt.Printf("Deleted StorageClass %q, which Longhorn creates and its chart does not remove\n", staticStorageClass)

	return nil
}
