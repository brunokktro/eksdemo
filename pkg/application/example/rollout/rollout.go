package rollout

import (
	"context"
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs: https://argo-rollouts.readthedocs.io/en/stable/features/canary/
//       https://argo-rollouts.readthedocs.io/en/stable/features/analysis/
// Repo: ghcr.io/stefanprodan/podinfo

type Options struct {
	application.ApplicationOptions

	Replicas   int
	Pause      string
	Analysis   bool
	Prometheus string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.0.0",
				Previous: "6.16.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "rollout",
		},
		Replicas:   4,
		Pause:      "30s",
		Prometheus: "http://prometheus-operated.monitoring.svc:9090",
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
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "analysis",
					Description: "let the success rate in Prometheus decide: promote a good version, roll back a bad one",
				},
				Option: &options.Analysis,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "prometheus",
					Description: "address of the Prometheus that --analysis reads",
				},
				Option: &options.Prometheus,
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

var crdGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

const podMonitorCRD = "podmonitors.monitoring.coreos.com"

// PreInstall checks, for --analysis, that there is a Prometheus Operator to scrape the Pods. Without it the
// analysis would find no data, and the canary would be rolled back with a message about an empty result.
func (o *Options) PreInstall() error {
	if !o.Analysis || o.DryRun {
		return nil
	}

	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if _, err := dynamicClient.Resource(crdGVR).Get(context.Background(), podMonitorCRD, metav1.GetOptions{}); err != nil {
		return fmt.Errorf("--analysis reads the success rate of the canary from Prometheus, which is not installed. "+
			"Install it with: eksdemo install kube-prometheus-stack -c %s -P <grafana-password>", o.ClusterName)
	}

	return nil
}

// A Rollout is a Deployment with a strategy of its own. A change of the Pod template, such as a new image, does
// not replace every Pod at once: the new version gets a quarter of the Pods, then half, then all of them, with a
// pause after each step. Without a service mesh or an ingress controller that splits traffic, the share of the
// requests that reach the new version is its share of the Pods.
//
// With --analysis the first pause is replaced by a question to Prometheus. A PodMonitor makes Prometheus scrape
// the Pods and keep the hash of their Pod template as a label, so the query can tell the new version from the
// old one. A small Deployment calls the Service all the time, because a success rate needs requests. The
// analysis waits for the first samples, then reads the share of the answers of the new version that are a 2xx,
// three times. All three at 95% or more: the release goes on. One below: Argo Rollouts aborts it and every
// Pod goes back to the old version, with nobody watching.
//
// The manifest is rendered twice, here and then as a Helm template, so the argument of the analysis, which Argo
// Rollouts writes between double braces, is written so that it survives both.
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
{{- if .Analysis }}
      - analysis:
          templates:
          - templateName: success-rate
          args:
          - name: canary-hash
            valueFrom:
              podTemplateHashValue: Latest
{{- else }}
      - pause:
          duration: {{ .Pause }}
{{- end }}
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
{{- if .Analysis }}
---
apiVersion: argoproj.io/v1alpha1
kind: AnalysisTemplate
metadata:
  name: success-rate
  namespace: {{ .Namespace }}
spec:
  args:
  - name: canary-hash
  metrics:
  - name: success-rate
    initialDelay: 45s
    interval: 20s
    count: 3
    failureLimit: 0
    successCondition: len(result) > 0 && result[0] >= 0.95
    provider:
      prometheus:
        address: {{ .Prometheus }}
        query: |
          sum(rate(http_requests_total{namespace="{{ .Namespace }}",rollouts_pod_template_hash="{{ "{{" }} {{ "{{args.canary-hash}}" | printf "%q" }} {{ "}}" }}",status=~"2.."}[1m]))
          /
          sum(rate(http_requests_total{namespace="{{ .Namespace }}",rollouts_pod_template_hash="{{ "{{" }} {{ "{{args.canary-hash}}" | printf "%q" }} {{ "}}" }}"}[1m]))
---
apiVersion: monitoring.coreos.com/v1
kind: PodMonitor
metadata:
  name: demo
  namespace: {{ .Namespace }}
  labels:
    # The Prometheus of "eksdemo install kube-prometheus-stack" only reads the PodMonitors with this label.
    release: kube-prometheus-stack
spec:
  selector:
    matchLabels:
      app: demo
  podTargetLabels:
  - rollouts-pod-template-hash
  podMetricsEndpoints:
  - port: http
    path: /metrics
    interval: 10s
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: load
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: load
  template:
    metadata:
      labels:
        app: load
    spec:
      containers:
      - name: load
        image: public.ecr.aws/docker/library/busybox:stable
        command:
        - sh
        - -c
        - while true; do wget -q -T 2 -O /dev/null http://demo/ || true; sleep 0.1; done
        resources:
          requests:
            cpu: 20m
            memory: 16Mi
{{- end }}
`
