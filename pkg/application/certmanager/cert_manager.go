package certmanager

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://cert-manager.io/docs/
// GitHub:  https://github.com/cert-manager/cert-manager
// Helm:    https://github.com/cert-manager/cert-manager/tree/master/deploy/charts/cert-manager
// Repo:    quay.io/jetstack/cert-manager-controller
// Version: Latest is Chart 1.21.3, App v1.21.3 (as of 12/11/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "cert-manager",
			Description: "Cloud Native Certificate Management",
			Aliases:     []string{"certmanager"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "cert-manager-irsa",
				},
				PolicyType: irsa.PolicyDocument,
				PolicyDocTemplate: &template.TextTemplate{
					Template: policyDocument,
				},
			}),
		},

		Options: &application.ApplicationOptions{
			Namespace:      "cert-manager",
			ServiceAccount: "cert-manager",
			EksAddonName:   "cert-manager",
			DefaultVersion: &application.LatestPrevious{
				// For Helm Chart version: https://artifacthub.io/packages/helm/cert-manager/cert-manager
				LatestChart:   "1.21.3",
				Latest:        "v1.21.3",
				PreviousChart: "1.15.3",
				Previous:      "v1.15.3",
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "cert-manager",
			ReleaseName:   "cert-manager",
			RepositoryURL: "https://charts.jetstack.io",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},

		PostInstallResources: []*resource.Resource{
			clusterIssuer(),
		},
	}
}

// https://github.com/cert-manager/cert-manager/blob/master/deploy/charts/cert-manager/values.yaml
const valuesTemplate = `---
crds:
  enabled: true
replicaCount: 1
image:
  tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
  annotations:
    {{ .IrsaAnnotation }}
`

// https://github.com/cert-manager/website/blob/master/content/docs/configuration/acme/dns01/route53.md#set-up-an-iam-role
const policyDocument = `
Version: '2012-10-17'
Statement:
- Effect: Allow
  Action:
  - route53:GetChange
  Resource: arn:aws:route53:::change/*
- Effect: Allow
  Action:
  - route53:ChangeResourceRecordSets
  - route53:ListResourceRecordSets
  Resource: arn:aws:route53:::hostedzone/*
- Effect: Allow
  Action: route53:ListHostedZonesByName
  Resource: "*"
`
