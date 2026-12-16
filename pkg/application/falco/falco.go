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

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "falco",
			Description: "Cloud Native Runtime Security",
			Aliases:     []string{"falco-security"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "falco",
			ReleaseName:   "falco",
			RepositoryURL: "https://falcosecurity.github.io/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: &application.ApplicationOptions{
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
}

// tty makes Falco write each alert to its log as it happens, instead of in blocks: a demo reads the log.
const valuesTemplate = `---
image:
  tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
tty: true
`
