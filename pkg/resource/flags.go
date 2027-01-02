package resource

import (
	"fmt"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/defaultcluster"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/spf13/cobra"
)

// NewClusterFlag is the -c flag of a resource command. required is true for a command that works on one
// cluster: given no -c, it takes the default cluster (see the defaultcluster package). A command with
// required false works with no cluster at all, for example a list of every subnet of the Region.
func (o *CommonOptions) NewClusterFlag(action Action, required bool) *cmd.StringFlag {
	description := fmt.Sprintf("cluster to %s resource", action)
	if required {
		description += defaultcluster.FlagNote
	}

	flag := &cmd.StringFlag{
		CommandFlag: cmd.CommandFlag{
			Name:        "cluster",
			Description: description,
			Shorthand:   "c",
			Validate: func(cmd *cobra.Command, args []string) error {
				if !required && o.ClusterName == "" {
					return nil
				}

				if o.ClusterName == "" {
					name, err := defaultcluster.Resolve(action == Delete)
					if err != nil {
						// The message says what to do. The usage of the command, which cobra prints before
						// an error of a flag, would push it off the screen.
						cmd.SilenceUsage = true
						return err
					}
					o.ClusterName = name
				}

				cluster, err := aws.NewEKSClient().DescribeCluster(o.ClusterName)
				if err != nil {
					return aws.FormatErrorAsMessageOnly(err)
				}

				kubeContext, err := kubernetes.KubeContextForCluster(cluster)
				if err != nil {
					return err
				}
				if kubeContext == "" {
					return fmt.Errorf("cluster %q not found in Kubeconfig", o.ClusterName)
				}

				o.Cluster = cluster
				o.KubeContext = kubeContext
				o.KubernetesVersion = awssdk.ToString(cluster.Version)

				o.Account = aws.AccountId()
				o.Partition = aws.Partition()
				o.Region = aws.Region()

				return nil
			},
		},
		Option: &o.ClusterName,
	}
	return flag
}

func (o *CommonOptions) NewDryRunFlag() *cmd.BoolFlag {
	flag := &cmd.BoolFlag{
		CommandFlag: cmd.CommandFlag{
			Name:        "dry-run",
			Description: "don't create, just print out all creation steps",
		},
		Option: &o.DryRun,
	}
	return flag
}

func (o *CommonOptions) NewNamespaceFlag(action Action) *cmd.StringFlag {
	flag := &cmd.StringFlag{
		CommandFlag: cmd.CommandFlag{
			Name:        "namespace",
			Description: fmt.Sprintf("namespace to %s resource", action),
			Shorthand:   "n",
		},
		Option: &o.Namespace,
	}
	return flag
}
