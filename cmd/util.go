package cmd

import (
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/defaultcluster"
	"github.com/brunokktro/eksdemo/pkg/util"
	"github.com/spf13/cobra"
)

var clusterName string
var namespace string

var utilCmd = &cobra.Command{
	Use:     "utils",
	Short:   "Utility commands",
	Aliases: []string{"util"},
}

var enablePrefixAssignmentCmd = &cobra.Command{
	Use:     "enable-prefix-assignment",
	Short:   "Enable Prefix Assignmenr with VPC CNI",
	Aliases: []string{"enable-prefix"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := useDefaultCluster(); err != nil {
			return err
		}
		cluster, err := aws.NewEKSClient().DescribeCluster(clusterName)
		if err != nil {
			return err
		}
		return util.EnablePrefixAssignment(cluster)
	},
}

var enableSecurityGroupsForPodsCmd = &cobra.Command{
	Use:     "enable-sg-for-pods",
	Short:   "Enable Security Groups for Pods with VPC CNI",
	Aliases: []string{"enable-sgpods"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := useDefaultCluster(); err != nil {
			return err
		}
		cluster, err := aws.NewEKSClient().DescribeCluster(clusterName)
		if err != nil {
			return err
		}
		return util.EnableSecurityGroupsForPods(cluster)
	},
}

var serviceAccountToken = &cobra.Command{
	Use:     "service-account-token SERVICE_ACCOUNT",
	Short:   "Print out the token for the service account",
	Aliases: []string{"sa-token"},
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := useDefaultCluster(); err != nil {
			return err
		}
		cluster, err := aws.NewEKSClient().DescribeCluster(clusterName)
		if err != nil {
			return err
		}
		return util.ServiceAccountToken(cluster, namespace, args[0])
	},
}

var tagSubnetsCmd = &cobra.Command{
	Use:     "tag-subnets",
	Short:   "Add kubernetes.io/cluster/<cluster-name> tag to private VPC subnets",
	Aliases: []string{"tag-subnet"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := useDefaultCluster(); err != nil {
			return err
		}
		_, err := aws.NewEKSClient().DescribeCluster(clusterName)
		if err != nil {
			return err
		}

		return util.TagSubnets(clusterName)
	},
}

// useDefaultCluster sets clusterName when the command was given no -c. None of these commands deletes.
func useDefaultCluster() error {
	if clusterName != "" {
		return nil
	}

	name, err := defaultcluster.Resolve(false)
	if err != nil {
		return err
	}
	clusterName = name

	return nil
}

func init() {
	rootCmd.AddCommand(utilCmd)
	utilCmd.AddCommand(tagSubnetsCmd)
	utilCmd.AddCommand(enablePrefixAssignmentCmd)
	utilCmd.AddCommand(enableSecurityGroupsForPodsCmd)
	utilCmd.AddCommand(serviceAccountToken)

	tagSubnetsCmd.Flags().StringVarP(&clusterName, "cluster", "c", "", "cluster"+defaultcluster.FlagNote)

	enablePrefixAssignmentCmd.Flags().StringVarP(&clusterName, "cluster", "c", "", "cluster"+defaultcluster.FlagNote)

	enableSecurityGroupsForPodsCmd.Flags().StringVarP(&clusterName, "cluster", "c", "", "cluster"+defaultcluster.FlagNote)

	serviceAccountToken.Flags().StringVarP(&clusterName, "cluster", "c", "", "cluster"+defaultcluster.FlagNote)
	serviceAccountToken.Flags().StringVarP(&namespace, "namespace", "n", "", "namespace (required)")
	serviceAccountToken.MarkFlagRequired("namespace")
}
