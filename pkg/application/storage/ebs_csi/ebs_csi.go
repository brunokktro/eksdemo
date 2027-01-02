package ebs_csi

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://github.com/kubernetes-sigs/aws-ebs-csi-driver/tree/master/docs
// GitHub:  https://github.com/kubernetes-sigs/aws-ebs-csi-driver
// Helm:    https://github.com/kubernetes-sigs/aws-ebs-csi-driver/tree/master/charts/aws-ebs-csi-driver
// Repo:    gallery.ecr.aws/ebs-csi-driver/aws-ebs-csi-driver
// Version: Latest is Chart 2.70.0, App v1.70.0 (as of 12/12/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "storage",
			Name:        "ebs-csi",
			Description: "Amazon EBS CSI driver",
			Aliases:     []string{"ebscsi", "ebs"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "ebs-csi-irsa",
				},
				PolicyType: irsa.PolicyARNs,
				Policy:     []string{"arn:aws:iam::aws:policy/service-role/AmazonEBSCSIDriverPolicy"},
			}),
		},

		// With --addon: the add-on has one StorageClass of its own to offer, the default one. The classes "gp3"
		// and "gp3-encrypted" of the chart are not created.
		AddonConfigTemplate: &template.TextTemplate{
			Template: addonConfigTemplate,
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "aws-ebs-csi-driver",
			ReleaseName:   releaseName,
			RepositoryURL: "https://kubernetes-sigs.github.io/aws-ebs-csi-driver",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options, app.Flags = newOptions()

	return app
}

const valuesTemplate = `---
image:
  tag: {{ .Version }}
controller:
  region: {{ .Region }}
  replicaCount: {{ .Replicas }}
  serviceAccount:
    name: {{ .ServiceAccount }}
    annotations:
      {{ .IrsaAnnotation }}
{{- if not .NoStorageClasses }}
storageClasses:
- name: gp3
  allowVolumeExpansion: true
  annotations:
    storageclass.kubernetes.io/is-default-class: "true"
  # Encrypted with the AWS managed key of EBS, like the node volumes and the default class of EKS Auto Mode.
  # The class "gp3-encrypted" below stays for manifests that name it.
  parameters:
    csi.storage.k8s.io/fstype: ext4
    encrypted: "true"
    type: gp3
  volumeBindingMode: WaitForFirstConsumer
- name: gp3-encrypted
  allowVolumeExpansion: true
  parameters:
    csi.storage.k8s.io/fstype: ext4
    encrypted: "true"
    type: gp3
  volumeBindingMode: WaitForFirstConsumer
{{- end }}
`

// https://docs.aws.amazon.com/eks/latest/userguide/ebs-csi.html
const addonConfigTemplate = `
{{- if not .NoStorageClasses -}}
{"defaultStorageClass":{"enabled":true}}
{{- end -}}
`
