package kubevirt

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs:    https://kubevirt.io/user-guide/storage/containerized_data_importer/
// GitHub:  https://github.com/kubevirt/containerized-data-importer
// Version: Latest is v1.67.0 (as of 12/26/26)

// The two manifests of a release of the Containerized Data Importer: its operator, and the object that asks the
// operator for the importer.
const (
	cdiOperatorURL = "https://github.com/kubevirt/containerized-data-importer/releases/download/%s/cdi-operator.yaml"
	cdiObjectURL   = "https://github.com/kubevirt/containerized-data-importer/releases/download/%s/cdi-cr.yaml"
	cdiNamespace   = "cdi"
)

var cdisGVR = schema.GroupVersionResource{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "cdis"}

// NewCDIApp is the Containerized Data Importer: the part of KubeVirt that fills a volume with the disk of a
// virtual machine, from a URL or from another volume. A virtual machine that boots from a container image, such
// as the Linux one of the example, does not need it. One that boots from a disk image of a vendor does.
func NewCDIApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "kubevirt-cdi",
			Description: "Containerized Data Importer: fills a volume with the disk image of a virtual machine, from a URL",
			Aliases:     []string{"cdi"},
		},

		Installer: &cdiInstaller{},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "v1.67.0",
				Previous: "v1.66.1",
			},
			// The manifest of the operator names its namespace and its service accounts.
			DisableNamespaceFlag:      true,
			DisableServiceAccountFlag: true,
			Namespace:                 cdiNamespace,
		},
	}
}

type cdiInstaller struct {
	dryRun bool
}

func (i *cdiInstaller) Install(options application.Options) error {
	o := options.Common()
	operator, object := fmt.Sprintf(cdiOperatorURL, o.Version), fmt.Sprintf(cdiObjectURL, o.Version)

	if i.dryRun {
		fmt.Println("\nManifest Installer Dry Run:")
		fmt.Printf("kubectl create -f %s\nkubectl create -f %s\n", operator, object)
		return nil
	}

	if err := kubernetes.CreateResources(o.KubeContext(), operator); err != nil {
		return err
	}
	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	// The object can only be created once the API server serves its kind, a few seconds after the definition.
	fmt.Println("Waiting for the API of the importer...")
	if err := waitUntil(2*time.Minute, 2*time.Second, func() (bool, error) {
		_, err := client.Resource(cdisGVR).List(context.Background(), metav1.ListOptions{})
		return err == nil, nil
	}); err != nil {
		return fmt.Errorf("the API server does not serve the CDI kind: %w", err)
	}
	if err := kubernetes.CreateResources(o.KubeContext(), object); err != nil {
		return err
	}

	fmt.Println("Waiting for the operator to have the importer deployed...")
	if err := waitForImporter(client, 5*time.Minute, 3*time.Second); err != nil {
		return fmt.Errorf("the importer is not deployed. The install is kept: look at 'kubectl get cdi' and "+
			"'kubectl -n %s get pods': %w", cdiNamespace, err)
	}
	fmt.Printf("Installed the Containerized Data Importer %s from %s\n", o.Version, operator)

	return settle(client)
}

// settle waits for KubeVirt after the importer came or went: see WaitUntilAccepted. Ten answers three seconds
// apart is half a minute with its API up.
func settle(client dynamic.Interface) error {
	fmt.Println("Waiting for KubeVirt to take the change into account...")

	return WaitUntilAccepted(client, 10, 5*time.Minute, 3*time.Second)
}

// waitForImporter waits until the operator says that the importer is deployed. An error of the API server does not
// end the wait, since its API can be away for a moment while the operator starts. The last one is kept: when the
// wait ends with no importer, it is the reason.
func waitForImporter(client dynamic.Interface, timeout, interval time.Duration) error {
	var last error
	err := waitUntil(timeout, interval, func() (bool, error) {
		var deployed bool
		deployed, last = cdiDeployed(client)

		return deployed, nil
	})
	if err != nil && last != nil {
		return fmt.Errorf("%w, and the last answer of the API server was: %w", err, last)
	}

	return err
}

// cdiDeployed reports whether the operator says that the importer is deployed. An object that is not there yet is
// not deployed, with no error. Any other answer of the API server is returned as an error, which the caller keeps
// as the reason of a wait that ends with no importer.
func cdiDeployed(client dynamic.Interface) (bool, error) {
	object, err := client.Resource(cdisGVR).Get(context.Background(), "cdi", metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to get the CDI object: %w", err)
	}
	phase, _, _ := unstructured.NestedString(object.Object, "status", "phase")

	return phase == "Deployed", nil
}

// Uninstall deletes the CDI object first, so that the operator removes what it created, and then the operator.
// An operator deleted first would leave the object, and its namespace, stuck in deletion.
func (i *cdiInstaller) Uninstall(options application.Options) error {
	o := options.Common()
	if o.Version == "" {
		o.Version = o.LatestVersion("")
	}
	url := fmt.Sprintf(cdiOperatorURL, o.Version)

	manifest, err := download(url)
	if err != nil {
		return err
	}
	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	if err := removeCDI(client, 5*time.Minute, 3*time.Second); err != nil {
		return err
	}

	fmt.Printf("Deleting what %s created\n", url)
	if err := kubernetes.DeleteResources(options.KubeContext(), manifest); err != nil {
		return err
	}

	// The namespace takes a few seconds to go after its delete. An install right after this uninstall, as a script
	// does, would create the operator in a namespace that is going away: seen on 2026-12-26, the new operator was
	// deleted with the old namespace and the install waited for an importer that nothing would deploy.
	fmt.Println("Waiting for the namespace of the importer to be gone...")
	err = waitUntil(3*time.Minute, 2*time.Second, func() (bool, error) {
		return namespaceGone(client)
	})
	if err != nil {
		return fmt.Errorf("the namespace %q is not gone. Look at what holds it with 'kubectl get namespace %s -o yaml': %w",
			cdiNamespace, cdiNamespace, err)
	}

	return settle(client)
}

var namespacesGVR = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}

// namespaceGone reports whether the namespace of the importer is gone.
func namespaceGone(client dynamic.Interface) (bool, error) {
	_, err := client.Resource(namespacesGVR).Get(context.Background(), cdiNamespace, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to get the namespace %q: %w", cdiNamespace, err)
	}

	return false, nil
}

// removeCDI deletes the CDI object and waits until the operator has removed it.
func removeCDI(client dynamic.Interface, timeout, interval time.Duration) error {
	cdis := client.Resource(cdisGVR)

	err := cdis.Delete(context.Background(), "cdi", metav1.DeleteOptions{})
	// No object, or no CDI kind at all: an uninstall that was interrupted is finished this way.
	if api_errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to delete the CDI object: %w", err)
	}

	fmt.Println("Waiting for the operator to remove the importer...")
	err = waitUntil(timeout, interval, func() (bool, error) {
		_, err := cdis.Get(context.Background(), "cdi", metav1.GetOptions{})
		return api_errors.IsNotFound(err), nil
	})
	if err != nil {
		return fmt.Errorf("the operator has not removed the importer. It is kept, so that it can finish: look at "+
			"'kubectl get cdi,datavolumes -A' and run the uninstall again: %w", err)
	}

	return nil
}

func (i *cdiInstaller) SetDryRun() {
	i.dryRun = true
}

func (i *cdiInstaller) Type() application.InstallerType {
	return application.ManifestInstaller
}
