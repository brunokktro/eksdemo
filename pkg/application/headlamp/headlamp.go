package headlamp

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://headlamp.dev/docs/latest/installation/in-cluster/
// GitHub:  https://github.com/kubernetes-sigs/headlamp
// Helm:    https://kubernetes-sigs.github.io/headlamp/
// Repo:    ghcr.io/headlamp-k8s/headlamp
// Version: Latest is Chart 0.47.0, App v0.47.0 (as of 12/23/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "headlamp",
			Description: "An easy-to-use and extensible Kubernetes web UI",
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "headlamp",
			ReleaseName:   "headlamp",
			RepositoryURL: "https://kubernetes-sigs.github.io/headlamp/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.47.0",
				Latest:        "v0.47.0",
				PreviousChart: "0.46.0",
				Previous:      "v0.46.0",
			},
			Namespace: "headlamp",
		},
	}

	return app
}

const valuesTemplate = `---
replicaCount: 1
image:
  tag: {{ .Version }}

config:
  baseURL: ""
  pluginsDir: "/headlamp/plugins"

serviceAccount:
  create: true

clusterRoleBinding:
  create: true

persistentVolumeClaim:
  enabled: false
`
