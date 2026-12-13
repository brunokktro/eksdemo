package emissary

import (
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func apiext(available int32) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: apiextNamespace, Name: apiextName},
		Status:     appsv1.DeploymentStatus{AvailableReplicas: available},
	}
}

// The defect this guards against: the chart was installed right after the CRDs, before the Deployment that serves
// their conversion webhook had a Pod, and the install failed with "no endpoints available for service".
func TestWaitForDeployment(t *testing.T) {
	if err := waitForDeployment(fake.NewSimpleClientset(apiext(1)), apiextNamespace, apiextName, time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("available Deployment: unexpected error: %v", err)
	}

	for name, client := range map[string]*fake.Clientset{
		"no Deployment":           fake.NewSimpleClientset(),
		"no replica available":    fake.NewSimpleClientset(apiext(0)),
		"Deployment of other app": fake.NewSimpleClientset(&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "other", Name: apiextName}, Status: appsv1.DeploymentStatus{AvailableReplicas: 1}}),
	} {
		err := waitForDeployment(client, apiextNamespace, apiextName, 50*time.Millisecond, 10*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), "is not available") {
			t.Errorf("%s: error = %v, want a timeout that names the Deployment", name, err)
		}
	}
}

// The Deployment becomes available while the wait runs: the wait must end without an error.
func TestWaitForDeploymentThatBecomesAvailable(t *testing.T) {
	client := fake.NewSimpleClientset(apiext(0))
	go func() {
		time.Sleep(40 * time.Millisecond)
		_, _ = client.AppsV1().Deployments(apiextNamespace).UpdateStatus(t.Context(), apiext(1), metav1.UpdateOptions{})
	}()

	if err := waitForDeployment(client, apiextNamespace, apiextName, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
