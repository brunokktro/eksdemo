package cilium

import (
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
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

func ciliumPod(name string, labels map[string]string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cleanupNamespace, Name: name, Labels: labels}}
}

// The uninstall returns when the Pods of the chart are gone, not when Helm has asked for their deletion.
func TestWaitForPods(t *testing.T) {
	ofCilium := map[string]string{"app.kubernetes.io/part-of": "cilium", "k8s-app": "cilium"}
	other := ciliumPod("coredns-1", map[string]string{"k8s-app": "kube-dns"})

	if err := waitForPods(fake.NewSimpleClientset(other), time.Second, time.Millisecond); err != nil {
		t.Errorf("no Pod of Cilium, and one of something else: %v", err)
	}

	client := fake.NewSimpleClientset(other, ciliumPod("cilium-abcde", ofCilium))
	go func() {
		time.Sleep(30 * time.Millisecond)
		_ = client.CoreV1().Pods(cleanupNamespace).Delete(context.Background(), "cilium-abcde", metav1.DeleteOptions{})
	}()
	if err := waitForPods(client, 2*time.Second, 5*time.Millisecond); err != nil {
		t.Errorf("the agent went away during the wait: %v", err)
	}

	err := waitForPods(fake.NewSimpleClientset(ciliumPod("cilium-abcde", ofCilium)), 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "cilium-abcde") {
		t.Errorf("an agent that stays is an error with its name: %v", err)
	}
}
