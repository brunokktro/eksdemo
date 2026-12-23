package istiod

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://istio.io/latest/docs/
// GitHub:  https://github.com/istio/istio
// Helm:    https://github.com/istio/istio/tree/master/manifests/charts/istio-control/istio-discovery
// Repo:    https://hub.docker.com/r/istio/pilot
// Version: Latest is Chart 1.32.2, App 1.32.2 (as of 12/23/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "istio",
			Name:        "istiod",
			Description: "Istio Control Plane",
			Aliases:     []string{"control-plane", "control", "cp"},
		},

		Options: &application.ApplicationOptions{
			Namespace:      "istio-system",
			ServiceAccount: "istiod",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.32.2",
				Latest:        "1.32.2",
				PreviousChart: "1.32.1",
				Previous:      "1.32.1",
			},
			// Service Account name is hard coded in the Chart
			// https://github.com/istio/istio/blob/master/manifests/charts/istio-control/istio-discovery/templates/serviceaccount.yaml#L10
			DisableServiceAccountFlag: true,
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "istiod",
				ReleaseName:   "istio-istiod",
				RepositoryURL: "https://blob.istio.io/istio-release/charts",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
			},
			After: cleanup,
		},

		// TODO: option to choose namespace for monitors

		// PostInstallResources: []*resource.Resource{
		// 	podMonitor(),
		// 	serviceMonitor(),
		// },
	}
	return app
}

const valuesTemplate = `---
pilot:
  tag: {{ .Version }}
global:
  istioNamespace: {{ .Namespace }}
`
