package cloud_map_mcs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	addonName = "coredns"
	// The Service of the CoreDNS with the multicluster plugin, in the namespace of the controller.
	dnsService = "coredns-multicluster"
	// How long the update of the add-on may take. Seen: 12 seconds.
	addonTimeout = 5 * time.Minute
)

// clusterDNS is the last step of the install and the first of the uninstall: the CoreDNS of the cluster, which
// is what every Pod asks, learns to send the names of clusterset.local to the CoreDNS that knows them.
//
// The project of the controller replaces the CoreDNS of the cluster with a build that has the multicluster
// plugin. On EKS that Deployment belongs to the coredns add-on, which would put its own image back. So the
// CoreDNS of the cluster stays as EKS manages it, a second one with the plugin runs next to the controller, and
// the add-on gets one more server block in its Corefile, through its configuration values, that forwards the zone.
type clusterDNS struct {
	dryRun bool
}

func (d *clusterDNS) Install(options application.Options) error {
	o := options.Common()
	if d.dryRun {
		fmt.Printf("\nCluster DNS Dry Run:\nWill add a server block for %s to the Corefile of the %s add-on, which "+
			"forwards to the Service %q\n", zone, addonName, dnsService)

		return nil
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	svc, err := client.CoreV1().Services(o.Namespace).Get(context.Background(), dnsService, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to read the Service %s: %w", dnsService, err)
	}
	live, err := client.CoreV1().ConfigMaps("kube-system").Get(context.Background(), addonName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to read the Corefile of the cluster: %w", err)
	}

	eksClient := aws.NewEKSClient()
	addon, err := eksClient.DescribeAddon(o.ClusterName, addonName)
	if err != nil {
		return fmt.Errorf("failed to describe the %s add-on: %w", addonName, err)
	}
	current := awssdk.ToString(addon.ConfigurationValues)

	values, err := valuesWithZone(current, live.Data["Corefile"], svc.Spec.ClusterIP)
	if err != nil {
		return err
	}
	if sameValues(values, current) {
		fmt.Printf("The Corefile of the %s add-on already forwards %s to %s\n", addonName, zone, svc.Spec.ClusterIP)

		return nil
	}

	fmt.Printf("Adding %s to the Corefile of the %s add-on, forwarded to %s...\n", zone, addonName, svc.Spec.ClusterIP)

	return updateAddon(eksClient, o.ClusterName, values)
}

func (d *clusterDNS) Uninstall(options application.Options) error {
	o := options.Common()

	eksClient := aws.NewEKSClient()
	addon, err := eksClient.DescribeAddon(o.ClusterName, addonName)
	if err != nil {
		var notFound *ekstypes.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return nil
		}

		return fmt.Errorf("failed to describe the %s add-on: %w", addonName, err)
	}

	values, changed, err := valuesWithoutZone(awssdk.ToString(addon.ConfigurationValues))
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}

	fmt.Printf("Taking %s out of the Corefile of the %s add-on...\n", zone, addonName)

	return updateAddon(eksClient, o.ClusterName, values)
}

func (d *clusterDNS) SetDryRun() {
	d.dryRun = true
}

func (d *clusterDNS) Type() application.InstallerType {
	return application.ManifestInstaller
}

// updateAddon sets the configuration values of the add-on and waits for that update to end. It follows the
// update and not the status of the add-on, which still says ACTIVE for a moment after the update is accepted.
func updateAddon(eksClient *aws.EKSClient, cluster, values string) error {
	updateID, err := eksClient.UpdateAddonConfiguration(cluster, addonName, values)
	if err != nil {
		return fmt.Errorf("failed to update the %s add-on: %w", addonName, err)
	}

	for deadline := time.Now().Add(addonTimeout); time.Now().Before(deadline); {
		time.Sleep(5 * time.Second)

		update, err := eksClient.DescribeAddonUpdate(cluster, addonName, updateID)
		if err != nil {
			return fmt.Errorf("failed to describe update %s of the %s add-on: %w", updateID, addonName, err)
		}

		switch update.Status {
		case ekstypes.UpdateStatusSuccessful:
			return nil
		case ekstypes.UpdateStatusFailed, ekstypes.UpdateStatusCancelled:
			return fmt.Errorf("update %s of the %s add-on ended as %s%s", updateID, addonName, update.Status, reasons(update.Errors))
		}
	}

	return fmt.Errorf("timed out waiting for update %s of the %s add-on", updateID, addonName)
}

func reasons(details []ekstypes.ErrorDetail) string {
	messages := []string{}
	for _, d := range details {
		messages = append(messages, awssdk.ToString(d.ErrorMessage))
	}
	if len(messages) == 0 {
		return ""
	}

	return ": " + strings.Join(messages, "; ")
}

// sameValues reports whether two sets of configuration values say the same, whatever their format.
func sameValues(a, b string) bool {
	left, errA := readValues(a)
	right, errB := readValues(b)
	if errA != nil || errB != nil {
		return false
	}
	x, _ := writeValues(left)
	y, _ := writeValues(right)

	return x == y
}
