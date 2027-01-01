package kubecost_vendor

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/kubecost"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://guide.kubecost.com/
// Helm:    https://github.com/kubecost/kubecost/tree/v3.3.2/kubecost
// Repo:    icr.io/kubecost/cost-model, icr.io/kubecost/frontend, icr.io/ibm-finops/agent
// Version: Latest is Chart/App 3.3.2 (as of 12/16/26). The chart "cost-analyzer" ends at 2.9, which only prepares
//          an upgrade to 3.0 and needs an object store.

const releaseName = "kubecost-vendor"

func NewApp() *application.Application {
	options, flags := kubecost.NewOptions(releaseName)

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "kubecost",
			Name:        "vendor",
			Description: "Vendor distribution of Kubecost",
		},

		Dependencies: options.Cloud.Dependencies(),

		Options: options,
		Flags:   flags,

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "kubecost",
				ReleaseName:   releaseName,
				RepositoryURL: "https://kubecost.github.io/kubecost/",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
				PostRenderKustomize: &template.TextTemplate{
					Template: kubecost.SpotFeedPatch,
				},
			},
			After: kubecost.DeleteVolumes(releaseName),
		},
	}

	return app
}

// Kubecost 3 has another architecture than Kubecost 1 and 2: an agent collects the data of the cluster, and there is
// no Prometheus and no Grafana in the chart. The name of the cluster is global.clusterId. The database of the
// aggregator asks for 128 GiB by default, which is 32 GiB here: a demo keeps days of data, not months.
// The flags of the cloud integration add what they add to the EKS bundle: see the comment there.
const valuesTemplate = `---
global:
  clusterId: {{ .ClusterName }}
frontend:
  image:
    tag: {{ .Version }}
  service:
    type: {{ .ServiceType }}
    annotations:
      {{- .ServiceAnnotations | nindent 6 }}
aggregator:
  image:
    tag: {{ .Version }}
  aggregatorDbStorage:
    storageRequest: 32Gi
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
clusterController:
  serviceAccount:
    annotations:
      eksdemo.io/iam-role: none
{{- end }}
{{- if .Cloud.Spot }}
finopsagent:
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
