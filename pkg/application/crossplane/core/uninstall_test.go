package core

import (
	"context"
	"strings"
	"testing"
	"time"

	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

var (
	bucketsGVR = schema.GroupVersionResource{Group: "s3.aws.upbound.io", Version: "v1beta1", Resource: "buckets"}
	configsGVR = schema.GroupVersionResource{Group: "aws.upbound.io", Version: "v1beta1", Resource: "providerconfigs"}
)

func obj(apiVersion, kind, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetName(name)
	return u
}

func crd(gvr schema.GroupVersionResource, kind string) *unstructured.Unstructured {
	u := obj("apiextensions.k8s.io/v1", "CustomResourceDefinition", gvr.Resource+"."+gvr.Group)
	_ = unstructured.SetNestedField(u.Object, gvr.Group, "spec", "group")
	_ = unstructured.SetNestedField(u.Object, gvr.Resource, "spec", "names", "plural")
	_ = unstructured.SetNestedField(u.Object, kind, "spec", "names", "kind")
	_ = unstructured.SetNestedSlice(u.Object, []interface{}{map[string]interface{}{"name": gvr.Version, "storage": true}}, "spec", "versions")
	return u
}

// A cluster with Crossplane, the AWS provider family, its default ProviderConfig and the S3 definition. When the
// last provider is deleted, its definitions go, as Crossplane does through the provider revisions.
func fakeCluster(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	base := []runtime.Object{
		obj("pkg.crossplane.io/v1", "Provider", "upbound-provider-family-aws"),
		obj("aws.upbound.io/v1beta1", "ProviderConfig", "default"),
		crd(configsGVR, "ProviderConfig"),
		crd(bucketsGVR, "Bucket"),
		crd(schema.GroupVersionResource{Group: "kro.run", Version: "v1alpha1", Resource: "resourcegraphdefinitions"}, "ResourceGraphDefinition"),
	}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		crdsGVR: "CustomResourceDefinitionList", providersGVR: "ProviderList", bucketsGVR: "BucketList", configsGVR: "ProviderConfigList",
	}, append(base, objects...)...)

	client.PrependReactor("delete", "providers", func(action k8stesting.Action) (bool, runtime.Object, error) {
		name := action.(k8stesting.DeleteAction).GetName()
		_ = client.Tracker().Delete(providersGVR, "", name)
		go func() {
			time.Sleep(30 * time.Millisecond)
			_ = client.Tracker().Delete(crdsGVR, "", "providerconfigs.aws.upbound.io")
			_ = client.Tracker().Delete(crdsGVR, "", "buckets.s3.aws.upbound.io")
		}()
		return true, nil, nil
	})
	return client
}

func count(t *testing.T, client *dynamicfake.FakeDynamicClient, gvr schema.GroupVersionResource) int {
	list, err := client.Resource(gvr).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list %s: %v", gvr.Resource, err)
	}
	return len(list.Items)
}

// The defect of issue 43: after the uninstall the provider Pod kept running and its definitions stayed.
func TestRemoveProvidersDeletesProviderConfigsAndDefinitions(t *testing.T) {
	client := fakeCluster()

	if err := removeProviders(client, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := count(t, client, providersGVR); n != 0 {
		t.Errorf("%d provider(s) left, want none", n)
	}
	if n := count(t, client, configsGVR); n != 0 {
		t.Errorf("%d ProviderConfig(s) left, want none", n)
	}
	crds, _ := awsCRDs(client)
	if len(crds) != 0 {
		t.Errorf("%d AWS definition(s) left, want none", len(crds))
	}
	if n := count(t, client, crdsGVR); n != 1 {
		t.Errorf("%d definition(s) in the cluster, want the one of kro, which is not of Crossplane", n)
	}
}

// With a managed resource, the uninstall stops and deletes nothing: the bucket would stay in the account.
func TestRemoveProvidersStopsWhileAManagedResourceExists(t *testing.T) {
	client := fakeCluster(obj("s3.aws.upbound.io/v1beta1", "Bucket", "shop-assets"))

	err := removeProviders(client, 2*time.Second, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "Bucket/shop-assets") {
		t.Fatalf("error = %v, want one that names Bucket/shop-assets", err)
	}
	if n := count(t, client, providersGVR); n != 1 {
		t.Errorf("%d provider(s) left, want the one that was there", n)
	}
	if n := count(t, client, configsGVR); n != 1 {
		t.Errorf("%d ProviderConfig(s) left, want the one that was there", n)
	}
}

func TestRemoveProvidersWithoutCrossplane(t *testing.T) {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		crdsGVR: "CustomResourceDefinitionList", providersGVR: "ProviderList",
	})
	if err := removeProviders(client, time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error with no Crossplane: %v", err)
	}
}

// A managed resource that is already being deleted is waited for: the provider has to keep running to remove it
// from AWS. The defect: the WebApp was gone, its bucket was still being deleted, and the uninstall refused.
func TestRemoveProvidersWaitsForAManagedResourceBeingDeleted(t *testing.T) {
	b := obj("s3.aws.upbound.io/v1beta1", "Bucket", "shop-assets")
	now := metav1.Now()
	b.SetDeletionTimestamp(&now)
	b.SetFinalizers([]string{"finalizer.managedresource.crossplane.io"})
	client := fakeCluster(b)
	go func() {
		time.Sleep(40 * time.Millisecond)
		_ = client.Tracker().Delete(bucketsGVR, "", "shop-assets")
	}()

	if err := removeProviders(client, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := count(t, client, providersGVR); n != 0 {
		t.Errorf("%d provider(s) left, want none", n)
	}
}

func TestRemoveProvidersStopsWhenADeletionDoesNotEnd(t *testing.T) {
	b := obj("s3.aws.upbound.io/v1beta1", "Bucket", "stuck")
	now := metav1.Now()
	b.SetDeletionTimestamp(&now)
	client := fakeCluster(b)

	err := removeProviders(client, 50*time.Millisecond, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still being deleted: Bucket/stuck") {
		t.Fatalf("error = %v, want one that names Bucket/stuck", err)
	}
	if n := count(t, client, providersGVR); n != 1 {
		t.Errorf("%d provider(s) left, want the one that was there", n)
	}
}

// The defect, seen when the uninstall of crossplane-core ran right after the one of a provider: a definition of
// the provider was in the list of definitions and gone a moment later, and the uninstall stopped with "failed to
// list bucketrequestpaymentconfigurations: the server could not find the requested resource".
func TestRemoveProvidersGoesOnWhenADefinitionGoesAwayMeanwhile(t *testing.T) {
	client := fakeCluster()
	client.PrependReactor("list", "buckets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, api_errors.NewNotFound(schema.GroupResource{Group: bucketsGVR.Group, Resource: bucketsGVR.Resource}, "")
	})

	if err := removeProviders(client, 2*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("a kind that is gone has no object left, the uninstall goes on: %v", err)
	}
	if n := count(t, client, providersGVR); n != 0 {
		t.Errorf("%d provider(s) left, want none", n)
	}
}
