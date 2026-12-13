package kyverno

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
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

		Installer: &installer.HelmInstaller{
			ChartName:     "kyverno",
			ReleaseName:   "policy-kyverno",
			RepositoryURL: "https://kyverno.github.io/kyverno/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}

	return app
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
