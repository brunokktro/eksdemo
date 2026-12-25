package kubecost

import (
	"strings"
	"testing"

	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func class(name string, isDefault bool) *storagev1.StorageClass {
	c := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: name}}
	if isDefault {
		c.Annotations = map[string]string{defaultClassAnnotation: "true"}
	}
	return c
}

// The cluster of the defect: the StorageClass "gp2" is there, and it is not the default one.
func TestRequireDefaultStorageClassStopsWithNoDefault(t *testing.T) {
	err := requireDefaultStorageClass(fake.NewSimpleClientset(class("gp2", false)), "demo")
	if err == nil || !strings.Contains(err.Error(), "eksdemo install storage-ebs-csi -c demo") {
		t.Fatalf("got %v, want the command that installs a default StorageClass", err)
	}
}

func TestRequireDefaultStorageClassPassesWithADefault(t *testing.T) {
	if err := requireDefaultStorageClass(fake.NewSimpleClientset(class("gp2", false), class("gp3", true)), "demo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
