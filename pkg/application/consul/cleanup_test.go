package consul

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func secret(name string, labels map[string]string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "consul", Labels: labels}}
}

func volume(name string, labels map[string]string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "consul", Labels: labels}}
}

// The defect: a second install in the namespace found the ACL token of the first, skipped the bootstrap, and the
// acl-init Job never ended.
func TestDeleteLeftoversRemovesTheTokensAndTheServerVolumes(t *testing.T) {
	servers := map[string]string{"app": "consul", "component": "server", "release": "consul"}
	client := fake.NewSimpleClientset(
		secret("consul-consul-bootstrap-acl-token", map[string]string{"managed-by": "consul-k8s"}),
		secret("consul-consul-connect-inject-operator-read-acl-token", map[string]string{"managed-by": "consul-k8s"}),
		secret("something-of-the-user", nil),
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: tlsInitAccount, Namespace: "consul"}},
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: "consul"}},
		volume("data-consul-consul-consul-server-0", servers),
		volume("data-of-the-user", map[string]string{"app": "mine"}),
	)

	if err := deleteLeftovers(client, "consul"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctx, all := context.Background(), metav1.ListOptions{}
	secrets, _ := client.CoreV1().Secrets("consul").List(ctx, all)
	if len(secrets.Items) != 1 || secrets.Items[0].Name != "something-of-the-user" {
		t.Errorf("Secrets left: %d, want only the one of the user", len(secrets.Items))
	}
	accounts, _ := client.CoreV1().ServiceAccounts("consul").List(ctx, all)
	if len(accounts.Items) != 1 || accounts.Items[0].Name != "default" {
		t.Errorf("service accounts left: %d, want only default", len(accounts.Items))
	}
	volumes, _ := client.CoreV1().PersistentVolumeClaims("consul").List(ctx, all)
	if len(volumes.Items) != 1 || volumes.Items[0].Name != "data-of-the-user" {
		t.Errorf("volumes left: %d, want only the one of the user", len(volumes.Items))
	}

	if err := deleteLeftovers(client, "consul"); err != nil {
		t.Errorf("second run, with nothing left: %v", err)
	}
}
