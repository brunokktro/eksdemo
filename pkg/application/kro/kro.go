package kro

import (
	"github.com/awslabs/eksdemo/pkg/application"
	"github.com/awslabs/eksdemo/pkg/cmd"
	"github.com/awslabs/eksdemo/pkg/installer"
	"github.com/awslabs/eksdemo/pkg/template"
)

// Docs:    https://kro.run/docs/overview
// GitHub:  https://github.com/kubernetes-sigs/kro
// Helm:    https://github.com/kubernetes-sigs/kro/tree/main/helm
// Repo:    registry.k8s.io/kro/kro
// Version: Latest is Chart 0.10.0, App v0.10.0 (as of 12/10/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "kro",
			Description: "Kube Resource Orchestrator (kro)",
		},

		Options: &application.ApplicationOptions{
			Namespace:      "kro",
			ServiceAccount: "kro",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.10.0",
				Latest:        "v0.10.0",
				PreviousChart: "0.10.0",
				Previous:      "v0.10.0",
			},
		},

		Installer: &installer.HelmInstaller{
			ReleaseName:   "kro",
			RepositoryURL: "oci://registry.k8s.io/kro/charts/kro",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
}

// https://github.com/kubernetes-sigs/kro/blob/main/helm/values.yaml
const valuesTemplate = `---
image:
  tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
`
