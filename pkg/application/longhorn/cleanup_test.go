package longhorn

import (
	"context"
	"testing"

	storagev1 "k8s.io/api/storage/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func storageClass(name, provisionerName string) *storagev1.StorageClass {
	return &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: name}, Provisioner: provisionerName}
}

func exists(t *testing.T, client *fake.Clientset, name string) bool {
	t.Helper()
	_, err := client.StorageV1().StorageClasses().Get(context.Background(), name, metav1.GetOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		t.Fatalf("get %s: %v", name, err)
	}
	return err == nil
}

func TestDeleteStaticStorageClassDeletesOnlyTheOneOfLonghorn(t *testing.T) {
	client := fake.NewSimpleClientset(storageClass(staticStorageClass, provisioner), storageClass("gp3", "ebs.csi.aws.com"))

	if err := deleteStaticStorageClass(client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exists(t, client, staticStorageClass) {
		t.Error("longhorn-static is still there")
	}
	if !exists(t, client, "gp3") {
		t.Error("the StorageClass of another driver was deleted")
	}
}

func TestDeleteStaticStorageClassKeepsOneOfAnotherDriver(t *testing.T) {
	client := fake.NewSimpleClientset(storageClass(staticStorageClass, "ebs.csi.aws.com"))

	if err := deleteStaticStorageClass(client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !exists(t, client, staticStorageClass) {
		t.Error("a StorageClass with the name of Longhorn but another provisioner was deleted")
	}
}

func TestDeleteStaticStorageClassWithNothingToDelete(t *testing.T) {
	if err := deleteStaticStorageClass(fake.NewSimpleClientset()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
