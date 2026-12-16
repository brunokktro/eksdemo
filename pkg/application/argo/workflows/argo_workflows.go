package workflows

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://argoproj.github.io/argo-workflows/
// GitHub:  https://github.com/argoproj/argo-workflows
// Helm:    https://github.com/argoproj/argo-helm/tree/main/charts/argo-workflows
// Repo:    quay.io/argoproj/argocli, quay.io/argoproj/workflow-controller
// Version: Latest Chart is 2.0.22, Argo Workflows v4.1.7 (as of 12/16/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "argo",
			Name:        "workflows",
			Description: "Workflow engine for Kubernetes",
			Aliases:     []string{"workflow"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "argo-workflows",
			ReleaseName:   "argo-workflows",
			RepositoryURL: "https://argoproj.github.io/argo-helm",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options, app.Flags = newOptions()

	return app
}

// The chart creates the Role that a workflow Pod needs to report its result, but no service account to hold it:
// a workflow then fails with "workflowtaskresults.argoproj.io is forbidden". Here the service account
// "argo-workflow" is created in the "default" namespace, and workflows that name none run with it.
const valuesTemplate = `---
images:
  tag: {{ .Version }}
fullnameOverride: argo
workflow:
  serviceAccount:
    create: true
controller:
  workflowDefaults:
    spec:
      serviceAccountName: argo-workflow
server:
  serviceType: {{ .ServiceType }}
{{- if eq .ServiceType "LoadBalancer" }}
  serviceAnnotations:
    {{- .ServiceAnnotations | nindent 4 }}
{{- end }}
  extraArgs:
  - --auth-mode={{ .AuthMode }}
{{- if .IngressHost }}
  ingress:
    enabled: true
    annotations:
      {{- .IngressAnnotations | nindent 6 }}
    ingressClassName: {{ .IngressClass }}
    hosts:
    - {{ .IngressHost }}
    paths:
    - /
    pathType: Prefix
    tls:
    - hosts:
      - {{ .IngressHost }}
    {{- if ne .IngressClass "alb" }}
      secretName: argo-workflows-tls
    {{- end }}
{{- end }}
`
