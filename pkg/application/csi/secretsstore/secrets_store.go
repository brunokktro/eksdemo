package secretsstore

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://secrets-store-csi-driver.sigs.k8s.io/
// GitHub:  https://github.com/kubernetes-sigs/secrets-store-csi-driver
// Helm:    https://github.com/kubernetes-sigs/secrets-store-csi-driver/tree/main/charts/secrets-store-csi-driver
// Repo:    registry.k8s.io/csi-secrets-store/driver
// Version: Latest is Chart 1.6.2, App v1.6.2 (as of 12/12/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Parent:      "secrets",
			Name:        "store-csi-driver",
			Description: "Integrates secrets stores with K8s via a CSI volume",
			Aliases:     []string{"store-csi", "store", "csi-driver", "csi"},
		},

		Flags: flags,

		Installer: &installer.HelmInstaller{
			ChartName:     "secrets-store-csi-driver",
			ReleaseName:   "secrets-store-csi-driver",
			RepositoryURL: "https://kubernetes-sigs.github.io/secrets-store-csi-driver/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		Options: options,
	}
}

// https://github.com/kubernetes-sigs/secrets-store-csi-driver/blob/main/charts/secrets-store-csi-driver/values.yaml
const valuesTemplate = `---
linux:
  image:
    tag: {{ .Version }}
  crds:
    image:
      tag: {{ .Version }}
syncSecret:
  enabled: true
# The AWS provider (3.x and later) gets the token of the Pod from the driver, for IAM roles for service accounts
# and for EKS Pod Identity. Without these audiences in the CSIDriver the mount fails with
# "serviceAccount.tokens not provided - ensure tokenRequests is configured in CSIDriver spec".
tokenRequests:
  - audience: sts.amazonaws.com
  - audience: pods.eks.amazonaws.com
{{- if .RotateEnabled }}
enableSecretRotation: {{ .RotateEnabled }}
rotationPollInterval: {{ .RotationPollInterval }}
{{- end }}
`
