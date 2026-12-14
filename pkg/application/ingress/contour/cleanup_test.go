package contour

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func secret(name string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "projectcontour"}}
}

// The defect: after the uninstall, contourcert and envoycert were still in the namespace.
func TestDeleteCertgenSecretsKeepsTheOthers(t *testing.T) {
	client := fake.NewSimpleClientset(secret("contourcert"), secret("envoycert"), secret("my-site-tls"))

	if err := deleteCertgenSecrets(client, "projectcontour"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	list, _ := client.CoreV1().Secrets("projectcontour").List(context.Background(), metav1.ListOptions{})
	if len(list.Items) != 1 || list.Items[0].Name != "my-site-tls" {
		t.Errorf("Secrets left: %d, want only my-site-tls", len(list.Items))
	}
	// Again, with nothing left to delete: no error.
	if err := deleteCertgenSecrets(client, "projectcontour"); err != nil {
		t.Errorf("second run: %v", err)
	}
}
