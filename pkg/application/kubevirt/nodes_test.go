package kubevirt

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestOfKubeVirt(t *testing.T) {
	// Keys read from a node after an uninstall of v1.10.0.
	for _, key := range []string{
		"cpu-feature.node.kubevirt.io/avx512f",
		"cpu-model.node.kubevirt.io/SapphireRapids",
		"host-model-cpu.node.kubevirt.io/SapphireRapids",
		"machine-type.node.kubevirt.io/q35",
		"scheduling.node.kubevirt.io/tsc-frequency-2899998000",
		"kubevirt.io/schedulable",
		"kubevirt.io/heartbeat",
		"kubevirt.io/ksm-handler-managed",
	} {
		if !ofKubeVirt(key) {
			t.Errorf("%q is of KubeVirt", key)
		}
	}

	for _, key := range []string{
		"kubernetes.io/os",
		"node.kubernetes.io/instance-type",
		"eks.amazonaws.com/nodegroup",
		"notkubevirt.io/x",        // another domain that ends the same way
		"example.com/kubevirt.io", // the name, not the domain
		"kubevirt.io",             // no domain at all
		"team",
	} {
		if ofKubeVirt(key) {
			t.Errorf("%q is not of KubeVirt", key)
		}
	}
}

func quantities(values map[string]string) corev1.ResourceList {
	list := corev1.ResourceList{}
	for name, value := range values {
		list[corev1.ResourceName(name)] = resource.MustParse(value)
	}
	return list
}

func nodeWith(name string, devices map[string]string) *corev1.Node {
	resources := map[string]string{"cpu": "4", "memory": "16Gi", "pods": "58"}
	for device, value := range devices {
		resources[device] = value
	}
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"kubernetes.io/os":                      "linux",
				"eks.amazonaws.com/nodegroup":           "main",
				"cpu-feature.node.kubevirt.io/avx512f":  "true",
				"cpu-model.node.kubevirt.io/Skylake":    "true",
				"machine-type.node.kubevirt.io/q35":     "true",
				"host-model-cpu.node.kubevirt.io/Other": "true",
			},
			Annotations: map[string]string{
				"kubevirt.io/heartbeat":           "2026-12-25T13:17:00Z",
				"kubevirt.io/ksm-handler-managed": "false",
				"node.alpha.kubernetes.io/ttl":    "0",
			},
		},
		Status: corev1.NodeStatus{Capacity: quantities(resources), Allocatable: quantities(resources)},
	}
}

func TestCleanNodes(t *testing.T) {
	released := map[string]string{"devices.kubevirt.io/kvm": "0", "devices.kubevirt.io/tun": "0", "devices.kubevirt.io/vhost-net": "0"}
	client := fake.NewSimpleClientset(
		nodeWith("released", released),
		nodeWith("never-had-devices", nil),
	)

	if err := cleanNodes(client, 200*time.Millisecond, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"released", "never-had-devices"} {
		node, err := client.CoreV1().Nodes().Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for key := range node.Labels {
			if ofKubeVirt(key) {
				t.Errorf("node %s still has the label %s", name, key)
			}
		}
		if len(node.Labels) != 2 {
			t.Errorf("node %s has %d labels, want the 2 that are not of KubeVirt: %v", name, len(node.Labels), node.Labels)
		}
		if len(node.Annotations) != 1 || node.Annotations["node.alpha.kubernetes.io/ttl"] != "0" {
			t.Errorf("node %s annotations %v, want only the one that is not of KubeVirt", name, node.Annotations)
		}
		if devices := append(devicesOf(node.Status.Capacity), devicesOf(node.Status.Allocatable)...); len(devices) != 0 {
			t.Errorf("node %s still lists %v", name, devices)
		}
		if len(node.Status.Capacity) != 3 || len(node.Status.Allocatable) != 3 {
			t.Errorf("node %s lost a resource that is not of KubeVirt: %v", name, node.Status.Capacity)
		}
	}
}

// While the kubelet still counts the devices of the agent that stopped, removing them is of no use: it writes them
// again. They are left, the labels are still removed, and the uninstall does not fail.
func TestCleanNodesLeavesDevicesTheKubeletStillHolds(t *testing.T) {
	client := fake.NewSimpleClientset(
		nodeWith("still-held", map[string]string{"devices.kubevirt.io/kvm": "1k", "devices.kubevirt.io/tun": "0"}),
	)

	if err := cleanNodes(client, 50*time.Millisecond, 10*time.Millisecond); err != nil {
		t.Fatalf("a node that still waits is not a failure of the uninstall: %v", err)
	}

	node, err := client.CoreV1().Nodes().Get(context.Background(), "still-held", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(node.Status.Capacity); len(got) != 2 {
		t.Errorf("the devices were removed while the kubelet holds one: %v", got)
	}
	for key := range node.Labels {
		if ofKubeVirt(key) {
			t.Errorf("the label %s stayed", key)
		}
	}
}

// A JSON patch fails as a whole on one path that does not exist: a device that is in the capacity and not in the
// allocatable resources must give one operation, not two.
func TestDevicePatch(t *testing.T) {
	status := corev1.NodeStatus{
		Capacity:    quantities(map[string]string{"cpu": "4", "devices.kubevirt.io/kvm": "0", "devices.kubevirt.io/vhost-net": "0"}),
		Allocatable: quantities(map[string]string{"cpu": "4", "devices.kubevirt.io/kvm": "0"}),
	}

	got, _ := json.Marshal(devicePatch(status))
	want := `[{"op":"remove","path":"/status/capacity/devices.kubevirt.io~1kvm"},` +
		`{"op":"remove","path":"/status/capacity/devices.kubevirt.io~1vhost-net"},` +
		`{"op":"remove","path":"/status/allocatable/devices.kubevirt.io~1kvm"}]`
	if string(got) != want {
		t.Errorf("patch\n got %s\nwant %s", got, want)
	}

	if ops := devicePatch(corev1.NodeStatus{Capacity: quantities(map[string]string{"cpu": "4"})}); len(ops) != 0 {
		t.Errorf("a node with no device of KubeVirt got a patch: %v", ops)
	}
}
