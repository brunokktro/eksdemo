package harbor

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://goharbor.io/docs
// GitHub:  https://github.com/goharbor/harbor
// Helm:    https://github.com/goharbor/harbor-helm
// Repo:    goharbor/harbor-core, goharbor/harbor-portal, goharbor/registry-photon
// Version: Latest is Chart 1.20.0, App v2.16.0 (as of 12/16/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "harbor",
			Description: "Cloud Native Registry",
		},

		Options: &application.ApplicationOptions{},

		Installer: &installer.HelmInstaller{
			ChartName:     "harbor",
			ReleaseName:   "harbor",
			RepositoryURL: "https://helm.goharbor.io",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options, app.Flags = newOptions()

	return app
}

// Harbor removed ChartMuseum in 2.8 and Notary in 2.9, and the chart has no values for them any more. Charts are
// stored as OCI artifacts, and signatures with Cosign or Notation.
const valuesTemplate = `---
expose:
  type: ingress
  ingress:
    hosts:
      core: {{ .IngressHost }}
    className: {{ .IngressClass }}
    annotations:
      {{- .IngressAnnotations | nindent 6 }}
externalURL: https://{{ .IngressHost }}
harborAdminPassword: {{ .AdminPassword }}
portal:
  image:
    tag: {{ .Version }}
core:
  image:
    tag: {{ .Version }}
jobservice:
  image:
    tag: {{ .Version }}
registry:
  registry:
    image:
      tag: {{ .Version }}
  controller:
    image:
      tag: {{ .Version }}
trivy:
  image:
    tag: {{ .Version }}
database:
  internal:
    image:
      tag: {{ .Version }}
redis:
  internal:
    image:
      tag: {{ .Version }}
exporter:
  image:
    tag: {{ .Version }}
`
