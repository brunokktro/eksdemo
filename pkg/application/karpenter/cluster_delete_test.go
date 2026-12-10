package karpenter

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

func object(gvr schema.GroupVersionResource, kind, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(gvr.Group + "/" + gvr.Version)
	u.SetKind(kind)
	u.SetName(name)
	return u
}

func fakeClient(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	lists := map[schema.GroupVersionResource]string{
		nodePoolsGVR:      "NodePoolList",
		nodeClaimsGVR:     "NodeClaimList",
		ec2NodeClassesGVR: "EC2NodeClassList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objects...)
}

// The defect this guards against: the cleanup used v1beta1, which Karpenter 1.1 and later do not serve,
// so it found nothing, deleted nothing, and the cluster was deleted with Karpenter nodes still running.
func TestResourcesAreV1(t *testing.T) {
	for _, gvr := range []schema.GroupVersionResource{nodePoolsGVR, nodeClaimsGVR, ec2NodeClassesGVR} {
		if gvr.Version != "v1" {
			t.Errorf("%s uses version %q, Karpenter 1.x only serves v1", gvr.Resource, gvr.Version)
		}
	}
}

func TestDeleteCustomResourcesDeletesEverything(t *testing.T) {
	client := fakeClient(
		object(nodePoolsGVR, "NodePool", "default"),
		object(nodeClaimsGVR, "NodeClaim", "default-abcde"),
		object(ec2NodeClassesGVR, "EC2NodeClass", "default"),
	)
	// Karpenter removes the NodeClaims of a deleted NodePool. Simulate it.
	client.PrependReactor("delete", "nodepools", func(k8stesting.Action) (bool, runtime.Object, error) {
		_ = client.Tracker().Delete(nodeClaimsGVR, "", "default-abcde")
		return false, nil, nil
	})

	if err := deleteCustomResources(client, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, gvr := range []schema.GroupVersionResource{nodePoolsGVR, nodeClaimsGVR, ec2NodeClassesGVR} {
		list, err := client.Resource(gvr).List(context.Background(), metav1.ListOptions{})
		if err != nil {
			t.Fatalf("list %s: %v", gvr.Resource, err)
		}
		if len(list.Items) != 0 {
			t.Errorf("%d %s left, want none", len(list.Items), gvr.Resource)
		}
	}
}

func TestDeleteCustomResourcesFailsWhenNodesStay(t *testing.T) {
	client := fakeClient(
		object(nodePoolsGVR, "NodePool", "default"),
		object(nodeClaimsGVR, "NodeClaim", "stuck"),
	)

	err := deleteCustomResources(client, 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still exist") {
		t.Fatalf("error = %v, want a timeout that names the NodeClaims left", err)
	}
}

func TestDeleteCustomResourcesWithoutNodePools(t *testing.T) {
	if err := deleteCustomResources(fakeClient(), time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error with nothing installed: %v", err)
	}
}
