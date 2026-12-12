package kube_state_metrics

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://github.com/kubernetes/kube-state-metrics/tree/main/docs
// GitHub:  https://github.com/kubernetes/kube-state-metrics
// Helm:    https://github.com/prometheus-community/helm-charts/tree/main/charts/kube-state-metrics
// Repo:    registry.k8s.io/kube-state-metrics/kube-state-metrics
// Version: Latest is Chart 9.2.0, App v2.21.0 (as of 12/11/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "kube-state-metrics",
			Description: "Kube State Metrics",
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "kube-state-metrics",
			ReleaseName:   "kube-state-metrics",
			RepositoryURL: "https://prometheus-community.github.io/helm-charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			Namespace:      "kube-system",
			ServiceAccount: "kube-state-metrics",
			EksAddonName:   "kube-state-metrics",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "9.2.0",
				Latest:        "v2.21.0",
				PreviousChart: "4.29.0",
				Previous:      "v2.7.0",
			},
		},
	}

	return app
}

const valuesTemplate = `---
image:
  tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
`
