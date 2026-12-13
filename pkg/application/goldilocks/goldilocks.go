package goldilocks

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://goldilocks.docs.fairwinds.com/
// GitHub:  https://github.com/FairwindsOps/goldilocks
// Helm:    https://github.com/FairwindsOps/charts/tree/master/stable/goldilocks
// Repo:    us-docker.pkg.dev/fairwinds-ops/oss/goldilocks
// Version: Latest is Chart 11.3.2, App v4.16.3 (as of 12/12/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Name:        "goldilocks",
			Description: "Get your resource requests \"Just Right\"",
		},

		Flags: flags,

		Installer: &installer.HelmInstaller{
			ChartName:     "goldilocks",
			ReleaseName:   "goldilocks",
			RepositoryURL: "https://charts.fairwinds.com/stable",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,
	}
}

// https://github.com/FairwindsOps/charts/blob/master/stable/goldilocks/values.yaml
const valuesTemplate = `---
vpa:
  enabled: {{ not .NoVPA }}
image:
  tag: {{ .Version }}
dashboard:
  replicaCount: 1
  service:
    type: {{ .ServiceType }}
    annotations:
      {{- .ServiceAnnotations | nindent 6 }}
{{- if .IngressHost }}
  ingress:
    enabled: true
    ingressClassName: {{ .IngressClass }}
    annotations:
      {{- .IngressAnnotations | nindent 6 }}
    hosts:
    - host: {{ .IngressHost }}
      paths:
      - path: /
        type: Prefix
    tls:
    - hosts:
      - {{ .IngressHost }}
    {{- if ne .IngressClass "alb" }}
      secretName: goldilocks-dashboard-tls
    {{- end }}
{{- end }}
`
