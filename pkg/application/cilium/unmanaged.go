package cilium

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
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"
)

var endpointsGVR = schema.GroupVersionResource{Group: "cilium.io", Version: "v2", Resource: "ciliumendpoints"}

// Install installs the chart and then says which Pods are not under Cilium yet.
//
// Cilium chained to the VPC CNI is called when a Pod gets its network. A Pod that was running before the install
// keeps the network it has: it is reachable, and no policy of Cilium applies to it, with nothing that says so. The
// documentation of Cilium asks for a restart of those Pods. The install does not restart the Pods of somebody else:
// it names the namespaces, and the command.
func (i *installerWithCleanup) Install(options application.Options) error {
	began := time.Now()
	if err := i.HelmInstaller.Install(options); err != nil {
		return err
	}
	if i.DryRun {
		return nil
	}

	kubeContext := options.Common().KubeContext()
	client, err := kubernetes.Client(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	dynamicClient, err := kubernetes.DynamicClient(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	namespaces, err := unmanagedWhenServed(client, dynamicClient, began, 2*time.Minute, 3*time.Second)
	if err != nil {
		// The chart is installed: what could not be read is only the hint.
		fmt.Printf("Warning: could not list the Pods that started before Cilium: %s\n", err)
		return nil
	}
	if hint := restartHint(namespaces); hint != "" {
		fmt.Println(hint)
	}

	return nil
}

// unmanagedWhenServed waits for the kind of the endpoints of Cilium before it counts. The chart does not create
// the CRDs of Cilium: its operator does when it starts, a few seconds after the install returned. Seen on
// 2026-12-26 on a cluster with no CRD of Cilium: "the server could not find the requested resource".
func unmanagedWhenServed(client k8s.Interface, dynamicClient dynamic.Interface, began time.Time, timeout, interval time.Duration) (map[string]int, error) {
	deadline := time.Now().Add(timeout)
	for {
		namespaces, err := unmanaged(client, dynamicClient, began)
		if err == nil || !api_errors.IsNotFound(err) || time.Now().After(deadline) {
			return namespaces, err
		}
		time.Sleep(interval)
	}
}

// unmanaged counts, by namespace, the running Pods with a network of their own that Cilium has no endpoint for and
// that were created before the install began. A Pod created after it, such as the ones of Hubble, went through
// Cilium, and its endpoint is a moment away: on 2026-12-26 two such Pods were counted as started before.
func unmanaged(client k8s.Interface, dynamicClient dynamic.Interface, began time.Time) (map[string]int, error) {
	ctx := context.Background()

	endpoints, err := dynamicClient.Resource(endpointsGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the endpoints of Cilium: %w", err)
	}
	managed := map[string]bool{}
	for _, e := range endpoints.Items {
		managed[e.GetNamespace()+"/"+e.GetName()] = true
	}

	pods, err := client.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the Pods: %w", err)
	}
	namespaces := map[string]int{}
	for _, pod := range pods.Items {
		// A Pod on the network of its node never goes through a CNI plugin.
		if pod.Spec.HostNetwork || pod.Status.Phase != corev1.PodRunning || managed[pod.Namespace+"/"+pod.Name] {
			continue
		}
		if !pod.CreationTimestamp.Time.Before(began) {
			continue
		}
		namespaces[pod.Namespace]++
	}

	return namespaces, nil
}

func restartHint(namespaces map[string]int) string {
	if len(namespaces) == 0 {
		return ""
	}

	names := make([]string, 0, len(namespaces))
	total := 0
	for name, count := range namespaces {
		names = append(names, fmt.Sprintf("%s (%d)", name, count))
		total += count
	}
	sort.Strings(names)

	return fmt.Sprintf("%d Pod(s) started before Cilium, so its policies do not apply to them and Hubble does not see "+
		"them until they restart: %s. Restart the ones you want under Cilium, for example with "+
		"`kubectl -n <namespace> rollout restart deployment`", total, strings.Join(names, ", "))
}
