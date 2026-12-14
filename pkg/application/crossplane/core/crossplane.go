package core

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://docs.crossplane.io
// GitHub:  https://github.com/crossplane/crossplane
// Helm:    https://github.com/crossplane/crossplane/tree/master/cluster/charts/crossplane
// Repo:    xpkg.upbound.io/crossplane/crossplane
// Version: Latest is Chart 2.5.0, App v2.5.0 (as of 12/13/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Parent:      "crossplane",
			Name:        "core",
			Description: "Crossplane Core Components",
		},

		Flags: flags,

		Installer: &installer.HelmInstaller{
			ChartName:     "crossplane",
			ReleaseName:   "crossplane",
			RepositoryURL: "https://charts.crossplane.io/stable/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,

		PostInstallResources: []*resource.Resource{
			waitForProviderCRD(),
			providerFamilyAWS(options),
			waitForProviderConfigCRD(),
			waitForClusterProviderConfigCRD(),
			defaultProviderConfig(),
		},
	}
}

const valuesTemplate = `---
image:
  tag: {{ .Version }}
`
