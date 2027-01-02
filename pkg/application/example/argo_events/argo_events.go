package argo_events

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/argo/events"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8s "k8s.io/client-go/kubernetes"
)

// Docs: https://argoproj.github.io/argo-events/quick_start/
//       https://argoproj.github.io/argo-events/eventsources/setup/webhook/
//       https://argoproj.github.io/argo-events/sensors/triggers/k8s-object-trigger/

// EventLabel is on every ConfigMap that the sensor creates, one for each event.
const EventLabel = "eksdemo.io/argo-event"

// NewApp is the smallest thing that Argo Events does, end to end: an HTTP request comes in, and an object is
// created in the cluster with what the request said.
//
// It is the webhook example of the project with one change. There the sensor starts an Argo Workflow, which
// needs Argo Workflows in the cluster. Here it creates a ConfigMap, so the example needs nothing else, and
// `kubectl get configmap` shows each event.
func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "argo-events",
			Description: "An HTTP request becomes an object in the cluster: event bus, webhook event source and sensor",
			Aliases:     []string{"argoevents"},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.ManifestInstaller{
				AppName: "example-argo-events",
				ResourceTemplate: &template.TextTemplate{
					Template: manifestTemplate,
				},
			},
			After: cleanup,
		},

		Options: &Options{
			ApplicationOptions: application.ApplicationOptions{
				DisableServiceAccountFlag: true,
				DisableVersionFlag:        true,
				Namespace:                 events.Namespace,
			},
		},
	}
}

type Options struct {
	application.ApplicationOptions
}

func (o *Options) EventLabel() string { return EventLabel }

var eventBusGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

// PreInstall stops when the cluster has no Argo Events: the manifest would be refused, kind by kind, with a
// message about a kind that no API has.
func (o *Options) PreInstall() error {
	if o.DryRun {
		return nil
	}

	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if _, err := dynamicClient.Resource(eventBusGVR).Get(context.Background(), "sensors.argoproj.io", metav1.GetOptions{}); err != nil {
		return fmt.Errorf("the example is made of the objects of Argo Events, which is not installed. "+
			"Install it with: eksdemo install argo events -c %s", o.ClusterName)
	}

	return nil
}

// cleanup deletes the ConfigMaps that the sensor created: they are of no release, so the uninstall leaves them.
func cleanup(options application.Options) error {
	client, err := kubernetes.Client(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return deleteEvents(client, options.Common().Namespace)
}

func deleteEvents(client k8s.Interface, namespace string) error {
	ctx := context.Background()

	events, err := client.CoreV1().ConfigMaps(namespace).List(ctx, metav1.ListOptions{LabelSelector: EventLabel})
	if err != nil {
		return fmt.Errorf("failed to list the ConfigMaps of the events in namespace %q: %w", namespace, err)
	}
	for _, event := range events.Items {
		if err := client.CoreV1().ConfigMaps(namespace).Delete(ctx, event.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("failed to delete the ConfigMap %q of an event: %w", event.Name, err)
		}
	}

	return nil
}

// The event bus is where the event source puts an event and the sensor takes it from: three NATS Pods. The
// event source is an HTTP server with one endpoint, and a Service in front of it. The sensor waits for an
// event of that endpoint and creates a ConfigMap, whose "message" is the "message" of the body of the request.
// The sensor creates it as its service account, which may create ConfigMaps and nothing else.
const manifestTemplate = `---
apiVersion: argoproj.io/v1alpha1
kind: EventBus
metadata:
  name: default
  namespace: {{ .Namespace }}
spec:
  jetstream:
    version: latest
---
apiVersion: argoproj.io/v1alpha1
kind: EventSource
metadata:
  name: webhook
  namespace: {{ .Namespace }}
spec:
  service:
    ports:
    - port: 12000
      targetPort: 12000
  webhook:
    example:
      port: "12000"
      endpoint: /example
      method: POST
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: example-sensor
  namespace: {{ .Namespace }}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: example-sensor
  namespace: {{ .Namespace }}
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["create"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: example-sensor
  namespace: {{ .Namespace }}
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: example-sensor
subjects:
- kind: ServiceAccount
  name: example-sensor
  namespace: {{ .Namespace }}
---
apiVersion: argoproj.io/v1alpha1
kind: Sensor
metadata:
  name: webhook
  namespace: {{ .Namespace }}
spec:
  template:
    serviceAccountName: example-sensor
  dependencies:
  - name: request
    eventSourceName: webhook
    eventName: example
  triggers:
  - template:
      name: record-the-event
      k8s:
        operation: create
        source:
          resource:
            apiVersion: v1
            kind: ConfigMap
            metadata:
              generateName: event-
              namespace: {{ .Namespace }}
              labels:
                {{ .EventLabel }}: webhook
            data:
              message: the request had no message
        parameters:
        - src:
            dependencyName: request
            dataKey: body.message
          dest: data.message
`
