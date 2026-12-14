package kyverno

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

func webhook(name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("admissionregistration.k8s.io/v1")
	u.SetKind("ValidatingWebhookConfiguration")
	u.SetName(name)
	return u
}

func names(t *testing.T, client *dynamicfake.FakeDynamicClient) []string {
	t.Helper()
	list, err := client.Resource(validatingWebhooksGVR).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var out []string
	for _, item := range list.Items {
		out = append(out, item.GetName())
	}
	return out
}

// The defect this guards against: after the uninstall of Kyverno, two webhook configurations of its cleanup
// controller stayed in the cluster. The controller writes them again while it shuts down, which is why one
// delete is not enough: the test writes one back after the first delete.
func TestDeleteLeftoverWebhooks(t *testing.T) {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{validatingWebhooksGVR: "ValidatingWebhookConfigurationList"},
		webhook(leftoverWebhooks[0]), webhook(leftoverWebhooks[1]), webhook("another-product"))

	var deletes int32
	client.PrependReactor("delete", "validatingwebhookconfigurations", func(k8stesting.Action) (bool, runtime.Object, error) {
		if atomic.AddInt32(&deletes, 1) == 2 {
			go func() {
				time.Sleep(5 * time.Millisecond)
				_ = client.Tracker().Add(webhook(leftoverWebhooks[0]))
			}()
		}
		return false, nil, nil
	})

	if err := deleteLeftoverWebhooks(client, 4, 20*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	left := names(t, client)
	if len(left) != 1 || left[0] != "another-product" {
		t.Errorf("webhook configurations left = %v, want only the one of another product", left)
	}
}

func TestDeleteLeftoverWebhooksWithNothingLeft(t *testing.T) {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{validatingWebhooksGVR: "ValidatingWebhookConfigurationList"})

	if err := deleteLeftoverWebhooks(client, 2, time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
