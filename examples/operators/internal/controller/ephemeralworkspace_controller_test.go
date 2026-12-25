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
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	labsv1alpha1 "github.com/brunokktro/eksdemo/examples/operators/api/v1alpha1"
)

func TestExpiry(t *testing.T) {
	// 14:00 in Sao Paulo, which is three hours behind UTC.
	created := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	hours := func(n int) metav1.Duration { return metav1.Duration{Duration: time.Duration(n) * time.Hour} }

	cases := []struct {
		name   string
		spec   labsv1alpha1.EphemeralWorkspaceSpec
		want   time.Time
		reason string
	}{
		{"the TTL alone", labsv1alpha1.EphemeralWorkspaceSpec{TTL: hours(2)}, created.Add(2 * time.Hour), labsv1alpha1.ReasonTTL},
		{"the end of the day comes first",
			labsv1alpha1.EphemeralWorkspaceSpec{TTL: hours(8), EndOfDay: "19:00", TimeZone: "America/Sao_Paulo"},
			time.Date(2026, 12, 25, 22, 0, 0, 0, time.UTC), labsv1alpha1.ReasonEndOfDay},
		{"the TTL comes first",
			labsv1alpha1.EphemeralWorkspaceSpec{TTL: hours(2), EndOfDay: "19:00", TimeZone: "America/Sao_Paulo"},
			created.Add(2 * time.Hour), labsv1alpha1.ReasonTTL},
		{"created after the end of the day: the end of the next one",
			labsv1alpha1.EphemeralWorkspaceSpec{TTL: hours(48), EndOfDay: "12:00", TimeZone: "America/Sao_Paulo"},
			time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC), labsv1alpha1.ReasonEndOfDay},
		{"no time zone is UTC",
			labsv1alpha1.EphemeralWorkspaceSpec{TTL: hours(8), EndOfDay: "19:00"},
			time.Date(2026, 12, 25, 19, 0, 0, 0, time.UTC), labsv1alpha1.ReasonEndOfDay},
	}
	for _, c := range cases {
		got, reason, err := expiry(created, c.spec)
		if err != nil || !got.Equal(c.want) || reason != c.reason {
			t.Errorf("%s: got %s %s %v, want %s %s", c.name, got.UTC(), reason, err, c.want, c.reason)
		}
	}

	for name, spec := range map[string]labsv1alpha1.EphemeralWorkspaceSpec{
		"no TTL":            {},
		"a bad time zone":   {TTL: hours(1), EndOfDay: "19:00", TimeZone: "Mars/Olympus"},
		"a bad time of day": {TTL: hours(1), EndOfDay: "7pm"},
	} {
		if _, _, err := expiry(created, spec); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The whole life of a workspace: what is asked for is created in its namespace, nothing is deleted before the
// end, the password of the database stays the same from pass to pass, and at the end the namespace goes.
func TestWorkspaceFromCreationToExpiry(t *testing.T) {
	scheme := testScheme(t)
	created := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	workspace := &labsv1alpha1.EphemeralWorkspace{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-123", CreationTimestamp: metav1.NewTime(created)},
		Spec: labsv1alpha1.EphemeralWorkspaceSpec{
			TTL:      metav1.Duration{Duration: 2 * time.Hour},
			Owner:    "team-checkout",
			Quota:    corev1.ResourceList{corev1.ResourcePods: resource.MustParse("10")},
			Database: &labsv1alpha1.DatabaseSpec{Image: "public.ecr.aws/docker/library/postgres:17-alpine"},
			Ingress:  &labsv1alpha1.IngressSpec{ClassName: "nginx", Host: "pr-123.example.com", ServiceName: "web", ServicePort: 80},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workspace).WithStatusSubresource(workspace).Build()
	clock := created.Add(time.Minute)
	r := &EphemeralWorkspaceReconciler{Client: c, Scheme: scheme, Now: func() time.Time { return clock }}
	ctx, request := context.Background(), ctrl.Request{NamespacedName: client.ObjectKey{Name: "pr-123"}}
	reconcile := func() ctrl.Result {
		t.Helper()
		result, err := r.Reconcile(ctx, request)
		if err != nil {
			t.Fatalf("reconcile: %v", err)
		}
		return result
	}
	get := func(object client.Object, name string) error {
		return c.Get(ctx, client.ObjectKey{Namespace: "ws-pr-123", Name: name}, object)
	}

	if result := reconcile(); result.RequeueAfter != 2*time.Hour-time.Minute {
		t.Errorf("asked to be called in %s, want at the end of the workspace", result.RequeueAfter)
	}
	current := &labsv1alpha1.EphemeralWorkspace{}
	if err := c.Get(ctx, request.NamespacedName, current); err != nil {
		t.Fatal(err)
	}
	status := current.Status
	if status.Phase != labsv1alpha1.WorkspaceActive || status.Namespace != "ws-pr-123" || status.Reason != labsv1alpha1.ReasonTTL ||
		!status.ExpiresAt.Time.Equal(created.Add(2*time.Hour)) || status.DatabaseSecret != "database" {
		t.Fatalf("status after the first pass: %+v", status)
	}

	namespace := &corev1.Namespace{}
	if err := c.Get(ctx, client.ObjectKey{Name: "ws-pr-123"}, namespace); err != nil {
		t.Fatal(err)
	}
	if namespace.Labels[ownerLabel] != "team-checkout" || len(namespace.OwnerReferences) != 1 || namespace.OwnerReferences[0].Name != "pr-123" {
		t.Errorf("namespace: labels %v, owners %v", namespace.Labels, namespace.OwnerReferences)
	}
	secret := &corev1.Secret{}
	for name, object := range map[string]client.Object{
		"workspace": &corev1.ResourceQuota{}, "database": secret,
	} {
		if err := get(object, name); err != nil {
			t.Errorf("%T %s: %v", object, name, err)
		}
	}
	database := &appsv1.Deployment{}
	for _, object := range []client.Object{database, &corev1.Service{}} {
		if err := get(object, "database"); err != nil {
			t.Errorf("%T database: %v", object, err)
		}
	}
	// A quota on CPU or memory refuses a Pod that does not say how much it asks for. Seen on a cluster: the database
	// of a workspace with such a quota got no Pod. So the database says it, and the others get it from a LimitRange.
	resources := database.Spec.Template.Spec.Containers[0].Resources
	for _, name := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory} {
		if resources.Requests[name] == (resource.Quantity{}) || resources.Limits[name] == (resource.Quantity{}) {
			t.Errorf("the database has no request or no limit of %s: %+v", name, resources)
		}
	}
	limits := &corev1.LimitRange{}
	if err := get(limits, "workspace"); err != nil {
		t.Fatalf("no LimitRange next to the quota: %v", err)
	}
	item := limits.Spec.Limits[0]
	if item.Type != corev1.LimitTypeContainer || item.DefaultRequest.Cpu().IsZero() || item.DefaultRequest.Memory().IsZero() ||
		item.Default.Cpu().IsZero() || item.Default.Memory().IsZero() {
		t.Errorf("the LimitRange does not give a container a request and a limit of CPU and memory: %+v", item)
	}
	ingress := &networkingv1.Ingress{}
	if err := get(ingress, "workspace"); err != nil || ingress.Spec.Rules[0].Host != "pr-123.example.com" || *ingress.Spec.IngressClassName != "nginx" {
		t.Errorf("ingress: %v %+v", err, ingress.Spec)
	}

	// An hour later: everything is there, and the password is the one of the first pass.
	password := secret.StringData["password"]
	clock = created.Add(time.Hour)
	reconcile()
	again := &corev1.Secret{}
	if err := get(again, "database"); err != nil || again.StringData["password"] != password || len(password) != 32 {
		t.Errorf("the password changed, or is not 32 characters: %q then %q (%v)", password, again.StringData["password"], err)
	}

	// At the end the namespace is deleted, and then the workspace is Expired.
	clock = created.Add(2 * time.Hour)
	reconcile()
	if err := c.Get(ctx, client.ObjectKey{Name: "ws-pr-123"}, &corev1.Namespace{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the namespace is still there after the end: %v", err)
	}
	reconcile()
	if err := c.Get(ctx, request.NamespacedName, current); err != nil {
		t.Fatal(err)
	}
	if current.Status.Phase != labsv1alpha1.WorkspaceExpired {
		t.Fatalf("status at the end: %+v", current.Status)
	}

	// An expired workspace does not come back.
	clock = created.Add(3 * time.Hour)
	reconcile()
	if err := c.Get(ctx, client.ObjectKey{Name: "ws-pr-123"}, &corev1.Namespace{}); !apierrors.IsNotFound(err) {
		t.Error("the namespace of an expired workspace was created again")
	}
}

// The control of the test above: one second before the end, nothing is deleted.
func TestWorkspaceIsKeptUntilItsEnd(t *testing.T) {
	scheme := testScheme(t)
	created := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	workspace := &labsv1alpha1.EphemeralWorkspace{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-9", CreationTimestamp: metav1.NewTime(created)},
		Spec:       labsv1alpha1.EphemeralWorkspaceSpec{TTL: metav1.Duration{Duration: time.Hour}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workspace).WithStatusSubresource(workspace).Build()
	clock := created
	r := &EphemeralWorkspaceReconciler{Client: c, Scheme: scheme, Now: func() time.Time { return clock }}
	request := ctrl.Request{NamespacedName: client.ObjectKey{Name: "pr-9"}}

	for _, at := range []time.Duration{0, time.Hour - time.Second} {
		clock = created.Add(at)
		if _, err := r.Reconcile(context.Background(), request); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(context.Background(), client.ObjectKey{Name: "ws-pr-9"}, &corev1.Namespace{}); err != nil {
			t.Fatalf("%s after the creation the namespace is not there: %v", at, err)
		}
	}
}
