package vault

import (
	"strconv"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

const releaseName = "vault"

func itoa(i int) string { return strconv.Itoa(i) }

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Name:        "vault",
			Description: "HashiCorp Vault Secrets and Encryption Management System",
		},

		Installer: &installer.HelmInstaller{
			ChartName: "vault",
			// Helm leaves the volume claims of a StatefulSet. A Vault installed again would find the data of the
			// one before, sealed with keys that are gone.
			PVCLabels: map[string]string{
				"app.kubernetes.io/instance": releaseName,
				"app.kubernetes.io/name":     "vault",
			},
			ReleaseName:   releaseName,
			RepositoryURL: "https://helm.releases.hashicorp.com",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
			ExtraResources: &template.TextTemplate{
				Template: tlsSecretTemplate,
			},
		},
	}

	app.Options, app.Flags = newOptions()

	return app
}

// https://github.com/hashicorp/vault-helm/blob/main/values.yaml
//
// With --tls the listener has the certificate of the Secret and no tls_disable, so the port answers over TLS
// only. global.tlsDisable makes the chart use https in the probes and in VAULT_ADDR, and VAULT_CACERT lets the
// vault command inside the Pod check the certificate. The Pods of a Raft cluster join each other by
// themselves, since a join by hand would need the certificate authority on every command.
const valuesTemplate = `---
{{- if .TLS }}
global:
  tlsDisable: false
{{- end }}
server:
{{- if .TLS }}
  extraEnvironmentVars:
    VAULT_CACERT: {{ .TLSMountPath }}/ca.crt
  volumes:
  - name: tls
    secret:
      secretName: {{ .TLSSecretName }}
  volumeMounts:
  - name: tls
    mountPath: {{ .TLSMountPath }}
    readOnly: true
{{- end }}
{{ if gt .Replicas 1 }}
  ha:
    enabled: true
    replicas: {{ .Replicas }}
    raft:
       enabled: true
       setNodeId: true
       config: |
          cluster_name = "vault-integrated-storage"
          storage "raft" {
             path    = "/vault/data/"
{{- if .TLS }}
{{- range .Peers }}
             retry_join {
                leader_api_addr = "https://{{ . }}:8200"
                leader_ca_cert_file = "{{ $.TLSMountPath }}/ca.crt"
             }
{{- end }}
{{- end }}
          }
          listener "tcp" {
             address = "[::]:8200"
             cluster_address = "[::]:8201"
{{- if .TLS }}
             tls_cert_file = "{{ .TLSMountPath }}/tls.crt"
             tls_key_file = "{{ .TLSMountPath }}/tls.key"
{{- else }}
             tls_disable = "true"
{{- end }}
          }
          service_registration "kubernetes" {}
{{ else }}
  ha:
    enabled: false
    replicas: 1
{{- if .TLS }}
  standalone:
    enabled: true
    config: |
      ui = true
      listener "tcp" {
        address = "[::]:8200"
        cluster_address = "[::]:8201"
        tls_cert_file = "{{ .TLSMountPath }}/tls.crt"
        tls_key_file = "{{ .TLSMountPath }}/tls.key"
      }
      storage "file" {
        path = "/vault/data"
      }
{{- end }}
{{ end }}`

// The Secret is part of the release: Helm creates it with the chart and deletes it with it.
//
//nolint:gosec // the shape of a Secret: its values are made at install time
const tlsSecretTemplate = `
{{- if .TLS -}}
apiVersion: v1
kind: Secret
metadata:
  name: {{ .TLSSecretName }}
  namespace: {{ .Namespace }}
type: kubernetes.io/tls
data:
  ca.crt: {{ .TLSCA }}
  tls.crt: {{ .TLSCert }}
  tls.key: {{ .TLSKey }}
{{- end -}}
`
