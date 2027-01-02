// Package defaultcluster chooses the cluster of a command that was given none with -c.
//
// The rule, in the order it is applied:
//
//  1. The Region has one cluster: that one.
//  2. It has more than one, and the command deletes or uninstalls: no default. The command stops and lists
//     the clusters, so that nothing is ever removed from a cluster that was not named.
//  3. It has more than one: the cluster of the current context of the kubeconfig, as kubectl and Helm do, when
//     it is one of them.
//
// Whatever is chosen is said on the standard error, so the standard output of the command stays as it is
// with -c.
package defaultcluster

import (
	"fmt"
	"os"
	"sort"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
)

// FlagNote is what the help of a -c flag says after its description.
const FlagNote = " (default: the only cluster of the Region, or the one of the current kubeconfig context)"

// Pick applies the rule. current is the name of the cluster of the current kubeconfig context, or "" when
// that context is not a cluster of the Region. It returns the cluster and why it was chosen.
func Pick(region string, clusters []string, current string, removes bool) (name, why string, err error) {
	names := append([]string{}, clusters...)
	sort.Strings(names)
	list := strings.Join(names, ", ")

	switch {
	case len(names) == 0:
		return "", "", fmt.Errorf("no cluster in %s to use without -c. Create one with: eksdemo create cluster <name>. "+
			"For a cluster of another Region: --region <region>", region)

	case len(names) == 1:
		return names[0], fmt.Sprintf("the only one in %s", region), nil

	case removes:
		return "", "", fmt.Errorf("%d clusters in %s (%s): say which one with -c <cluster>. Without -c, a delete or "+
			"an uninstall goes ahead only when the Region has one cluster", len(names), region, list)
	}

	for _, n := range names {
		if n == current {
			return n, fmt.Sprintf("the current context of the kubeconfig (%s has %d clusters)", region, len(names)), nil
		}
	}

	return "", "", fmt.Errorf("%d clusters in %s (%s), and the current context of the kubeconfig is none of them: "+
		"say which one with -c <cluster>, or choose one with: eksdemo use-context <cluster>", len(names), region, list)
}

// Resolve returns the cluster for a command that was given none. removes is true for a command that deletes
// or uninstalls.
func Resolve(removes bool) (string, error) {
	eks := aws.NewEKSClient()

	clusters, err := eks.ListClusters()
	if err != nil {
		return "", fmt.Errorf("listing the clusters of %s to choose one failed: %w", aws.Region(), err)
	}

	current := ""
	if len(clusters) > 1 && !removes {
		current = clusterOfCurrentContext(eks, clusters)
	}

	name, why, err := Pick(aws.Region(), clusters, current, removes)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(os.Stderr, "Using cluster %q, %s\n", name, why)

	return name, nil
}

// clusterOfCurrentContext returns the cluster whose API server is the one of the current kubeconfig context,
// or "". The endpoint is compared and not the name of the context, which eksctl, the AWS CLI and eksdemo
// each write in their own way.
func clusterOfCurrentContext(eks *aws.EKSClient, clusters []string) string {
	server := kubernetes.ClusterURLForCurrentContext()
	if server == "" {
		return ""
	}

	for _, name := range clusters {
		cluster, err := eks.DescribeCluster(name)
		if err != nil {
			continue
		}
		if awssdk.ToString(cluster.Endpoint) == server {
			return name
		}
	}

	return ""
}
