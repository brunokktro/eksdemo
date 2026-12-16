package cd

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The chart creates the password of its Redis with a Job that runs as a Helm hook. Helm does not remove what a
// hook created: the Secret with the password, and the service account, Role and RoleBinding of the Job.
const (
	redisSecret     = "argocd-redis"
	redisSecretInit = "argocd-redis-secret-init"
)

func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteHookLeftovers(client, options.Common().Namespace)
}

func deleteHookLeftovers(client k8s.Interface, namespace string) error {
	ctx, opts := context.Background(), metav1.DeleteOptions{}

	deletes := []struct {
		kind string
		name string
		do   func() error
	}{
		{"Secret", redisSecret, func() error { return client.CoreV1().Secrets(namespace).Delete(ctx, redisSecret, opts) }},
		{"RoleBinding", redisSecretInit, func() error { return client.RbacV1().RoleBindings(namespace).Delete(ctx, redisSecretInit, opts) }},
		{"Role", redisSecretInit, func() error { return client.RbacV1().Roles(namespace).Delete(ctx, redisSecretInit, opts) }},
		{"ServiceAccount", redisSecretInit, func() error { return client.CoreV1().ServiceAccounts(namespace).Delete(ctx, redisSecretInit, opts) }},
	}

	for _, d := range deletes {
		if err := d.do(); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete %s %q in namespace %q: %w", d.kind, d.name, namespace, err)
		}
	}
	return nil
}
