package adot

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func meta(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: "adot-system"}
}

// The defect: after the uninstall the namespace still had the webhook certificate and the collector service account.
func TestDeleteLeftoversKeepsTheRest(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Secret{ObjectMeta: meta(webhookCertSecret)},
		&corev1.Secret{ObjectMeta: meta("a-secret-of-the-user")},
		&corev1.ServiceAccount{ObjectMeta: meta("adot-collector")},
		&corev1.ServiceAccount{ObjectMeta: meta("default")},
	)

	if err := deleteLeftovers(client, "adot-system", "adot-collector"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctx, all := context.Background(), metav1.ListOptions{}
	secrets, _ := client.CoreV1().Secrets("adot-system").List(ctx, all)
	if len(secrets.Items) != 1 || secrets.Items[0].Name != "a-secret-of-the-user" {
		t.Errorf("Secrets left: %d, want only the one of the user", len(secrets.Items))
	}
	accounts, _ := client.CoreV1().ServiceAccounts("adot-system").List(ctx, all)
	if len(accounts.Items) != 1 || accounts.Items[0].Name != "default" {
		t.Errorf("service accounts left: %d, want only default", len(accounts.Items))
	}

	// Again, with nothing left to delete: no error.
	if err := deleteLeftovers(client, "adot-system", "adot-collector"); err != nil {
		t.Errorf("second run: %v", err)
	}
}
