package istio_base

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:     https://github.com/istio/istio/blob/master/manifests/charts/README.md
// Helm:     https://github.com/istio/istio/tree/master/manifests/charts/base
// Versions: https://artifacthub.io/packages/helm/istio-official/base

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "istio",
			Name:        "base",
			Description: "Istio Base (includes CRDs)",
		},

		Options: &application.ApplicationOptions{
			Namespace: "istio-system",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.32.1",
				Latest:        "none",
				PreviousChart: "1.14.1",
				Previous:      "none",
			},
			DisableServiceAccountFlag: true,
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "base",
			ReleaseName:   "istio-base",
			RepositoryURL: "https://blob.istio.io/istio-release/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	return app
}

const valuesTemplate = ``
