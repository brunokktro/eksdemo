package opentofu

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const namespace = "flux-system"

func state() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("v1")
	u.SetKind("Secret")
	u.SetNamespace(namespace)
	u.SetName(stateSecretName)
	return u
}

// terraform is the object of the module; applied says whether tofu-controller ever applied a revision of it.
func terraform(applied bool) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("infra.contrib.fluxcd.io/v1alpha2")
	u.SetKind("Terraform")
	u.SetNamespace(namespace)
	u.SetName(objectName)
	u.SetFinalizers([]string{"finalizers.tf.contrib.fluxcd.io"})
	if applied {
		_ = unstructured.SetNestedField(u.Object, "main@sha1:abc", "status", "lastAppliedRevision")
	}
	return u
}

// A client whose Terraform object, once deleted, stays for a while: the time tofu-controller needs to destroy.
// With destroys == false it never goes away, like a destroy that fails.
func fakeClient(destroys bool, objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{terraformsGVR: "TerraformList", secretsGVR: "SecretList"}, objects...)

	client.PrependReactor("delete", "terraforms", func(k8stesting.Action) (bool, runtime.Object, error) {
		obj, err := client.Tracker().Get(terraformsGVR, namespace, objectName)
		if err != nil {
			return false, nil, nil // not there: the default reaction answers NotFound
		}
		u := obj.(*unstructured.Unstructured)
		now := metav1.Now()
		u.SetDeletionTimestamp(&now)
		if destroys {
			go func() {
				time.Sleep(40 * time.Millisecond)
				_ = client.Tracker().Delete(terraformsGVR, namespace, objectName)
			}()
		}
		return true, nil, client.Tracker().Update(terraformsGVR, u, namespace)
	})

	return client
}

// The defect this guards against: the uninstall removed the GitRepository together with the Terraform object, the
// controller could not run the destroy without the module, and the bucket stayed in the account.
func TestDestroyFirstWaitsForTheController(t *testing.T) {
	client := fakeClient(true, terraform(true), state())

	start := time.Now()
	if err := destroyFirst(client, namespace, time.Second, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 40*time.Millisecond {
		t.Errorf("returned after %s, before the object was gone", waited)
	}

	list, err := client.Resource(terraformsGVR).Namespace(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil || len(list.Items) != 0 {
		t.Errorf("Terraform objects left: %d (error %v), want none", len(list.Items), err)
	}
	if _, err := client.Tracker().Get(secretsGVR, namespace, stateSecretName); err == nil {
		t.Error("the state Secret is still there after the destroy")
	}
}

func TestDestroyFirstStopsWhenTheDestroyDoesNotEnd(t *testing.T) {
	client := fakeClient(false, terraform(true), state())

	err := destroyFirst(client, namespace, time.Second, 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still exists") {
		t.Fatalf("error = %v, want one that says the object still exists", err)
	}
	if _, err := client.Tracker().Get(secretsGVR, namespace, stateSecretName); err != nil {
		t.Errorf("the state Secret was deleted while the resources still exist: %v", err)
	}
}

// A module whose plan failed, or still waits for an approval, was never applied. The controller cannot destroy
// what was never created, so the object is told not to destroy before it is deleted. The state Secret is there
// all the same, as on a real cluster: the controller writes it even when the plan fails.
func TestDestroyFirstSkipsTheDestroyWhenNeverApplied(t *testing.T) {
	client := fakeClient(true, terraform(false), state())

	if err := destroyFirst(client, namespace, time.Second, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var patched bool
	for _, action := range client.Actions() {
		if patch, ok := action.(k8stesting.PatchAction); ok && strings.Contains(string(patch.GetPatch()), `"destroyResourcesOnDeletion":false`) {
			patched = true
		}
	}
	if !patched {
		t.Error("the object was deleted with destroyResourcesOnDeletion still on")
	}
}

// The control of the test above: once applied, the destroy is left on.
func TestDestroyFirstKeepsTheDestroyWhenApplied(t *testing.T) {
	client := fakeClient(true, terraform(true), state())

	if err := destroyFirst(client, namespace, time.Second, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, action := range client.Actions() {
		if _, ok := action.(k8stesting.PatchAction); ok {
			t.Error("the object with a state was told not to destroy")
		}
	}
}

// auto is a module that the controller plans and applies with no approval, as the install creates it by default.
func auto(planned bool, ready string) *unstructured.Unstructured {
	u := terraform(false)
	_ = unstructured.SetNestedField(u.Object, "auto", "spec", "approvePlan")
	if planned {
		_ = unstructured.SetNestedField(u.Object, "main@sha1:abc", "status", "lastPlannedRevision")
	}
	if ready != "" {
		_ = unstructured.SetNestedSlice(u.Object, []interface{}{map[string]interface{}{"type": "Ready", "status": ready}}, "status", "conditions")
	}
	return u
}

func destroyWasTurnedOff(client *dynamicfake.FakeDynamicClient) bool {
	for _, action := range client.Actions() {
		if patch, ok := action.(k8stesting.PatchAction); ok && strings.Contains(string(patch.GetPatch()), `"destroyResourcesOnDeletion":false`) {
			return true
		}
	}
	return false
}

// The defect of 2026-12-24: an uninstall that comes while the apply is in flight read "never applied" and turned
// the destroy off, and what the apply created stayed in the account. The uninstall waits for the apply to end.
func TestDestroyFirstWaitsForAnApplyInFlight(t *testing.T) {
	client := fakeClient(true, auto(true, "Unknown"), state())

	go func() {
		time.Sleep(60 * time.Millisecond)
		applied := auto(true, "True")
		_ = unstructured.SetNestedField(applied.Object, "main@sha1:abc", "status", "lastAppliedRevision")
		_ = client.Tracker().Update(terraformsGVR, applied, namespace)
	}()

	start := time.Now()
	if err := destroyFirst(client, namespace, 2*time.Second, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited := time.Since(start); waited < 60*time.Millisecond {
		t.Errorf("returned after %s, before the apply had ended", waited)
	}
	if destroyWasTurnedOff(client) {
		t.Error("the destroy was turned off for a module whose apply was in flight")
	}
}

// What settles the wait, and what each end means for the destroy.
func TestDestroyFirstAfterTheControllerSettled(t *testing.T) {
	cases := map[string]struct {
		object  *unstructured.Unstructured
		destroy bool
	}{
		"the plan failed: nothing was created":             {auto(false, "False"), false},
		"the apply failed: a part may have been created":   {auto(true, "False"), true},
		"it never settles: the destroy stays on":           {auto(true, "Unknown"), true},
		"no status yet and it never settles: stays on":     {auto(false, ""), true},
		"a plan that waits for an approval: nothing to do": {terraform(false), false},
	}
	for name, c := range cases {
		client := fakeClient(true, c.object, state())

		if err := destroyFirst(client, namespace, 80*time.Millisecond, 2*time.Second, 10*time.Millisecond); err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if got := !destroyWasTurnedOff(client); got != c.destroy {
			t.Errorf("%s: destroy on = %v, want %v", name, got, c.destroy)
		}
	}
}

func TestDestroyFirstWithNothingToDestroy(t *testing.T) {
	if err := destroyFirst(fakeClient(true), namespace, time.Second, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error with no Terraform object: %v", err)
	}
}

// The module ships lambda.zip, built from handler.py by build-zip.py. They must not drift apart: the function
// that is deployed is the archive, and the file a person reads is handler.py.
func TestLambdaZipMatchesItsSource(t *testing.T) {
	dir := "../../../../examples/opentofu/serverless/"

	source, err := os.ReadFile(dir + "handler.py")
	if err != nil {
		t.Fatalf("read handler.py: %v", err)
	}

	archive, err := zip.OpenReader(dir + "lambda.zip")
	if err != nil {
		t.Fatalf("open lambda.zip: %v", err)
	}
	defer archive.Close()

	if len(archive.File) != 1 || archive.File[0].Name != "handler.py" {
		t.Fatalf("lambda.zip must hold handler.py and nothing else, it holds %d file(s)", len(archive.File))
	}

	f, err := archive.File[0].Open()
	if err != nil {
		t.Fatalf("open handler.py in lambda.zip: %v", err)
	}
	defer f.Close()

	inZip, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read handler.py in lambda.zip: %v", err)
	}
	if !bytes.Equal(inZip, source) {
		t.Error("lambda.zip is not built from the current handler.py: run examples/opentofu/serverless/build-zip.py")
	}
}

// The defect this guards against: the artifact of the whole repository was 4.3 MB, over the 4 MB that
// tofu-controller can send to its runner, and the plan never started.
func TestIgnoreRulesKeepOnlyTheModule(t *testing.T) {
	o := &Options{ModulePath: "./examples/opentofu/serverless"}
	want := "/* !/examples/ /examples/* !/examples/opentofu/ /examples/opentofu/* !/examples/opentofu/serverless/ !*.zip"
	if got := strings.Join(o.IgnoreRules(), " "); got != want {
		t.Errorf("rules = %q, want %q", got, want)
	}
	o.ModulePath = "infra/"
	if got := strings.Join(o.IgnoreRules(), " "); got != "/* !/infra/ !*.zip" {
		t.Errorf("rules for a top-level module = %q", got)
	}
}
