package kubescape

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func secret(namespace, name string, kind corev1.SecretType) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name}, Type: kind}
}

func secretNames(t *testing.T, client *fake.Clientset, namespace string) map[string]bool {
	t.Helper()
	list, err := client.CoreV1().Secrets(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	names := map[string]bool{}
	for _, item := range list.Items {
		names[item.Name] = true
	}
	return names
}

func TestDeleteKeptSecretDeletesOnlyTheOneOfTheChart(t *testing.T) {
	client := fake.NewSimpleClientset(
		secret("kubescape", keptSecretName, corev1.SecretTypeTLS),
		secret("kubescape", "something-else", corev1.SecretTypeTLS),
		secret("other", keptSecretName, corev1.SecretTypeTLS),
	)

	if err := deleteKeptSecret(client, "kubescape"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if left := secretNames(t, client, "kubescape"); left[keptSecretName] || !left["something-else"] {
		t.Errorf("Secrets left in the namespace: %v, want only something-else", left)
	}
	if left := secretNames(t, client, "other"); !left[keptSecretName] {
		t.Error("a Secret of another namespace was deleted")
	}
}

func TestDeleteKeptSecretKeepsASecretOfAnotherType(t *testing.T) {
	client := fake.NewSimpleClientset(secret("kubescape", keptSecretName, corev1.SecretTypeOpaque))

	if err := deleteKeptSecret(client, "kubescape"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if left := secretNames(t, client, "kubescape"); !left[keptSecretName] {
		t.Error("a Secret with the name of the chart but another type was deleted")
	}
}

func TestDeleteKeptSecretWithNothingToDelete(t *testing.T) {
	if err := deleteKeptSecret(fake.NewSimpleClientset(), "kubescape"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
