package knative

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://knative.dev/docs/serving/autoscaling/scale-to-zero/
// Repo: ghcr.io/stefanprodan/podinfo

type Options struct {
	application.ApplicationOptions

	Window   string
	MaxScale int
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "knative-demo",
		},
		Window:   "30s",
		MaxScale: 10,
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "knative",
			Description: "A Knative Service that has no Pod until a request comes, and a client to call it",
			Aliases:     []string{"function", "scale-to-zero"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-knative-serving",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Knative Serving",
					Message:  "please install \"knative-serving\" first",
					Group:    "serving.knative.dev",
					Resource: "services",
					Version:  "v1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "window",
					Description: "how long with no request before the Pods go away",
				},
				Option: &options.Window,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "max-scale",
					Description: "the most Pods the service may have under load",
				},
				Option: &options.MaxScale,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-knative",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// A Knative Service is a container image and a few lines: Knative makes the Deployment, the routing and the
// autoscaling. This one is asked for one Pod for every ten requests in flight and for none when there is no
// request, so it starts with zero Pods and goes back to zero.
//
// The client is a Pod to call the service from inside the cluster, where its address resolves. It is a plain
// Deployment, outside Knative, so it stays up.
const manifestTemplate = `---
apiVersion: serving.knative.dev/v1
kind: Service
metadata:
  name: hello
  namespace: {{ .Namespace }}
spec:
  template:
    metadata:
      annotations:
        autoscaling.knative.dev/window: {{ .Window }}
        autoscaling.knative.dev/target: "10"
        autoscaling.knative.dev/max-scale: "{{ .MaxScale }}"
    spec:
      containers:
      - image: ghcr.io/stefanprodan/podinfo:{{ .Version }}
        ports:
        - containerPort: 9898
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: client
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: client
  template:
    metadata:
      labels:
        app: client
    spec:
      containers:
      - name: client
        image: ghcr.io/stefanprodan/podinfo:{{ .Version }}
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
`
