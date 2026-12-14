package tofu_controller

import (
	"context"
	"fmt"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var secretsGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

// The controller writes the TLS certificate of its runners into a Secret at run time, outside the chart, so Helm
// does not remove it.
const runnerTLSPrefix = "terraform-runner.tls"

type Options struct {
	application.ApplicationOptions
}

func (o *Options) PreDependencies(action application.Action) error {
	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}
	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}
	return deleteRunnerTLS(client, o.Namespace)
}

func deleteRunnerTLS(client dynamic.Interface, namespace string) error {
	secrets := client.Resource(secretsGVR).Namespace(namespace)
	list, err := secrets.List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list Secrets in %q: %w", namespace, err)
	}
	for _, s := range list.Items {
		if !strings.HasPrefix(s.GetName(), runnerTLSPrefix) {
			continue
		}
		if err := secrets.Delete(context.Background(), s.GetName(), metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete Secret %q: %w", s.GetName(), err)
		}
	}
	return nil
}
