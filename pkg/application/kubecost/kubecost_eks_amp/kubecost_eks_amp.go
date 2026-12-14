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
// Helm:    https://github.com/kubecost/kubecost/tree/v1.103.3/cost-analyzer
// Values:  https://github.com/kubecost/kubecost/blob/v1.103.3/cost-analyzer/values.yaml
// Values:  https://github.com/kubecost/kubecost/blob/v1.103.3/cost-analyzer/values-eks-cost-monitoring.yaml
// Values:  https://github.com/kubecost/kubecost/blob/v1.103.3/cost-analyzer/values-amp.yaml
// Repo:    https://gallery.ecr.aws/kubecost/cost-model
// Repo:    https://gallery.ecr.aws/kubecost/frontend
// Repo:    https://gallery.ecr.aws/kubecost/prometheus
// Repo:    https://github.com/jimmidyson/configmap-reload (ghcr.io/jimmidyson/configmap-reload)
// Version: Latest is Chart/App 1.103.3 (as of 5/24/23)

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
  # The total number of days the ETL storage will build
  etlStoreDurationDays: 120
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
  kube-state-metrics:
    fullnameOverride: kubecost-kube-state-metrics
  server:
    fullnameOverride: kubecost-prometheus-server
    image:
      repository: public.ecr.aws/kubecost/prometheus
      tag: v2.35.0
    global:
      # overrides kubecost default of 60s, sets to prom default of 10s
      scrape_timeout: 10s
      external_labels:
        cluster_id: {{ .ClusterName }} # Each cluster should have a unique ID
  configmapReload:
    prometheus:
      enabled: false
      image:
        repository: ghcr.io/jimmidyson/configmap-reload
        tag: v0.15.0
  nodeExporter:
    enabled: {{ .EnableNodeExporter }}
    fullnameOverride: kubecost-prometheus-node-exporter
reporting:
  productAnalytics: false
kubecostProductConfigs:
  clusterName: {{ .ClusterName }}
`
