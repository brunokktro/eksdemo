package contour

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://projectcontour.io/docs/
// GitHub:  https://github.com/projectcontour/contour
// Helm:    https://github.com/projectcontour/helm-charts/tree/main/charts/contour (the chart of the project)
// Repo:    ghcr.io/projectcontour/contour, docker.io/envoyproxy/envoy
// Version: Latest is Chart 0.10.0, App v1.34.0 (as of 12/23/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "ingress",
			Name:        "contour",
			Description: "Ingress Controller using Envoy proxy",
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "contour",
			ReleaseName:   "ingress-contour",
			RepositoryURL: "https://projectcontour.github.io/helm-charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options, app.Flags = newOptions()

	return app
}

// The Envoy image is the one the chart version was written for, so the two cannot drift apart.
const valuesTemplate = `---
fullnameOverride: contour
contour:
  image:
    tag: {{ .Version }}
  replicaCount: {{ .Replicas }}
`
