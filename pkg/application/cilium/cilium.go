package cilium

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://docs.cilium.io/
// GitHub:  https://github.com/cilium/cilium
// Helm:    https://github.com/cilium/cilium/tree/master/install/kubernetes/cilium
// Repo:    https://quay.io/repository/cilium/cilium
// Version: Latest is Chart 1.20.6, App v1.20.6 (as of 12/23/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "cilium",
			Description: "eBPF-based Networking, Observability, Security",
		},

		Installer: &installerWithCleanup{&installer.HelmInstaller{
			ChartName:     "cilium",
			ReleaseName:   "cilium",
			RepositoryURL: "https://helm.cilium.io/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		}},
	}
	app.Options, app.Flags = newOptions()

	return app
}

const valuesTemplate = `---
image:
  tag: {{ .Version }}
{{- if not .Overlay }}
cni:
  chainingMode: aws-cni
  exclusive: false
{{- end }}
{{- if .Wireguard }}
encryption:
  # -- Enable transparent network encryption.
  enabled: true
  # -- Encryption method. Can be either ipsec or wireguard.
  type: wireguard
{{- end }}
{{- if not .Overlay }}
enableIPv4Masquerade: false
routingMode: native
{{- end }}
{{- if .Wireguard }}
l7Proxy: false
{{- end }}
{{- if .Hubble }}
hubble:
  relay:
    enabled: true
  ui:
    enabled: true
{{- end }}
`
