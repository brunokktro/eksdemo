package kubevirt

import (
	"errors"
	"strings"
	"testing"
	"time"

	api_errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

// answers makes the fake API server answer the creates of a VirtualMachine with these errors in turn, and with
// the last one for good. nil is a create that is accepted.
func answers(errs ...error) (*dynamicfake.FakeDynamicClient, *int) {
	kinds := map[schema.GroupVersionResource]string{machinesGVR: "VirtualMachineList"}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds)
	calls := 0
	client.PrependReactor("create", "virtualmachines", func(action k8stesting.Action) (bool, runtime.Object, error) {
		err := errs[len(errs)-1]
		if calls < len(errs) {
			err = errs[calls]
		}
		calls++

		return true, probe(), err
	})

	return client, &calls
}

func TestWaitUntilKubeVirtAcceptsAMachine(t *testing.T) {
	down := errors.New(`failed calling webhook "virtualmachines-mutator.kubevirt.io": no endpoints available for service "virt-api"`)

	// The API is up, goes down for its restart, and comes back: the wait ends three answers after it is back,
	// not at the answers before the restart.
	client, calls := answers(nil, nil, down, down, nil, nil, nil)
	if err := WaitUntilAccepted(client, 3, time.Second, time.Millisecond); err != nil || *calls != 7 {
		t.Errorf("a restart in the middle: %v after %d calls, want none after 7", err, *calls)
	}

	// An API that does not come back ends the wait with what it answered, and where to look.
	client, _ = answers(down)
	err := WaitUntilAccepted(client, 3, 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no endpoints available") || !strings.Contains(err.Error(), "kubectl -n kubevirt") {
		t.Errorf("an API that stays down: %v", err)
	}

	// With no KubeVirt there is no such kind, and nothing to wait for.
	client, calls = answers(api_errors.NewNotFound(schema.GroupResource{Group: "kubevirt.io", Resource: "virtualmachines"}, ""))
	if err := WaitUntilAccepted(client, 3, time.Second, time.Millisecond); err != nil || *calls != 1 {
		t.Errorf("no KubeVirt: %v after %d calls", err, *calls)
	}
}

// Every create of the wait is a dry run: the probe must never become a machine.
func TestTheProbeIsOnlyADryRun(t *testing.T) {
	client, _ := answers(nil)
	if err := WaitUntilAccepted(client, 2, time.Second, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for _, action := range client.Actions() {
		create, ok := action.(k8stesting.CreateActionImpl)
		if !ok {
			t.Fatalf("an action that is not a create: %v", action)
		}
		if len(create.CreateOptions.DryRun) != 1 || create.CreateOptions.DryRun[0] != "All" {
			t.Errorf("a create that is not a dry run: %+v", create.CreateOptions)
		}
	}
}
