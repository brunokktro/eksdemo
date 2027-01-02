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
// GitHub:  https://github.com/aws-controllers-k8s/sqs-controller
// Helm:    https://github.com/aws-controllers-k8s/sqs-controller/tree/main/helm
// Chart:   https://gallery.ecr.aws/aws-controllers-k8s/sqs-chart
// Repo:    https://gallery.ecr.aws/aws-controllers-k8s/sqs-controller
// Version: Latest is v1.11.0 (as of 01/02/27)

func NewSQSController() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "ack",
			Name:        "sqs-controller",
			Description: "ACK SQS Controller",
			Aliases:     []string{"sqs"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "ack-sqs-controller-irsa",
				},
				// https://github.com/aws-controllers-k8s/sqs-controller/blob/main/config/iam/recommended-policy-arn
				PolicyType: irsa.PolicyARNs,
				Policy:     []string{"arn:aws:iam::aws:policy/AmazonSQSFullAccess"},
			}),
		},

		Options: &application.ApplicationOptions{
			Namespace:      "ack-system",
			ServiceAccount: "ack-sqs-controller",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.11.0",
				Latest:        "1.11.0",
				PreviousChart: "1.10.0",
				Previous:      "1.10.0",
			},
		},

		Installer: &installer.HelmInstaller{
			ReleaseName:   "ack-sqs-controller",
			RepositoryURL: "oci://public.ecr.aws/aws-controllers-k8s/sqs-chart",
			ValuesTemplate: &template.TextTemplate{
				Template: sqsValuesTemplate,
			},
		},
	}
}

// https://github.com/aws-controllers-k8s/sqs-controller/blob/main/helm/values.yaml
const sqsValuesTemplate = `---
image:
  tag: {{ .Version }}
fullnameOverride: ack-sqs-controller
aws:
  region: {{ .Region }}
serviceAccount:
  name: {{ .ServiceAccount }}
  annotations:
    {{ .IrsaAnnotation }}
`
