package crds

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "linkerd",
			Name:        "crds",
			Description: "Linkerd Service Mesh Custom Resource Definitions",
			Aliases:     []string{"crd"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "linkerd-crds",
			ReleaseName:   "linkerd-crds",
			RepositoryURL: "https://helm.linkerd.io/edge",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2026.12.4",
				PreviousChart: "2026.12.3",
			},
			Namespace: "linkerd",
		},
	}
}

// https://github.com/linkerd/linkerd2/blob/main/charts/linkerd-crds/values.yaml
const valuesTemplate = ``
