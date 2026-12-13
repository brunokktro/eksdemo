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
		deploymentsGVR:    "DeploymentList",
	}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objects...)

	// The fake client deletes at once and ignores finalizers. Behave like the API server for the two kinds that
	// have one: a delete only marks the object, and the object goes away when its finalizers are removed.
	for _, gvr := range []schema.GroupVersionResource{nodePoolsGVR, ec2NodeClassesGVR} {
		client.PrependReactor("delete", gvr.Resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
			name := action.(k8stesting.DeleteAction).GetName()
			obj, err := client.Tracker().Get(gvr, "", name)
			if err != nil {
				return false, nil, nil
			}
			u := obj.(*unstructured.Unstructured)
			if len(u.GetFinalizers()) == 0 {
				return false, nil, nil
			}
			now := metav1.Now()
			u.SetDeletionTimestamp(&now)
			return true, nil, client.Tracker().Update(gvr, u, "")
		})
		client.PrependReactor("patch", gvr.Resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
			patch := action.(k8stesting.PatchAction)
			if !strings.Contains(string(patch.GetPatch()), `"finalizers":null`) {
				return false, nil, nil
			}
			return true, nil, client.Tracker().Delete(gvr, "", patch.GetName())
		})
	}

	return client
}

// controller is the Deployment of the Karpenter chart, with one replica available or none.
func controller(available int64) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("apps/v1")
	u.SetKind("Deployment")
	u.SetNamespace("karpenter")
	u.SetName("karpenter")
	u.SetLabels(map[string]string{"app.kubernetes.io/name": "karpenter"})
	_ = unstructured.SetNestedField(u.Object, available, "status", "availableReplicas")
	return u
}

// withFinalizer is an object that only its controller lets go.
func withFinalizer(u *unstructured.Unstructured, finalizer string) *unstructured.Unstructured {
	u.SetFinalizers([]string{finalizer})
	return u
}

func left(t *testing.T, client *dynamicfake.FakeDynamicClient, gvr schema.GroupVersionResource) int {
	t.Helper()
	list, err := client.Resource(gvr).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list %s: %v", gvr.Resource, err)
	}
	return len(list.Items)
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
		controller(1),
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
		controller(1),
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

// Fork issue 40: Karpenter was uninstalled and its EC2NodeClass stayed, with a finalizer that only the controller
// removes. The cleanup waited 5 minutes for a controller that was gone and stopped the delete of the cluster.
func TestDeleteCustomResourcesWithoutController(t *testing.T) {
	for _, tt := range []struct {
		name    string
		objects []runtime.Object
	}{
		{"no Deployment", nil},
		{"Deployment without an available replica", []runtime.Object{controller(0)}},
	} {
		client := fakeClient(append(tt.objects,
			withFinalizer(object(nodePoolsGVR, "NodePool", "default"), "karpenter.sh/termination"),
			withFinalizer(object(ec2NodeClassesGVR, "EC2NodeClass", "default"), "karpenter.k8s.aws/termination"),
		)...)

		start := time.Now()
		if err := deleteCustomResources(client, 2*time.Second, 10*time.Millisecond); err != nil {
			t.Fatalf("%s: unexpected error: %v", tt.name, err)
		}
		if waited := time.Since(start); waited > time.Second {
			t.Errorf("%s: waited %s for a controller that does not run", tt.name, waited)
		}

		for _, gvr := range []schema.GroupVersionResource{nodePoolsGVR, ec2NodeClassesGVR} {
			if n := left(t, client, gvr); n != 0 {
				t.Errorf("%s: %d %s left, want none", tt.name, n, gvr.Resource)
			}
		}
	}
}

// Without the controller nobody deletes the instance profile of the EC2NodeClass, and it keeps the node role in IAM.
func TestDeleteCustomResourcesWithoutControllerDeletesTheInstanceProfile(t *testing.T) {
	class := withFinalizer(object(ec2NodeClassesGVR, "EC2NodeClass", "default"), "karpenter.k8s.aws/termination")
	_ = unstructured.SetNestedField(class.Object, "KarpenterNodeRole-demo", "spec", "role")
	_ = unstructured.SetNestedField(class.Object, "demo_123", "status", "instanceProfile")

	var deleted []string
	original := deleteInstanceProfile
	deleteInstanceProfile = func(profile, role string) error {
		deleted = append(deleted, profile+" of "+role)
		return nil
	}
	defer func() { deleteInstanceProfile = original }()

	if err := deleteCustomResources(fakeClient(class), time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "demo_123 of KarpenterNodeRole-demo" {
		t.Errorf("instance profiles deleted = %v, want the one of the EC2NodeClass", deleted)
	}
}

// The control of the test above: with the controller running the finalizers are its job, never removed here.
func TestDeleteCustomResourcesLeavesFinalizersToTheController(t *testing.T) {
	client := fakeClient(
		controller(1),
		withFinalizer(object(nodePoolsGVR, "NodePool", "default"), "karpenter.sh/termination"),
		withFinalizer(object(ec2NodeClassesGVR, "EC2NodeClass", "default"), "karpenter.k8s.aws/termination"),
	)

	err := deleteCustomResources(client, 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still exist") {
		t.Fatalf("error = %v, want a timeout: the controller of the test never removes the finalizer", err)
	}
	if n := left(t, client, ec2NodeClassesGVR); n != 1 {
		t.Errorf("%d EC2NodeClass left, want the one that waits for its controller", n)
	}
}

// Without a controller nothing terminates the EC2 instance of a NodeClaim: stop at once and delete nothing.
func TestDeleteCustomResourcesWithoutControllerAndWithNodes(t *testing.T) {
	client := fakeClient(
		withFinalizer(object(nodePoolsGVR, "NodePool", "default"), "karpenter.sh/termination"),
		object(nodeClaimsGVR, "NodeClaim", "default-abcde"),
		withFinalizer(object(ec2NodeClassesGVR, "EC2NodeClass", "default"), "karpenter.k8s.aws/termination"),
	)

	err := deleteCustomResources(client, time.Second, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "controller is not running") {
		t.Fatalf("error = %v, want one that says the controller is not running", err)
	}

	for _, gvr := range []schema.GroupVersionResource{nodePoolsGVR, nodeClaimsGVR, ec2NodeClassesGVR} {
		obj, err := client.Tracker().Get(gvr, "", map[bool]string{true: "default-abcde", false: "default"}[gvr == nodeClaimsGVR])
		if err != nil {
			t.Fatalf("%s is gone: %v", gvr.Resource, err)
		}
		if obj.(*unstructured.Unstructured).GetDeletionTimestamp() != nil {
			t.Errorf("%s was marked for deletion", gvr.Resource)
		}
	}
}

// An EC2NodeClass whose NodePool is already gone must not be skipped: it is what keeps the node role in IAM.
func TestDeleteCustomResourcesWithOnlyAnEC2NodeClass(t *testing.T) {
	client := fakeClient(withFinalizer(object(ec2NodeClassesGVR, "EC2NodeClass", "default"), "karpenter.k8s.aws/termination"))

	if err := deleteCustomResources(client, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := left(t, client, ec2NodeClassesGVR); n != 0 {
		t.Errorf("%d EC2NodeClass left, want none", n)
	}
}
