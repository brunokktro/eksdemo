package chaos

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://chaos-mesh.org/docs/simulate-pod-chaos-on-kubernetes/
//       https://chaos-mesh.org/docs/define-scheduling-rules/
// Repo: ghcr.io/stefanprodan/podinfo

type Options struct {
	application.ApplicationOptions

	Replicas int
	Interval string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "chaos",
		},
		Replicas: 1,
		Interval: "30s",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "chaos",
			Description: "A web application whose Pod is killed on a schedule, and a probe that counts what the users see",
			Aliases:     []string{"chaos-mesh"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-chaos-mesh",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Chaos Mesh",
					Message:  "please install \"chaos-mesh\" first",
					Group:    "chaos-mesh.org",
					Resource: "schedules",
					Version:  "v1alpha1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "number of Pods of the web application",
				},
				Option: &options.Replicas,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "interval",
					Description: "how often one Pod of the web application is killed",
				},
				Option: &options.Interval,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-chaos",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// Three objects. The web application, with one Pod unless --replicas says more. A probe that calls it five times
// a second, as a user would, and writes every ten seconds how many calls were answered and how many were not. And
// a Schedule of Chaos Mesh that kills one Pod of the web application at each interval.
//
// With one Pod, every kill is a few seconds with no answer. Scale the web application to three and the same
// fault goes by with the users served: that difference, in numbers, is the demo.
const manifestTemplate = `---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: {{ .Namespace }}
spec:
  replicas: {{ .Replicas }}
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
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
          periodSeconds: 2
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
---
apiVersion: v1
kind: Service
metadata:
  name: web
  namespace: {{ .Namespace }}
spec:
  type: ClusterIP
  selector:
    app: web
  ports:
  - port: 80
    targetPort: http
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: probe
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: probe
  template:
    metadata:
      labels:
        app: probe
    spec:
      containers:
      - name: probe
        image: public.ecr.aws/docker/library/busybox:stable
        command:
        - sh
        - -c
        - |
          ok=0; failed=0; n=0
          while true; do
            if wget -q -T 1 -O /dev/null http://web/ 2>/dev/null; then ok=$((ok+1)); else failed=$((failed+1)); fi
            n=$((n+1))
            if [ $n -ge 50 ]; then echo "answered=$ok failed=$failed"; n=0; fi
            sleep 0.2
          done
        resources:
          requests:
            cpu: 20m
            memory: 16Mi
---
apiVersion: chaos-mesh.org/v1alpha1
kind: Schedule
metadata:
  name: kill-a-pod
  namespace: {{ .Namespace }}
spec:
  schedule: "@every {{ .Interval }}"
  type: PodChaos
  concurrencyPolicy: Forbid
  historyLimit: 2
  podChaos:
    action: pod-kill
    mode: one
    selector:
      namespaces:
      - {{ .Namespace }}
      labelSelectors:
        app: web
`
