package ebs_csi

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// The name of the driver in a PersistentVolume that it provisioned.
const driverName = "ebs.csi.aws.com"

// How long the uninstall waits for the driver to finish the volumes it is deleting.
const volumesGoneTimeout = 3 * time.Minute

// PreDependencies on uninstall waits until the driver has deleted the volumes that are on their way out.
//
// The driver is what deletes an EBS volume, some seconds after its PersistentVolumeClaim is deleted. An uninstall
// of an application deletes its claims and returns, and an uninstall of the driver right after it, as the cleanup
// of a demo does, removed the driver before it had deleted the volumes. Seen on 2026-12-25 with the demo of
// Kubecost: two of its four EBS volumes, 32 GiB and 1 GiB, stayed in the account as "available", with no object
// in the cluster that pointed at them.
//
// It is here, and not in the uninstall of the release, because this runs first: with --delete-dependencies the
// IAM role of the driver is deleted before the release, and the driver needs that role to delete a volume.
func (o *EbsCsiOptions) PreDependencies(action application.Action) error {
	if action != application.Uninstall {
		return o.ApplicationOptions.PreDependencies(action)
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return waitForDeletions(client, volumesGoneTimeout, 3*time.Second)
}

// waitForDeletions waits while the driver has a volume to delete, and then says what is left.
//
// A volume that could not be deleted in time stops the uninstall: without the driver nothing would delete it, and
// it would go on costing. A volume that is in use does not: it belongs to an application that is still there, and
// the uninstall says that it stays.
func waitForDeletions(client k8s.Interface, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	said := false
	for {
		leaving, staying, err := volumesOfDriver(client)
		if err != nil {
			return err
		}
		if len(leaving) == 0 {
			if len(staying) > 0 {
				fmt.Printf("%d volumes of the EBS CSI driver stay in the cluster, in use: %s.\n"+
					"Without the driver they cannot be attached to a new Pod, nor deleted with their claim.\n",
					len(staying), strings.Join(staying, ", "))
			}
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the EBS CSI driver has not deleted %d volumes: %s. The driver is kept, "+
				"so that it can finish: look at 'kubectl get pv' and run the uninstall again",
				timeout, len(leaving), strings.Join(leaving, ", "))
		}
		if !said {
			fmt.Printf("Waiting for the EBS CSI driver to delete %d volumes whose claim was deleted...\n", len(leaving))
			said = true
		}
		time.Sleep(interval)
	}
}

// volumesOfDriver returns the PersistentVolumes that the driver provisioned, in two lists: the ones on their way
// out, which the driver still has to delete, and the ones that stay. A volume is on its way out when it is in
// deletion, when it was released by its claim, or when its claim is gone or in deletion, and its reclaim policy
// is Delete. Each one is named with its EBS volume id.
func volumesOfDriver(client k8s.Interface) (leaving, staying []string, err error) {
	ctx := context.Background()

	volumes, err := client.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list the PersistentVolumes: %w", err)
	}

	for _, pv := range volumes.Items {
		if pv.Spec.CSI == nil || pv.Spec.CSI.Driver != driverName {
			continue
		}
		name := fmt.Sprintf("%s (%s)", pv.Name, pv.Spec.CSI.VolumeHandle)

		out, err := onItsWayOut(ctx, client, &pv)
		if err != nil {
			return nil, nil, err
		}
		if out {
			leaving = append(leaving, name)
		} else {
			staying = append(staying, name)
		}
	}
	sort.Strings(leaving)
	sort.Strings(staying)

	return leaving, staying, nil
}

func onItsWayOut(ctx context.Context, client k8s.Interface, pv *corev1.PersistentVolume) (bool, error) {
	if pv.DeletionTimestamp != nil {
		return true, nil
	}
	if pv.Spec.PersistentVolumeReclaimPolicy != corev1.PersistentVolumeReclaimDelete {
		return false, nil
	}
	if pv.Status.Phase == corev1.VolumeReleased || pv.Status.Phase == corev1.VolumeFailed {
		return true, nil
	}

	ref := pv.Spec.ClaimRef
	if ref == nil {
		return false, nil
	}
	claim, err := client.CoreV1().PersistentVolumeClaims(ref.Namespace).Get(ctx, ref.Name, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to read PersistentVolumeClaim %s/%s: %w", ref.Namespace, ref.Name, err)
	}

	return claim.DeletionTimestamp != nil, nil
}
