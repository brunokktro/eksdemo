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

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "kubecost",
			Name:        "vendor",
			Description: "Vendor distribution of Kubecost",
		},

		Options: &options{ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "kubecost",
			ServiceAccount:               "kubecost",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "3.3.2",
				Latest:        "3.3.2",
				PreviousChart: "3.3.1",
				Previous:      "3.3.1",
			},
		}},

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "kubecost",
				ReleaseName:   "kubecost-vendor",
				RepositoryURL: "https://kubecost.github.io/kubecost/",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
			},
			After: kubecost.DeleteVolumes("kubecost-vendor"),
		},
	}

	return app
}

// Kubecost 3 has another architecture than Kubecost 1 and 2: an agent collects the data of the cluster, and there is
// no Prometheus and no Grafana in the chart. The name of the cluster is global.clusterId. The database of the
// aggregator asks for 128 GiB by default, which is 32 GiB here: a demo keeps days of data, not months.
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
serviceAccount:
  name: {{ .ServiceAccount }}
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

type options struct {
	application.ApplicationOptions
}

// PreInstall stops on a cluster with no default StorageClass, where the volumes of Kubecost would stay Pending.
func (o *options) PreInstall() error {
	return kubecost.RequireDefaultStorageClass(&o.ApplicationOptions)
}
