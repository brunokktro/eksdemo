package rollout

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://argo-rollouts.readthedocs.io/en/stable/features/canary/
// Repo: ghcr.io/stefanprodan/podinfo

type Options struct {
	application.ApplicationOptions

	Replicas int
	Pause    string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "6.16.0",
				Previous: "6.16.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "rollout",
		},
		Replicas: 4,
		Pause:    "30s",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "rollout",
			Description: "Canary release with Argo Rollouts: a new version takes over one step at a time",
			Aliases:     []string{"canary"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-argo-rollouts",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Argo Rollouts",
					Message:  "please install \"argo-rollouts\" first",
					Group:    "argoproj.io",
					Resource: "rollouts",
					Version:  "v1alpha1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "number of Pods of the application",
				},
				Option: &options.Replicas,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "pause",
					Description: "how long each step of the canary waits before the next one",
				},
				Option: &options.Pause,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-rollout",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// A Rollout is a Deployment with a strategy of its own. A change of the Pod template, such as a new image, does
// not replace every Pod at once: the new version gets a quarter of the Pods, then half, then all of them, with a
// pause after each step. Without a service mesh or an ingress controller that splits traffic, the share of the
// requests that reach the new version is its share of the Pods.
const manifestTemplate = `---
apiVersion: argoproj.io/v1alpha1
kind: Rollout
metadata:
  name: demo
  namespace: {{ .Namespace }}
spec:
  replicas: {{ .Replicas }}
  revisionHistoryLimit: 2
  selector:
    matchLabels:
      app: demo
  strategy:
    canary:
      maxSurge: 1
      maxUnavailable: 0
      steps:
      - setWeight: 25
      - pause:
          duration: {{ .Pause }}
      - setWeight: 50
      - pause:
          duration: {{ .Pause }}
  template:
    metadata:
      labels:
        app: demo
    spec:
      containers:
      - name: web
        image: ghcr.io/stefanprodan/podinfo:{{ .Version }}
        ports:
        - name: http
          containerPort: 9898
        readinessProbe:
          httpGet:
            path: /readyz
            port: http
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
---
apiVersion: v1
kind: Service
metadata:
  name: demo
  namespace: {{ .Namespace }}
spec:
  type: ClusterIP
  selector:
    app: demo
  ports:
  - port: 80
    targetPort: http
`
