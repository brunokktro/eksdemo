package rancher

import (
	"context"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func job(condition batchv1.JobConditionType) *batchv1.Job {
	j := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: cleanupJob, Namespace: cleanupNamespace}}
	if condition != "" {
		j.Status.Conditions = []batchv1.JobCondition{{Type: condition, Status: corev1.ConditionTrue, Message: "the reason"}}
	}
	return j
}

func TestWaitForJob(t *testing.T) {
	if err := waitForJob(fake.NewSimpleClientset(job(batchv1.JobComplete)), time.Second, 10*time.Millisecond); err != nil {
		t.Errorf("a complete Job: %v", err)
	}
	err := waitForJob(fake.NewSimpleClientset(job(batchv1.JobFailed)), time.Second, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "the reason") {
		t.Errorf("a failed Job: got %v, want its reason", err)
	}
	for name, client := range map[string]*fake.Clientset{"a Job that runs": fake.NewSimpleClientset(job("")), "no Job": fake.NewSimpleClientset()} {
		err := waitForJob(client, 50*time.Millisecond, 10*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), "did not end") {
			t.Errorf("%s: got %v, want the error of the time that is over", name, err)
		}
	}
}

// The Job is complete a moment after the wait started.
func TestWaitForJobWaits(t *testing.T) {
	client := fake.NewSimpleClientset(job(""))
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _ = client.BatchV1().Jobs(cleanupNamespace).Update(context.Background(), job(batchv1.JobComplete), metav1.UpdateOptions{})
	}()

	start := time.Now()
	if err := waitForJob(client, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 50*time.Millisecond {
		t.Errorf("returned after %s, before the Job was complete", waited)
	}
}

func namespace(name string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

func TestDeleteLeftNamespacesOnlyTheOnesOfRancher(t *testing.T) {
	client := fake.NewSimpleClientset(namespace("cattle-ui-plugin-system"), namespace("cattle-local-user-passwords"),
		namespace("kube-system"), namespace("my-cattle-ranch"), namespace("ingress-nginx"))

	deleted, err := deleteLeftNamespaces(client, time.Second, 10*time.Millisecond)
	if err != nil || deleted != 2 {
		t.Fatalf("deleted %d, error %v, want 2", deleted, err)
	}
	list, _ := client.CoreV1().Namespaces().List(context.Background(), metav1.ListOptions{})
	var left []string
	for _, n := range list.Items {
		left = append(left, n.Name)
	}
	if got := strings.Join(left, ","); got != "ingress-nginx,kube-system,my-cattle-ranch" {
		t.Errorf("namespaces left: %s", got)
	}
}

func TestDeleteLeftRBACOnlyWithALabelOfRancher(t *testing.T) {
	labeled := func(key string) map[string]string { return map[string]string{key: "x"} }
	client := fake.NewSimpleClientset(
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "capi-manager-role", Labels: labeled("clusterctl.cluster.x-k8s.io")}},
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "rke2-machineconfig-cleanup-role", Labels: labeled("objectset.rio.cattle.io/hash")}},
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "cluster-admin"}},
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "my-cattle-role", Labels: labeled("team")}},
		&rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "helm-op-pod-impersonation-helm-op-1", Labels: labeled("pod-impersonation.cattle.io/for-role")}},
		&rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "cluster-admin"}},
	)

	deleted, err := deleteLeftRBAC(client)
	if err != nil || deleted != 3 {
		t.Fatalf("deleted %d, error %v, want 3", deleted, err)
	}
	roles, _ := client.RbacV1().ClusterRoles().List(context.Background(), metav1.ListOptions{})
	bindings, _ := client.RbacV1().ClusterRoleBindings().List(context.Background(), metav1.ListOptions{})
	if len(roles.Items) != 2 || len(bindings.Items) != 1 {
		t.Errorf("left: %d roles and %d bindings, want the 2 roles and the binding of somebody else", len(roles.Items), len(bindings.Items))
	}
}
