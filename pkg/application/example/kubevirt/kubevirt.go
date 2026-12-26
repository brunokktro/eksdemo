package kubevirt

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/application/kubevirt"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs: https://kubevirt.io/user-guide/user_workloads/virtual_machine_instances/
// Repo: quay.io/kubevirt/cirros-container-disk-demo, public.ecr.aws/docker/library/busybox

var instancesGVR = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances"}

type Options struct {
	application.ApplicationOptions

	Memory string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "v1.10.0",
				Previous: "v1.9.1",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "vms",
		},
		Memory: "256Mi",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "kubevirt",
			Description: "A small virtual machine that answers HTTP behind a Service, and a Pod that calls it",
			Aliases:     []string{"vm"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-kubevirt",
				},
				Manager: &core.CheckResourceManager{
					Name:     "KubeVirt",
					Message:  "please install \"kubevirt\" first",
					Group:    "kubevirt.io",
					Resource: "virtualmachines",
					Version:  "v1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "memory",
					Description: "memory of the virtual machine",
				},
				Option: &options.Memory,
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.ManifestInstaller{
				AppName: "example-kubevirt",
				ResourceTemplate: &template.TextTemplate{
					Template: manifestTemplate,
				},
			},
			After: waitForInstances,
		},

		Options: options,
	}
}

// PreInstall waits until KubeVirt accepts a virtual machine. Right after an install or an uninstall of the
// importer KubeVirt restarts its API, and a machine created then is refused: see kubevirt.WaitUntilAccepted.
func (o *Options) PreInstall() error {
	if o.DryRun {
		return nil
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return kubevirt.WaitUntilAccepted(client, 3, 3*time.Minute, 3*time.Second)
}

// waitForInstances returns when KubeVirt has stopped the virtual machine. The uninstall deletes the VirtualMachine,
// and KubeVirt then shuts its instance down and removes the Pod that ran it. An uninstall of KubeVirt right after
// this one, as a script or an agent does, would find an instance still going away.
func waitForInstances(options application.Options) error {
	client, err := kubernetes.DynamicClient(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return waitUntilGone(client, options.Common().Namespace, 5*time.Minute, 3*time.Second)
}

func waitUntilGone(client dynamic.Interface, namespace string, timeout, interval time.Duration) error {
	fmt.Println("Waiting for KubeVirt to stop the virtual machine...")
	deadline := time.Now().Add(timeout)
	for {
		list, err := client.Resource(instancesGVR).Namespace(namespace).List(context.Background(), metav1.ListOptions{})
		// No instance, or no KubeVirt at all: nothing is left to wait for.
		if api_errors.IsNotFound(err) || (err == nil && len(list.Items) == 0) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to list the virtual machine instances: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s KubeVirt has not stopped the %d virtual machine instance(s) of the namespace %q. "+
				"Keep KubeVirt installed until they are gone: see 'kubectl -n %s get vmi'", timeout, len(list.Items),
				namespace, namespace)
		}
		time.Sleep(interval)
	}
}

// What the example is:
//
//   - A VirtualMachine with CirrOS, a Linux of a few megabytes made for tests. Its disk is a container image, so
//     nothing is kept when the machine stops. At boot, cloud-init starts a loop that answers HTTP on port 8080 with
//     the kernel of the machine, which is not the kernel of the node.
//   - A Service that selects the machine by a label, the way a Service selects Pods: KubeVirt runs each machine in
//     a Pod, and the label of the template goes to that Pod.
//   - A Pod, "client", to call the machine from inside the cluster.
//
// The machine has the address of its Pod (masquerade), so NetworkPolicies and Services apply to it as to any Pod.
const manifestTemplate = `---
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: cirros
  namespace: {{ .Namespace }}
spec:
  runStrategy: Always
  template:
    metadata:
      labels:
        app: vm-web
    spec:
      terminationGracePeriodSeconds: 10
      domain:
        cpu:
          cores: 1
        memory:
          guest: {{ .Memory }}
        devices:
          disks:
          - name: disk
            disk:
              bus: virtio
          - name: cloudinit
            disk:
              bus: virtio
          interfaces:
          - name: default
            masquerade: {}
      networks:
      - name: default
        pod: {}
      volumes:
      - name: disk
        containerDisk:
          image: quay.io/kubevirt/cirros-container-disk-demo:{{ .Version }}
      - name: cloudinit
        cloudInitNoCloud:
          userData: |
            #!/bin/sh
            BODY="Hello from a virtual machine: $(uname -sr) on $(hostname), $(grep MemTotal /proc/meminfo | tr -s ' ')"
            while true; do
              printf 'HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %s\r\nConnection: close\r\n\r\n%s' "${#BODY}" "$BODY" | nc -l -p 8080 >/dev/null
            done &
---
apiVersion: v1
kind: Service
metadata:
  name: vm-web
  namespace: {{ .Namespace }}
spec:
  selector:
    app: vm-web
  ports:
  - port: 8080
    targetPort: 8080
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: client
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: client
  template:
    metadata:
      labels:
        app: client
    spec:
      terminationGracePeriodSeconds: 1
      containers:
      - name: client
        image: public.ecr.aws/docker/library/busybox:stable
        command: ["sleep", "infinity"]
        resources:
          requests:
            cpu: 10m
            memory: 16Mi
`
