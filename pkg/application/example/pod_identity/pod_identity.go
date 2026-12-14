package pod_identity

import (
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cloudformation"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html
// Repo: https://gallery.ecr.aws/aws-cli/aws-cli

func roleName(clusterName string) string {
	return "eksdemo-" + clusterName + "-pod-identity"
}

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "pod-identity",
			Description: "Two Pods side by side: one with an IAM role of its own through EKS Pod Identity, one without",
			Aliases:     []string{"podidentity"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{Name: "pod-identity-agent"},
				Manager: &agentManager{},
			},
			{
				Options: &resource.CommonOptions{Name: "pod-identity-role"},
				Manager: &cloudformation.ResourceManager{
					Capabilities: []types.Capability{types.CapabilityCapabilityNamedIam},
					Template: &template.TextTemplate{
						Template: roleTemplate,
					},
				},
			},
			{
				Options: &resource.CommonOptions{Name: "pod-identity-association"},
				Manager: &associationManager{},
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-pod-identity",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "2.43.7",
				Previous: "2.43.7",
			},
			Namespace: "pod-identity",
			// The service account that gets the IAM role. The other one of the example gets none.
			ServiceAccount: "with-identity",
		},
	}
}

// The role trusts the EKS Pod Identity service, not the OIDC provider of one cluster. Its one permission is
// harmless and is not in the IAM role of the nodes, so that it shows which of the two Pods has the role.
const roleTemplate = `
AWSTemplateFormatVersion: "2010-09-09"
Description: IAM role of the EKS Pod Identity example of eksdemo
Resources:
  Role:
    Type: AWS::IAM::Role
    Properties:
      RoleName: eksdemo-{{ .ClusterName }}-pod-identity
      AssumeRolePolicyDocument:
        Version: "2012-10-17"
        Statement:
        - Effect: Allow
          Principal:
            Service: pods.eks.amazonaws.com
          Action:
          - sts:AssumeRole
          - sts:TagSession
      Policies:
      - PolicyName: describe-availability-zones
        PolicyDocument:
          Version: "2012-10-17"
          Statement:
          - Effect: Allow
            Action: ec2:DescribeAvailabilityZones
            Resource: "*"
`

// The two Deployments are the same except for the service account. Each Pod prints who it is for AWS and the
// answer to one API call, every 30 seconds.
const manifestTemplate = `
{{- range $name := list "with-identity" "without-identity" }}
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: {{ $name }}
  template:
    metadata:
      labels:
        app: {{ $name }}
    spec:
      serviceAccountName: {{ $name }}
      terminationGracePeriodSeconds: 2
      containers:
      - name: aws
        image: public.ecr.aws/aws-cli/aws-cli:{{ $.Version }}
        env:
        - name: AWS_REGION
          value: {{ $.Region }}
        command:
        - /bin/sh
        - -c
        - |
          while true; do
            echo "who am I:  $(aws sts get-caller-identity --query Arn --output text 2>&1 | tail -1)"
            echo "the zones: $(aws ec2 describe-availability-zones --query 'AvailabilityZones[].ZoneName' --output text 2>&1 | tail -1 | cut -c1-150)"
            sleep 30
          done
        resources:
          requests:
            cpu: 20m
            memory: 96Mi
{{- end }}
`
