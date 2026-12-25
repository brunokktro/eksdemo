package certmanager

import (
	"context"
	"sort"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
)

func secret(namespace, name string, labels map[string]string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels}}
}

func TestDeleteOwnSecrets(t *testing.T) {
	const ns = "cert-manager"
	managedBy := func(who string) map[string]string { return map[string]string{"app.kubernetes.io/managed-by": who} }

	client := fake.NewSimpleClientset(
		// The two that the uninstall of 1.22.0 left, with the labels they had.
		secret(ns, "cert-manager-webhook-ca", managedBy("cert-manager-webhook")),
		secret(ns, "letsencrypt-prod", managedBy("cert-manager")),
		// What must stay.
		secret(ns, "of-helm", managedBy("Helm")),
		secret(ns, "no-label", nil),
		secret("kargo", "kargo-webhooks-server-cert", managedBy("cert-manager")), // another namespace
	)

	if err := deleteOwnSecrets(client, ns); err != nil {
		t.Fatal(err)
	}

	list, err := client.CoreV1().Secrets(metav1.NamespaceAll).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, s := range list.Items {
		left = append(left, s.Namespace+"/"+s.Name)
	}
	sort.Strings(left)

	want := []string{"cert-manager/no-label", "cert-manager/of-helm", "kargo/kargo-webhooks-server-cert"}
	if len(left) != len(want) {
		t.Fatalf("left %v, want %v", left, want)
	}
	for i := range want {
		if left[i] != want[i] {
			t.Errorf("left %v, want %v", left, want)
			break
		}
	}

	if err := deleteOwnSecrets(client, ns); err != nil {
		t.Errorf("second run: %v", err)
	}
}

func issuer(name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("cert-manager.io/v1")
	u.SetKind("ClusterIssuer")
	u.SetName(name)
	return u
}

// The ClusterIssuer of the install goes, another one stays, and a cluster with none is not an error.
func TestDeleteClusterIssuer(t *testing.T) {
	kinds := map[schema.GroupVersionResource]string{clusterIssuersGVR: "ClusterIssuerList"}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, issuer(issuerName), issuer("of-the-team"))

	if err := deleteClusterIssuer(client); err != nil {
		t.Fatal(err)
	}
	list, err := client.Resource(clusterIssuersGVR).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].GetName() != "of-the-team" {
		t.Errorf("left %d issuers, want only the one that this install did not create", len(list.Items))
	}

	if err := deleteClusterIssuer(client); err != nil {
		t.Errorf("second run, with no issuer of the install: %v", err)
	}
}
