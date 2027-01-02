package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// An uninstall returns when Helm has asked for the objects of the application to be deleted. Some take a
// minute more to go: an Ingress or a Service with a load balancer stays until the load balancer is deleted,
// and so does a namespace with one of them in it.
//
// An install in that minute goes wrong with no error. Helm finds the Ingress of the uninstall, which has the
// name and the labels of the release, takes it for its own and reports the install as complete. Then the
// Ingress finishes going, and the application is there with no Ingress. It was seen on a cluster: an
// uninstall and, 40 seconds later, an install of the same application with another flag.
//
// So an install first waits for what an uninstall left on its way out.

const previousUninstallTimeout = 5 * time.Minute

func (o *ApplicationOptions) waitForPreviousUninstall() error {
	if o.DryRun || o.Namespace == "" {
		return nil
	}

	client, err := kubernetes.Client(o.kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return waitForPreviousUninstall(client, o.Namespace, previousUninstallTimeout, 3*time.Second)
}

// goingAway returns what is being deleted: the namespace itself, or the Ingresses and the Services of it.
func goingAway(client k8s.Interface, namespace string) ([]string, error) {
	ctx := context.Background()

	ns, err := client.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the namespace %q: %w", namespace, err)
	}
	if ns.Status.Phase == corev1.NamespaceTerminating {
		return []string{"namespace " + namespace}, nil
	}

	going := []string{}

	ingresses, err := client.NetworkingV1().Ingresses(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the Ingresses of namespace %q: %w", namespace, err)
	}
	for _, ingress := range ingresses.Items {
		if ingress.DeletionTimestamp != nil {
			going = append(going, "Ingress "+ingress.Name)
		}
	}

	services, err := client.CoreV1().Services(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list the Services of namespace %q: %w", namespace, err)
	}
	for _, service := range services.Items {
		if service.DeletionTimestamp != nil {
			going = append(going, "Service "+service.Name)
		}
	}

	return going, nil
}

func waitForPreviousUninstall(client k8s.Interface, namespace string, timeout, interval time.Duration) error {
	said := false

	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		going, err := goingAway(client, namespace)
		if err != nil {
			return err
		}
		if len(going) == 0 {
			if said {
				fmt.Println("done")
			}
			return nil
		}

		if !said {
			fmt.Printf("Waiting for what an uninstall is still deleting (%s)", strings.Join(going, ", "))
			said = true
		}
		fmt.Print(".")

		if !time.Now().Before(deadline) {
			fmt.Println()
			return fmt.Errorf("%s is still being deleted after %s, and an install now would lose it. See what holds it with "+
				"kubectl -n %s get ingress,service, and with kubectl get namespace %s -o yaml",
				strings.Join(going, ", "), timeout, namespace, namespace)
		}
	}
}
