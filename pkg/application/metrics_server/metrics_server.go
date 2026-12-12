package metrics_server

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://github.com/kubernetes-sigs/metrics-server/blob/master/README.md
// GitHub:  https://github.com/kubernetes-sigs/metrics-server
// Helm:    https://github.com/kubernetes-sigs/metrics-server/tree/master/charts/metrics-server
// Repo:    registry.k8s.io/metrics-server/metrics-server
// Version: Latest is Chart 3.14.0, App v0.9.0 (as of 12/11/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "metrics-server",
			Description: "Kubernetes Metric Server",
			Aliases:     []string{"metrics"},
		},

		Options: &application.ApplicationOptions{
			Namespace:      "kube-system",
			ServiceAccount: "metrics-server",
			EksAddonName:   "metrics-server",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "3.14.0",
				Latest:        "v0.9.0",
				PreviousChart: "3.10.0",
				Previous:      "v0.6.3",
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "metrics-server",
			ReleaseName:   "metrics-server",
			RepositoryURL: "https://kubernetes-sigs.github.io/metrics-server/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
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
