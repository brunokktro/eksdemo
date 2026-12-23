package kube_prometheus

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
)

// The defect: after the uninstall the namespace still had the Secret "prometheus-admission".
func TestDeleteAdmissionSecretKeepsTheRest(t *testing.T) {
	secret := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "monitoring"}}
	}
	client := fake.NewSimpleClientset(secret(AdmissionSecret), secret("grafana-tls"), secret("of-the-user"))

	if err := deleteAdmissionSecret(client, "monitoring"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	left, _ := client.CoreV1().Secrets("monitoring").List(context.Background(), metav1.ListOptions{})
	if len(left.Items) != 2 {
		t.Fatalf("Secrets left: %d, want the 2 that are not the admission certificate", len(left.Items))
	}
	for _, s := range left.Items {
		if s.Name == AdmissionSecret {
			t.Errorf("the Secret %q is still there", s.Name)
		}
	}

	// Again, with nothing left to delete: no error.
	if err := deleteAdmissionSecret(client, "monitoring"); err != nil {
		t.Errorf("second run: %v", err)
	}
}

var (
	prometheusesGVR  = operatorObjects[0]
	alertmanagersGVR = operatorObjects[1]
)

func operatorObject(gvr schema.GroupVersionResource, kind, namespace, name string, deleted bool, finalizers ...string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(gvr.Group + "/" + gvr.Version)
	u.SetKind(kind)
	u.SetNamespace(namespace)
	u.SetName(name)
	u.SetFinalizers(finalizers)
	if deleted {
		now := metav1.Now()
		u.SetDeletionTimestamp(&now)
	}
	return u
}

func finalizersOf(t *testing.T, client *dynamicfake.FakeDynamicClient, gvr schema.GroupVersionResource, namespace, name string) []string {
	t.Helper()
	obj, err := client.Resource(gvr).Namespace(namespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("%s %s/%s: %v", gvr.Resource, namespace, name, err)
	}
	return obj.GetFinalizers()
}

// The defect, seen with operator v0.96.0: the uninstall returned, and the Prometheus and the Alertmanager stayed in
// Terminating with their Pods running, because the operator that removes the finalizer was already gone.
func TestReleaseDeletedObjectsOnlyTheOnesBeingDeleted(t *testing.T) {
	lists := map[schema.GroupVersionResource]string{
		operatorObjects[0]: "PrometheusList", operatorObjects[1]: "AlertmanagerList",
		operatorObjects[2]: "ThanosRulerList", operatorObjects[3]: "PrometheusAgentList",
	}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists,
		operatorObject(prometheusesGVR, "Prometheus", "monitoring", "prometheus", true, StatusCleanupFinalizer),
		operatorObject(alertmanagersGVR, "Alertmanager", "monitoring", "prometheus", true, StatusCleanupFinalizer, "example.com/other"),
		// Not being deleted: it runs under another operator, and is not touched
		operatorObject(prometheusesGVR, "Prometheus", "monitoring", "of-the-user", false, StatusCleanupFinalizer),
		// Another namespace
		operatorObject(prometheusesGVR, "Prometheus", "other", "prometheus", true, StatusCleanupFinalizer),
	)

	if err := releaseDeletedObjects(client, "monitoring"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if f := finalizersOf(t, client, prometheusesGVR, "monitoring", "prometheus"); len(f) != 0 {
		t.Errorf("the deleted Prometheus still has finalizers: %v", f)
	}
	if f := finalizersOf(t, client, alertmanagersGVR, "monitoring", "prometheus"); len(f) != 1 || f[0] != "example.com/other" {
		t.Errorf("the deleted Alertmanager has finalizers %v, want only the one that is not of the operator", f)
	}
	if f := finalizersOf(t, client, prometheusesGVR, "monitoring", "of-the-user"); len(f) != 1 {
		t.Errorf("the Prometheus that is not being deleted lost its finalizer: %v", f)
	}
	if f := finalizersOf(t, client, prometheusesGVR, "other", "prometheus"); len(f) != 1 {
		t.Errorf("the Prometheus of another namespace lost its finalizer: %v", f)
	}

	// Again, with nothing left to release: no error.
	if err := releaseDeletedObjects(client, "monitoring"); err != nil {
		t.Errorf("second run: %v", err)
	}
}
