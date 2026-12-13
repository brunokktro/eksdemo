package opa_gatekeeper

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://open-policy-agent.github.io/gatekeeper/website/docs/
// GitHub:  https://github.com/open-policy-agent/gatekeeper
// Helm:    https://github.com/open-policy-agent/gatekeeper/tree/master/charts/gatekeeper
// Repo:    openpolicyagent/gatekeeper
// Version: Latest is Chart 3.24.0, App v3.24.0 (as of 12/12/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "policy",
			Name:        "opa-gatekeeper",
			Description: "Policy Controller for Kubernetes",
			Aliases:     []string{"opa", "gatekeeper"},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "gatekeeper",
			ReleaseName:   "policy-opa-gatekeeper",
			RepositoryURL: "https://open-policy-agent.github.io/gatekeeper/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options = options
	app.Flags = flags

	return app
}

const valuesTemplate = `---
replicas: {{ .Replicas }}
image:
  release: {{ .Version }}
`
