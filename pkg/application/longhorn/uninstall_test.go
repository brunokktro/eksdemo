package longhorn

import (
	"context"
	"errors"
	"strings"
	"testing"

	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const namespace = "longhorn-system"

func longhornNode(name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("longhorn.io/v1beta2")
	u.SetKind("Node")
	u.SetName(name)
	u.SetNamespace(namespace)
	_ = unstructured.SetNestedField(u.Object, true, "spec", "allowScheduling")
	return u
}

func clusterNode(name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("v1")
	u.SetKind("Node")
	u.SetName(name)
	return u
}

// A cluster where Longhorn refuses, as the real one does, to delete a node that still takes replicas.
func fakeCluster(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		longhornNodesGVR: "NodeList", nodesGVR: "NodeList",
	}, objects...)

	client.PrependReactor("delete", "nodes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetResource() != longhornNodesGVR {
			return false, nil, nil
		}
		name := action.(k8stesting.DeleteAction).GetName()
		obj, err := client.Tracker().Get(longhornNodesGVR, namespace, name)
		if err != nil {
			return true, nil, err
		}
		allow, _, _ := unstructured.NestedBool(obj.(*unstructured.Unstructured).Object, "spec", "allowScheduling")
		if allow {
			return true, nil, api_errors.NewInvalid(schema.GroupKind{Group: "longhorn.io", Kind: "Node"}, name, nil)
		}
		return false, nil, nil
	})

	return client
}

func names(t *testing.T, client *dynamicfake.FakeDynamicClient) string {
	t.Helper()
	list, err := client.Resource(longhornNodesGVR).Namespace(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var out []string
	for _, item := range list.Items {
		out = append(out, item.GetName())
	}
	return strings.Join(out, ",")
}

func TestRemoveGoneNodesRemovesOnlyTheNodeWithNoKubernetesNode(t *testing.T) {
	client := fakeCluster(longhornNode("node-a"), longhornNode("node-gone"), clusterNode("node-a"), clusterNode("node-new"))

	removed, err := removeGoneNodes(context.Background(), client, namespace)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(removed, ",") != "node-gone" {
		t.Errorf("removed %v, want only node-gone", removed)
	}
	if got := names(t, client); got != "node-a" {
		t.Errorf("Longhorn nodes left: %q, want node-a", got)
	}

	// The node that stays was not touched: it still takes replicas.
	left, _ := client.Resource(longhornNodesGVR).Namespace(namespace).Get(context.Background(), "node-a", metav1.GetOptions{})
	if allow, _, _ := unstructured.NestedBool(left.Object, "spec", "allowScheduling"); !allow {
		t.Error("scheduling was turned off on a node that is in the cluster")
	}
}

// The control of the test above: without turning scheduling off first, the fake cluster refuses the delete, so a
// pass there is the patch doing its job and not a fake that accepts anything.
func TestFakeClusterRefusesTheDeleteOfANodeThatTakesReplicas(t *testing.T) {
	client := fakeCluster(longhornNode("node-gone"))

	err := client.Resource(longhornNodesGVR).Namespace(namespace).Delete(context.Background(), "node-gone", metav1.DeleteOptions{})
	if !api_errors.IsInvalid(err) {
		t.Fatalf("delete returned %v, want an Invalid error", err)
	}
}

func TestRemoveGoneNodesWithEveryNodeInTheCluster(t *testing.T) {
	client := fakeCluster(longhornNode("node-a"), longhornNode("node-b"), clusterNode("node-a"), clusterNode("node-b"))

	removed, err := removeGoneNodes(context.Background(), client, namespace)
	if err != nil || len(removed) != 0 {
		t.Fatalf("removed %v, error %v, want nothing", removed, err)
	}
	if got := names(t, client); got != "node-a,node-b" {
		t.Errorf("Longhorn nodes left: %q", got)
	}
}

func TestRemoveGoneNodesWithNoLonghorn(t *testing.T) {
	client := fakeCluster(clusterNode("node-a"))
	client.PrependReactor("list", "nodes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetResource() != longhornNodesGVR {
			return false, nil, nil
		}
		return true, nil, api_errors.NewNotFound(schema.GroupResource{Group: "longhorn.io", Resource: "nodes"}, "")
	})

	removed, err := removeGoneNodes(context.Background(), client, namespace)
	if err != nil || len(removed) != 0 {
		t.Fatalf("removed %v, error %v, want nothing and no error", removed, err)
	}
}

func TestRemoveGoneNodesReportsAFailedList(t *testing.T) {
	client := fakeCluster(longhornNode("node-gone"))
	client.PrependReactor("list", "nodes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetResource() != nodesGVR {
			return false, nil, nil
		}
		return true, nil, errors.New("the API server is away")
	})

	_, err := removeGoneNodes(context.Background(), client, namespace)
	if err == nil || !strings.Contains(err.Error(), "the API server is away") {
		t.Fatalf("error %v, want the one of the list", err)
	}
	if got := names(t, client); got != "node-gone" {
		t.Errorf("a node was removed with no list of the cluster to compare with: %q left", got)
	}
}
