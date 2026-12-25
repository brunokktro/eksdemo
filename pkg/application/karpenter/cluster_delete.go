package karpenter

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

// Karpenter 1.x serves its custom resources as v1 only: v1beta1 was removed in Karpenter 1.1.
var (
	nodePoolsGVR      = schema.GroupVersionResource{Group: "karpenter.sh", Version: "v1", Resource: "nodepools"}
	nodeClaimsGVR     = schema.GroupVersionResource{Group: "karpenter.sh", Version: "v1", Resource: "nodeclaims"}
	ec2NodeClassesGVR = schema.GroupVersionResource{Group: "karpenter.k8s.aws", Version: "v1", Resource: "ec2nodeclasses"}
	deploymentsGVR    = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
)

// The label that the Karpenter chart puts on the Deployment of its controller.
const controllerSelector = "app.kubernetes.io/name=karpenter"

// How long to wait for Karpenter to terminate its nodes before the cluster is deleted, or before Karpenter is
// uninstalled. It was 5 minutes, which a GPU node does not fit in: in the run of 2026-12-24 the node of the LLM demo
// was gone 6 minutes and 15 seconds after its NodePool was deleted, and the uninstall had given up 67 seconds before.
const nodeClaimsDeleteTimeout = 10 * time.Minute

// deleteInstanceProfile deletes the instance profile that Karpenter created for an EC2NodeClass. A variable so
// that the tests do not call IAM.
var deleteInstanceProfile = func(profile, role string) error {
	client := aws.NewIAMClient()
	if err := client.RemoveRoleFromInstanceProfile(profile, role); err != nil {
		return err
	}
	return client.DeleteInstanceProfile(profile)
}

// DeleteCustomResources removes the Karpenter NodePools and EC2NodeClasses and waits until Karpenter has
// terminated the EC2 instances it launched and removed the instance profiles it created. It must run while the
// Karpenter controller still runs: without it the instances keep running, and they keep the VPC and the node IAM
// role from being deleted. It runs before a cluster is deleted and before Karpenter is uninstalled.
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
	running := controllerRuns(client)

	if !running {
		// Only the controller terminates the EC2 instance of a NodeClaim, so waiting would never end.
		claims, err := listAll(client, nodeClaimsGVR, "NodeClaim")
		if err != nil {
			return err
		}
		if len(claims) > 0 {
			return fmt.Errorf("the Karpenter controller is not running and %d NodeClaim(s) exist: only the controller "+
				"terminates their EC2 instances. Run `eksdemo install karpenter` again, then repeat this command",
				len(claims))
		}
	}

	pools, err := deleteAll(client, nodePoolsGVR, "NodePool")
	if err != nil {
		return err
	}

	if pools && running {
		if err := waitUntilGone(client, nodeClaimsGVR, "NodeClaim", timeout, interval); err != nil {
			return err
		}
	}

	classes, err := deleteAll(client, ec2NodeClassesGVR, "EC2NodeClass")
	if err != nil {
		return err
	}

	if !pools && !classes {
		// Neither kind is served or neither has an object: Karpenter is not installed or left nothing.
		return nil
	}

	if !running {
		fmt.Println("The Karpenter controller is not running and no NodeClaim is left: removing the finalizers of its " +
			"NodePools and EC2NodeClasses, which only the controller removes")

		for _, gvr := range []schema.GroupVersionResource{nodePoolsGVR, ec2NodeClassesGVR} {
			if err := removeFinalizers(client, gvr); err != nil {
				return err
			}
		}
	}

	return waitUntilGone(client, ec2NodeClassesGVR, "EC2NodeClass", timeout, interval)
}

// controllerRuns reports whether a Karpenter controller has an available replica. When the Deployments cannot be
// read it answers yes: the caller then waits for the controller, and never removes a finalizer on a guess.
func controllerRuns(client dynamic.Interface) bool {
	deployments, err := client.Resource(deploymentsGVR).List(context.Background(),
		metav1.ListOptions{LabelSelector: controllerSelector})
	if err != nil {
		return true
	}

	for _, item := range deployments.Items {
		if available, _, _ := unstructured.NestedInt64(item.Object, "status", "availableReplicas"); available > 0 {
			return true
		}
	}

	return false
}

// listAll returns the objects of a cluster-scoped kind, and nothing when the kind is not served.
func listAll(client dynamic.Interface, gvr schema.GroupVersionResource, kind string) ([]unstructured.Unstructured, error) {
	list, err := client.Resource(gvr).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		if api_errors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list Karpenter %ss: %w", kind, err)
	}

	return list.Items, nil
}

// removeFinalizers lets the objects of a kind be deleted without the controller. For an EC2NodeClass the controller
// would also have deleted the instance profile it created, which keeps the node role from being deleted: it is
// deleted here, and when that fails the commands that delete it are printed.
func removeFinalizers(client dynamic.Interface, gvr schema.GroupVersionResource) error {
	items, err := listAll(client, gvr, gvr.Resource)
	if err != nil {
		return err
	}

	for _, item := range items {
		if len(item.GetFinalizers()) == 0 {
			continue
		}

		patch := []byte(`{"metadata":{"finalizers":null}}`)
		_, err := client.Resource(gvr).Patch(context.Background(), item.GetName(), types.MergePatchType, patch, metav1.PatchOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to remove the finalizers of %s %q: %w", gvr.Resource, item.GetName(), err)
		}

		profile, _, _ := unstructured.NestedString(item.Object, "status", "instanceProfile")
		role, _, _ := unstructured.NestedString(item.Object, "spec", "role")
		if profile == "" || role == "" {
			continue
		}

		fmt.Printf("Deleting the instance profile %q that Karpenter created for EC2NodeClass %q\n", profile, item.GetName())
		if err := deleteInstanceProfile(profile, role); err != nil {
			fmt.Printf("Warning: failed to delete it: %s\nIt keeps the role %q from being deleted. To delete it:\n"+
				"  aws iam remove-role-from-instance-profile --instance-profile-name %s --role-name %s\n"+
				"  aws iam delete-instance-profile --instance-profile-name %s\n", err, role, profile, role, profile)
		}
	}

	return nil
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
