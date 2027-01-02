// Package kro_event_queue is a demo of kro with ACK: one Kubernetes object that creates the AWS resources of
// an application. The application here is the smallest one with more than one resource: events of Amazon
// EventBridge that land in an Amazon SQS queue.
package kro_event_queue

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs: https://kro.run/docs/concepts/resource-group-definitions
//       https://aws-controllers-k8s.github.io/community/reference/sqs/v1alpha1/queue/
//       https://aws-controllers-k8s.github.io/community/reference/eventbridge/v1alpha1/rule/

var (
	crdGVR        = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
	deploymentGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	definitionGVR = schema.GroupVersionResource{Group: "kro.run", Version: "v1alpha1", Resource: "resourcegraphdefinitions"}
	instanceGVR   = schema.GroupVersionResource{Group: "kro.run", Version: "v1alpha1", Resource: "eventqueues"}
)

const (
	instanceCRD    = "eventqueues.kro.run"
	definitionName = "eventqueue.eksdemo"

	// The label that kro puts on the API it makes from a definition, with the name of the definition.
	definitionLabel = "kro.run/resource-graph-definition-name"

	// The label that a chart puts on its Deployment, with the name of the Helm release.
	releaseLabel = "app.kubernetes.io/instance"

	// How long the new API may take to be served, and the AWS resources of an instance to be deleted.
	apiTimeout    = 2 * time.Minute
	deleteTimeout = 5 * time.Minute
)

// What the cluster needs before the example, with the command that installs each: the API of the controller,
// and the controller itself, found by the name of its Helm release. The API alone does not say it: Helm leaves
// the definitions of a chart in the cluster when the chart is uninstalled.
var needs = []struct{ crd, release, install string }{
	{"resourcegraphdefinitions.kro.run", "kro", "eksdemo install kro"},
	{"queues.sqs.services.k8s.aws", "ack-sqs-controller", "eksdemo install ack sqs-controller"},
	{"rules.eventbridge.services.k8s.aws", "ack-eventbridge-controller", "eksdemo install ack eventbridge-controller"},
}

type Options struct {
	application.ApplicationOptions

	// Queue is the name of the EventQueue that the install creates.
	Queue string
}

// Source is the source of the events that go to the queue of the install.
func (o *Options) Source() string {
	return "eksdemo." + o.Queue
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "default",
		},
		Queue: "demo",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "kro-event-queue",
			Description: "One object creates an SQS queue, an EventBridge rule and the policy between them: kro with ACK",
			Aliases:     []string{"kroeventqueue", "kro-queue"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "queue",
					Description: "name of the EventQueue to create; the events with the source eksdemo.<name> go to its queue",
				},
				Option: &options.Queue,
			},
		},

		// In this order, and the other way around on uninstall: the definition makes the API, and an object of
		// that API can only be created once the API is served. On uninstall the object goes first, and the
		// definition stays until kro and the controllers have deleted what the object created in AWS.
		Installer: &installer.Sequence{
			Strict: true,
			Installers: []application.Installer{
				&installer.WithCleanup{
					Installer: &installer.ManifestInstaller{
						AppName:          "example-kro-event-queue-definition",
						ResourceTemplate: &template.TextTemplate{Template: definitionTemplate},
					},
					After: deleteAPI,
				},
				&apiServed{},
				&installer.WithCleanup{
					Installer: &installer.ManifestInstaller{
						AppName:          "example-kro-event-queue",
						ResourceTemplate: &template.TextTemplate{Template: instanceTemplate},
					},
					After: waitForInstancesGone,
				},
			},
		},

		Options: options,
	}
}

// PreInstall stops when kro or one of the two controllers is missing, and says which command installs it.
func (o *Options) PreInstall() error {
	if o.DryRun {
		return nil
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	if missing := missingCommands(client); len(missing) > 0 {
		return fmt.Errorf("the example needs kro and the ACK controllers of Amazon SQS and of Amazon EventBridge. Missing: "+
			"%s (each with -c %s)", strings.Join(missing, ", "), o.ClusterName)
	}

	return nil
}

func missingCommands(client dynamic.Interface) []string {
	missing := []string{}
	for _, need := range needs {
		if _, err := client.Resource(crdGVR).Get(context.Background(), need.crd, metav1.GetOptions{}); err != nil {
			missing = append(missing, need.install)
			continue
		}
		controllers, err := client.Resource(deploymentGVR).List(context.Background(), metav1.ListOptions{
			LabelSelector: releaseLabel + "=" + need.release,
		})
		if err != nil || len(controllers.Items) == 0 {
			missing = append(missing, need.install)
		}
	}
	return missing
}

// apiServed is the step between the definition and the object: it waits until the API server serves the
// kind that kro made from the definition.
type apiServed struct {
	dryRun bool
}

func (a *apiServed) Install(options application.Options) error {
	if a.dryRun {
		return nil
	}

	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	fmt.Print("Waiting for kro to serve the new API, EventQueue")
	if err := waitForAPI(client, apiTimeout, 2*time.Second); err != nil {
		fmt.Println()
		return err
	}
	fmt.Println("...done")

	return nil
}

func waitForAPI(client dynamic.Interface, timeout, interval time.Duration) error {
	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		crd, err := client.Resource(crdGVR).Get(context.Background(), instanceCRD, metav1.GetOptions{})
		if err == nil && established(crd) {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("kro did not make the API of the definition in %s: see why with "+
				"kubectl describe resourcegraphdefinition eventqueue.eksdemo", timeout)
		}
	}
}

func established(crd *unstructured.Unstructured) bool {
	conditions, _, _ := unstructured.NestedSlice(crd.Object, "status", "conditions")
	for _, c := range conditions {
		condition, ok := c.(map[string]any)
		if ok && condition["type"] == "Established" && condition["status"] == "True" {
			return true
		}
	}
	return false
}

func (a *apiServed) Uninstall(_ application.Options) error { return nil }
func (a *apiServed) SetDryRun()                            { a.dryRun = true }
func (a *apiServed) Type() application.InstallerType       { return application.ManifestInstaller }

// deleteAPI deletes the API that kro made from the definition. kro leaves it in the cluster when the definition
// is deleted (its chart has allowCRDDeletion off), and the uninstall leaves nothing. It runs after the wait for
// the instances, so no EventQueue is deleted with its API.
func deleteAPI(options application.Options) error {
	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	deleted, err := deleteLeftAPI(client, apiTimeout, 2*time.Second)
	if deleted {
		fmt.Printf("Deleted the API %q, which kro leaves when its definition is deleted\n", instanceCRD)
	}

	return err
}

// deleteLeftAPI waits until the definition is gone, and then deletes its API when it is the one of the
// definition: an API with the same name that something else made is left alone.
func deleteLeftAPI(client dynamic.Interface, timeout, interval time.Duration) (bool, error) {
	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		_, err := client.Resource(definitionGVR).Get(context.Background(), definitionName, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			break
		}
		if !time.Now().Before(deadline) {
			return false, fmt.Errorf("the definition %s is still there after %s, so its API %s was left: see what holds it "+
				"with kubectl get resourcegraphdefinition %s -o yaml", definitionName, timeout, instanceCRD, definitionName)
		}
	}

	crd, err := client.Resource(crdGVR).Get(context.Background(), instanceCRD, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed reading the API %s: %w", instanceCRD, err)
	}
	if crd.GetLabels()[definitionLabel] != definitionName {
		return false, nil
	}

	err = client.Resource(crdGVR).Delete(context.Background(), instanceCRD, metav1.DeleteOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return false, fmt.Errorf("failed deleting the API %s: %w", instanceCRD, err)
	}

	return true, nil
}

// waitForInstancesGone waits until no EventQueue is left. An EventQueue that is deleted stays until the
// controllers have deleted its queue and its rule in AWS. The definition, which is uninstalled next, has to
// outlive it: without the definition nothing would finish the delete, and the queue would stay in AWS.
func waitForInstancesGone(options application.Options) error {
	client, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	fmt.Print("Waiting for the queue and the rule to be deleted in AWS")
	if err := waitForNoInstances(client, deleteTimeout, 3*time.Second); err != nil {
		fmt.Println()
		return err
	}
	fmt.Println("...done")

	return nil
}

func waitForNoInstances(client dynamic.Interface, timeout, interval time.Duration) error {
	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		list, err := client.Resource(instanceGVR).List(context.Background(), metav1.ListOptions{})
		if apierrors.IsNotFound(err) || (err == nil && len(list.Items) == 0) {
			return nil
		}
		if !time.Now().Before(deadline) {
			names := []string{}
			if err == nil {
				for _, item := range list.Items {
					names = append(names, item.GetNamespace()+"/"+item.GetName())
				}
			}
			return fmt.Errorf("an EventQueue is still there after %s (%s), so the definition was left in place: it is what "+
				"deletes the queue and the rule in AWS. See what holds it with kubectl get eventqueue -A -o yaml, and run "+
				"the uninstall again", timeout, strings.Join(names, ", "))
		}
	}
}

// The definition is a new API, kind EventQueue, with one field: the source of the events. For each EventQueue
// kro creates two objects of ACK, and the controllers create what they describe in AWS:
//
//   - a queue of Amazon SQS, with a policy that lets Amazon EventBridge send to it, and only from the rule below
//   - a rule of Amazon EventBridge on the default event bus, for the events of the source, with the queue as its target
//
// The rule waits for the queue, since its target is the ARN that the queue has once it exists. The policy of
// the queue names the rule by the ARN it will have, which is known from its name, so the queue waits for nothing.
const definitionTemplate = `---
apiVersion: kro.run/v1alpha1
kind: ResourceGraphDefinition
metadata:
  name: eventqueue.eksdemo
spec:
  schema:
    apiVersion: v1alpha1
    kind: EventQueue
    spec:
      source: string | default="eksdemo.demo"
    status:
      queueURL: ${queue.status.queueURL}
      queueARN: ${queue.status.ackResourceMetadata.arn}
      ruleARN: ${rule.status.ackResourceMetadata.arn}
  resources:
    - id: queue
      template:
        apiVersion: sqs.services.k8s.aws/v1alpha1
        kind: Queue
        metadata:
          name: ${schema.metadata.name}-events
        spec:
          queueName: eksdemo-{{ .ClusterName }}-${schema.metadata.name}-events
          policy: |
            {
              "Version": "2012-10-17",
              "Statement": [{
                "Sid": "EventsOfTheRule",
                "Effect": "Allow",
                "Principal": {"Service": "events.amazonaws.com"},
                "Action": "sqs:SendMessage",
                "Resource": "arn:{{ .Partition }}:sqs:{{ .Region }}:{{ .Account }}:eksdemo-{{ .ClusterName }}-${schema.metadata.name}-events",
                "Condition": {"ArnEquals": {"aws:SourceArn": "arn:{{ .Partition }}:events:{{ .Region }}:{{ .Account }}:rule/eksdemo-{{ .ClusterName }}-${schema.metadata.name}"}}
              }]
            }
    - id: rule
      template:
        apiVersion: eventbridge.services.k8s.aws/v1alpha1
        kind: Rule
        metadata:
          name: ${schema.metadata.name}-events
        spec:
          name: eksdemo-{{ .ClusterName }}-${schema.metadata.name}
          description: "eksdemo: events of ${schema.spec.source} to the queue of EventQueue ${schema.metadata.name}"
          eventBusName: default
          eventPattern: '{"source": ["${schema.spec.source}"]}'
          state: ENABLED
          targets:
            - id: queue
              arn: ${queue.status.ackResourceMetadata.arn}
`

const instanceTemplate = `---
apiVersion: kro.run/v1alpha1
kind: EventQueue
metadata:
  name: {{ .Queue }}
  namespace: {{ .Namespace }}
spec:
  source: {{ .Source }}
`
