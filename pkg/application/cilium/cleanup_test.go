package cilium

import (
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/yaml"
)

func cleanup(desired, ready int32) *appsv1.DaemonSet {
	return &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Namespace: cleanupNamespace, Name: cleanupName},
		Status:     appsv1.DaemonSetStatus{DesiredNumberScheduled: desired, NumberReady: ready},
	}
}

func TestWaitForCleanup(t *testing.T) {
	if err := waitForCleanup(fake.NewSimpleClientset(cleanup(3, 3)), time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("every node cleaned: unexpected error: %v", err)
	}

	for name, client := range map[string]*fake.Clientset{
		"one node not cleaned":  fake.NewSimpleClientset(cleanup(3, 2)),
		"no Pod scheduled yet":  fake.NewSimpleClientset(cleanup(0, 0)),
		"DaemonSet not created": fake.NewSimpleClientset(),
	} {
		err := waitForCleanup(client, 50*time.Millisecond, 10*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), "05-cilium.conflist") {
			t.Errorf("%s: error = %v, want one that names the file to remove", name, err)
		}
	}
}

// The Pods of the cleanup must use the network of the node: on a node that still has the Cilium configuration,
// a Pod with a network of its own does not start, and the cleanup would wait for itself.
func TestCleanupManifest(t *testing.T) {
	var ds appsv1.DaemonSet
	if err := yaml.Unmarshal([]byte(cleanupManifest), &ds); err != nil {
		t.Fatalf("the manifest is not a DaemonSet: %v", err)
	}

	spec := ds.Spec.Template.Spec
	if !spec.HostNetwork {
		t.Error("the cleanup Pods do not use the network of the node")
	}
	if len(spec.Tolerations) != 1 || spec.Tolerations[0].Operator != "Exists" {
		t.Errorf("tolerations = %v, want one that tolerates every taint", spec.Tolerations)
	}
	if ds.Name != cleanupName || ds.Namespace != cleanupNamespace {
		t.Errorf("DaemonSet is %s/%s, the wait looks for %s/%s", ds.Namespace, ds.Name, cleanupNamespace, cleanupName)
	}
}
