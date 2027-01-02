package pod_identity

import (
	"errors"
	"fmt"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/podidentity"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

const agentAddon = podidentity.AgentAddon

// agentManager makes sure the cluster has the EKS Pod Identity Agent, the DaemonSet that hands the credentials
// of the IAM role to the Pods. EKS Auto Mode has it built in. The add-on is left in place on delete: other
// applications of the cluster may depend on it, and it goes away with the cluster.
type agentManager struct {
	resource.EmptyInit
	resource.DryRun
	resource.UpdateNotSupported
}

func (m *agentManager) Create(options resource.Options) error {
	o := options.Common()

	if m.DryRun.DryRun {
		fmt.Printf("\nEKS Pod Identity Agent Dry Run:\nWill create the EKS add-on %q unless the cluster has it or runs EKS Auto Mode\n", agentAddon)
		return nil
	}

	return podidentity.EnsureAgent(o.Cluster, o.ClusterName)
}

func (m *agentManager) Delete(_ resource.Options) error {
	return nil
}

// associationManager links the service account of the example to its IAM role. The link is an object of the EKS
// API, not of Kubernetes: the service account itself carries no annotation.
type associationManager struct {
	resource.EmptyInit
	resource.DryRun
	resource.UpdateNotSupported
}

func roleArn(o *resource.CommonOptions) string {
	return fmt.Sprintf("arn:%s:iam::%s:role/%s", o.Partition, o.Account, roleName(o.ClusterName))
}

func (m *associationManager) Create(options resource.Options) error {
	o := options.Common()

	if m.DryRun.DryRun {
		fmt.Printf("\nEKS Pod Identity Association Dry Run:\nEKS API Call %q with request parameters:\n", "CreatePodIdentityAssociation")
		fmt.Printf("clusterName: %q\nnamespace: %q\nserviceAccount: %q\nroleArn: %q\n", o.ClusterName, o.Namespace, o.ServiceAccount, roleArn(o))
		return nil
	}

	client := aws.NewEKSClient()

	existing, err := client.ListPodIdentityAssociations(o.ClusterName, o.Namespace, o.ServiceAccount)
	if err != nil {
		return fmt.Errorf("failed to list the Pod Identity associations: %w", err)
	}
	if len(existing) > 0 {
		fmt.Printf("Pod Identity association of service account %q in namespace %q already exists\n", o.ServiceAccount, o.Namespace)
		return nil
	}

	fmt.Printf("Creating the Pod Identity association of service account %q in namespace %q with role %q\n",
		o.ServiceAccount, o.Namespace, roleName(o.ClusterName))

	// The role was created a moment ago, and EKS may not see it yet.
	for attempt := 1; ; attempt++ {
		err = client.CreatePodIdentityAssociation(o.ClusterName, o.Namespace, o.ServiceAccount, roleArn(o))

		var invalid *types.InvalidParameterException
		if err == nil || attempt == 6 || !errors.As(err, &invalid) {
			break
		}
		time.Sleep(5 * time.Second)
	}
	if err != nil {
		return fmt.Errorf("failed to create the Pod Identity association: %w", err)
	}

	return nil
}

func (m *associationManager) Delete(options resource.Options) error {
	o := options.Common()
	client := aws.NewEKSClient()

	existing, err := client.ListPodIdentityAssociations(o.ClusterName, o.Namespace, o.ServiceAccount)
	if err != nil {
		return fmt.Errorf("failed to list the Pod Identity associations: %w", err)
	}

	for _, association := range existing {
		fmt.Printf("Deleting the Pod Identity association %q\n", awssdk.ToString(association.AssociationId))
		if err := client.DeletePodIdentityAssociation(o.ClusterName, awssdk.ToString(association.AssociationId)); err != nil {
			return fmt.Errorf("failed to delete the Pod Identity association: %w", err)
		}
	}

	return nil
}
