package tofu_controller

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://flux-iac.github.io/tofu-controller/
// GitHub:  https://github.com/flux-iac/tofu-controller
// Helm:    https://github.com/flux-iac/tofu-controller/tree/main/charts/tofu-controller
// Repo:    ghcr.io/flux-iac/tofu-controller, ghcr.io/flux-iac/tf-runner (it carries the tofu binary)
// Version: Latest is Chart 0.17.0, App v0.17.0 (as of 12/13/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "flux",
			Name:        "tofu-controller",
			Description: "Flux controller that plans and applies OpenTofu modules from Git",
			Aliases:     []string{"tofu"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-flux-controllers",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Flux source controller",
					Message:  "tofu-controller reads its modules through Flux: please install \"flux-controllers\" first",
					Group:    "source.toolkit.fluxcd.io",
					Resource: "gitrepositories",
					Version:  "v1",
				},
			},
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "tofu-runner-irsa",
				},
				PolicyType: irsa.PolicyDocument,
				PolicyDocTemplate: &template.TextTemplate{
					Template: runnerPolicyDocument,
				},
			}),
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "tofu-controller",
			ReleaseName:   "tofu-controller",
			RepositoryURL: "oci://ghcr.io/flux-iac/charts/tofu-controller",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
			Wait: true,
		},

		Options: &Options{ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.17.0",
				Latest:        "v0.17.0",
				PreviousChart: "0.16.6",
				Previous:      "v0.16.6",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "flux-system",
			// The service account of the runner Pods, which are the ones that call AWS. Used for the IAM role.
			ServiceAccount: "tf-runner",
		}},
	}
}

// The runner Pods run "tofu plan" and "tofu apply" with this role. It is scoped to what the example of eksdemo
// creates: a DynamoDB table, a Lambda function, its role and its log group, all with a name that starts with
// "eksdemo-tofu-", and HTTP APIs of API Gateway, whose ARNs have no name to scope by. A module of your own needs
// its own permissions.
const runnerPolicyDocument = `
Version: "2012-10-17"
Statement:
- Effect: Allow
  Action: "dynamodb:*"
  Resource: "arn:{{ .Partition }}:dynamodb:{{ .Region }}:{{ .Account }}:table/eksdemo-tofu-*"
- Effect: Allow
  Action: "lambda:*"
  Resource: "arn:{{ .Partition }}:lambda:{{ .Region }}:{{ .Account }}:function:eksdemo-tofu-*"
- Effect: Allow
  Action: "logs:*"
  Resource:
  - "arn:{{ .Partition }}:logs:{{ .Region }}:{{ .Account }}:log-group:/aws/lambda/eksdemo-tofu-*"
  - "arn:{{ .Partition }}:logs:{{ .Region }}:{{ .Account }}:log-group:/aws/lambda/eksdemo-tofu-*:*"
- Effect: Allow
  Action: "logs:DescribeLogGroups"
  Resource: "*"
- Effect: Allow
  Action:
  - iam:CreateRole
  - iam:DeleteRole
  - iam:GetRole
  - iam:TagRole
  - iam:UntagRole
  - iam:UpdateAssumeRolePolicy
  - iam:PutRolePolicy
  - iam:GetRolePolicy
  - iam:DeleteRolePolicy
  - iam:ListRolePolicies
  - iam:ListAttachedRolePolicies
  - iam:ListInstanceProfilesForRole
  Resource: "arn:{{ .Partition }}:iam::{{ .Account }}:role/eksdemo-tofu-*"
- Effect: Allow
  Action: iam:PassRole
  Resource: "arn:{{ .Partition }}:iam::{{ .Account }}:role/eksdemo-tofu-*"
  Condition:
    StringEquals:
      iam:PassedToService: lambda.amazonaws.com
- Effect: Allow
  Action: "apigateway:*"
  Resource:
  - "arn:{{ .Partition }}:apigateway:{{ .Region }}::/apis"
  - "arn:{{ .Partition }}:apigateway:{{ .Region }}::/apis/*"
  - "arn:{{ .Partition }}:apigateway:{{ .Region }}::/tags/*"
`

// The AWS primitive modules of the chart are not installed: the example brings its own module.
const valuesTemplate = `---
image:
  tag: {{ .Version }}
awsPackage:
  install: false
runner:
  image:
    tag: {{ .Version }}
  serviceAccount:
    annotations:
      {{ .IrsaAnnotation }}
    allowedNamespaces:
    - {{ .Namespace }}
`
