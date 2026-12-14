package kyverno

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs:    https://kyverno.io/docs/
// GitHub:  https://github.com/kyverno/kyverno/
// Helm:    https://github.com/kyverno/kyverno/tree/main/charts/kyverno
// Repo:    ghcr.io/kyverno/kyverno
// Version: Latest is Chart 3.10.0, App v1.20.0 (as of 12/12/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "policy",
			Name:        "kyverno",
			Description: "Kubernetes Native Policy Management",
		},

		Options: &application.ApplicationOptions{
			Namespace:      "kyverno",
			ServiceAccount: "kyverno",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "3.10.0",
				Latest:        "v1.20.0",
				PreviousChart: "2.5.2",
				Previous:      "v1.7.2",
			},
		},

		Installer: &installerWithCleanup{&installer.HelmInstaller{
			ChartName:     "kyverno",
			ReleaseName:   "policy-kyverno",
			RepositoryURL: "https://kyverno.github.io/kyverno/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		}},
	}

	return app
}

// The webhook configurations that the cleanup controller of Kyverno creates when it starts. The chart does not
// own them, and they are still in the cluster after its uninstall. The second one is called for every create and
// update in the cluster, and then points to a Service that is gone.
var leftoverWebhooks = []string{"kyverno-cleanup-validating-webhook-cfg", "kyverno-ttl-validating-webhook-cfg"}

var validatingWebhooksGVR = schema.GroupVersionResource{
	Group: "admissionregistration.k8s.io", Version: "v1", Resource: "validatingwebhookconfigurations",
}

type installerWithCleanup struct {
	*installer.HelmInstaller
}

func (i *installerWithCleanup) Uninstall(options application.Options) error {
	if err := i.HelmInstaller.Uninstall(options); err != nil {
		return err
	}

	client, err := kubernetes.DynamicClient(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return deleteLeftoverWebhooks(client, 6, 3*time.Second)
}

// deleteLeftoverWebhooks deletes the webhook configurations more than once: the controller that creates them is
// still shutting down when the uninstall returns, and may write them again.
func deleteLeftoverWebhooks(client dynamic.Interface, rounds int, interval time.Duration) error {
	for round := 0; round < rounds; round++ {
		for _, name := range leftoverWebhooks {
			err := client.Resource(validatingWebhooksGVR).Delete(context.Background(), name, metav1.DeleteOptions{})
			if err == nil {
				fmt.Printf("Deleted the webhook configuration %q that Kyverno left behind\n", name)
			} else if !api_errors.IsNotFound(err) {
				return fmt.Errorf("failed to delete webhook configuration %q: %w", name, err)
			}
		}
		if round < rounds-1 {
			time.Sleep(interval)
		}
	}

	return nil
}

// Chart 3 has one section for each controller. Only the admission controller is named here: the others keep
// the names of the chart. The images are the ones of the chart version, so the version of the application and
// the chart cannot drift apart.
const valuesTemplate = `---
fullnameOverride: kyverno
admissionController:
  rbac:
    serviceAccount:
      name: {{ .ServiceAccount }}
`
