package kargo

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://docs.kargo.io/
// GitHub:  https://github.com/akuity/kargo
// Helm:    https://github.com/akuity/kargo/tree/main/charts/kargo
// Repo:    ghcr.io/akuity/kargo
// Version: Latest is Chart 1.12.10, App v1.12.10 (as of 12/25/26)

type Options struct {
	application.ApplicationOptions

	AdminPassword string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			Namespace: "kargo",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.12.10",
				Latest:        "v1.12.10",
				PreviousChart: "1.12.9",
				Previous:      "v1.12.9",
			},
			// The names of the service accounts are fixed in the chart.
			DisableServiceAccountFlag: true,
		},
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "kargo",
			Description: "Promotion of the same artifact from stage to stage (dev, staging, production), next to Argo CD",
		},

		// The webhooks of Kargo get their certificates from cert-manager: without it the install waits and fails.
		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-cert-manager",
				},
				Manager: &core.CheckResourceManager{
					Name:     "cert-manager",
					Message:  "please install \"cert-manager\" first",
					Group:    "cert-manager.io",
					Resource: "certificates",
					Version:  "v1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "admin-pass",
					Description: "Kargo admin password",
					Required:    true,
					Shorthand:   "P",
				},
				Option: &options.AdminPassword,
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ReleaseName:   "kargo",
				RepositoryURL: "oci://ghcr.io/akuity/kargo-charts/kargo",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
				Wait: true,
			},
			After: cleanup,
		},

		Options: options,
	}
}

// What differs from the chart as it comes:
//
//   - The API and the UI are a ClusterIP Service with no TLS, reached with "kubectl port-forward": with TLS the
//     certificate is self-signed, and the browser stops at a warning.
//   - The admin account is on, with the password of the flag. Its tokens are signed with a random key, so a new
//     install signs out the sessions of the one before.
//   - No server for webhooks from outside the cluster: nothing of this install is reachable from outside.
//
// https://github.com/akuity/kargo/blob/main/charts/kargo/values.yaml
const valuesTemplate = `---
image:
  tag: {{ .Version }}
api:
  tls:
    enabled: false
  service:
    type: ClusterIP
  adminAccount:
    passwordHash: "{{ .AdminPassword | bcrypt }}"
    tokenSigningKey: {{ randAlphaNum 32 }}
externalWebhooksServer:
  enabled: false
`
