package kargo

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const ns = "kargo"

func serviceAccount(name string, inDeletion bool, labels map[string]string, finalizers ...string) *corev1.ServiceAccount {
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, Labels: labels, Finalizers: finalizers}}
	if inDeletion {
		now := metav1.NewTime(time.Now())
		sa.DeletionTimestamp = &now
	}
	return sa
}

func TestRemoveLeftovers(t *testing.T) {
	ofKargo := map[string]string{"app.kubernetes.io/instance": "kargo"}

	client := fake.NewSimpleClientset(
		// What the uninstall of 1.12.10 left.
		serviceAccount("kargo-controller", true, ofKargo, finalizer),
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: webhookSecret, Namespace: ns, Annotations: map[string]string{certificateNameAt: webhookCert}},
			Type:       corev1.SecretTypeTLS,
		},
		// What must stay.
		serviceAccount("kargo-api", false, ofKargo, finalizer),                             // not in deletion
		serviceAccount("with-two", true, ofKargo, "example.com/other", finalizer),          // keeps the other finalizer
		serviceAccount("of-somebody-else", true, map[string]string{"app": "x"}, finalizer), // not of the release
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "another", Namespace: ns}},
	)

	if err := removeLeftovers(client, ns); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	finalizersOf := func(name string) []string {
		t.Helper()
		sa, err := client.CoreV1().ServiceAccounts(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			t.Fatalf("ServiceAccount %s: %v", name, err)
		}
		return sa.Finalizers
	}

	if got := finalizersOf("kargo-controller"); len(got) != 0 {
		t.Errorf("kargo-controller still has finalizers %v", got)
	}
	if got := finalizersOf("kargo-api"); len(got) != 1 {
		t.Errorf("a service account that is not in deletion was changed: %v", got)
	}
	if got := finalizersOf("with-two"); len(got) != 1 || got[0] != "example.com/other" {
		t.Errorf("the finalizer of somebody else must stay, got %v", got)
	}
	if got := finalizersOf("of-somebody-else"); len(got) != 1 {
		t.Errorf("a service account that is not of the release was changed: %v", got)
	}

	if _, err := client.CoreV1().Secrets(ns).Get(ctx, webhookSecret, metav1.GetOptions{}); !api_errors.IsNotFound(err) {
		t.Errorf("the Secret of the webhooks is still there (err: %v)", err)
	}
	if _, err := client.CoreV1().Secrets(ns).Get(ctx, "another", metav1.GetOptions{}); err != nil {
		t.Errorf("another Secret was deleted: %v", err)
	}

	// Run again on a namespace with nothing left: no error.
	if err := removeLeftovers(client, ns); err != nil {
		t.Errorf("second run: %v", err)
	}
	if err := removeLeftovers(fake.NewSimpleClientset(), ns); err != nil {
		t.Errorf("empty namespace: %v", err)
	}
}

// A Secret with the same name that cert-manager did not write for the Certificate of Kargo stays.
func TestWebhookSecretOfSomebodyElseStays(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: webhookSecret, Namespace: ns}},
	)

	if err := removeLeftovers(client, ns); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CoreV1().Secrets(ns).Get(context.Background(), webhookSecret, metav1.GetOptions{}); err != nil {
		t.Errorf("a Secret with no Certificate of Kargo was deleted: %v", err)
	}
}
