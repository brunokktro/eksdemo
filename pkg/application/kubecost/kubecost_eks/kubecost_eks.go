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

const releaseName = "kubecost-eks"

func NewApp() *application.Application {
	options, flags := kubecost.NewOptions(releaseName)

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "kubecost",
			Name:        "eks",
			Description: "EKS optimized bundle of Kubecost",
		},

		Dependencies: options.Cloud.Dependencies(),

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "kubecost",
				ReleaseName:   releaseName,
				RepositoryURL: "oci://public.ecr.aws/kubecost/kubecost",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
				PostRenderKustomize: &template.TextTemplate{
					Template: kubecost.SpotFeedPatch,
				},
			},
			After: kubecost.DeleteVolumes(releaseName),
		},

		Options: options,
		Flags:   flags,
	}

	return app
}

// Kubecost 3 has another architecture than Kubecost 1 and 2: an agent collects the data of the cluster, and there is
// no Prometheus and no Grafana in the chart. The name of the cluster is global.clusterId. The database of the
// aggregator asks for 128 GiB by default, which is 32 GiB here: a demo keeps days of data, not months.
// The images are the ones of values-eks-cost-monitoring.yaml of the chart, from public.ecr.aws.
//
// With the flags of the cloud integration, three things more. The cloud cost part gets its configuration, which
// the chart keeps in a Secret, and the service account it runs with gets the role that queries the report. The
// chart puts the annotations of that service account on the one of the cluster controller too, unless it has
// its own, so it gets one that names no role: the role trusts one service account, and a Pod that is told to
// use a role it cannot assume has no credentials at all. And the agent gets the place of the Spot data feed,
// and its service account the role that reads it.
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
{{- if .Cloud.Athena }}
  cloudIntegrationJSON: {{ .CloudIntegrationJSON | squote }}
{{- end }}
serviceAccount:
  name: {{ .ServiceAccount }}
{{- if .Cloud.Athena }}
  annotations:
    {{ .IrsaAnnotation }}
{{- end }}
forecasting:
  image:
    repository: kubecost/modeling
networkCosts:
  image:
    repository: kubecost/network-costs
clusterController:
  image:
    repository: kubecost/cluster-controller
{{- if .Cloud.Athena }}
  serviceAccount:
    annotations:
      eksdemo.io/iam-role: none
{{- end }}
finopsagent:
  image:
    repository: kubecost/agent
{{- if .Cloud.Spot }}
  serviceAccount:
    annotations:
      {{ .IrsaAnnotationFor .Cloud.AgentServiceAccount }}
  agent:
    kubecost:
      projectID: {{ .Account | quote }}
      awsSpotDataBucket: {{ .Cloud.SpotBucket }}
      awsSpotDataRegion: {{ .Cloud.SpotRegion }}
      {{- if .Cloud.SpotPrefix }}
      awsSpotDataPrefix: {{ .Cloud.SpotPrefix }}
      {{- end }}
{{- end }}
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
