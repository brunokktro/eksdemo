package tofu_controller

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func secret(name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("v1")
	u.SetKind("Secret")
	u.SetNamespace("flux-system")
	u.SetName(name)
	return u
}

// Only the certificate Secret of the runners goes: the other Secrets of the namespace belong to Flux or to the user.
func TestDeleteRunnerTLSKeepsTheOtherSecrets(t *testing.T) {
	client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(),
		secret("terraform-runner.tls-1765720000"), secret("flux-system"), secret("tfstate-default-mine"))

	if err := deleteRunnerTLS(client, "flux-system"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	list, _ := client.Resource(secretsGVR).Namespace("flux-system").List(context.Background(), metav1.ListOptions{})
	var names []string
	for _, s := range list.Items {
		names = append(names, s.GetName())
	}
	if len(names) != 2 {
		t.Errorf("Secrets left: %v, want flux-system and tfstate-default-mine", names)
	}
	for _, n := range names {
		if n == "terraform-runner.tls-1765720000" {
			t.Error("the runner certificate Secret is still there")
		}
	}
}
