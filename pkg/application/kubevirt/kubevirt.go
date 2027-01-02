package kubevirt

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/highlight"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"
)

// Docs:    https://kubevirt.io/user-guide/cluster_admin/installation/
// GitHub:  https://github.com/kubevirt/kubevirt
// Repo:    quay.io/kubevirt/virt-operator
// Version: Latest is v1.10.0 (as of 12/25/26)

// KubeVirt has no chart: its release is the manifest of an operator, and one object that asks it for KubeVirt.
const operatorURL = "https://github.com/kubevirt/kubevirt/releases/download/%s/kubevirt-operator.yaml"

// The resource that a node offers when it can run virtual machines with hardware virtualization.
const kvmResource = "devices.kubevirt.io/kvm"

var (
	kubevirtsGVR = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "kubevirts"}
	nodesGVR     = schema.GroupVersionResource{Version: "v1", Resource: "nodes"}
)

type Options struct {
	application.ApplicationOptions

	Emulation bool
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "v1.10.0",
				Previous: "v1.9.1",
			},
			// The manifest of the operator names its namespace and its service accounts.
			DisableNamespaceFlag:      true,
			DisableServiceAccountFlag: true,
			Namespace:                 "kubevirt",
		},
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "kubevirt",
			Description: "Virtual machines as Kubernetes objects, next to the Pods, on nodes that can run a hypervisor",
		},

		Flags: cmd.Flags{
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "emulation",
					Description: "run the virtual machines by software emulation, for nodes with no hardware " +
						"virtualization (slower)",
				},
				Option: &options.Emulation,
			},
		},

		Installer: &installer{},

		Options: options,
	}
}

// PreInstall stops on EKS Auto Mode. Seen on 2026-12-25 with v1.10.0, with and without --emulation: the agent that
// KubeVirt runs on every node (virt-handler) does not start on the nodes of Auto Mode. It ends with "error
// relabeling file /dev/net/tun with label system_u:object_r:container_file_t:s0. Reason: operation not supported",
// KubeVirt stays in the phase Deploying, and the install would wait ten minutes to say so.
func (o *Options) PreInstall() error {
	if application.IsAutoMode(o.Cluster) {
		return fmt.Errorf("cluster %q runs EKS Auto Mode. The agent that KubeVirt runs on every node sets SELinux "+
			"labels on devices of the node, and the nodes of Auto Mode do not allow it, so KubeVirt never gets "+
			"ready there. Use a cluster with node groups on Amazon Linux 2023, and add nodes that can run virtual "+
			"machines with: eksdemo create nodegroup kvm -c <cluster> -i c8i.xlarge --nested-virtualization", o.ClusterName)
	}

	return nil
}

// The name of the Deployment of the operator in the manifest of KubeVirt.
const operatorName = "virt-operator"

// What is asked of the operator. Emulation is for a cluster with no node that offers KVM: QEMU then emulates the
// processor, which works everywhere and is slow.
//
// The placement of the control components (virt-api, virt-controller and the job that installs them) is given, as
// any Linux node: when it is left out, KubeVirt asks for nodes with the role of control plane, which an EKS
// cluster does not have.
const kubevirtTemplate = `---
apiVersion: kubevirt.io/v1
kind: KubeVirt
metadata:
  name: kubevirt
  namespace: %s
spec:
  certificateRotateStrategy: {}
  configuration:
    developerConfiguration:
      useEmulation: %t
  customizeComponents: {}
  imagePullPolicy: IfNotPresent
  infra:
    nodePlacement:
      nodeSelector:
        kubernetes.io/os: linux
  workloadUpdateStrategy: {}
`

type installer struct {
	dryRun bool
}

func (i *installer) Install(options application.Options) error {
	o, ok := options.(*Options)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to kubevirt.Options")
	}
	url := fmt.Sprintf(operatorURL, o.Version)
	object := fmt.Sprintf(kubevirtTemplate, o.Namespace, o.Emulation)

	if i.dryRun {
		fmt.Println("\nManifest Installer Dry Run:")
		fmt.Printf("kubectl create -f %s\n%s", url, highlight.YAML(object))
		return nil
	}

	if err := kubernetes.CreateResources(o.KubeContext(), url); err != nil {
		return err
	}

	clientset, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if err := runOperatorOnWorkers(clientset, o.Namespace); err != nil {
		return err
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	// The object can only be created once the API server serves its kind, a few seconds after the definition.
	fmt.Println("Waiting for the API of KubeVirt...")
	if err := waitUntil(2*time.Minute, 2*time.Second, func() (bool, error) {
		_, err := client.Resource(kubevirtsGVR).Namespace(o.Namespace).List(context.Background(), metav1.ListOptions{})
		return err == nil, nil
	}); err != nil {
		return fmt.Errorf("the API server does not serve the KubeVirt kind: %w", err)
	}
	if err := kubernetes.CreateResources(o.KubeContext(), object); err != nil {
		return err
	}

	fmt.Println("Waiting for the operator to have KubeVirt available...")
	if err := waitUntil(10*time.Minute, 5*time.Second, func() (bool, error) {
		return available(client, o.Namespace)
	}); err != nil {
		return fmt.Errorf("KubeVirt is not available. The install is kept: look at 'kubectl -n %s get kubevirt,pods': %w",
			o.Namespace, err)
	}
	fmt.Printf("Installed KubeVirt %s from %s\n", o.Version, url)

	return reportNodes(client, o.Emulation, o.ClusterName)
}

// runOperatorOnWorkers removes, from the Deployment of the operator, the rule that its Pods only run on nodes with
// the role of control plane. Since v1.10.0 the manifest of KubeVirt has it. An EKS cluster has no such node: the
// control plane is run by AWS, outside the cluster. Seen on 2026-12-25: the two Pods of the operator stayed Pending
// with "node(s) didn't match Pod's node affinity/selector", and the install waited until its time was over.
func runOperatorOnWorkers(client k8s.Interface, namespace string) error {
	deployments := client.AppsV1().Deployments(namespace)

	return waitUntil(time.Minute, 2*time.Second, func() (bool, error) {
		operator, err := deployments.Get(context.Background(), operatorName, metav1.GetOptions{})
		if api_errors.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("failed to read the Deployment of the KubeVirt operator: %w", err)
		}
		affinity := operator.Spec.Template.Spec.Affinity
		if affinity == nil || affinity.NodeAffinity == nil || affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
			return true, nil
		}
		affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution = nil
		_, err = deployments.Update(context.Background(), operator, metav1.UpdateOptions{})
		// Somebody else changed it in between: read it again.
		if api_errors.IsConflict(err) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("failed to update the Deployment of the KubeVirt operator: %w", err)
		}
		return true, nil
	})
}

// available says whether the operator reports KubeVirt as Available.
func available(client dynamic.Interface, namespace string) (bool, error) {
	obj, err := client.Resource(kubevirtsGVR).Namespace(namespace).Get(context.Background(), "kubevirt", metav1.GetOptions{})
	if err != nil {
		return false, nil
	}
	conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	for _, c := range conditions {
		condition, ok := c.(map[string]interface{})
		if ok && condition["type"] == "Available" && condition["status"] == "True" {
			return true, nil
		}
	}

	return false, nil
}

// reportNodes says how many nodes can run a virtual machine with hardware virtualization. KubeVirt installs and is
// "available" on a cluster where no node can: a virtual machine then stays Pending, and the reason is far from
// where a person looks. So the install says it.
func reportNodes(client dynamic.Interface, emulation bool, cluster string) error {
	var withKVM, total int
	// The agent of each node reports the device a little after KubeVirt is available.
	_ = waitUntil(90*time.Second, 5*time.Second, func() (bool, error) {
		nodes, err := client.Resource(nodesGVR).List(context.Background(), metav1.ListOptions{})
		if err != nil {
			return false, nil
		}
		withKVM, total = countKVM(nodes.Items), len(nodes.Items)
		return withKVM > 0, nil
	})

	switch {
	case withKVM > 0:
		fmt.Printf("%d of %d nodes can run virtual machines with hardware virtualization\n", withKVM, total)
	case emulation:
		fmt.Printf("None of the %d nodes offers hardware virtualization: virtual machines run by emulation, slowly\n", total)
	default:
		fmt.Printf("None of the %d nodes offers hardware virtualization, so a virtual machine would stay Pending.\n"+
			"Add nodes that do, with nested virtualization on an instance type that has it:\n"+
			"  eksdemo create nodegroup kvm -c %s -i c8i.xlarge --nested-virtualization\n"+
			"or install again with --emulation, which is slow and works on any node.\n", total, cluster)
	}

	return nil
}

func countKVM(nodes []unstructured.Unstructured) int {
	count := 0
	for _, node := range nodes {
		allocatable, _, _ := unstructured.NestedStringMap(node.Object, "status", "allocatable")
		if v := allocatable[kvmResource]; v != "" && v != "0" {
			count++
		}
	}

	return count
}

// Uninstall follows the order KubeVirt documents: the KubeVirt object first, so that the operator removes what it
// created, then what the operator leaves, then the operator. An operator deleted first would leave the object, and
// its namespace, stuck in deletion. Last, what KubeVirt wrote on the nodes, which nothing of KubeVirt removes.
func (i *installer) Uninstall(options application.Options) error {
	o := options.Common()
	if o.Version == "" {
		o.Version = o.LatestVersion("")
	}
	url := fmt.Sprintf(operatorURL, o.Version)

	manifest, err := download(url)
	if err != nil {
		return err
	}
	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	if err := removeKubeVirt(client, o.Namespace, 10*time.Minute, 5*time.Second); err != nil {
		return err
	}
	for _, leftover := range leftovers {
		err := client.Resource(leftover.gvr).Delete(context.Background(), leftover.name, metav1.DeleteOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete %s %q: %w", leftover.gvr.Resource, leftover.name, err)
		}
	}

	fmt.Printf("Deleting what %s created\n", url)
	if err := kubernetes.DeleteResources(options.KubeContext(), manifest); err != nil {
		return err
	}

	clientset, err := kubernetes.Client(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return cleanNodes(clientset, kubeletReleaseTimeout, 15*time.Second)
}

// What stays when the KubeVirt object is gone, as listed in the page of KubeVirt about its removal.
var leftovers = []struct {
	gvr  schema.GroupVersionResource
	name string
}{
	{schema.GroupVersionResource{Group: "apiregistration.k8s.io", Version: "v1", Resource: "apiservices"}, "v1.subresources.kubevirt.io"},
	{schema.GroupVersionResource{Group: "admissionregistration.k8s.io", Version: "v1", Resource: "mutatingwebhookconfigurations"}, "virt-api-mutator"},
	{schema.GroupVersionResource{Group: "admissionregistration.k8s.io", Version: "v1", Resource: "validatingwebhookconfigurations"}, "virt-operator-validator"},
	{schema.GroupVersionResource{Group: "admissionregistration.k8s.io", Version: "v1", Resource: "validatingwebhookconfigurations"}, "virt-api-validator"},
}

// removeKubeVirt deletes the KubeVirt object and waits until the operator has removed it. With the default
// strategy the operator also removes the virtual machines that are left.
func removeKubeVirt(client dynamic.Interface, namespace string, timeout, interval time.Duration) error {
	kubevirts := client.Resource(kubevirtsGVR).Namespace(namespace)

	err := kubevirts.Delete(context.Background(), "kubevirt", metav1.DeleteOptions{})
	// No object, or no KubeVirt kind at all: an uninstall that was interrupted is finished this way.
	if api_errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to delete the KubeVirt object: %w", err)
	}

	fmt.Println("Waiting for the operator to remove KubeVirt...")
	err = waitUntil(timeout, interval, func() (bool, error) {
		_, err := kubevirts.Get(context.Background(), "kubevirt", metav1.GetOptions{})
		return api_errors.IsNotFound(err), nil
	})
	if err != nil {
		return fmt.Errorf("the operator has not removed KubeVirt. It is kept, so that it can finish: look at "+
			"'kubectl -n %s get kubevirt,pods' and run the uninstall again: %w", namespace, err)
	}

	return nil
}

// waitUntil calls done every interval until it says yes, fails, or the time is over.
func waitUntil(timeout, interval time.Duration, done func() (bool, error)) error {
	deadline := time.Now().Add(timeout)
	for {
		ok, err := done()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("still waiting after %s", timeout)
		}
		time.Sleep(interval)
	}
}

func (i *installer) SetDryRun() {
	i.dryRun = true
}

func (i *installer) Type() application.InstallerType {
	return application.ManifestInstaller
}

func download(url string) (string, error) {
	client := &http.Client{Timeout: 60 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to download %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to download %s: %s", url, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", url, err)
	}

	return string(body), nil
}
