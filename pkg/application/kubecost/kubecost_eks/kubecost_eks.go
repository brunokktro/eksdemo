package kubecost_eks

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/kubecost"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://docs.aws.amazon.com/eks/latest/userguide/cost-monitoring.html
// Docs:    https://guide.kubecost.com/
// Helm:    https://github.com/kubecost/kubecost/tree/v3.3.2/kubecost
// Values:  https://github.com/kubecost/kubecost/blob/v3.3.2/kubecost/values.yaml
// Values:  https://github.com/kubecost/kubecost/blob/v3.3.2/kubecost/values-eks-cost-monitoring.yaml
// Repo:    https://gallery.ecr.aws/kubecost/cost-model
// Repo:    https://gallery.ecr.aws/kubecost/frontend
// Repo:    https://gallery.ecr.aws/kubecost/agent
// Version: Latest is Chart/App 3.3.2 (as of 12/16/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "kubecost",
			Name:        "eks",
			Description: "EKS optimized bundle of Kubecost",
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "kubecost",
				ReleaseName:   "kubecost-eks",
				RepositoryURL: "oci://public.ecr.aws/kubecost/kubecost",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
			},
			After: kubecost.DeleteVolumes("kubecost-eks"),
		},
	}

	app.Options, app.Flags = newOptions()

	return app
}

// Kubecost 3 has another architecture than Kubecost 1 and 2: an agent collects the data of the cluster, and there is
// no Prometheus and no Grafana in the chart. The name of the cluster is global.clusterId. The database of the
// aggregator asks for 128 GiB by default, which is 32 GiB here: a demo keeps days of data, not months.
// The images are the ones of values-eks-cost-monitoring.yaml of the chart, from public.ecr.aws.
const valuesTemplate = `---
global:
  clusterId: {{ .ClusterName }}
  imageRegistry: public.ecr.aws
frontend:
  image:
    repository: kubecost/frontend
    tag: {{ .Version }}
  service:
    type: {{ .ServiceType }}
    annotations:
      {{- .ServiceAnnotations | nindent 6 }}
aggregator:
  image:
    repository: kubecost/cost-model
    tag: {{ .Version }}
  aggregatorDbStorage:
    storageRequest: 32Gi
  retention1d: 16
localStore:
  image:
    tag: {{ .Version }}
cloudCost:
  image:
    tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
forecasting:
  image:
    repository: kubecost/modeling
networkCosts:
  image:
    repository: kubecost/network-costs
clusterController:
  image:
    repository: kubecost/cluster-controller
finopsagent:
  image:
    repository: kubecost/agent
mcp:
  image:
    repository: kubecost/mcp-kubecost
{{- if .IngressHost }}
ingress:
  enabled: true
  className: {{ .IngressClass }}
  annotations:
    {{- .IngressAnnotations | nindent 4 }}
  pathType: Prefix
  hosts:
    - {{ .IngressHost }}
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: cost-analyzer-tls
  {{- end }}
{{- end }}
`
