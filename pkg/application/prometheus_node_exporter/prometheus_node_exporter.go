package prometheus_node_exporter

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://prometheus.io/docs/guides/node-exporter/
// GitHub:  https://github.com/prometheus/node_exporter
// Helm:    https://github.com/prometheus-community/helm-charts/tree/main/charts/prometheus-node-exporter
// Repo:    quay.io/prometheus/node-exporter
// Version: Latest is Chart 6.0.1, App v1.13.1 (as of 12/23/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "prometheus-node-exporter",
			Description: "Prometheus Node Exporter",
			Aliases:     []string{"node-exporter"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "prometheus-node-exporter",
			ReleaseName:   "prometheus-node-exporter",
			RepositoryURL: "https://prometheus-community.github.io/helm-charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			Namespace:      "monitoring",
			ServiceAccount: "prometheus-node-exporter",
			EksAddonName:   "prometheus-node-exporter",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "6.0.1",
				Latest:        "v1.13.1",
				PreviousChart: "6.0.0",
				Previous:      "v1.13.1",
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
rbac:
  pspEnabled: false
`
