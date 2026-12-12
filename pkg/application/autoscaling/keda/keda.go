package keda

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://keda.sh/docs/
// GitHub:  https://github.com/kedacore/keda
// Helm:    https://github.com/kedacore/charts/tree/main/keda
// Repo:    ghcr.io/kedacore/keda
// Version: Latest is Chart 2.21.1, App 2.21.1 (as of 12/11/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "autoscaling",
			Name:        "keda",
			Description: "Kubernetes-based Event Driven Autoscaling",
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "keda",
			ReleaseName:   "autoscaling-keda",
			RepositoryURL: "https://kedacore.github.io/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options = options
	app.Flags = flags

	return app
}

const valuesTemplate = `---
serviceAccount:
  name: {{ .ServiceAccount }}
`
