package karpenter

import (
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func runningController(namespace string, available int32) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "karpenter", Namespace: namespace, Labels: map[string]string{"app.kubernetes.io/name": "karpenter"}},
		Status:     appsv1.DeploymentStatus{AvailableReplicas: available},
	}
}

func TestRequireController(t *testing.T) {
	const whose = "the GPU nodes of the job are"

	// Running, in the namespace of eksdemo and in another one.
	for _, namespace := range []string{"karpenter", "kube-system"} {
		if err := RequireController(fake.NewSimpleClientset(runningController(namespace, 1)), "demo", whose); err != nil {
			t.Errorf("Karpenter running in %s was not found: %v", namespace, err)
		}
	}

	// Not installed, which is also what an uninstall leaves: the definitions stay and the controller goes.
	err := RequireController(fake.NewSimpleClientset(), "demo", whose)
	if err == nil {
		t.Fatal("a cluster with no Karpenter controller was accepted")
	}
	for _, want := range []string{whose, "is not installed", "eksdemo install karpenter -c demo"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q: %v", want, err)
		}
	}

	// Installed and not ready.
	err = RequireController(fake.NewSimpleClientset(runningController("karpenter", 0)), "demo", whose)
	if err == nil || !strings.Contains(err.Error(), "has no Pod ready") || !strings.Contains(err.Error(), "kubectl -n karpenter get pods") {
		t.Errorf("a Karpenter with no Pod ready: %v", err)
	}

	// Another Deployment is not Karpenter.
	other := runningController("karpenter", 1)
	other.Labels = map[string]string{"app.kubernetes.io/name": "something-else"}
	if err := RequireController(fake.NewSimpleClientset(other), "demo", whose); err == nil {
		t.Error("a Deployment that is not Karpenter was taken for it")
	}
}
