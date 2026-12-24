package ambient

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/istio/istiod"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://istio.io/latest/docs/ambient/install/helm/
// GitHub:  https://github.com/istio/istio
// Helm:    https://github.com/istio/istio/tree/master/manifests/charts (base, istio-control/istio-discovery,
//          istio-cni, ztunnel)
// Repo:    https://hub.docker.com/r/istio/ztunnel
// Version: Latest is Chart 1.32.2, App 1.32.2 (as of 12/24/26)

const repositoryURL = "https://blob.istio.io/istio-release/charts"

// Ambient mode is four charts of the same version that only work together: the CRDs, the control plane with the
// ambient profile, the CNI agent that redirects the traffic of a Pod on its node, and ztunnel, the proxy of the
// node that speaks mTLS for the Pods. They are one application here, installed in the order Istio documents and
// removed in the reverse order. The release names are the ones of "istio base" and "istio istiod", so a cluster
// that has the sidecar mode installed is upgraded in place.
func NewApp() *application.Application {
	chart := func(name, release, values string) application.Installer {
		return &installer.HelmInstaller{
			ChartName:     name,
			ReleaseName:   release,
			RepositoryURL: repositoryURL,
			ValuesTemplate: &template.TextTemplate{
				Template: values,
			},
			Wait: true,
		}
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "istio",
			Name:        "ambient",
			Description: "Istio ambient mode: a service mesh with no sidecar (base, istiod, CNI and ztunnel)",
			Aliases:     []string{"ambient-mode"},
		},

		Options: &application.ApplicationOptions{
			Namespace: "istio-system",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.32.2",
				Latest:        "1.32.2",
				PreviousChart: "1.32.1",
				Previous:      "1.32.1",
			},
			// The names of the service accounts are fixed in the charts.
			DisableServiceAccountFlag: true,
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.Sequence{
				Installers: []application.Installer{
					chart("base", "istio-base", ""),
					chart("istiod", "istio-istiod", istiodValues),
					chart("cni", "istio-cni", cniValues),
					chart("ztunnel", "ztunnel", ztunnelValues),
				},
			},
			After: istiod.Cleanup,
		},
	}
}

const istiodValues = `---
profile: ambient
pilot:
  tag: {{ .Version }}
global:
  istioNamespace: {{ .Namespace }}
`

// The images of the CNI agent and of ztunnel have the version of their chart, which is the one of the release.
const cniValues = `---
profile: ambient
`

const ztunnelValues = `---
istioNamespace: {{ .Namespace }}
`
