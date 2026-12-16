package falco

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://falco.org/docs/getting-started/falco-kubernetes-quickstart/
// GitHub:  https://github.com/falcosecurity/event-generator
// Helm:    https://github.com/falcosecurity/charts/tree/master/charts/event-generator
// Repo:    falcosecurity/event-generator
// Version: Latest is Chart 0.4.0, event-generator 0.13.0 (as of 12/16/26)

type EventGeneratorOptions struct {
	application.ApplicationOptions

	Replicas int
}

// The event generator was a part of the Falco chart until chart 2. It is a chart of its own since then, so it is
// an application of its own here, in place of the "--event-generator" flag that "eksdemo install falco" had.
func NewEventGeneratorApp() *application.Application {
	options := &EventGeneratorOptions{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			Namespace:                 "falco",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.4.0",
				Latest:        "0.13.0",
				PreviousChart: "0.4.0",
				Previous:      "0.13.0",
			},
		},
		Replicas: 1,
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "falco-event-generator",
			Description: "Suspicious actions on purpose, in a loop, for Falco to detect",
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "number of event generator Pods",
				},
				Option: &options.Replicas,
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "event-generator",
			ReleaseName:   "falco-event-generator",
			RepositoryURL: "https://falcosecurity.github.io/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: eventGeneratorValuesTemplate,
			},
		},

		Options: options,
	}
}

// The chart points to the "latest" image tag by default. The actions are the system calls that the default rules
// of Falco watch, repeated until the application is uninstalled.
const eventGeneratorValuesTemplate = `---
fullnameOverride: event-generator
replicasCount: {{ .Replicas }}
image:
  tag: {{ .Version }}
config:
  command: run
  actions: "^syscall"
  loop: true
`
