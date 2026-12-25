package knative

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	"helm.sh/helm/v3/pkg/storage/driver"
	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"
)

// Docs:    https://knative.dev/docs/install/operator/knative-with-operators/
// GitHub:  https://github.com/knative/operator
// Helm:    https://github.com/knative/operator/tree/main/charts/knative-operator
// Repo:    gcr.io/knative-releases/knative.dev/operator/cmd/operator
// Version: Latest is Chart v1.24.2, Knative Serving 1.24 (as of 12/24/26)

// The namespace of Knative Serving is fixed: its operator only accepts a KnativeServing object there.
const servingNamespace = "knative-serving"

// The name of the KnativeServing object that this application creates.
const servingName = "knative-serving"

// Knative Serving is installed the way its project recommends: the operator, from its chart, and then one object
// that asks the operator for Knative Serving with Kourier, the small ingress of the project. They are one
// application here. The uninstall deletes the object first and waits for the operator to remove what it had
// created, then deletes the namespace, and uninstalls the operator last: an operator that is gone leaves the
// object, and its namespace, stuck in deletion.
func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "knative-serving",
			Description: "Serverless containers that scale to zero (Knative Serving with the Kourier ingress)",
			Aliases:     []string{"knative", "kn"},
		},

		Options: &application.ApplicationOptions{
			Namespace: "knative-operator",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "v1.24.2",
				Latest:        "v1.24.2",
				PreviousChart: "v1.24.1",
				Previous:      "v1.24.1",
			},
			// The names of the service accounts are fixed in the chart.
			DisableServiceAccountFlag: true,
		},

		Installer: &installer.Sequence{
			Strict: true,
			Installers: []application.Installer{
				&installer.HelmInstaller{
					ChartName:      "knative-operator",
					ReleaseName:    "knative-operator",
					RepositoryURL:  "https://knative.github.io/operator",
					ValuesTemplate: &template.TextTemplate{Template: operatorValues},
					Wait:           true,
				},
				&serving{ManifestInstaller: installer.ManifestInstaller{
					AppName:          "knative-serving",
					ResourceTemplate: &template.TextTemplate{Template: servingTemplate},
				}},
			},
		},
	}
}

const operatorValues = `---
knative_operator:
  knative_operator:
    tag: {{ .Version }}
  operator_webhook:
    tag: {{ .Version }}
`

// Kourier is a ClusterIP Service: the applications are reached from inside the cluster, or with
// "kubectl port-forward" and a Host header. Nothing is exposed to the internet.
//
// Helm keeps the namespace at the uninstall: it is deleted by this application, after the operator has removed
// Knative Serving from it. Deleted together with the object, as in the first version, the two removals got in
// the way of each other and the namespace took more than five minutes to go.
const servingTemplate = `---
apiVersion: v1
kind: Namespace
metadata:
  name: ` + servingNamespace + `
  annotations:
    helm.sh/resource-policy: keep
---
apiVersion: operator.knative.dev/v1beta1
kind: KnativeServing
metadata:
  name: ` + servingName + `
  namespace: ` + servingNamespace + `
spec:
  ingress:
    kourier:
      enabled: true
      service-type: ClusterIP
  config:
    network:
      ingress-class: kourier.ingress.networking.knative.dev
`

var knativeServingGVR = schema.GroupVersionResource{Group: "operator.knative.dev", Version: "v1beta1", Resource: "knativeservings"}

// serving is the release with the KnativeServing object. Its uninstall is done in the order that leaves nothing
// behind: the object is deleted, the operator removes what it had created for it, and only then the namespace
// goes. A release that is not there does not stop it: an uninstall that was interrupted is finished this way.
type serving struct {
	installer.ManifestInstaller
}

// Install returns when the operator has Knative Serving ready, about a minute after the object is created. Without
// the wait the command returned in 22 seconds, and an "eksdemo install example-knative" right after it, which is
// what a script or an agent does, found no Knative yet.
func (s *serving) Install(options application.Options) error {
	if err := s.ManifestInstaller.Install(options); err != nil {
		return err
	}
	if s.DryRun {
		return nil
	}

	dynamicClient, err := kubernetes.DynamicClient(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return waitForServing(dynamicClient, 5*time.Minute, 5*time.Second)
}

func waitForServing(dynamicClient dynamic.Interface, timeout, interval time.Duration) error {
	ctx := context.Background()

	fmt.Println("Waiting for the operator to have Knative Serving ready...")
	deadline := time.Now().Add(timeout)
	for {
		obj, err := dynamicClient.Resource(knativeServingGVR).Namespace(servingNamespace).Get(ctx, servingName, metav1.GetOptions{})
		if err != nil && !api_errors.IsNotFound(err) {
			return fmt.Errorf("failed to read the KnativeServing object: %w", err)
		}
		if err == nil && conditionIsTrue(obj.Object, "Ready") {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s Knative Serving is not ready. The install is kept: look at "+
				"'kubectl -n %s get knativeserving,pods'", timeout, servingNamespace)
		}
		time.Sleep(interval)
	}
}

func conditionIsTrue(object map[string]interface{}, kind string) bool {
	conditions, _, _ := unstructured.NestedSlice(object, "status", "conditions")
	for _, c := range conditions {
		condition, ok := c.(map[string]interface{})
		if ok && condition["type"] == kind && condition["status"] == "True" {
			return true
		}
	}

	return false
}

func (s *serving) Uninstall(options application.Options) error {
	if err := s.ManifestInstaller.Uninstall(options); err != nil && !errors.Is(err, driver.ErrReleaseNotFound) {
		return err
	}

	kubeContext := options.Common().KubeContext()
	dynamicClient, err := kubernetes.DynamicClient(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	client, err := kubernetes.Client(kubeContext)
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return removeServing(dynamicClient, client, 5*time.Minute, 5*time.Second)
}

func removeServing(dynamicClient dynamic.Interface, client k8s.Interface, timeout, interval time.Duration) error {
	ctx := context.Background()

	fmt.Println("Waiting for the operator to remove Knative Serving...")
	deadline := time.Now().Add(timeout)
	for {
		list, err := dynamicClient.Resource(knativeServingGVR).Namespace(servingNamespace).List(ctx, metav1.ListOptions{})
		if api_errors.IsNotFound(err) || (err == nil && len(list.Items) == 0) {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to list the KnativeServing objects: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the operator has not removed Knative Serving. It is kept, so that it can finish: "+
				"look at 'kubectl -n %s get knativeserving' and run the uninstall again", timeout, servingNamespace)
		}
		time.Sleep(interval)
	}

	// The namespace is deleted with no Pod left in it. A namespace deleted while a Pod is still ending waits for
	// that Pod, and Kubernetes looks again only after a part of its grace period, which is 10 minutes for the
	// activator of Knative. Seen on 2026-12-24: the namespace stayed 4 to 9 minutes in Terminating with nothing in
	// it. If the Pods do not end in time the uninstall goes on, as before.
	fmt.Println("Waiting for the Pods of Knative Serving to end...")
	deadline = time.Now().Add(timeout)
	for {
		running, err := runningPods(ctx, client)
		if err != nil {
			return err
		}
		if running == 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(interval)
	}

	err := client.CoreV1().Namespaces().Delete(ctx, servingNamespace, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete the namespace %q: %w", servingNamespace, err)
	}

	fmt.Printf("Waiting for the namespace %q to go...\n", servingNamespace)
	deadline = time.Now().Add(timeout)
	for {
		if _, err := client.CoreV1().Namespaces().Get(ctx, servingNamespace, metav1.GetOptions{}); api_errors.IsNotFound(err) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the namespace %q is still being deleted. The operator is kept: run the uninstall again", timeout, servingNamespace)
		}
		time.Sleep(interval)
	}
}

// runningPods counts the Pods of the namespace of Knative Serving that have not ended. The Pods of its two Jobs,
// which have completed, do not count: nothing waits for them.
func runningPods(ctx context.Context, client k8s.Interface) (int, error) {
	pods, err := client.CoreV1().Pods(servingNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return 0, fmt.Errorf("failed to list the Pods of the namespace %q: %w", servingNamespace, err)
	}

	running := 0
	for _, pod := range pods.Items {
		if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
			running++
		}
	}

	return running, nil
}
