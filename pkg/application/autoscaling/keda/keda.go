package keda

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://keda.sh/docs/
// GitHub:  https://github.com/kedacore/keda
// Helm:    https://github.com/kedacore/charts/tree/main/keda
// Repo:    ghcr.io/kedacore/keda
// Version: Latest is Chart 2.21.2, App 2.21.2 (as of 12/23/26)

func NewApp() *application.Application {
	options, flags := newOptions()

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "autoscaling",
			Name:        "keda",
			Description: "Kubernetes-based Event Driven Autoscaling",
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "keda-irsa",
				},
				PolicyType: irsa.PolicyDocument,
				PolicyDocTemplate: &template.TextTemplate{
					Template: policyDocument,
				},
			}),
		},

		Installer: &installer.HelmInstaller{
			ChartName: "keda",
			// The install returns when the Pods are ready. The next step of a demo creates objects that the admission
			// webhook of this application has to answer for, and a webhook with no Pod behind it refuses them.
			Wait:          true,
			ReleaseName:   "autoscaling-keda",
			RepositoryURL: "https://kedacore.github.io/charts",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options = options
	app.Flags = flags

	return app
}

// What the KEDA operator may read to decide how many replicas a workload needs: the length of SQS queues and
// CloudWatch metrics. It changes nothing in AWS.
const policyDocument = `
Version: "2012-10-17"
Statement:
- Effect: Allow
  Action:
  - sqs:GetQueueAttributes
  - cloudwatch:GetMetricData
  Resource: "*"
`

const valuesTemplate = `---
serviceAccount:
  operator:
    name: {{ .ServiceAccount }}
    annotations:
      {{ .IrsaAnnotation }}
`
