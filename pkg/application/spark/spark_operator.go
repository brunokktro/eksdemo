package spark

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://www.kubeflow.org/docs/components/spark-operator/
// GitHub:  https://github.com/kubeflow/spark-operator
// Helm:    https://github.com/kubeflow/spark-operator/tree/master/charts/spark-operator-chart
// Repo:    https://hub.docker.com/r/kubeflow/spark-operator/
// Version: Latest is Chart 2.6.1, App 2.6.1 (as of 12/13/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Name:        "spark-operator",
			Description: "Kubeflow Spark Operator",
			Aliases:     []string{"spark"},
		},

		Flags: flags,

		Installer: &installer.HelmInstaller{
			ChartName:     "spark-operator",
			ReleaseName:   "spark-operator",
			RepositoryURL: "https://kubeflow.github.io/spark-operator",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,
	}
}

// https://github.com/kubeflow/spark-operator/blob/master/charts/spark-operator-chart/values.yaml
const valuesTemplate = `---
image:
  tag: {{ .Version }}
controller:
  serviceAccount:
    name: {{ .ServiceAccount }}
`
