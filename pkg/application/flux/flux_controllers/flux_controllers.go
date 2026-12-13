package flux_controllers

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://fluxcd.io/docs/
// GitHub:  https://github.com/fluxcd/flux2/
// Helm:    https://github.com/fluxcd-community/helm-charts/tree/main/charts/flux2
// Repo:    ghcr.io/fluxcd/<resource>-controller
// Version: Latest Chart is 2.20.0, Flux v2.10.0 (as of 12/13/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "flux",
			Name:        "controllers",
			Description: "Flux Controllers",
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "flux2",
			ReleaseName:   "flux2",
			RepositoryURL: "https://fluxcd-community.github.io/helm-charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.20.0",
				Latest:        "v2.10.0",
				PreviousChart: "1.0.0",
				Previous:      "v0.31.3",
			},
			DisableServiceAccountFlag: true,
			LockVersionFlag:           true,
			Namespace:                 "flux-system",
		},
	}

	return app
}

const valuesTemplate = ``
