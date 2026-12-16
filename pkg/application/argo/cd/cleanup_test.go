package cd

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func meta(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: "argocd"}
}

// The defect: after the uninstall the namespace still had the Redis Secret and three objects of the hook Job.
func TestDeleteHookLeftoversKeepsTheRest(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Secret{ObjectMeta: meta(redisSecret)},
		&corev1.Secret{ObjectMeta: meta("repo-credentials-of-the-user")},
		&corev1.ServiceAccount{ObjectMeta: meta(redisSecretInit)},
		&corev1.ServiceAccount{ObjectMeta: meta("default")},
		&rbacv1.Role{ObjectMeta: meta(redisSecretInit)},
		&rbacv1.RoleBinding{ObjectMeta: meta(redisSecretInit)},
	)

	if err := deleteHookLeftovers(client, "argocd"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctx, all := context.Background(), metav1.ListOptions{}
	secrets, _ := client.CoreV1().Secrets("argocd").List(ctx, all)
	if len(secrets.Items) != 1 || secrets.Items[0].Name != "repo-credentials-of-the-user" {
		t.Errorf("Secrets left: %d, want only the one of the user", len(secrets.Items))
	}
	accounts, _ := client.CoreV1().ServiceAccounts("argocd").List(ctx, all)
	if len(accounts.Items) != 1 || accounts.Items[0].Name != "default" {
		t.Errorf("service accounts left: %d, want only default", len(accounts.Items))
	}
	roles, _ := client.RbacV1().Roles("argocd").List(ctx, all)
	bindings, _ := client.RbacV1().RoleBindings("argocd").List(ctx, all)
	if len(roles.Items) != 0 || len(bindings.Items) != 0 {
		t.Errorf("%d Role(s) and %d RoleBinding(s) left, want none", len(roles.Items), len(bindings.Items))
	}

	// Again, with nothing left to delete: no error.
	if err := deleteHookLeftovers(client, "argocd"); err != nil {
		t.Errorf("second run: %v", err)
	}
}
