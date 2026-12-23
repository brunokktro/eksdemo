package podinfo

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://github.com/stefanprodan/podinfo/blob/master/README.md
// GitHub:  https://github.com/stefanprodan/podinfo
// Helm:    https://github.com/stefanprodan/podinfo/tree/master/charts/podinfo
// Repo:    ghcr.io/stefanprodan/podinfo
// Version: Latest is Chart 7.1.0, App 7.1.0 (as of 12/23/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "podinfo",
			Description: "Go app w/microservices best practices",
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "podinfo",
			ReleaseName:   "example-podinfo",
			RepositoryURL: "https://stefanprodan.github.io/podinfo",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "7.1.0",
				Latest:        "7.1.0",
				PreviousChart: "7.0.0",
				Previous:      "7.0.0",
			},
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "podinfo",
		},
	}

	return app
}

const valuesTemplate = `---
fullnameOverride: podinfo
image:
  tag: {{ .Version }}
service:
  type: {{ .ServiceType }}
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
{{- if .IngressHost }}
ingress:
  enabled: true
  className: {{ .IngressClass }}
  annotations:
    {{- .IngressAnnotations | nindent 4 }}
  hosts:
  - host: {{ .IngressHost }}
    paths:
    - path: /
      pathType: Prefix
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: podinfo-tls
  {{- end }}
{{- end }}
`
