package application

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

func namespace(name string, phase corev1.NamespacePhase) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NamespaceStatus{Phase: phase}}
}

func meta(name string, going bool) metav1.ObjectMeta {
	m := metav1.ObjectMeta{Name: name, Namespace: "demo"}
	if going {
		now := metav1.Now()
		m.DeletionTimestamp, m.Finalizers = &now, []string{"ingress.k8s.aws/resources"}
	}
	return m
}

func TestNothingToWaitFor(t *testing.T) {
	active := namespace("demo", corev1.NamespaceActive)

	for name, objects := range map[string][]runtime.Object{
		"no namespace":                          nil,
		"a namespace that stays":                {active},
		"another namespace going":               {active, namespace("other", corev1.NamespaceTerminating)},
		"an Ingress and a Service that stay":    {active, &networkingv1.Ingress{ObjectMeta: meta("web", false)}, &corev1.Service{ObjectMeta: meta("web", false)}},
		"an Ingress going in another namespace": {active, &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "other", DeletionTimestamp: &metav1.Time{Time: time.Now()}, Finalizers: []string{"x"}}}},
	} {
		start := time.Now()
		if err := waitForPreviousUninstall(fake.NewSimpleClientset(objects...), "demo", time.Minute, time.Hour); err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
		}
		if time.Since(start) > time.Second {
			t.Errorf("%s: waited with nothing to wait for", name)
		}
	}
}

func TestWaitsForWhatIsGoing(t *testing.T) {
	ctx := context.Background()

	cases := map[string]struct {
		objects []runtime.Object
		remove  func(*fake.Clientset)
		says    string
	}{
		"the namespace": {
			objects: []runtime.Object{namespace("demo", corev1.NamespaceTerminating)},
			remove:  func(c *fake.Clientset) { _ = c.CoreV1().Namespaces().Delete(ctx, "demo", metav1.DeleteOptions{}) },
			says:    "namespace demo",
		},
		"an Ingress": {
			objects: []runtime.Object{namespace("demo", corev1.NamespaceActive), &networkingv1.Ingress{ObjectMeta: meta("web", true)}},
			remove: func(c *fake.Clientset) {
				_ = c.NetworkingV1().Ingresses("demo").Delete(ctx, "web", metav1.DeleteOptions{})
			},
			says: "Ingress web",
		},
		"a Service": {
			objects: []runtime.Object{namespace("demo", corev1.NamespaceActive), &corev1.Service{ObjectMeta: meta("lb", true)}},
			remove:  func(c *fake.Clientset) { _ = c.CoreV1().Services("demo").Delete(ctx, "lb", metav1.DeleteOptions{}) },
			says:    "Service lb",
		},
	}

	for name, c := range cases {
		// Gone a moment later: the wait ends with no error.
		client := fake.NewSimpleClientset(c.objects...)
		go func() {
			time.Sleep(60 * time.Millisecond)
			c.remove(client)
		}()
		start := time.Now()
		if err := waitForPreviousUninstall(client, "demo", 5*time.Second, 10*time.Millisecond); err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
		}
		if waited := time.Since(start); waited < 50*time.Millisecond || waited > 2*time.Second {
			t.Errorf("%s: waited %s for something that went after 60ms", name, waited)
		}

		// Never gone: the install stops, and says what holds it.
		err := waitForPreviousUninstall(fake.NewSimpleClientset(c.objects...), "demo", 50*time.Millisecond, 10*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "still being deleted") {
			t.Errorf("%s never goes: %v", name, err)
		}
	}
}
