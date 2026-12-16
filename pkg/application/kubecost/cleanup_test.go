package kubecost

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func volume(name, release string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "kubecost", Labels: map[string]string{"app.kubernetes.io/instance": release},
	}}
}

func TestDeleteVolumesOnlyOfTheRelease(t *testing.T) {
	client := fake.NewSimpleClientset(
		volume("aggregator-db-storage-kubecost-vendor-aggregator-0", "kubecost-vendor"),
		volume("kubecost-vendor-local-store", "kubecost-vendor"),
		volume("kubecost-eks-local-store", "kubecost-eks"),
		volume("data-of-the-user", "mine"),
	)

	if err := deleteVolumes(client, "kubecost", "kubecost-vendor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	left, _ := client.CoreV1().PersistentVolumeClaims("kubecost").List(context.Background(), metav1.ListOptions{})
	if len(left.Items) != 2 {
		t.Fatalf("volumes left: %d, want the 2 that do not belong to kubecost-vendor", len(left.Items))
	}
	for _, v := range left.Items {
		if v.Name == "kubecost-vendor-local-store" || v.Name == "aggregator-db-storage-kubecost-vendor-aggregator-0" {
			t.Errorf("the volume %q of the release is still there", v.Name)
		}
	}

	if err := deleteVolumes(client, "kubecost", "kubecost-vendor"); err != nil {
		t.Errorf("second run, with nothing left: %v", err)
	}
}
