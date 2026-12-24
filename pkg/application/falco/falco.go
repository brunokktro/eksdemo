package falco

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://falco.org/docs/
// GitHub:  https://github.com/falcosecurity/falco
// Helm:    https://github.com/falcosecurity/charts/tree/master/charts/falco
// Repo:    falcosecurity/falco
// Version: Latest is Chart 9.2.2, Falco 0.45.2 (as of 12/16/26)

type Options struct {
	application.ApplicationOptions

	UI bool
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			Namespace:      "falco",
			ServiceAccount: "falco",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "9.2.2",
				Latest:        "0.45.2",
				PreviousChart: "1.19.4",
				Previous:      "0.32.0",
			},
		},
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "falco",
			Description: "Cloud Native Runtime Security",
			Aliases:     []string{"falco-security"},
		},

		Flags: cmd.Flags{
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "ui",
					Description: "add Falcosidekick and its web UI, to see the alerts in a browser",
				},
				Option: &options.UI,
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "falco",
			ReleaseName:   "falco",
			RepositoryURL: "https://falcosecurity.github.io/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,
	}
}

// tty makes Falco write each alert to its log as it happens, instead of in blocks: a demo reads the log.
//
// With --ui, Falco also sends each alert to Falcosidekick, which keeps them for the web UI. The UI is a ClusterIP
// Service reached with "kubectl port-forward", so access to it is access to the Kubernetes API and the login of
// the UI, which the chart ships as admin:admin, is turned off. Its Redis keeps the alerts in memory: a demo needs
// no volume, and a cluster with no default StorageClass (EKS Auto Mode) would leave the Pod pending.
const valuesTemplate = `---
image:
  tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
tty: true
{{- if .UI }}
falcosidekick:
  enabled: true
  replicaCount: 1
  webui:
    enabled: true
    replicaCount: 1
    disableauth: true
    redis:
      storageEnabled: false
{{- end }}
`
