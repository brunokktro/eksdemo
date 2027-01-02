package events

import (
	"context"
	"fmt"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs:    https://argoproj.github.io/argo-events/
// GitHub:  https://github.com/argoproj/argo-events
// Helm:    https://github.com/argoproj/argo-helm/tree/main/charts/argo-events
// Repo:    quay.io/argoproj/argo-events
// Version: Latest Chart is 2.5.1, Argo Events v1.9.14 (as of 01/02/27)

// Namespace is where the controller runs, and where the example creates its event bus by default.
const Namespace = "argo-events"

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "argo",
			Name:        "events",
			Description: "Event-driven workflow automation: event sources, sensors and triggers",
			Aliases:     []string{"event"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "argo-events",
			ReleaseName:   "argo-events",
			RepositoryURL: "https://argoproj.github.io/argo-helm",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
			// The example comes right after, and the controller has to be there to act on its objects.
			Wait: true,
		},

		Options: &Options{
			ApplicationOptions: application.ApplicationOptions{
				DefaultVersion: &application.LatestPrevious{
					LatestChart:   "2.5.1",
					Latest:        "v1.9.14",
					PreviousChart: "2.5.0",
					Previous:      "v1.9.13",
				},
				DisableServiceAccountFlag: true,
				Namespace:                 Namespace,
			},
		},
	}
}

type Options struct {
	application.ApplicationOptions
}

// The kinds of Argo Events. Its definitions go with the release, and every object of these kinds with them.
var kinds = []schema.GroupVersionResource{
	{Group: "argoproj.io", Version: "v1alpha1", Resource: "sensors"},
	{Group: "argoproj.io", Version: "v1alpha1", Resource: "eventsources"},
	{Group: "argoproj.io", Version: "v1alpha1", Resource: "eventbus"},
}

// PreDependencies stops an uninstall while the cluster has event sources, sensors or event buses: they would
// be deleted with the definitions, with no word, and whatever installed them would be left half there.
func (o *Options) PreDependencies(action application.Action) error {
	if err := o.ApplicationOptions.PreDependencies(action); err != nil {
		return err
	}
	if action != application.Uninstall {
		return nil
	}

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	if inUse := objectsInUse(client); len(inUse) > 0 {
		return fmt.Errorf("the cluster still has objects of Argo Events, which an uninstall would delete: %s. "+
			"Uninstall what created them first, for example: eksdemo uninstall example-argo-events -c %s",
			strings.Join(inUse, ", "), o.ClusterName)
	}

	return nil
}

// objectsInUse lists the objects of Argo Events of the cluster, as kind namespace/name.
func objectsInUse(client dynamic.Interface) []string {
	inUse := []string{}
	for _, kind := range kinds {
		list, err := client.Resource(kind).List(context.Background(), metav1.ListOptions{})
		if err != nil {
			// The kind is not there: Argo Events is not installed, or not all of it.
			continue
		}
		for _, item := range list.Items {
			inUse = append(inUse, fmt.Sprintf("%s %s/%s", item.GetKind(), item.GetNamespace(), item.GetName()))
		}
	}
	return inUse
}

// The definitions of EventBus, EventSource and Sensor go with the release: the chart keeps them by default,
// and an uninstall would leave them in the cluster. Deleting them deletes every object of those kinds, so
// uninstall what uses them first.
//
// https://github.com/argoproj/argo-helm/blob/main/charts/argo-events/values.yaml
const valuesTemplate = `---
fullnameOverride: argo-events
global:
  image:
    tag: {{ .Version }}
crds:
  install: true
  keep: false
`
