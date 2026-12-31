package kubecost_eks_amp

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/amp_workspace"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://docs.aws.amazon.com/eks/latest/userguide/cost-monitoring.html
// Docs:    https://guide.kubecost.com/
// Helm:    https://github.com/kubecost/kubecost/tree/v2.8.4/cost-analyzer
// Values:  https://github.com/kubecost/kubecost/blob/v2.8.4/cost-analyzer/values.yaml
// Values:  https://github.com/kubecost/kubecost/blob/v2.8.4/cost-analyzer/values-eks-cost-monitoring.yaml
// Repo:    https://gallery.ecr.aws/kubecost/cost-model
// Repo:    https://gallery.ecr.aws/kubecost/frontend
// Repo:    https://gallery.ecr.aws/kubecost/prometheus
// Repo:    https://gallery.ecr.aws/kubecost/prometheus-config-reloader
// Version: Chart/App 2.8.4 (as of 12/16/26). It stays on Kubecost 2.8 on purpose: Kubecost 3 has no Prometheus,
//          so there is nothing in it to send to Amazon Managed Service for Prometheus. Chart 2.9 only prepares an
//          upgrade to 3.0.

func NewApp() *application.Application {
	options, flags := newOptions()

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "kubecost",
			Name:        "eks-amp",
			Description: "EKS optimized Kubecost using Amazon Managed Prometheus",
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "kubecost-cost-analyzer-irsa",
				},
				PolicyType: irsa.PolicyARNs,
				Policy: []string{
					"arn:aws:iam::aws:policy/AmazonPrometheusQueryAccess",
					"arn:aws:iam::aws:policy/AmazonPrometheusRemoteWriteAccess",
				},
			}),
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name:           "kubecost-prometheus-server-irsa",
					ServiceAccount: "kubecost-prometheus-server",
				},
				PolicyType: irsa.PolicyARNs,
				Policy: []string{
					"arn:aws:iam::aws:policy/AmazonPrometheusQueryAccess",
					"arn:aws:iam::aws:policy/AmazonPrometheusRemoteWriteAccess",
				},
			}),
			amp_workspace.NewResourceWithOptions(options.AmpWorkspaceOptions),
		},

		Flags: flags,

		Options: options,

		Installer: &installer.HelmInstaller{
			ChartName:     "cost-analyzer",
			ReleaseName:   "kubecost-eks-amp",
			RepositoryURL: "oci://public.ecr.aws/kubecost/cost-analyzer",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}

	return app
}

// networkCosts is off unless --network-costs asks for it: it is a DaemonSet of privileged Pods on the network of
// the host, which is more than a cost dashboard needs by default. Its settings name the address ranges of the
// AWS services, and not the ones of the two other clouds that the chart turns on, so that traffic to Amazon S3
// or to another AWS service is shown as that and not as "internet".
const valuesTemplate = `---
fullnameOverride: kubecost-cost-analyzer
global:
  amp:
    enabled: true
    prometheusServerEndpoint: http://localhost:8005/workspaces/{{ .AmpId }}
    remoteWriteService: {{ .AmpEndpoint }}api/v1/remote_write
    sigv4:
      region: {{ .Region }}
  grafana:
    # If false, Grafana will not be installed
    enabled: false
    # If true, the kubecost frontend will route to your grafana through its service endpoint
    proxy: false
  prometheus:
    enabled: {{ not .DisablePrometheus }}
sigV4Proxy:
  region: {{ .Region }}
  host: aps-workspaces.{{ .Region }}.amazonaws.com
imageVersion: prod-{{ .Version }}
kubecostFrontend:
  image: public.ecr.aws/kubecost/frontend
kubecostModel:
  image: public.ecr.aws/kubecost/cost-model
forecasting:
  image:
    repository: public.ecr.aws/kubecost/kubecost-modeling
networkCosts:
  enabled: {{ .NetworkCosts }}
  image:
    repository: public.ecr.aws/kubecost/kubecost-network-costs
  config:
    services:
      amazon-web-services: true
      google-cloud-services: false
      azure-cloud-services: false
clusterController:
  image:
    repository: public.ecr.aws/kubecost/cluster-controller
serviceAccount:
  name: {{ .ServiceAccount }}
  annotations:
    {{ .IrsaAnnotation }}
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
service:
  type: {{ .ServiceType }}
  annotations: 
    {{- .ServiceAnnotations | nindent 4 }}
prometheus:
  serviceAccounts:
    server:
      annotations:
        {{ .IrsaAnnotationFor "kubecost-prometheus-server" }}
  server:
    fullnameOverride: kubecost-prometheus-server
    image:
      repository: public.ecr.aws/kubecost/prometheus
    global:
      # overrides kubecost default of 60s, sets to prom default of 10s
      scrape_timeout: 10s
      external_labels:
        cluster_id: {{ .ClusterName }} # Each cluster should have a unique ID
  configmapReload:
    prometheus:
      image:
        repository: public.ecr.aws/kubecost/prometheus-config-reloader
  nodeExporter:
    enabled: {{ .EnableNodeExporter }}
    fullnameOverride: kubecost-prometheus-node-exporter
reporting:
  productAnalytics: false
kubecostProductConfigs:
  clusterName: {{ .ClusterName }}
`
