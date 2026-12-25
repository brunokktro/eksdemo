/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	labsv1alpha1 "github.com/brunokktro/eksdemo/examples/operators/api/v1alpha1"
)

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := labsv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

// lab is a scenario in a cluster with no controllers: the test plays the Deployment controller, the endpoints
// controller and the player.
type lab struct {
	t      *testing.T
	client client.Client
	r      *ChallengeScenarioReconciler
	clock  time.Time
	key    client.ObjectKey
	// How many of the next writes of the status of the scenario the API server refuses as a conflict.
	refuse int
}

func newLab(t *testing.T, steps ...labsv1alpha1.ChallengeStep) *lab {
	scheme := testScheme(t)
	scenario := &labsv1alpha1.ChallengeScenario{
		ObjectMeta: metav1.ObjectMeta{Name: "lab", Namespace: "ctf"},
		Spec:       labsv1alpha1.ChallengeScenarioSpec{Image: "public.ecr.aws/nginx/nginx:stable", Replicas: 2, Steps: steps},
	}
	l := &lab{t: t, clock: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), key: client.ObjectKeyFromObject(scenario)}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(scenario).WithStatusSubresource(scenario).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourceUpdate: func(ctx context.Context, c client.Client, subResource string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
				if _, ok := obj.(*labsv1alpha1.ChallengeScenario); ok && l.refuse > 0 {
					l.refuse--
					return apierrors.NewConflict(schema.GroupResource{Group: "labs.eksdemo.io", Resource: "challengescenarios"}, obj.GetName(), errors.New("the object has been modified"))
				}
				return c.SubResource(subResource).Update(ctx, obj, opts...)
			},
		}).Build()
	l.client = c
	l.r = &ChallengeScenarioReconciler{Client: c, Scheme: scheme, Now: func() time.Time { return l.clock }}
	return l
}

func (l *lab) reconcile() ctrl.Result {
	l.t.Helper()
	result, err := l.r.Reconcile(context.Background(), ctrl.Request{NamespacedName: l.key})
	if err != nil {
		l.t.Fatalf("reconcile: %v", err)
	}
	return result
}

func (l *lab) scenario() *labsv1alpha1.ChallengeScenario {
	l.t.Helper()
	scenario := &labsv1alpha1.ChallengeScenario{}
	if err := l.client.Get(context.Background(), l.key, scenario); err != nil {
		l.t.Fatal(err)
	}
	return scenario
}

func (l *lab) application() (*appsv1.Deployment, *corev1.Service) {
	l.t.Helper()
	key := client.ObjectKey{Namespace: "ctf", Name: "lab-web"}
	deployment, service := &appsv1.Deployment{}, &corev1.Service{}
	if err := l.client.Get(context.Background(), key, deployment); err != nil {
		l.t.Fatal(err)
	}
	if err := l.client.Get(context.Background(), key, service); err != nil {
		l.t.Fatal(err)
	}
	return deployment, service
}

// rollOut is what the Deployment controller reports once every Pod of the current template is ready, or with
// ready == false while the new Pods are not.
func (l *lab) rollOut(ready bool) {
	l.t.Helper()
	deployment, _ := l.application()
	deployment.Status = appsv1.DeploymentStatus{Replicas: 2, UpdatedReplicas: 2, AvailableReplicas: 2}
	if !ready {
		deployment.Status = appsv1.DeploymentStatus{Replicas: 3, UpdatedReplicas: 1, AvailableReplicas: 2}
	}
	if err := l.client.Status().Update(context.Background(), deployment); err != nil {
		l.t.Fatal(err)
	}
}

// endpoints is what the endpoints controller does: the Service has Pods behind it, or none.
func (l *lab) endpoints(some bool) {
	l.t.Helper()
	slice := &discoveryv1.EndpointSlice{
		ObjectMeta:  metav1.ObjectMeta{Name: "lab-web-abcde", Namespace: "ctf", Labels: map[string]string{discoveryv1.LabelServiceName: "lab-web"}},
		AddressType: discoveryv1.AddressTypeIPv4,
	}
	_ = l.client.Delete(context.Background(), slice)
	if some {
		slice.Endpoints = []discoveryv1.Endpoint{{Addresses: []string{"10.0.0.1"}}}
	}
	if err := l.client.Create(context.Background(), slice); err != nil {
		l.t.Fatal(err)
	}
}

func step(name string, fault labsv1alpha1.FaultType) labsv1alpha1.ChallengeStep {
	return labsv1alpha1.ChallengeStep{Name: name, Fault: fault, Task: "the task of " + name}
}

// The whole life of a scenario with two steps: nothing is injected into an application that does not work yet,
// a fault stays active while it is in the cluster, the fix solves the step and releases the next one, and the
// last fix ends the scenario.
func TestScenarioFromStartToSolved(t *testing.T) {
	l := newLab(t, step("no-endpoints", labsv1alpha1.FaultServiceSelector), step("bad-image", labsv1alpha1.FaultImageTag))

	l.reconcile()
	if got := l.scenario().Status; got.Phase != labsv1alpha1.PhasePreparing || got.Total != 2 || got.Steps[0].State != labsv1alpha1.StepLocked {
		t.Fatalf("before the application works: %+v", got)
	}
	if _, service := l.application(); service.Spec.Selector["app"] != "lab-web" {
		t.Fatalf("a fault was injected into an application that did not work yet: %v", service.Spec.Selector)
	}

	l.rollOut(true)
	l.endpoints(true)
	l.reconcile()
	_, service := l.application()
	status := l.scenario().Status
	if service.Spec.Selector["app"] != "lab-web-v2" || status.Phase != labsv1alpha1.PhaseRunning ||
		status.Current != "no-endpoints" || status.Task != "the task of no-endpoints" {
		t.Fatalf("after the release of step 1: selector %v, status %+v", service.Spec.Selector, status)
	}

	// The fault is there and the endpoints of the test still say the Service has Pods: it is not solved.
	l.reconcile()
	l.reconcile()
	if got := l.scenario().Status; got.Solved != 0 || !got.Steps[0].Observed {
		t.Fatalf("with the fault still there: %+v", got)
	}

	// The player fixes the selector 42 seconds after the injection.
	l.clock = l.clock.Add(42 * time.Second)
	service.Spec.Selector = map[string]string{"app": "lab-web"}
	if err := l.client.Update(context.Background(), service); err != nil {
		t.Fatal(err)
	}
	if result := l.reconcile(); result.RequeueAfter != time.Second {
		t.Errorf("a solved step has to ask for the next pass at once, asked for it in %s", result.RequeueAfter)
	}
	status = l.scenario().Status
	if status.Solved != 1 || status.Steps[0].State != labsv1alpha1.StepSolved || status.Steps[0].Seconds != 42 || status.Current != "" {
		t.Fatalf("after the fix of step 1: %+v", status)
	}

	l.reconcile()
	deployment, _ := l.application()
	if image := deployment.Spec.Template.Spec.Containers[0].Image; image != "public.ecr.aws/nginx/nginx:does-not-exist" {
		t.Fatalf("step 2 did not break the image: %s", image)
	}

	// The new Pods cannot start: the rollout is not complete.
	l.rollOut(false)
	l.reconcile()
	if got := l.scenario().Status; got.Solved != 1 || got.Current != "bad-image" {
		t.Fatalf("with the bad image: %+v", got)
	}

	// The player sets an image that exists, another one than the first, and the rollout ends.
	deployment, _ = l.application()
	deployment.Spec.Template.Spec.Containers[0].Image = "public.ecr.aws/nginx/nginx:mainline"
	if err := l.client.Update(context.Background(), deployment); err != nil {
		t.Fatal(err)
	}
	l.rollOut(true)
	l.reconcile()
	l.reconcile()
	status = l.scenario().Status
	if status.Phase != labsv1alpha1.PhaseSolved || status.Solved != 2 || !meta.IsStatusConditionTrue(status.Conditions, "Solved") {
		t.Fatalf("at the end: %+v", status)
	}

	// A solved scenario is left alone.
	l.reconcile()
	if deployment, _ := l.application(); !strings.HasSuffix(deployment.Spec.Template.Spec.Containers[0].Image, ":mainline") {
		t.Error("the operator changed the application of a solved scenario")
	}
}

// A step is solved only after the operator has seen its fault in the cluster. An application that works with no
// fault in it is also what a read from before the injection shows, and that is not a fix.
func TestStepIsNotSolvedBeforeTheFaultWasSeen(t *testing.T) {
	l := newLab(t, step("probe", labsv1alpha1.FaultReadinessProbe))
	l.reconcile()
	l.rollOut(true)
	l.endpoints(true)
	l.reconcile()

	deployment, _ := l.application()
	probe := deployment.Spec.Template.Spec.Containers[0].ReadinessProbe
	if probe.HTTPGet.Port.IntValue() != brokenProbePort {
		t.Fatalf("the probe was not broken: %v", probe.HTTPGet.Port)
	}

	// What a stale read looks like: the Deployment as it was before the injection.
	probe.HTTPGet.Port.IntVal = appPort
	if err := l.client.Update(context.Background(), deployment); err != nil {
		t.Fatal(err)
	}
	l.rollOut(true)
	l.reconcile()
	if got := l.scenario().Status; got.Solved != 0 || got.Steps[0].State != labsv1alpha1.StepActive {
		t.Fatalf("solved without the fault ever being seen: %+v", got)
	}
}

func TestBrokenAndRepository(t *testing.T) {
	for image, want := range map[string]string{
		"public.ecr.aws/nginx/nginx:stable": "public.ecr.aws/nginx/nginx",
		"nginx":                             "nginx",
		"localhost:5000/web":                "localhost:5000/web",
		"localhost:5000/web:1.2":            "localhost:5000/web",
	} {
		if got := repository(image); got != want {
			t.Errorf("repository(%q) = %q, want %q", image, got, want)
		}
	}

	healthy := &appsv1.Deployment{Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
		Containers: []corev1.Container{{Image: "nginx:stable"}},
	}}}}
	service := &corev1.Service{Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "lab-web"}}}
	for _, fault := range []labsv1alpha1.FaultType{labsv1alpha1.FaultServiceSelector, labsv1alpha1.FaultImageTag, labsv1alpha1.FaultReadinessProbe} {
		if broken(fault, healthy, service) {
			t.Errorf("%s is reported in an application with no fault", fault)
		}
	}
}

// Seen on a cluster on 2026-12-25: the fault was injected, and the write of the status that says so was refused as
// a conflict. The application was broken, the status said that no step was active, and the scenario waited for
// ever for the application to work. The refusal must not be an error, and the next pass must find the fault in
// the cluster, without injecting it again.
func TestFaultInjectedAndStatusWriteRefused(t *testing.T) {
	l := newLab(t, step("no-endpoints", labsv1alpha1.FaultServiceSelector))
	l.reconcile()
	l.rollOut(true)
	l.endpoints(true)

	l.refuse = 1
	result, err := l.r.Reconcile(context.Background(), ctrl.Request{NamespacedName: l.key})
	if err != nil {
		t.Fatalf("a status write refused as a conflict is not an error of the reconcile: %v", err)
	}
	if result.RequeueAfter == 0 {
		t.Error("after a refused write the operator has to ask to be called again")
	}
	_, service := l.application()
	if service.Spec.Selector["app"] != "lab-web-v2" {
		t.Fatalf("the fault was not injected: %v", service.Spec.Selector)
	}
	if got := l.scenario().Status; len(got.Steps) != 0 && got.Steps[0].State == labsv1alpha1.StepActive {
		t.Fatalf("the test did not refuse the write: %+v", got)
	}

	// What the cluster does with the fault, and then the next pass.
	l.endpoints(false)
	written := service.ResourceVersion
	l.clock = l.clock.Add(5 * time.Second)
	l.reconcile()
	status := l.scenario().Status
	if status.Phase != labsv1alpha1.PhaseRunning || status.Current != "no-endpoints" || status.Steps[0].State != labsv1alpha1.StepActive || status.Steps[0].InjectedAt == nil {
		t.Fatalf("the fault is in the cluster and the step is not active: %+v", status)
	}
	if _, service := l.application(); service.Spec.Selector["app"] != "lab-web-v2" || service.ResourceVersion != written {
		t.Errorf("the Service was written again: %v", service.Spec.Selector)
	}

	// From here on it is a step like any other: seen, fixed, solved.
	l.reconcile()
	_, service = l.application()
	service.Spec.Selector = map[string]string{"app": "lab-web"}
	if err := l.client.Update(context.Background(), service); err != nil {
		t.Fatal(err)
	}
	l.endpoints(true)
	l.reconcile()
	l.reconcile()
	if got := l.scenario().Status; got.Phase != labsv1alpha1.PhaseSolved || got.Solved != 1 {
		t.Fatalf("after the fix: %+v", got)
	}
}

// The scenario is read with the Reader when there is one: the cache of a manager can be a write behind.
func TestScenarioIsReadWithTheReader(t *testing.T) {
	l := newLab(t, step("no-endpoints", labsv1alpha1.FaultServiceSelector))
	reads := 0
	l.r.Reader = countingReader{Reader: l.client, reads: &reads}
	l.reconcile()
	if reads != 1 {
		t.Errorf("the scenario was read %d times with the Reader, want 1", reads)
	}
}

type countingReader struct {
	client.Reader
	reads *int
}

func (r countingReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*labsv1alpha1.ChallengeScenario); ok {
		*r.reads++
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}
