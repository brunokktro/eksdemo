package nodegroup

import (
	"fmt"
	"strings"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

// The add-ons that make a node of a node group ready: the one that gives it a network, and the one that makes
// the Services reachable from it.
var nodeAddons = []string{"vpc-cni", "kube-proxy"}

// checkAutoMode refuses a node group on a cluster that runs EKS Auto Mode with no add-on for the nodes of a node
// group. Auto Mode brings the network of the nodes it adds itself, and a cluster created with --auto-mode has
// neither add-on. Seen on 2026-12-26 with the Graviton demo: the node group was created, its node joined and
// stayed NotReady, and the command waited until the stack of the node group timed out.
func checkAutoMode(cluster *ekstypes.Cluster, name string, listAddons func(cluster string) ([]string, error)) error {
	if cluster == nil || cluster.ComputeConfig == nil || cluster.ComputeConfig.Enabled == nil || !*cluster.ComputeConfig.Enabled {
		return nil
	}

	addons, err := listAddons(name)
	if err != nil {
		return fmt.Errorf("failed to list the add-ons of cluster %q: %w", name, err)
	}
	installed := map[string]bool{}
	for _, addon := range addons {
		installed[addon] = true
	}
	var missing []string
	for _, addon := range nodeAddons {
		if !installed[addon] {
			missing = append(missing, addon)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	return fmt.Errorf("cluster %q runs EKS Auto Mode and has no %s add-on, so the nodes of a node group would join "+
		"and never get ready. Auto Mode adds the nodes itself: ask for the architecture or the instance type in the "+
		"Pod, with a nodeSelector such as kubernetes.io/arch: arm64, or in a NodePool",
		name, strings.Join(missing, " and no "))
}
