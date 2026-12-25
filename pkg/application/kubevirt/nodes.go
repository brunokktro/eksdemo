package kubevirt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	k8s "k8s.io/client-go/kubernetes"
)

// What KubeVirt writes on every node, and leaves when it is removed. Seen with v1.10.0 on 2026-12-25, after an
// uninstall that left nothing else: 327 labels on an m5.xlarge and 626 on a c8i.xlarge (one for each CPU model and
// feature a virtual machine could ask for), 2 annotations, and 5 devices in the capacity of the node, at zero.
const (
	kubevirtDomain = "kubevirt.io"
	devicePrefix   = "devices.kubevirt.io/"
)

// The kubelet keeps the devices of an agent that stopped for 5 minutes, in case it comes back. Until then it
// writes them again on the node. After that it sets them to zero and never touches them again.
const kubeletReleaseTimeout = 7 * time.Minute

// ofKubeVirt says whether the key of a label or of an annotation belongs to KubeVirt: its domain, the part before
// the slash, is kubevirt.io or ends with .kubevirt.io.
func ofKubeVirt(key string) bool {
	domain, _, found := strings.Cut(key, "/")
	return found && (domain == kubevirtDomain || strings.HasSuffix(domain, "."+kubevirtDomain))
}

// cleanNodes removes from every node what KubeVirt wrote on it. A failure on one node does not stop the others,
// and is not a failure of the uninstall: it is reported, with the node.
func cleanNodes(client k8s.Interface, timeout, interval time.Duration) error {
	ctx := context.Background()

	nodes, err := client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list the nodes: %w", err)
	}

	labels, annotations := 0, 0
	for i := range nodes.Items {
		l, a, err := removeNodeMetadata(ctx, client, &nodes.Items[i])
		if err != nil {
			fmt.Printf("Node %q keeps its labels of KubeVirt: %v\n", nodes.Items[i].Name, err)
			continue
		}
		labels, annotations = labels+l, annotations+a
	}
	if labels+annotations > 0 {
		fmt.Printf("Removed %d labels and %d annotations of KubeVirt from %d nodes\n", labels, annotations, len(nodes.Items))
	}

	if !anyDevice(nodes.Items) {
		return nil
	}

	fmt.Println("Waiting for the kubelet of each node to let go of the devices of KubeVirt (5 minutes after its agent stops)...")
	var waiting []string
	_ = waitUntil(timeout, interval, func() (bool, error) {
		waiting = removeReleasedDevices(ctx, client)
		return len(waiting) == 0, nil
	})
	if len(waiting) > 0 {
		fmt.Printf("%d nodes still list devices of KubeVirt in their capacity: %s.\n"+
			"They are at no cost and a new node does not have them. Run the uninstall again to remove them.\n",
			len(waiting), strings.Join(waiting, ", "))
	}

	return nil
}

// removeNodeMetadata removes the labels and the annotations of KubeVirt from a node, and says how many of each.
func removeNodeMetadata(ctx context.Context, client k8s.Interface, node *corev1.Node) (labels, annotations int, err error) {
	remove := func(from map[string]string) map[string]interface{} {
		gone := map[string]interface{}{}
		for key := range from {
			if ofKubeVirt(key) {
				gone[key] = nil // null in a merge patch removes the key
			}
		}
		return gone
	}

	goneLabels, goneAnnotations := remove(node.Labels), remove(node.Annotations)
	if len(goneLabels)+len(goneAnnotations) == 0 {
		return 0, 0, nil
	}

	patch, err := json.Marshal(map[string]interface{}{
		"metadata": map[string]interface{}{"labels": goneLabels, "annotations": goneAnnotations},
	})
	if err != nil {
		return 0, 0, err
	}

	_, err = client.CoreV1().Nodes().Patch(ctx, node.Name, types.MergePatchType, patch, metav1.PatchOptions{})
	if api_errors.IsNotFound(err) {
		return 0, 0, nil // the node left the cluster in between
	}
	if err != nil {
		return 0, 0, err
	}

	return len(goneLabels), len(goneAnnotations), nil
}

func anyDevice(nodes []corev1.Node) bool {
	for _, node := range nodes {
		if len(devicesOf(node.Status.Capacity)) > 0 {
			return true
		}
	}
	return false
}

// devicesOf returns the names of the devices of KubeVirt in a list of resources, sorted.
func devicesOf(resources corev1.ResourceList) []string {
	var names []string
	for name := range resources {
		if strings.HasPrefix(string(name), devicePrefix) {
			names = append(names, string(name))
		}
	}
	sort.Strings(names)
	return names
}

// removeReleasedDevices removes the devices of KubeVirt from the status of each node where the kubelet has let go
// of all of them, that is, where their capacity is zero. It returns the nodes that still wait.
func removeReleasedDevices(ctx context.Context, client k8s.Interface) (waiting []string) {
	nodes, err := client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return []string{"(the nodes could not be listed: " + err.Error() + ")"}
	}

	for _, node := range nodes.Items {
		devices := devicesOf(node.Status.Capacity)
		if len(devices) == 0 {
			continue
		}
		if !allZero(node.Status.Capacity, devices) {
			waiting = append(waiting, node.Name)
			continue
		}

		patch, err := json.Marshal(devicePatch(node.Status))
		if err == nil {
			_, err = client.CoreV1().Nodes().Patch(ctx, node.Name, types.JSONPatchType, patch, metav1.PatchOptions{}, "status")
		}
		if err != nil && !api_errors.IsNotFound(err) {
			waiting = append(waiting, node.Name)
		}
	}

	return waiting
}

func allZero(resources corev1.ResourceList, names []string) bool {
	for _, name := range names {
		if quantity := resources[corev1.ResourceName(name)]; !quantity.IsZero() {
			return false
		}
	}
	return true
}

type jsonPatchOp struct {
	Op   string `json:"op"`
	Path string `json:"path"`
}

// devicePatch is the JSON patch that removes the devices of KubeVirt from the capacity and the allocatable
// resources of a node. A JSON patch fails on a path that does not exist, so each list gives its own paths.
func devicePatch(status corev1.NodeStatus) []jsonPatchOp {
	var ops []jsonPatchOp
	for _, list := range []struct {
		path      string
		resources corev1.ResourceList
	}{
		{"/status/capacity/", status.Capacity},
		{"/status/allocatable/", status.Allocatable},
	} {
		for _, name := range devicesOf(list.resources) {
			// In a JSON pointer, "/" inside a key is written "~1".
			ops = append(ops, jsonPatchOp{Op: "remove", Path: list.path + strings.ReplaceAll(name, "/", "~1")})
		}
	}
	return ops
}
