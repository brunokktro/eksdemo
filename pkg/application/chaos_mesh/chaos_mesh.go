package chaos_mesh

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://chaos-mesh.org/docs/
// GitHub:  https://github.com/chaos-mesh/chaos-mesh
// Helm:    https://github.com/chaos-mesh/chaos-mesh/tree/master/helm/chaos-mesh
// Repo:    ghcr.io/chaos-mesh/chaos-mesh
// Version: Latest is Chart 2.8.10, App 2.8.10 (as of 12/24/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "chaos-mesh",
			Description: "Chaos engineering for Kubernetes: break things on purpose, as objects",
			Aliases:     []string{"chaosmesh", "chaos"},
		},

		Installer: &installer.HelmInstaller{
			ChartName: "chaos-mesh",
			// The install returns when the Pods are ready. The next step of a demo creates objects that the admission
			// webhook of this application has to answer for, and a webhook with no Pod behind it refuses them.
			Wait:          true,
			ReleaseName:   "chaos-mesh",
			RepositoryURL: "https://charts.chaos-mesh.org",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			Namespace: "chaos-mesh",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.8.10",
				Latest:        "v2.8.10",
				PreviousChart: "2.8.9",
				Previous:      "v2.8.9",
			},
			// The names of the service accounts are fixed in the chart.
			DisableServiceAccountFlag: true,
		},
	}
}

// The chart is written for Docker. The nodes of Amazon EKS run containerd, and the agent of each node, which
// injects network and stress faults into a container, has to be told where its socket is.
//
// One controller is enough for a demo. The chart exposes the dashboard as a NodePort Service. Here it is a
// ClusterIP Service reached with "kubectl port-forward", so access to it is access to the Kubernetes API, and its
// own login by token is turned off. The DNS server is only for the DNS faults and is left out.
const valuesTemplate = `---
images:
  tag: {{ .Version }}
controllerManager:
  replicaCount: 1
chaosDaemon:
  runtime: containerd
  socketPath: /run/containerd/containerd.sock
dashboard:
  securityMode: false
  service:
    type: ClusterIP
dnsServer:
  create: false
`
