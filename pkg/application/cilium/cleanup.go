package cilium

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

const (
	cleanupNamespace = "kube-system"
	cleanupName      = "eksdemo-cilium-cleanup"
)

// Cilium chained to the VPC CNI writes /etc/cni/net.d/05-cilium.conflist on every node, and its uninstall leaves
// the file there. The container runtime keeps sending new Pods to the Cilium plugin, whose agent is gone, and they
// stay in ContainerCreating. This DaemonSet removes the file. Its Pods use the network of the node, because a Pod
// with a network of its own cannot start on such a node.
const cleanupManifest = `---
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: ` + cleanupName + `
  namespace: ` + cleanupNamespace + `
spec:
  selector:
    matchLabels:
      app: ` + cleanupName + `
  template:
    metadata:
      labels:
        app: ` + cleanupName + `
    spec:
      hostNetwork: true
      terminationGracePeriodSeconds: 1
      nodeSelector:
        kubernetes.io/os: linux
      tolerations:
      - operator: Exists
      containers:
      - name: cleanup
        image: public.ecr.aws/docker/library/busybox:stable
        command:
        - /bin/sh
        - -c
        - rm -f /host/etc/cni/net.d/05-cilium.conflist && touch /tmp/done && sleep 3600
        readinessProbe:
          exec:
            command: ["test", "-f", "/tmp/done"]
          periodSeconds: 2
        volumeMounts:
        - name: cni
          mountPath: /host/etc/cni/net.d
      volumes:
      - name: cni
        hostPath:
          path: /etc/cni/net.d
`

type installerWithCleanup struct {
	*installer.HelmInstaller
}

func (i *installerWithCleanup) Uninstall(options application.Options) error {
	if err := i.HelmInstaller.Uninstall(options); err != nil {
		return err
	}

	kubeContext := options.Common().KubeContext()

	client, err := kubernetes.Client(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	// The Pods of the chart take a few seconds to stop. An install right after this uninstall, or a check of what
	// is left, would find an agent still going away: seen on 2026-12-26, one Pod 39 seconds after the command.
	if err := waitForPods(client, 2*time.Minute, 2*time.Second); err != nil {
		return err
	}

	fmt.Println("Removing the CNI configuration that Cilium left on the nodes")
	if err := kubernetes.CreateResources(kubeContext, cleanupManifest); err != nil {
		return fmt.Errorf("failed to create the DaemonSet that removes the CNI configuration of Cilium: %w", err)
	}

	waitErr := waitForCleanup(client, 3*time.Minute, 3*time.Second)

	err = client.AppsV1().DaemonSets(cleanupNamespace).Delete(context.Background(), cleanupName, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete DaemonSet %q in namespace %q: %w", cleanupName, cleanupNamespace, err)
	}
	if waitErr != nil {
		return waitErr
	}

	dynamicClient, err := kubernetes.DynamicClient(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return removeDefinitions(dynamicClient, 2*time.Minute, 2*time.Second)
}

// waitForCleanup waits until the DaemonSet has a ready Pod on every node it is meant for. A Pod is ready when
// it has removed the file.
func waitForCleanup(client k8s.Interface, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		ds, err := client.AppsV1().DaemonSets(cleanupNamespace).Get(context.Background(), cleanupName, metav1.GetOptions{})
		if err == nil && ds.Status.DesiredNumberScheduled > 0 && ds.Status.NumberReady == ds.Status.DesiredNumberScheduled {
			fmt.Printf("Removed from %d node(s)\n", ds.Status.NumberReady)
			return nil
		}

		if time.Now().After(deadline) {
			ready, desired := int32(0), int32(0)
			if err == nil {
				ready, desired = ds.Status.NumberReady, ds.Status.DesiredNumberScheduled
			}
			return fmt.Errorf("the CNI configuration of Cilium was removed from %d of %d node(s) after %s. New Pods do not "+
				"start on the others: remove /etc/cni/net.d/05-cilium.conflist from them, or replace them", ready, desired, timeout)
		}

		time.Sleep(interval)
	}
}

// The label that the chart of Cilium puts on every Pod it creates: the agents, their proxies, the operator, and
// the relay and the UI of Hubble.
const partOfCilium = "app.kubernetes.io/part-of=cilium"

// waitForPods waits until the Pods of the chart are gone.
func waitForPods(client k8s.Interface, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		pods, err := client.CoreV1().Pods(cleanupNamespace).List(context.Background(), metav1.ListOptions{LabelSelector: partOfCilium})
		if err != nil {
			return fmt.Errorf("failed to list the Pods of Cilium: %w", err)
		}
		if len(pods.Items) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s %d Pod(s) of Cilium are still in the namespace %q, the first one %q. Look at "+
				"them with `kubectl -n %s get pods -l %s`", timeout, len(pods.Items), cleanupNamespace, pods.Items[0].Name,
				cleanupNamespace, partOfCilium)
		}
		time.Sleep(interval)
	}
}
