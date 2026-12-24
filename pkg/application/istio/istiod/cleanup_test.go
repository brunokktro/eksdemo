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

// The defect, seen with the four charts of ambient mode 1.32.2: after the uninstall the namespace of Istio still
// had the Secret "istio-ca-secret" and three ConfigMaps of leader elections.
func TestDeleteControlPlaneStateOnlyInTheNamespaceOfIstio(t *testing.T) {
	election := map[string]string{"control-plane.alpha.kubernetes.io/leader": "{}"}
	client := fake.NewSimpleClientset(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "istio-ca-secret", Namespace: "istio-system"}, Type: "istio.io/ca-root"},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "istio-leader", Namespace: "istio-system", Annotations: election}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "istio-ip-autoallocate", Namespace: "istio-system", Annotations: election}},
		// Same prefix, not a leader election: stays
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "istio-notes", Namespace: "istio-system"}},
		// A leader election of something else: stays
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "my-controller", Namespace: "istio-system", Annotations: election}},
		// Another namespace: stays
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "istio-leader", Namespace: "other", Annotations: election}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "istio-ca-secret", Namespace: "other"}, Type: "istio.io/ca-root"},
	)

	if err := deleteControlPlaneState(client, "istio-system"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := map[string]bool{}
	cms, _ := client.CoreV1().ConfigMaps(metav1.NamespaceAll).List(context.Background(), metav1.ListOptions{})
	for _, cm := range cms.Items {
		got["cm/"+cm.Namespace+"/"+cm.Name] = true
	}
	secrets, _ := client.CoreV1().Secrets(metav1.NamespaceAll).List(context.Background(), metav1.ListOptions{})
	for _, s := range secrets.Items {
		got["secret/"+s.Namespace+"/"+s.Name] = true
	}

	want := []string{"cm/istio-system/istio-notes", "cm/istio-system/my-controller", "cm/other/istio-leader", "secret/other/istio-ca-secret"}
	if len(got) != len(want) {
		t.Fatalf("left: got %v, want %v", got, want)
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("%s was deleted and is not of istiod in its namespace", name)
		}
	}
}

// A Secret with the name of the one of istiod and another type is not its certificate authority, and stays.
func TestDeleteControlPlaneStateKeepsASecretOfAnotherType(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "istio-ca-secret", Namespace: "istio-system"}, Type: corev1.SecretTypeOpaque},
	)
	if err := deleteControlPlaneState(client, "istio-system"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := client.CoreV1().Secrets("istio-system").Get(context.Background(), "istio-ca-secret", metav1.GetOptions{}); err != nil {
		t.Fatalf("the Secret of another type was deleted: %v", err)
	}
}
