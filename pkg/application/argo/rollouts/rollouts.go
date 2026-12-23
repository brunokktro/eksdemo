package rollouts

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://argo-rollouts.readthedocs.io/
// GitHub:  https://github.com/argoproj/argo-rollouts
// Helm:    https://github.com/argoproj/argo-helm/tree/main/charts/argo-rollouts
// Repo:    quay.io/argoproj/argo-rollouts
// Version: Latest is Chart 2.44.2, App v1.11.0 (as of 12/23/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "argo",
			Name:        "rollouts",
			Description: "Progressive delivery for Kubernetes: canary and blue-green",
			Aliases:     []string{"rollout"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "argo-rollouts",
			ReleaseName:   "argo-rollouts",
			RepositoryURL: "https://argoproj.github.io/argo-helm",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
			Wait: true,
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.44.2",
				Latest:        "v1.11.0",
				PreviousChart: "2.44.1",
				Previous:      "v1.11.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "argo-rollouts",
		},
	}
}

// One replica of the controller is enough for a demo. The chart default is two.
const valuesTemplate = `---
# The chart keeps its custom resource definitions after the uninstall by default.
keepCRDs: false
controller:
  replicas: 1
  image:
    tag: {{ .Version }}
`
