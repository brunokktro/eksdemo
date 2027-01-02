package karpenter

import (
	"fmt"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource/ssm/parameter"
	"github.com/spf13/cobra"
)

type KarpenterOptions struct {
	application.ApplicationOptions

	AMIFamily        string
	AMISelectorIDs   []string
	ConsolidateAfter string
	EnableSpotToSpot bool
	ExpireAfter      string
	Replicas         int
}

// PreDependencies on uninstall removes the NodePools and the EC2NodeClasses while the controller still runs. Left
// in the cluster, an EC2NodeClass keeps its instance profile, which keeps the node role from being deleted, and its
// finalizer makes a later `delete cluster` wait for a controller that is gone.
//
// On install it stops on a cluster that only reads the aws-auth ConfigMap: the node role gets its access to the
// cluster through an EKS access entry.
func (o *KarpenterOptions) PreDependencies(action application.Action) error {
	if action == application.Install {
		if err := accessEntriesSupported(o.Cluster, o.ClusterName); err != nil {
			return err
		}
	}

	if action != application.Uninstall || application.IsAutoMode(o.Cluster) {
		return o.ApplicationOptions.PreDependencies(action)
	}

	return DeleteCustomResources(o.KubeContext())
}

func accessEntriesSupported(cluster *ekstypes.Cluster, name string) error {
	if cluster == nil || cluster.AccessConfig == nil ||
		cluster.AccessConfig.AuthenticationMode != ekstypes.AuthenticationModeConfigMap {
		return nil
	}
	return fmt.Errorf("cluster %q uses authentication mode CONFIG_MAP, which does not support access entries, and "+
		"the nodes of Karpenter join the cluster through one; "+
		"run: aws eks update-cluster-config --name %s --access-config authenticationMode=API_AND_CONFIG_MAP",
		name, name)
}

func newOptions() (options *KarpenterOptions, flags cmd.Flags) {
	options = &KarpenterOptions{
		ApplicationOptions: application.ApplicationOptions{
			PodIdentitySupported: true,
			Namespace:            "karpenter",
			ServiceAccount:       "karpenter",
			BuiltIntoAutoMode: "Auto Mode adds and removes nodes with its own Karpenter. " +
				"To choose instance types, create a NodePool that points to the NodeClass named \"default\"",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.15.4",
				Latest:        "1.15.4",
				PreviousChart: "1.0.5",
				Previous:      "1.0.5",
			},
		},
		AMIFamily:        "AL2023",
		ConsolidateAfter: "1m",
		ExpireAfter:      "720h",
		Replicas:         1,
	}

	flags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "ami-family",
				Description: "node class AMI family",
				Shorthand:   "a",
				Validate: func(_ *cobra.Command, _ []string) error {
					eksVersion := awssdk.ToString(options.Common().Cluster.Version)
					ssm := parameter.NewGetter(aws.NewSSMClient())

					if strings.EqualFold(options.AMIFamily, "AL2") {
						options.AMIFamily = "AL2"

						al2AMI, err := ssm.GetEKSOptimizedAL2AMI(eksVersion)
						if err != nil {
							return err
						}
						al2Arm64AMI, err := ssm.GetEKSOptimizedAL2Arm64AMI(eksVersion)
						if err != nil {
							return err
						}

						options.AMISelectorIDs = append(options.AMISelectorIDs, al2AMI, al2Arm64AMI)

						return nil
					}
					if strings.EqualFold(options.AMIFamily, "AL2023") {
						options.AMIFamily = "AL2023"

						al2023AMI, err := ssm.GetEKSOptimizedAL2023AMI(eksVersion)
						if err != nil {
							return err
						}
						al2023Arm64AMI, err := ssm.GetEKSOptimizedAL2023Arm64AMI(eksVersion)
						if err != nil {
							return err
						}

						options.AMISelectorIDs = append(options.AMISelectorIDs, al2023AMI, al2023Arm64AMI)
						return nil
					}
					if strings.EqualFold(options.AMIFamily, "Bottlerocket") {
						options.AMIFamily = "Bottlerocket"

						bottlerocketAMI, err := ssm.GetBottlerocketAMI(eksVersion)
						if err != nil {
							return err
						}

						bottlerocketArm64AMI, err := ssm.GetBottlerocketArm64AMI(eksVersion)
						if err != nil {
							return err
						}

						options.AMISelectorIDs = append(options.AMISelectorIDs, bottlerocketAMI, bottlerocketArm64AMI)
					}
					return nil
				},
			},
			Option:  &options.AMIFamily,
			Choices: []string{"AL2", "AL2023", "Bottlerocket"},
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "consolidate-after",
				Description: "time after a pod is scheduled/removed before considering the node consolidatable",
			},
			Option: &options.ConsolidateAfter,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "enable-spottospot",
				Description: "enables the spot to spot consolidation feature",
			},
			Option: &options.EnableSpotToSpot,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "expire-after",
				Description: "time a node can live on the cluster before being deleted",
			},
			Option: &options.ExpireAfter,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "number of replicas for the controller deployment",
			},
			Option: &options.Replicas,
		},
	}
	return
}
