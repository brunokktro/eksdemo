package trainer

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://www.kubeflow.org/docs/components/trainer/
// GitHub:  https://github.com/kubeflow/trainer
// Helm:    https://github.com/kubeflow/trainer/tree/master/charts/kubeflow-trainer
// Repo:    ghcr.io/kubeflow/trainer/trainer-controller-manager
// Version: Latest is Chart 2.4.0, App v2.4.0 (as of 12/25/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "kubeflow-trainer",
			Description: "Training jobs as Kubernetes objects: one TrainJob runs a model training on several nodes",
			Aliases:     []string{"trainer"},
		},

		Installer: &installer.HelmInstaller{
			ReleaseName:   "kubeflow-trainer",
			RepositoryURL: "oci://ghcr.io/kubeflow/charts/kubeflow-trainer",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
			Wait: true,
		},

		Options: &application.ApplicationOptions{
			Namespace: "kubeflow-system",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.4.0",
				Latest:        "v2.4.0",
				PreviousChart: "2.3.0",
				Previous:      "v2.3.0",
			},
			// The names of the service accounts are fixed in the chart.
			DisableServiceAccountFlag: true,
		},
	}
}

// Kubeflow Trainer and JobSet, which it uses to run the Pods of a job as one unit, with one runtime: PyTorch
// distributed. A runtime is the blueprint of a kind of training, written once by who runs the platform. A person
// who trains a model writes a TrainJob that names it. The other runtimes of the chart (DeepSpeed, MLX, JAX,
// TorchTune) are left out: "--set runtimes.defaultEnabled=true" brings them all.
//
// https://github.com/kubeflow/trainer/blob/master/charts/kubeflow-trainer/values.yaml
const valuesTemplate = `---
jobset:
  install: true
runtimes:
  torchDistributed:
    enabled: true
`
