package knative

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
)

func knativeServing() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("operator.knative.dev/v1beta1")
	u.SetKind("KnativeServing")
	u.SetName("knative-serving")
	u.SetNamespace(servingNamespace)

	return u
}

func clients(objects ...runtime.Object) (*dynamicfake.FakeDynamicClient, *fake.Clientset) {
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{knativeServingGVR: "KnativeServingList"}, objects...)
	client := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: servingNamespace}})

	return dynamicClient, client
}

// The order of the uninstall: the namespace is deleted only when the operator has removed the object. In the
// first version both were deleted at once, and the namespace took more than five minutes to go.
func TestRemoveServingDeletesTheNamespaceAfterTheObjectIsGone(t *testing.T) {
	dynamicClient, client := clients(knativeServing())

	go func() {
		time.Sleep(40 * time.Millisecond)
		if _, err := client.CoreV1().Namespaces().Get(context.Background(), servingNamespace, metav1.GetOptions{}); err != nil {
			t.Errorf("the namespace was deleted while the object was still there: %v", err)
		}
		_ = dynamicClient.Tracker().Delete(knativeServingGVR, servingNamespace, "knative-serving")
	}()

	if err := removeServing(dynamicClient, client, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := client.CoreV1().Namespaces().Get(context.Background(), servingNamespace, metav1.GetOptions{}); err == nil {
		t.Error("the namespace is still there")
	}
}

func setReady(t *testing.T, dynamicClient *dynamicfake.FakeDynamicClient, status string) {
	t.Helper()
	obj := knativeServing()
	_ = unstructured.SetNestedSlice(obj.Object, []interface{}{
		map[string]interface{}{"type": "InstallSucceeded", "status": "True"},
		map[string]interface{}{"type": "Ready", "status": status},
	}, "status", "conditions")
	if err := dynamicClient.Tracker().Update(knativeServingGVR, obj, servingNamespace); err != nil {
		t.Errorf("update: %v", err)
	}
}

// The install returns when the operator says Knative Serving is ready, and not before.
func TestWaitForServingReturnsWhenTheObjectIsReady(t *testing.T) {
	dynamicClient, _ := clients(knativeServing())
	setReady(t, dynamicClient, "False")

	go func() {
		time.Sleep(60 * time.Millisecond)
		setReady(t, dynamicClient, "True")
	}()

	start := time.Now()
	if err := waitForServing(dynamicClient, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 60*time.Millisecond {
		t.Errorf("returned after %s, before the object was ready", waited)
	}
}

// An object that never gets ready, or that is not there, ends the wait with what to look at.
func TestWaitForServingStopsWhenItIsNeverReady(t *testing.T) {
	for name, objects := range map[string][]runtime.Object{"not ready": {knativeServing()}, "no object": {}} {
		dynamicClient, _ := clients(objects...)

		err := waitForServing(dynamicClient, 60*time.Millisecond, 10*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), "is not ready") {
			t.Errorf("%s: got %v, want the error that says it is not ready", name, err)
		}
	}
}

func pod(name string, phase corev1.PodPhase) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: servingNamespace}, Status: corev1.PodStatus{Phase: phase}}
}

// The namespace is deleted only when the Pods have ended. Deleted with the activator still ending, it stayed in
// Terminating for minutes with nothing in it. A Pod of a Job that has completed is not waited for.
func TestRemoveServingDeletesTheNamespaceAfterThePodsHaveEnded(t *testing.T) {
	dynamicClient, client := clients()
	ctx := context.Background()
	for _, p := range []*corev1.Pod{pod("activator", corev1.PodRunning), pod("cleanup-serving", corev1.PodSucceeded)} {
		if _, err := client.CoreV1().Pods(servingNamespace).Create(ctx, p, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	go func() {
		time.Sleep(60 * time.Millisecond)
		if _, err := client.CoreV1().Namespaces().Get(ctx, servingNamespace, metav1.GetOptions{}); err != nil {
			t.Errorf("the namespace was deleted while a Pod was still running: %v", err)
		}
		_ = client.CoreV1().Pods(servingNamespace).Delete(ctx, "activator", metav1.DeleteOptions{})
	}()

	start := time.Now()
	if err := removeServing(dynamicClient, client, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 60*time.Millisecond || waited > time.Second {
		t.Errorf("returned after %s: want after the Pod ended, and without waiting for the completed one", waited)
	}
	if _, err := client.CoreV1().Namespaces().Get(ctx, servingNamespace, metav1.GetOptions{}); err == nil {
		t.Error("the namespace is still there")
	}
}

// Pods that do not end do not stop the uninstall: the namespace is deleted when the wait is over.
func TestRemoveServingGoesOnWhenAPodDoesNotEnd(t *testing.T) {
	dynamicClient, client := clients()
	ctx := context.Background()
	if _, err := client.CoreV1().Pods(servingNamespace).Create(ctx, pod("activator", corev1.PodRunning), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := removeServing(dynamicClient, client, 80*time.Millisecond, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := client.CoreV1().Namespaces().Get(ctx, servingNamespace, metav1.GetOptions{}); err == nil {
		t.Error("the namespace is still there")
	}
}

// An operator that does not finish is kept, and so is the namespace: the error says what to look at.
func TestRemoveServingStopsWhenTheOperatorDoesNotFinish(t *testing.T) {
	dynamicClient, client := clients(knativeServing())

	err := removeServing(dynamicClient, client, 60*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "has not removed Knative Serving") {
		t.Fatalf("got %v, want the error about the operator", err)
	}
	if _, err := client.CoreV1().Namespaces().Get(context.Background(), servingNamespace, metav1.GetOptions{}); err != nil {
		t.Errorf("the namespace was deleted with the object still there: %v", err)
	}
}

// With nothing left of a previous uninstall, there is nothing to wait for.
func TestRemoveServingWithNothingThere(t *testing.T) {
	dynamicClient, _ := clients()
	client := fake.NewSimpleClientset()

	if err := removeServing(dynamicClient, client, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
