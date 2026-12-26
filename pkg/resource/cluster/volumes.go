package cluster

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The EBS volumes of a cluster that is deleted with its claims still there.
//
// A PersistentVolume with the reclaim policy Delete is an EBS volume that the driver deletes when its claim is
// deleted. `delete cluster` deletes no claim: the nodes go, the volumes are detached and they stay in the account
// as "available", with nothing left that would ever delete them, and they go on costing. They carry no tag with
// the name of the cluster, so they are not found afterwards either. So the delete reads the volumes of the cluster
// before it goes, and deletes the ones that are still there after it is gone.

// The names of the EBS CSI driver in a PersistentVolume: the add-on or the chart, and the one of EKS Auto Mode.
var ebsDrivers = map[string]bool{"ebs.csi.aws.com": true, "ebs.csi.eks.amazonaws.com": true}

// How long the delete waits for a volume to be detached from a node that is being terminated.
const volumeDetachTimeout = 10 * time.Minute

// clusterVolume is an EBS volume that the cluster would have deleted with its claim.
type clusterVolume struct {
	ID    string
	Claim string // namespace/name, for the message
}

// volumesOfClaims lists the EBS volumes with the reclaim policy Delete. A volume with the policy Retain is not
// listed: whoever set it said that the volume outlives its claim.
func volumesOfClaims(client k8s.Interface) ([]clusterVolume, error) {
	pvs, err := client.CoreV1().PersistentVolumes().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the PersistentVolumes: %w", err)
	}

	var volumes []clusterVolume
	for _, pv := range pvs.Items {
		csi := pv.Spec.CSI
		if csi == nil || !ebsDrivers[csi.Driver] || !strings.HasPrefix(csi.VolumeHandle, "vol-") {
			continue
		}
		if pv.Spec.PersistentVolumeReclaimPolicy != corev1.PersistentVolumeReclaimDelete {
			continue
		}

		claim := "no claim"
		if ref := pv.Spec.ClaimRef; ref != nil {
			claim = ref.Namespace + "/" + ref.Name
		}
		volumes = append(volumes, clusterVolume{ID: csi.VolumeHandle, Claim: claim})
	}
	sort.Slice(volumes, func(i, j int) bool { return volumes[i].ID < volumes[j].ID })

	return volumes, nil
}

// volumeAPI is what the delete needs from EC2.
type volumeAPI interface {
	DescribeVolumes(id string) ([]types.Volume, error)
	DeleteVolume(id string) error
}

// deleteVolumes deletes the volumes that are still in the account, and returns a line for each one it deleted. A
// volume that is gone already is not an error: the driver deleted it, or EKS Auto Mode did. A volume that is
// still attached when the time is over is one, with its id, since nothing else would delete it.
func deleteVolumes(api volumeAPI, volumes []clusterVolume, timeout, interval time.Duration) (deleted []string, err error) {
	var attached []string
	deadline := time.Now().Add(timeout)

	for _, v := range volumes {
		for {
			found, err := api.DescribeVolumes(v.ID)
			if err != nil {
				return deleted, fmt.Errorf("failed to describe volume %q: %w", v.ID, err)
			}
			if len(found) == 0 || found[0].State == types.VolumeStateDeleting || found[0].State == types.VolumeStateDeleted {
				break
			}

			if found[0].State == types.VolumeStateAvailable {
				if err := api.DeleteVolume(v.ID); err != nil {
					return deleted, fmt.Errorf("failed to delete volume %q of the claim %s: %w", v.ID, v.Claim, err)
				}
				deleted = append(deleted, fmt.Sprintf("%s (%d GiB) of the claim %s", v.ID, awssdk.ToInt32(found[0].Size), v.Claim))
				break
			}

			if !time.Now().Before(deadline) {
				attached = append(attached, fmt.Sprintf("%s of the claim %s (%s)", v.ID, v.Claim, found[0].State))
				break
			}
			time.Sleep(interval)
		}
	}

	if len(attached) > 0 {
		return deleted, fmt.Errorf("these EBS volumes of the cluster are still attached, so they were not deleted and "+
			"they go on costing: %s. Delete them with `eksdemo delete volume <id>` once they are available",
			strings.Join(attached, ", "))
	}

	return deleted, nil
}
