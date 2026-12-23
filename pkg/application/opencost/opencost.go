package opencost

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://opencost.io/docs/
// GitHub:  https://github.com/opencost/opencost
// Helm:    https://github.com/opencost/opencost-helm-chart/tree/main/charts/opencost
// Repo:    ghcr.io/opencost/opencost, ghcr.io/opencost/opencost-ui
// Version: Latest is Chart 2.5.37, OpenCost 1.122.0 (as of 12/23/26)

type Options struct {
	application.ApplicationOptions

	PrometheusURL string
}

// OpenCost is the CNCF project for the cost of a cluster by namespace, workload and label. By default it collects
// the usage data itself (its "collector" data source), so the install has no dependency. "--prometheus-url" makes
// it read from a Prometheus you already have, and creates the ServiceMonitor that makes that Prometheus scrape it.
// Prices are the public AWS list prices, which need no IAM permission.
func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "opencost",
			ServiceAccount:               "opencost",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.5.37",
				Latest:        "1.122.0",
				PreviousChart: "2.5.36",
				Previous:      "1.122.0",
			},
		},
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "opencost",
			Description: "CNCF cost monitoring for Kubernetes, by namespace and workload",
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "prometheus-url",
					Description: "read usage from this Prometheus, for example http://prometheus-prometheus.monitoring:9090 " +
						"(default is the collector of OpenCost, with no Prometheus)",
				},
				Option: &options.PrometheusURL,
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "opencost",
			ReleaseName:   "opencost",
			RepositoryURL: "https://opencost.github.io/opencost-helm-chart",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,
	}
}

// The chart has one Service for the API (9003), the MCP server (8081) and the UI (9090). The Ingress, when asked
// for, points to the UI only. "clusterName" of the chart is the DNS domain of the cluster, not the name of the
// EKS cluster, so the name goes in defaultClusterId.
const valuesTemplate = `---
fullnameOverride: opencost
serviceAccount:
  name: {{ .ServiceAccount }}
service:
  type: {{ .ServiceType }}
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
opencost:
  exporter:
    defaultClusterId: {{ .ClusterName }}
    image:
      tag: {{ .Version }}
    collectorDataSource:
      enabled: {{ not .PrometheusURL }}
  ui:
    image:
      tag: {{ .Version }}
{{- if .IngressHost }}
    ingress:
      enabled: true
      ingressClassName: {{ .IngressClass }}
      annotations:
        {{- .IngressAnnotations | nindent 8 }}
      hosts:
      - host: {{ .IngressHost }}
        paths:
        - /
      tls:
      - hosts:
        - {{ .IngressHost }}
      {{- if ne .IngressClass "alb" }}
        secretName: opencost-tls
      {{- end }}
{{- end }}
  prometheus:
    internal:
      enabled: false
{{- if .PrometheusURL }}
    external:
      enabled: true
      url: {{ .PrometheusURL }}
  metrics:
    serviceMonitor:
      enabled: true
{{- end }}
`
