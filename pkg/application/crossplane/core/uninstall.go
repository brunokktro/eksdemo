package core

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var (
	crdsGVR      = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
	providersGVR = schema.GroupVersionResource{Group: "pkg.crossplane.io", Version: "v1", Resource: "providers"}
)

// Kinds of the AWS providers that configure them, rather than describe something in the account.
var configKinds = map[string]bool{
	"ProviderConfig": true, "ClusterProviderConfig": true, "ProviderConfigUsage": true, "ClusterProviderConfigUsage": true,
}

// PreDependencies on uninstall removes the providers before the chart. Helm removes only Crossplane itself: the
// providers it installed would keep running, with their custom resource definitions, in a cluster with no Crossplane.
func (o *Options) PreDependencies(action application.Action) error {
	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return removeProviders(client, 5*time.Minute, 3*time.Second)
}

func removeProviders(client dynamic.Interface, timeout, interval time.Duration) error {
	ctx := context.Background()

	crds, err := awsCRDs(client)
	if err != nil {
		return err
	}

	// Without a provider, nothing deletes a managed resource in AWS any more: what it created would stay in the
	// account, out of sight. So the uninstall stops while one exists.
	var configs []schema.GroupVersionResource
	deadline := time.Now().Add(timeout)
	for {
		var live, deleting []string
		configs = configs[:0]
		for _, crd := range crds {
			gvr, kind := crdGVR(crd)
			if configKinds[kind] {
				configs = append(configs, gvr)
				continue
			}
			list, err := client.Resource(gvr).List(ctx, metav1.ListOptions{})
			// A definition can go away between the list of definitions and this call: a provider that was
			// uninstalled a moment ago is still removing its own. A kind that is gone has no object left.
			if api_errors.IsNotFound(err) {
				continue
			}
			if err != nil {
				return fmt.Errorf("failed to list %s: %w", gvr.Resource, err)
			}
			for _, item := range list.Items {
				if item.GetDeletionTimestamp() != nil {
					deleting = append(deleting, kind+"/"+item.GetName())
				} else {
					live = append(live, kind+"/"+item.GetName())
				}
			}
		}
		if len(live) > 0 {
			sort.Strings(live)
			return fmt.Errorf("these managed resources still exist, and without the providers what they created would stay "+
				"in the AWS account: %s. Uninstall the examples that created them, or delete them with kubectl, "+
				"then run the uninstall again", strings.Join(live, ", "))
		}
		if len(deleting) == 0 {
			break
		}
		// Being deleted: the provider removes them from AWS, and needs to keep running until it has.
		if time.Now().After(deadline) {
			sort.Strings(deleting)
			return fmt.Errorf("after %s these managed resources are still being deleted: %s. See why with "+
				"`kubectl describe`, then run the uninstall again", timeout, strings.Join(deleting, ", "))
		}
		time.Sleep(interval)
	}

	// The configurations go first: their finalizer is removed by the provider, which must still be running.
	for _, gvr := range configs {
		list, err := client.Resource(gvr).List(ctx, metav1.ListOptions{})
		if api_errors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("failed to list %s: %w", gvr.Resource, err)
		}
		for _, item := range list.Items {
			err := client.Resource(gvr).Namespace(item.GetNamespace()).Delete(ctx, item.GetName(), metav1.DeleteOptions{})
			if err != nil && !api_errors.IsNotFound(err) {
				return fmt.Errorf("failed to delete %s %q: %w", gvr.Resource, item.GetName(), err)
			}
		}
	}

	providers, err := client.Resource(providersGVR).List(ctx, metav1.ListOptions{})
	if api_errors.IsNotFound(err) {
		return nil // Crossplane is not there, or its definitions are already gone
	}
	if err != nil {
		return fmt.Errorf("failed to list Crossplane providers: %w", err)
	}
	if len(providers.Items) == 0 && len(crds) == 0 {
		return nil
	}
	for _, p := range providers.Items {
		fmt.Printf("Deleting Crossplane provider %q\n", p.GetName())
		if err := client.Resource(providersGVR).Delete(ctx, p.GetName(), metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete provider %q: %w", p.GetName(), err)
		}
	}

	// Crossplane deletes the revisions of a provider, and with them its definitions, while it still runs.
	fmt.Printf("Waiting up to %s for Crossplane to remove the providers and their custom resource definitions...", timeout)
	deadline = time.Now().Add(timeout)
	for {
		left, err := client.Resource(providersGVR).List(ctx, metav1.ListOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to list Crossplane providers: %w", err)
		}
		crds, cerr := awsCRDs(client)
		if cerr != nil {
			return cerr
		}
		if (left == nil || len(left.Items) == 0) && len(crds) == 0 {
			fmt.Println("done")
			return nil
		}
		if time.Now().After(deadline) {
			fmt.Println()
			n := 0
			if left != nil {
				n = len(left.Items)
			}
			return fmt.Errorf("after %s, %d provider(s) and %d custom resource definition(s) of the AWS providers are "+
				"still there. See why with `kubectl get providers,providerrevisions` and run the uninstall again", timeout, n, len(crds))
		}
		time.Sleep(interval)
	}
}

// awsCRDs returns the custom resource definitions of the AWS providers, both the cluster-scoped ones of Crossplane 1
// (group aws.upbound.io and its subgroups) and the namespaced ones of Crossplane 2 (aws.m.upbound.io).
func awsCRDs(client dynamic.Interface) ([]unstructured.Unstructured, error) {
	list, err := client.Resource(crdsGVR).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list custom resource definitions: %w", err)
	}
	var out []unstructured.Unstructured
	for _, crd := range list.Items {
		group, _, _ := unstructured.NestedString(crd.Object, "spec", "group")
		if group == "aws.upbound.io" || strings.HasSuffix(group, ".aws.upbound.io") ||
			group == "aws.m.upbound.io" || strings.HasSuffix(group, ".aws.m.upbound.io") {
			out = append(out, crd)
		}
	}
	return out, nil
}

// crdGVR returns the resource of the stored version of a definition, and its kind.
func crdGVR(crd unstructured.Unstructured) (schema.GroupVersionResource, string) {
	group, _, _ := unstructured.NestedString(crd.Object, "spec", "group")
	plural, _, _ := unstructured.NestedString(crd.Object, "spec", "names", "plural")
	kind, _, _ := unstructured.NestedString(crd.Object, "spec", "names", "kind")
	version := ""
	versions, _, _ := unstructured.NestedSlice(crd.Object, "spec", "versions")
	for _, v := range versions {
		m, _ := v.(map[string]interface{})
		if stored, _ := m["storage"].(bool); stored {
			version, _ = m["name"].(string)
		}
	}
	return schema.GroupVersionResource{Group: group, Version: version, Resource: plural}, kind
}
