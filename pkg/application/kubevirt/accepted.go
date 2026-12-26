package kubevirt

import (
	"context"
	"fmt"
	"time"

	api_errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var machinesGVR = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"}

// probe is the smallest VirtualMachine that KubeVirt accepts. It is only ever sent as a dry run.
func probe() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "kubevirt.io/v1",
		"kind":       "VirtualMachine",
		"metadata":   map[string]any{"name": "eksdemo-probe", "namespace": "default"},
		"spec": map[string]any{
			"runStrategy": "Halted",
			"template": map[string]any{"spec": map[string]any{"domain": map[string]any{
				"devices":   map[string]any{},
				"resources": map[string]any{"requests": map[string]any{"memory": "64Mi"}},
			}}},
		},
	}}
}

// WaitUntilAccepted waits until KubeVirt accepts a VirtualMachine, as many times in a row as asked. It asks with a
// dry run, which goes through the webhooks of KubeVirt and creates nothing.
//
// KubeVirt restarts its API when the importer is installed or removed, to learn or forget the DataVolume kind,
// and for a moment its webhooks have nobody behind them. Seen on 2026-12-26: a VirtualMachine created 30 seconds
// after the install of the importer was refused with "failed calling webhook virtualmachines-mutator.kubevirt.io:
// no endpoints available for service virt-api". Several answers in a row, because the first ones can come
// before the restart begins.
//
// A cluster with no KubeVirt has nothing to wait for.
func WaitUntilAccepted(client dynamic.Interface, inARow int, timeout, interval time.Duration) error {
	machines := client.Resource(machinesGVR).Namespace("default")
	deadline := time.Now().Add(timeout)
	accepted := 0

	for {
		_, err := machines.Create(context.Background(), probe(), metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}})
		switch {
		case err == nil:
			accepted++
			if accepted >= inARow {
				return nil
			}
		case api_errors.IsNotFound(err) || meta.IsNoMatchError(err):
			return nil // no VirtualMachine kind: KubeVirt is not installed
		default:
			accepted = 0
			if time.Now().After(deadline) {
				return fmt.Errorf("after %s KubeVirt still refuses a virtual machine: %w. Look at its API with "+
					"'kubectl -n kubevirt get pods -l kubevirt.io=virt-api'", timeout, err)
			}
		}
		time.Sleep(interval)
	}
}
