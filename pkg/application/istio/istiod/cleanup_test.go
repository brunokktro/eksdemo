package istiod

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func configMap(namespace, name string, ofIstio bool) *corev1.ConfigMap {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	if ofIstio {
		cm.Labels = map[string]string{"istio.io/config": "true"}
	}
	return cm
}

// The defect, seen with istiod 1.32.2: after the uninstall, 17 namespaces still had the ConfigMap "istio-ca-crl".
func TestDeleteCAConfigMapsInEveryNamespace(t *testing.T) {
	client := fake.NewSimpleClientset(
		configMap("default", "istio-ca-crl", true),
		configMap("default", "istio-ca-root-cert", true),
		configMap("monitoring", "istio-ca-crl", true),
		// Same label, another name: not one of the two
		configMap("default", "mesh-settings", true),
		// Same name, no label: not written by istiod
		configMap("mine", "istio-ca-crl", false),
		configMap("default", "kube-root-ca.crt", false),
	)

	if err := deleteCAConfigMaps(client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	left, _ := client.CoreV1().ConfigMaps(metav1.NamespaceAll).List(context.Background(), metav1.ListOptions{})
	got := map[string]bool{}
	for _, cm := range left.Items {
		got[cm.Namespace+"/"+cm.Name] = true
	}
	want := []string{"default/mesh-settings", "mine/istio-ca-crl", "default/kube-root-ca.crt"}
	if len(got) != len(want) {
		t.Errorf("ConfigMaps left: %v, want %v", got, want)
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("%s was deleted", w)
		}
	}

	// Again, with nothing left to delete: no error.
	if err := deleteCAConfigMaps(client); err != nil {
		t.Errorf("second run: %v", err)
	}
}
