package cluster

import (
	"errors"
	"fmt"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
)

// eksctl creates the role of the hybrid nodes with eks:DescribeCluster only. `nodeadm init` also lists the access
// entries of the cluster, to check that the role has one, and stops at "cluster-access-validation" without
// eks:ListAccessEntries. This inline policy adds that one action, for this cluster only. It is not part of the
// stack of eksctl, so `delete cluster` removes it before CloudFormation deletes the role.
const (
	hybridRoleOutput       = "RemoteNodesRoleARN"
	hybridAccessPolicyName = "eksdemo-list-access-entries"
)

func hybridAccessPolicy(clusterArn string) string {
	return fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"eks:ListAccessEntries","Resource":%q}]}`, clusterArn)
}

// hybridRoleName returns the name of the role of the hybrid nodes from the outputs of the cluster stack, or ""
// when the cluster has no hybrid nodes.
func hybridRoleName(stacks []cfntypes.Stack) string {
	for _, stack := range stacks {
		for _, output := range stack.Outputs {
			if awssdk.ToString(output.OutputKey) != hybridRoleOutput {
				continue
			}
			arn := awssdk.ToString(output.OutputValue)
			return arn[strings.LastIndex(arn, "/")+1:]
		}
	}
	return ""
}

func clusterStackName(cluster string) string {
	return "eksctl-" + cluster + "-cluster"
}

// allowHybridNodesToListAccessEntries runs after the cluster is created with --hybrid-node-cidrs.
func (o *ClusterOptions) allowHybridNodesToListAccessEntries() error {
	if o.DryRun {
		fmt.Printf("\nHybrid Nodes Dry Run:\nAdd the inline policy %q (eks:ListAccessEntries on this cluster) to the role of the "+
			"hybrid nodes, so that `nodeadm init` can check its access entry\n", hybridAccessPolicyName)
		return nil
	}

	stacks, err := aws.NewCloudformationClient().DescribeStacks(clusterStackName(o.ClusterName))
	if err != nil {
		return fmt.Errorf("the cluster is up, but reading its stack to find the role of the hybrid nodes failed: %w", err)
	}
	role := hybridRoleName(stacks)
	if role == "" {
		return fmt.Errorf("the cluster is up, but its stack has no output %q, so the role of the hybrid nodes did not get "+
			"eks:ListAccessEntries; join with `nodeadm init --skip cluster-access-validation`", hybridRoleOutput)
	}

	cluster, err := aws.NewEKSClient().DescribeCluster(o.ClusterName)
	if err != nil {
		return fmt.Errorf("the cluster is up, but describing it failed: %w", err)
	}

	if err := aws.NewIAMClient().PutRolePolicy(role, hybridAccessPolicyName, hybridAccessPolicy(awssdk.ToString(cluster.Arn))); err != nil {
		return fmt.Errorf("failed to add eks:ListAccessEntries to the role %q of the hybrid nodes: %w", role, err)
	}
	fmt.Printf("Added eks:ListAccessEntries on this cluster to the role %q of the hybrid nodes, for `nodeadm init`\n", role)

	return nil
}

// removeHybridAccessPolicy runs before the cluster is deleted. CloudFormation cannot delete a role that has an
// inline policy the stack does not know.
func removeHybridAccessPolicy(cluster string) error {
	stacks, err := aws.NewCloudformationClient().DescribeStacks(clusterStackName(cluster))
	if err != nil {
		return nil // no cluster stack, nothing to remove
	}
	role := hybridRoleName(stacks)
	if role == "" {
		return nil
	}

	err = aws.NewIAMClient().DeleteRolePolicy(role, hybridAccessPolicyName)
	var notFound *iamtypes.NoSuchEntityException
	if err != nil && !errors.As(err, &notFound) {
		return fmt.Errorf("failed to remove the inline policy %q from the role %q of the hybrid nodes: %w", hybridAccessPolicyName, role, err)
	}
	if err == nil {
		fmt.Printf("Removed the inline policy %q from the role %q of the hybrid nodes\n", hybridAccessPolicyName, role)
	}

	return nil
}
