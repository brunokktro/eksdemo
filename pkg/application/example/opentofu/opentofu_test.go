package opentofu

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

const namespace = "flux-system"

func state() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("v1")
	u.SetKind("Secret")
	u.SetNamespace(namespace)
	u.SetName(stateSecretName)
	return u
}

func terraform() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("infra.contrib.fluxcd.io/v1alpha2")
	u.SetKind("Terraform")
	u.SetNamespace(namespace)
	u.SetName(objectName)
	u.SetFinalizers([]string{"finalizers.tf.contrib.fluxcd.io"})
	return u
}

// A client whose Terraform object, once deleted, stays for a while: the time tofu-controller needs to destroy.
// With destroys == false it never goes away, like a destroy that fails.
func fakeClient(destroys bool, objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{terraformsGVR: "TerraformList", secretsGVR: "SecretList"}, objects...)

	client.PrependReactor("delete", "terraforms", func(k8stesting.Action) (bool, runtime.Object, error) {
		obj, err := client.Tracker().Get(terraformsGVR, namespace, objectName)
		if err != nil {
			return false, nil, nil // not there: the default reaction answers NotFound
		}
		u := obj.(*unstructured.Unstructured)
		now := metav1.Now()
		u.SetDeletionTimestamp(&now)
		if destroys {
			go func() {
				time.Sleep(40 * time.Millisecond)
				_ = client.Tracker().Delete(terraformsGVR, namespace, objectName)
			}()
		}
		return true, nil, client.Tracker().Update(terraformsGVR, u, namespace)
	})

	return client
}

// The defect this guards against: the uninstall removed the GitRepository together with the Terraform object, the
// controller could not run the destroy without the module, and the bucket stayed in the account.
func TestDestroyFirstWaitsForTheController(t *testing.T) {
	client := fakeClient(true, terraform(), state())

	start := time.Now()
	if err := destroyFirst(client, namespace, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 40*time.Millisecond {
		t.Errorf("returned after %s, before the object was gone", waited)
	}

	list, err := client.Resource(terraformsGVR).Namespace(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil || len(list.Items) != 0 {
		t.Errorf("Terraform objects left: %d (error %v), want none", len(list.Items), err)
	}
	if _, err := client.Tracker().Get(secretsGVR, namespace, stateSecretName); err == nil {
		t.Error("the state Secret is still there after the destroy")
	}
}

func TestDestroyFirstStopsWhenTheDestroyDoesNotEnd(t *testing.T) {
	client := fakeClient(false, terraform(), state())

	err := destroyFirst(client, namespace, 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still exists") {
		t.Fatalf("error = %v, want one that says the object still exists", err)
	}
	if _, err := client.Tracker().Get(secretsGVR, namespace, stateSecretName); err != nil {
		t.Errorf("the state Secret was deleted while the resources still exist: %v", err)
	}
}

func TestDestroyFirstWithNothingToDestroy(t *testing.T) {
	if err := destroyFirst(fakeClient(true), namespace, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error with no Terraform object: %v", err)
	}
}
