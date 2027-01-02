// Package podidentity has what more than one part of eksdemo needs of EKS Pod Identity.
package podidentity

import (
	"errors"
	"fmt"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
)

// Docs: https://docs.aws.amazon.com/eks/latest/userguide/pod-id-agent-setup.html

// AgentAddon is the EKS add-on with the DaemonSet that hands the credentials of an IAM role to the Pods.
const AgentAddon = "eks-pod-identity-agent"

// EnsureAgent makes sure the cluster has the EKS Pod Identity Agent, and waits until it is active. EKS Auto
// Mode has it built in. The add-on is never deleted by eksdemo: other applications of the cluster may depend
// on it, and it goes away with the cluster.
func EnsureAgent(cluster *types.Cluster, clusterName string) error {
	if cluster != nil && cluster.ComputeConfig != nil && awssdk.ToBool(cluster.ComputeConfig.Enabled) {
		fmt.Println("EKS Auto Mode has the Pod Identity Agent built in")
		return nil
	}

	client := aws.NewEKSClient()

	addon, err := client.DescribeAddon(clusterName, AgentAddon)
	if err != nil {
		var notFound *types.ResourceNotFoundException
		if !errors.As(err, &notFound) {
			return fmt.Errorf("failed to describe the EKS add-on %q: %w", AgentAddon, err)
		}

		fmt.Printf("Creating the EKS add-on %q", AgentAddon)
		if err := client.CreateAddon(clusterName, AgentAddon); err != nil {
			fmt.Println()
			return fmt.Errorf("failed to create the EKS add-on %q: %w", AgentAddon, err)
		}
	} else if addon.Status == types.AddonStatusActive {
		fmt.Printf("EKS add-on %q is already active\n", AgentAddon)
		return nil
	} else {
		fmt.Printf("Waiting for the EKS add-on %q", AgentAddon)
	}

	for deadline := time.Now().Add(5 * time.Minute); time.Now().Before(deadline); time.Sleep(5 * time.Second) {
		fmt.Print(".")
		addon, err := client.DescribeAddon(clusterName, AgentAddon)
		if err == nil && addon.Status == types.AddonStatusActive {
			fmt.Println("done")
			return nil
		}
		if err == nil && (addon.Status == types.AddonStatusCreateFailed || addon.Status == types.AddonStatusDegraded) {
			fmt.Println()
			return fmt.Errorf("the EKS add-on %q is %s: look at it with `eksdemo get addon -c %s`", AgentAddon, addon.Status, clusterName)
		}
	}

	fmt.Println()
	return fmt.Errorf("the EKS add-on %q is not active after 5 minutes", AgentAddon)
}
