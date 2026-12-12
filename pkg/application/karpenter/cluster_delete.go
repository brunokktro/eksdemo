package karpenter

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Karpenter 1.x serves its custom resources as v1 only: v1beta1 was removed in Karpenter 1.1.
var (
	nodePoolsGVR      = schema.GroupVersionResource{Group: "karpenter.sh", Version: "v1", Resource: "nodepools"}
	nodeClaimsGVR     = schema.GroupVersionResource{Group: "karpenter.sh", Version: "v1", Resource: "nodeclaims"}
	ec2NodeClassesGVR = schema.GroupVersionResource{Group: "karpenter.k8s.aws", Version: "v1", Resource: "ec2nodeclasses"}
)

// How long to wait for Karpenter to terminate its nodes before the cluster is deleted.
const nodeClaimsDeleteTimeout = 5 * time.Minute

// DeleteCustomResources removes the Karpenter NodePools and EC2NodeClasses and waits until Karpenter has
// terminated the EC2 instances it launched. It must run while the Karpenter controller still runs: deleting the
// cluster first leaves those instances running, and they keep the VPC and the node IAM role from being deleted.
func DeleteCustomResources(kubeContext string) error {
	client, err := kubernetes.DynamicClient(kubeContext)
	if err != nil {
		fmt.Printf("Warning: failed creating kubernetes dynamic client: %s\n", err)
		fmt.Println("Skipping cleaning up Karpenter resource.")
		return nil
	}

	return deleteCustomResources(client, nodeClaimsDeleteTimeout, 5*time.Second)
}

func deleteCustomResources(client dynamic.Interface, timeout, interval time.Duration) error {
	found, err := deleteAll(client, nodePoolsGVR, "NodePool")
	if err != nil || !found {
		// No NodePool kind or no NodePool: Karpenter is not installed or launched nothing.
		return err
	}

	if err := waitUntilGone(client, nodeClaimsGVR, "NodeClaim", timeout, interval); err != nil {
		return err
	}

	if _, err := deleteAll(client, ec2NodeClassesGVR, "EC2NodeClass"); err != nil {
		return err
	}

	return waitUntilGone(client, ec2NodeClassesGVR, "EC2NodeClass", timeout, interval)
}

// deleteAll deletes every object of a cluster-scoped kind. It reports false when the kind is not served
// or when there is nothing to delete.
func deleteAll(client dynamic.Interface, gvr schema.GroupVersionResource, kind string) (bool, error) {
	list, err := client.Resource(gvr).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		if api_errors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to list Karpenter %ss: %w", kind, err)
	}

	for _, item := range list.Items {
		fmt.Printf("Deleting Karpenter %s %q\n", kind, item.GetName())
		err := client.Resource(gvr).Delete(context.Background(), item.GetName(), metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return false, fmt.Errorf("failed to delete Karpenter %s %q: %w", kind, item.GetName(), err)
		}
	}

	return len(list.Items) > 0, nil
}

func waitUntilGone(client dynamic.Interface, gvr schema.GroupVersionResource, kind string, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	announced := false

	for {
		list, err := client.Resource(gvr).List(context.Background(), metav1.ListOptions{})
		if err != nil {
			if api_errors.IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("failed to list Karpenter %ss: %w", kind, err)
		}
		if len(list.Items) == 0 {
			if announced {
				fmt.Println("done")
			}
			return nil
		}
		if !announced {
			fmt.Printf("Waiting up to %s for Karpenter to remove %d %s(s)...", timeout, len(list.Items), kind)
			announced = true
		}
		if time.Now().After(deadline) {
			fmt.Println()
			return fmt.Errorf("%d Karpenter %s(s) still exist after %s: delete them, or terminate their EC2 instances, "+
				"then run the delete again", len(list.Items), kind, timeout)
		}
		time.Sleep(interval)
	}
}
