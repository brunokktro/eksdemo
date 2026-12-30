package kubevirt_windows

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/kubevirt"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"
)

// Docs:    https://kubevirt.io/user-guide/user_workloads/startup_scripts/#sysprep
// Images:  https://www.microsoft.com/evalcenter/evaluate-windows-server-2025 (and -2022)
// Drivers: https://quay.io/repository/kubevirt/virtio-container-disk
// Version: Latest is Windows Server 2025, Previous is Windows Server 2022 (as of 12/26/26)

// Release is what differs between the two Windows Server releases, as measured on 2026-12-26. The template of the
// machine reads it through the Release method of the options, so the type is exported with its fields.
type Release struct {
	// The evaluation image of Microsoft: a disk with Windows installed and not set up yet, free for 180 days.
	URL string
	// The size of the volume: the size of the disk inside the image (64 and 40 GiB), and room for the file system.
	Disk string
	// The 2025 image boots with UEFI, the 2022 one with BIOS.
	UEFI bool
	// Windows Server 2025 has no driver for the network card that KubeVirt emulates for Windows (e1000e): the
	// machine booted with no network. It gets the paravirtual card, with its driver from a CD.
	Virtio bool
}

var releases = map[string]Release{
	"2025": {
		URL:    "https://software-static.download.prss.microsoft.com/dbazure/888969d5-f34g-4e03-ac9d-1f9786c66749/26100.1742.amd64fre.ge_release_svc_refresh.240906-0331_server_serverdatacentereval_en-us.vhdx",
		Disk:   "70Gi",
		UEFI:   true,
		Virtio: true,
	},
	"2022": {
		URL:  "https://software-download.microsoft.com/download/pr/20348.169.amd64fre.fe_release_svc_refresh.210806-2348_server_serverdatacentereval_en-us.vhd",
		Disk: "45Gi",
	},
}

type Options struct {
	application.ApplicationOptions

	AdminPassword string
	DiskSize      string
	DriversImage  string
	ImageURL      string
	Memory        string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "2025",
				Previous: "2022",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "vms",
		},
		DriversImage: "quay.io/kubevirt/virtio-container-disk:v1.10.0",
		Memory:       "4Gi",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "kubevirt-windows",
			Description: "A Windows Server virtual machine with IIS behind a Service, from the evaluation image of Microsoft",
			Aliases:     []string{"windows-vm"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "admin-pass",
					Description: "password of the Administrator of the virtual machine",
					Required:    true,
					Shorthand:   "P",
				},
				Option: &options.AdminPassword,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "memory",
					Description: "memory of the virtual machine",
				},
				Option: &options.Memory,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "image-url",
					Description: "address of another VHD or VHDX of that release of Windows Server, such as one in another language",
				},
				Option: &options.ImageURL,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "disk-size",
					Description: "size of the volume, when the disk inside the image of --image-url is larger",
				},
				Option: &options.DiskSize,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "drivers-image",
					Description: "container image with the virtio drivers for Windows, for the release of KubeVirt in the cluster",
				},
				Option: &options.DriversImage,
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.ManifestInstaller{
				AppName: "example-kubevirt-windows",
				ResourceTemplate: &template.TextTemplate{
					Template: manifestTemplate,
				},
			},
			After: waitUntilGone,
		},

		Options: options,
	}
}

// Release is what the template needs to know about the release of Windows Server of --version.
func (o *Options) Release() Release {
	return releases[o.Version]
}

func (o *Options) PreInstall() error {
	r, ok := releases[o.Version]
	if !ok {
		return fmt.Errorf("--version is 2025 or 2022, the releases of Windows Server that were run, not %q", o.Version)
	}
	if err := checkPassword(o.AdminPassword); err != nil {
		return err
	}
	if _, err := resource.ParseQuantity(o.Memory); err != nil {
		return fmt.Errorf("--memory %q is not a quantity as 4Gi", o.Memory)
	}
	if o.ImageURL == "" {
		o.ImageURL = r.URL
	}
	if !strings.HasPrefix(o.ImageURL, "https://") {
		return fmt.Errorf("--image-url is an https address of a VHD or VHDX")
	}
	if o.DiskSize == "" {
		o.DiskSize = r.Disk
	}
	if _, err := resource.ParseQuantity(o.DiskSize); err != nil {
		return fmt.Errorf("--disk-size %q is not a quantity as 70Gi", o.DiskSize)
	}
	if o.DryRun {
		return nil
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	if err := requirements(client, dynamicClient, o.ClusterName); err != nil {
		return err
	}

	// A machine created while KubeVirt restarts its API is refused, and the release is left half installed.
	return kubevirt.WaitUntilAccepted(dynamicClient, 3, 3*time.Minute, 3*time.Second)
}

// checkPassword refuses a password that Windows would refuse. Windows Server asks for three of the four kinds of
// character, and with a password it does not take the setup stops at a screen that asks for another one, with the
// machine running and nothing that says why from outside.
func checkPassword(password string) error {
	var lower, upper, digit, other int
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			lower = 1
		case unicode.IsUpper(r):
			upper = 1
		case unicode.IsDigit(r):
			digit = 1
		default:
			other = 1
		}
	}
	if len(password) < 8 || lower+upper+digit+other < 3 {
		return fmt.Errorf("--admin-pass needs 8 characters or more, of three of these kinds: lower case, upper case, " +
			"digits, symbols. Windows Server refuses a simpler one, and its setup would stop and wait at the console")
	}
	if strings.ContainsAny(password, "\r\n") {
		return fmt.Errorf("--admin-pass cannot have a line break")
	}

	return nil
}

var (
	kubevirtsGVR = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "kubevirts"}
	cdisGVR      = schema.GroupVersionResource{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "cdis"}
	instancesGVR = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances"}
	volumesGVR   = schema.GroupVersionResource{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datavolumes"}
)

const defaultClassAnnotation = "storageclass.kubernetes.io/is-default-class"

// requirements stops before anything is created when one of the three things the example stands on is missing.
// Each one, when missing, would leave the machine waiting for ever with no error: no KubeVirt to run it, no
// importer to fill its disk, or no StorageClass to create the volume.
func requirements(client k8s.Interface, dynamicClient dynamic.Interface, cluster string) error {
	ctx := context.Background()

	if list, err := dynamicClient.Resource(kubevirtsGVR).List(ctx, metav1.ListOptions{}); err != nil || len(list.Items) == 0 {
		return fmt.Errorf("KubeVirt is not installed in cluster %q. Install it first, on a node that can run virtual "+
			"machines: eksdemo create nodegroup kvm -c %s -i c8i.2xlarge --nested-virtualization, then "+
			"eksdemo install kubevirt -c %s", cluster, cluster, cluster)
	}
	if list, err := dynamicClient.Resource(cdisGVR).List(ctx, metav1.ListOptions{}); err != nil || len(list.Items) == 0 {
		return fmt.Errorf("the Containerized Data Importer is not installed in cluster %q, and it is what downloads "+
			"the image of Windows into the volume. Install it first with: eksdemo install kubevirt-cdi -c %s", cluster, cluster)
	}

	classes, err := client.StorageV1().StorageClasses().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list the StorageClasses: %w", err)
	}
	for _, class := range classes.Items {
		if class.Annotations[defaultClassAnnotation] == "true" {
			return nil
		}
	}

	return fmt.Errorf("cluster %q has no default StorageClass, and the disk of the virtual machine is a volume. "+
		"Install one with: eksdemo install storage-ebs-csi -c %s", cluster, cluster)
}

// waitUntilGone returns when the machine has stopped and its volume is gone. The uninstall deletes the
// VirtualMachine and the DataVolume, and then KubeVirt shuts the machine down and the storage driver deletes the
// EBS volume. An uninstall of KubeVirt, of the importer or of the storage driver right after this one, as a
// script or an agent does, would find them still going away, and a driver removed too soon leaves the volume in
// the account.
func waitUntilGone(options application.Options) error {
	client, err := kubernetes.DynamicClient(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	fmt.Println("Waiting for the virtual machine to stop and for its volume to be deleted...")

	return waitFor(client, options.Common().Namespace, 5*time.Minute, 3*time.Second)
}

func waitFor(client dynamic.Interface, namespace string, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		left, err := leftOf(client, namespace)
		if err != nil {
			return err
		}
		if left == "" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the Windows virtual machine is not gone: %s. Keep KubeVirt, the importer and "+
				"the storage driver installed until it is: see 'kubectl -n %s get vmi,datavolumes,pvc'", timeout, left, namespace)
		}
		time.Sleep(interval)
	}
}

// leftOf says what of the example is still in the namespace, or nothing.
func leftOf(client dynamic.Interface, namespace string) (string, error) {
	ctx := context.Background()

	for _, kind := range []struct {
		gvr  schema.GroupVersionResource
		what string
	}{{instancesGVR, "the instance of the machine"}, {volumesGVR, "the DataVolume of its disk"}} {
		_, err := client.Resource(kind.gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
		// Not there, or no such kind at all because KubeVirt or the importer is gone: nothing to wait for.
		if api_errors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to get %s: %w", kind.what, err)
		}
		return kind.what + " is still there", nil
	}

	claims := schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}
	_, err := client.Resource(claims).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get the claim of the disk: %w", err)
	}

	return "the claim of its disk is still there", nil
}
