package ack

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://aws-controllers-k8s.github.io/community/docs/community/overview/
// Docs:    https://aws-controllers-k8s.github.io/community/reference/
// GitHub:  https://github.com/aws-controllers-k8s/eventbridge-controller
// Helm:    https://github.com/aws-controllers-k8s/eventbridge-controller/tree/main/helm
// Chart:   https://gallery.ecr.aws/aws-controllers-k8s/eventbridge-chart
// Repo:    https://gallery.ecr.aws/aws-controllers-k8s/eventbridge-controller
// Version: Latest is v1.11.0 (as of 01/02/27)

func NewEventBridgeController() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "ack",
			Name:        "eventbridge-controller",
			Description: "ACK EventBridge Controller",
			Aliases:     []string{"eventbridge"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "ack-eventbridge-controller-irsa",
				},
				// https://github.com/aws-controllers-k8s/eventbridge-controller/blob/main/config/iam/recommended-policy-arn
				PolicyType: irsa.PolicyARNs,
				Policy:     []string{"arn:aws:iam::aws:policy/AmazonEventBridgeFullAccess"},
			}),
		},

		Options: &application.ApplicationOptions{
			Namespace:      "ack-system",
			ServiceAccount: "ack-eventbridge-controller",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.11.0",
				Latest:        "1.11.0",
				PreviousChart: "1.10.0",
				Previous:      "1.10.0",
			},
		},

		Installer: &installer.HelmInstaller{
			ReleaseName:   "ack-eventbridge-controller",
			RepositoryURL: "oci://public.ecr.aws/aws-controllers-k8s/eventbridge-chart",
			ValuesTemplate: &template.TextTemplate{
				Template: eventbridgeValuesTemplate,
			},
		},
	}
}

// https://github.com/aws-controllers-k8s/eventbridge-controller/blob/main/helm/values.yaml
const eventbridgeValuesTemplate = `---
image:
  tag: {{ .Version }}
fullnameOverride: ack-eventbridge-controller
aws:
  region: {{ .Region }}
serviceAccount:
  name: {{ .ServiceAccount }}
  annotations:
    {{ .IrsaAnnotation }}
`
