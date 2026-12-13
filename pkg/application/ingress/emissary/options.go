package emissary

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

type EmissaryOptions struct {
	application.ApplicationOptions

	Replicas int
}

const crdUrl = "https://app.getambassador.io/yaml/emissary/%s/emissary-crds.yaml"

// The Deployment that the CRD file creates to serve the conversion webhook of the CRDs.
const (
	apiextNamespace = "emissary-system"
	apiextName      = "emissary-apiext"
)

func newOptions() (options *EmissaryOptions, flags cmd.Flags) {
	options = &EmissaryOptions{
		ApplicationOptions: application.ApplicationOptions{
			Namespace:      "emissary",
			ServiceAccount: "emissary-ingress",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "8.12.2",
				Latest:        "3.12.2",
				PreviousChart: "8.0.0",
				Previous:      "3.0.0",
			},
		},
		Replicas: 1,
	}

	flags = cmd.Flags{
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "number of Ambassador replicas",
			},
			Option: &options.Replicas,
		},
	}

	return
}

func (o *EmissaryOptions) PreInstall() error {
	url := fmt.Sprintf(crdUrl, o.Version)

	if o.DryRun {
		fmt.Println("Preinstall will install CRDs from: " + url)
		return nil
	}

	fmt.Println("Installing CRDs from: " + url)

	if err := kubernetes.CreateResources(o.KubeContext(), url); err != nil {
		return err
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	fmt.Printf("Waiting for Deployment %q, which serves the CRDs\n", apiextName)

	return waitForDeployment(client, apiextNamespace, apiextName, 3*time.Minute, 3*time.Second)
}

// waitForDeployment waits until a Deployment has an available replica. The CRDs of Emissary have a conversion
// webhook that the emissary-apiext Deployment serves, and the chart creates a resource of one of those CRDs: the
// install fails with "no endpoints available for service" when it starts before that Deployment answers.
func waitForDeployment(client k8s.Interface, namespace, name string, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		d, err := client.AppsV1().Deployments(namespace).Get(context.Background(), name, metav1.GetOptions{})
		if err == nil && d.Status.AvailableReplicas > 0 {
			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("deployment %q in namespace %q is not available after %s, and the Emissary chart cannot be "+
				"installed without it: look at its Pods with `kubectl -n %s get pods`", name, namespace, timeout, namespace)
		}

		time.Sleep(interval)
	}
}
