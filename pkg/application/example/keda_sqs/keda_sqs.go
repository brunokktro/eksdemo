package keda_sqs

import (
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cloudformation"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://keda.sh/docs/latest/scalers/aws-sqs/
// Repo: https://gallery.ecr.aws/aws-cli/aws-cli

type Options struct {
	application.ApplicationOptions

	MaxReplicas       int
	MessagesPerWorker int
	WorkSeconds       int
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "2.43.7",
				Previous: "2.43.7",
			},
			Namespace:      "keda-sqs",
			ServiceAccount: "worker",
		},
		MaxReplicas:       10,
		MessagesPerWorker: 5,
		WorkSeconds:       2,
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "keda-sqs",
			Description: "Workers that KEDA scales from zero on the length of an SQS queue",
			Aliases:     []string{"kedasqs"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-keda",
				},
				Manager: &core.CheckResourceManager{
					Name:     "KEDA",
					Message:  "please install \"autoscaling-keda\" first",
					Group:    "keda.sh",
					Resource: "scaledobjects",
					Version:  "v1alpha1",
				},
			},
			{
				Options: &resource.CommonOptions{
					Name: "keda-sqs-queue",
				},
				Manager: &cloudformation.ResourceManager{
					Capabilities: []types.Capability{},
					Template: &template.TextTemplate{
						Template: queueTemplate,
					},
				},
			},
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "keda-sqs-worker-irsa",
				},
				PolicyType: irsa.PolicyDocument,
				PolicyDocTemplate: &template.TextTemplate{
					Template: workerPolicyDocument,
				},
			}),
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "max-replicas",
					Description: "most workers that KEDA may run",
				},
				Option: &options.MaxReplicas,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "messages-per-worker",
					Description: "messages in the queue for each worker: 20 messages and a value of 5 give 4 workers",
				},
				Option: &options.MessagesPerWorker,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "work-seconds",
					Description: "how long a worker takes to process one message",
				},
				Option: &options.WorkSeconds,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-keda-sqs",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

const queueTemplate = `
AWSTemplateFormatVersion: "2010-09-09"
Description: Queue of the KEDA example of eksdemo
Resources:
  Queue:
    Type: AWS::SQS::Queue
    Properties:
      QueueName: eksdemo-keda-{{ .ClusterName }}
      MessageRetentionPeriod: 3600
      SqsManagedSseEnabled: true
`

// What a worker may do: take messages from the queue of the example and delete them.
const workerPolicyDocument = `
Version: "2012-10-17"
Statement:
- Effect: Allow
  Action:
  - sqs:ReceiveMessage
  - sqs:DeleteMessage
  - sqs:GetQueueAttributes
  Resource: "arn:{{ .Partition }}:sqs:{{ .Region }}:{{ .Account }}:eksdemo-keda-{{ .ClusterName }}"
`

// The Deployment starts with no replica. The ScaledObject tells KEDA to read the length of the queue and to run
// one worker for every few messages, up to a limit, and none when the queue is empty. KEDA reads the queue with
// the IAM role of its own operator, and each worker takes messages with the IAM role of its service account.
const manifestTemplate = `---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ .ServiceAccount }}
  namespace: {{ .Namespace }}
  annotations:
    {{ .IrsaAnnotation }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: worker
  namespace: {{ .Namespace }}
spec:
  replicas: 0
  selector:
    matchLabels:
      app: worker
  template:
    metadata:
      labels:
        app: worker
    spec:
      serviceAccountName: {{ .ServiceAccount }}
      terminationGracePeriodSeconds: 5
      containers:
      - name: worker
        image: public.ecr.aws/aws-cli/aws-cli:{{ .Version }}
        env:
        - name: QUEUE_URL
          value: https://sqs.{{ .Region }}.amazonaws.com/{{ .Account }}/eksdemo-keda-{{ .ClusterName }}
        - name: AWS_REGION
          value: {{ .Region }}
        - name: WORK_SECONDS
          value: "{{ .WorkSeconds }}"
        command:
        - /bin/sh
        - -c
        - |
          echo "worker started, waiting for messages"
          while true; do
            handle=$(aws sqs receive-message --queue-url "$QUEUE_URL" --wait-time-seconds 10 \
              --query 'Messages[0].ReceiptHandle' --output text)
            if [ -n "$handle" ] && [ "$handle" != "None" ]; then
              echo "processing a message"
              sleep "$WORK_SECONDS"
              aws sqs delete-message --queue-url "$QUEUE_URL" --receipt-handle "$handle"
            fi
          done
        resources:
          requests:
            cpu: 50m
            memory: 96Mi
---
apiVersion: keda.sh/v1alpha1
kind: TriggerAuthentication
metadata:
  name: aws
  namespace: {{ .Namespace }}
spec:
  podIdentity:
    provider: aws
---
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: worker
  namespace: {{ .Namespace }}
spec:
  scaleTargetRef:
    name: worker
  minReplicaCount: 0
  maxReplicaCount: {{ .MaxReplicas }}
  pollingInterval: 5
  cooldownPeriod: 30
  triggers:
  - type: aws-sqs-queue
    authenticationRef:
      name: aws
    metadata:
      queueURL: https://sqs.{{ .Region }}.amazonaws.com/{{ .Account }}/eksdemo-keda-{{ .ClusterName }}
      queueLength: "{{ .MessagesPerWorker }}"
      awsRegion: {{ .Region }}
`
