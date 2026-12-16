package k8sgpt

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

func instance(namespace, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("core.k8sgpt.ai/v1alpha1")
	u.SetKind("K8sGPT")
	u.SetNamespace(namespace)
	u.SetName(name)
	u.SetFinalizers([]string{"k8sgpt.ai/finalizer"})
	return u
}

// A client whose K8sGPT object, once deleted, stays for a while: the time the operator needs to remove the
// workload and the finalizer. With removes == false it never goes away, as when the operator is not running.
func fakeClient(removes bool, objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{k8sgptsGVR: "K8sGPTList"}, objects...)

	client.PrependReactor("delete", "k8sgpts", func(action k8stesting.Action) (bool, runtime.Object, error) {
		a := action.(k8stesting.DeleteAction)
		if removes {
			go func() {
				time.Sleep(40 * time.Millisecond)
				_ = client.Tracker().Delete(k8sgptsGVR, a.GetNamespace(), a.GetName())
			}()
		}
		return true, nil, nil
	})
	return client
}

func left(t *testing.T, client *dynamicfake.FakeDynamicClient, namespace string) int {
	list, err := client.Resource(k8sgptsGVR).Namespace(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	return len(list.Items)
}

// Without this, the chart was removed first and the object stayed for ever with its finalizer.
func TestDeleteInstancesWaitsForTheOperator(t *testing.T) {
	client := fakeClient(true, instance("k8sgpt", "k8sgpt-bedrock"), instance("other", "theirs"))

	start := time.Now()
	if err := deleteInstances(client, "k8sgpt", 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 40*time.Millisecond {
		t.Errorf("returned after %s, before the object was gone", waited)
	}
	if n := left(t, client, "k8sgpt"); n != 0 {
		t.Errorf("%d object(s) left in the namespace of the application, want none", n)
	}
	if n := left(t, client, "other"); n != 1 {
		t.Errorf("%d object(s) left in another namespace, want the one that was there", n)
	}
}

func TestDeleteInstancesStopsWhenTheObjectStays(t *testing.T) {
	client := fakeClient(false, instance("k8sgpt", "k8sgpt-bedrock"))

	err := deleteInstances(client, "k8sgpt", 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still being deleted") {
		t.Fatalf("error = %v, want one that says the objects are still being deleted", err)
	}
}

func TestDeleteInstancesWithNothingToDelete(t *testing.T) {
	if err := deleteInstances(fakeClient(true), "k8sgpt", time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error with no object: %v", err)
	}
}

// The defect this guards against: the IAM role trusted a service account named "k8sgpt", the operator created
// "k8sgpt-k8sgpt", and every call to Amazon Bedrock failed to get credentials.
func TestWorkloadServiceAccountFollowsTheNamespace(t *testing.T) {
	if got := workloadServiceAccount("k8sgpt"); got != "k8sgpt-k8sgpt" {
		t.Errorf("service account = %q, want k8sgpt-k8sgpt", got)
	}
	if got := workloadServiceAccount("team-a"); got != "k8sgpt-team-a" {
		t.Errorf("service account = %q, want k8sgpt-team-a", got)
	}
	if app := NewApp(); app.Options.Common().ServiceAccount != "k8sgpt-k8sgpt" {
		t.Errorf("default service account = %q, want k8sgpt-k8sgpt", app.Options.Common().ServiceAccount)
	}
}

// Operator 0.2.29 panics on a K8sGPT object that has extraOptions and no backstage block.
func TestInstanceTemplateSetsBackstage(t *testing.T) {
	if !strings.Contains(instanceTemplate, "backstage:\n      enabled: false") {
		t.Fatal("the K8sGPT object must set extraOptions.backstage, or the operator panics and creates no Result")
	}
}
