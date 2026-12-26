package cilium

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var crdsGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

// The API group of every kind of Cilium: policies, endpoints, identities, nodes.
const ciliumGroup = "cilium.io"

// removeDefinitions deletes the CRDs of Cilium, and with them their objects. The operator of Cilium creates them
// when it starts, so they belong to no Helm release and the uninstall of the chart leaves them: 13 of them on
// 2026-12-26. They are more than leftovers. A CiliumNetworkPolicy that stays is accepted by the API server and
// enforced by nothing, so a namespace looks protected when it is not.
func removeDefinitions(client dynamic.Interface, timeout, interval time.Duration) error {
	ctx := context.Background()
	crds := client.Resource(crdsGVR)

	names, err := definitions(ctx, crds)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return nil
	}

	fmt.Printf("Deleting the %d CRDs of Cilium, with their objects\n", len(names))
	for _, name := range names {
		if err := crds.Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete the CRD %s: %w", name, err)
		}
	}

	deadline := time.Now().Add(timeout)
	for {
		left, err := definitions(ctx, crds)
		if err != nil {
			return err
		}
		if len(left) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s these CRDs of Cilium are still there, held by objects that something keeps: %s. "+
				"Look at them with `kubectl get <name> -A`", timeout, strings.Join(left, ", "))
		}
		time.Sleep(interval)
	}
}

func definitions(ctx context.Context, crds dynamic.NamespaceableResourceInterface) ([]string, error) {
	list, err := crds.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the CRDs: %w", err)
	}

	var names []string
	for _, crd := range list.Items {
		if group, _, _ := unstructured.NestedString(crd.Object, "spec", "group"); group == ciliumGroup {
			names = append(names, crd.GetName())
		}
	}
	sort.Strings(names)

	return names, nil
}
