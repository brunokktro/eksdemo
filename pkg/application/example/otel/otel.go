package otel

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://opentelemetry.io/docs/platforms/kubernetes/operator/automatic/
//       https://www.jaegertracing.io/docs/latest/getting-started/
// Repo: public.ecr.aws/docker/library/node, quay.io/jaegertracing/jaeger

type Options struct {
	application.ApplicationOptions

	JaegerVersion string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "22-alpine",
				Previous: "20-alpine",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "otel-demo",
		},
		JaegerVersion: "2.23.0",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "otel",
			Description: "Traces with no code change: two services with no OpenTelemetry in them, a collector and Jaeger",
			Aliases:     []string{"opentelemetry", "tracing"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-opentelemetry-operator",
				},
				Manager: &core.CheckResourceManager{
					Name:     "OpenTelemetry Operator",
					Message:  "please install \"adot-operator\" first",
					Group:    "opentelemetry.io",
					Resource: "instrumentations",
					Version:  "v1alpha1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "jaeger-version",
					Description: "version of Jaeger, the place where the traces are kept and seen",
				},
				Option: &options.JaegerVersion,
			},
		},

		// Two releases, in this order. The operator puts the agent into a Pod when the Pod is created, from the
		// Instrumentation object that exists at that moment. Helm creates custom resources after Deployments, so
		// in one release the Pods would start before the Instrumentation and send nothing.
		Installer: &installer.Sequence{
			Installers: []application.Installer{
				&installer.ManifestInstaller{
					AppName:          "example-otel-pipeline",
					ResourceTemplate: &template.TextTemplate{Template: pipelineTemplate},
				},
				&installer.ManifestInstaller{
					AppName:          "example-otel",
					ResourceTemplate: &template.TextTemplate{Template: servicesTemplate},
				},
			},
		},

		Options: options,
	}
}

// The two services are 15 lines of Node.js each, with the http module of the language and nothing else: no
// OpenTelemetry package, no tracing code. What makes them send traces is one annotation on their Pods. The
// operator sees it, and puts the OpenTelemetry agent of Node.js into the Pod with the settings of the
// Instrumentation object: where to send, and what to call the service.
//
// The traces go to a collector, declared as an OpenTelemetryCollector object, which sends them on to Jaeger.
// Both run in the namespace of the demo, and Jaeger keeps the traces in memory: nothing leaves the cluster and
// nothing is stored. The collector is where a real setup changes the destination, to AWS X-Ray or to a managed
// service, with no change to the applications.
const pipelineTemplate = `---
apiVersion: v1
kind: ConfigMap
metadata:
  name: app
  namespace: {{ .Namespace }}
data:
  frontend.js: |
    const http = require('http');
    http.createServer((req, res) => {
      if (req.url !== '/') { res.writeHead(404); return res.end(); }
      http.get('http://backend:8080/price', (r) => {
        let body = '';
        r.on('data', (d) => body += d);
        r.on('end', () => { res.writeHead(200, {'Content-Type': 'application/json'}); res.end(JSON.stringify({page: 'home', price: JSON.parse(body)})); });
      }).on('error', (e) => { res.writeHead(502); res.end(e.message); });
    }).listen(8080);
  backend.js: |
    const http = require('http');
    http.createServer((req, res) => {
      const wait = 20 + Math.floor(Math.random() * 80);
      setTimeout(() => { res.writeHead(200, {'Content-Type': 'application/json'}); res.end(JSON.stringify({amount: 42, waited_ms: wait})); }, wait);
    }).listen(8080);
---
apiVersion: opentelemetry.io/v1alpha1
kind: Instrumentation
metadata:
  name: demo
  namespace: {{ .Namespace }}
spec:
  exporter:
    endpoint: http://otel-collector.{{ .Namespace }}.svc:4318
  propagators:
  - tracecontext
  - baggage
  sampler:
    type: parentbased_always_on
  nodejs:
    env:
    - name: OTEL_METRICS_EXPORTER
      value: none
    - name: OTEL_LOGS_EXPORTER
      value: none
---
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: otel
  namespace: {{ .Namespace }}
spec:
  mode: deployment
  replicas: 1
  config:
    receivers:
      otlp:
        protocols:
          grpc:
            endpoint: 0.0.0.0:4317
          http:
            endpoint: 0.0.0.0:4318
    processors:
      batch: {}
    exporters:
      otlp/jaeger:
        endpoint: jaeger.{{ .Namespace }}.svc:4317
        tls:
          insecure: true
    service:
      pipelines:
        traces:
          receivers: [otlp]
          processors: [batch]
          exporters: [otlp/jaeger]
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: jaeger
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: jaeger
  template:
    metadata:
      labels:
        app: jaeger
    spec:
      containers:
      - name: jaeger
        image: quay.io/jaegertracing/jaeger:{{ .JaegerVersion }}
        ports:
        - name: ui
          containerPort: 16686
        - name: otlp-grpc
          containerPort: 4317
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
---
apiVersion: v1
kind: Service
metadata:
  name: jaeger
  namespace: {{ .Namespace }}
spec:
  type: ClusterIP
  selector:
    app: jaeger
  ports:
  - name: ui
    port: 16686
  - name: otlp-grpc
    port: 4317
`

const servicesTemplate = `
{{- range $name := list "frontend" "backend" }}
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
      annotations:
        instrumentation.opentelemetry.io/inject-nodejs: "true"
    spec:
      containers:
      - name: {{ $name }}
        image: public.ecr.aws/docker/library/node:{{ $.Version }}
        command: ["node", "/app/{{ $name }}.js"]
        ports:
        - name: http
          containerPort: 8080
        readinessProbe:
          tcpSocket:
            port: http
        resources:
          requests:
            cpu: 50m
            memory: 96Mi
        volumeMounts:
        - name: app
          mountPath: /app
      volumes:
      - name: app
        configMap:
          name: app
---
apiVersion: v1
kind: Service
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
spec:
  type: ClusterIP
  selector:
    app: {{ $name }}
  ports:
  - port: 8080
    targetPort: http
{{- end }}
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
        - while true; do wget -q -T 2 -O /dev/null http://frontend:8080/ || true; sleep 1; done
        resources:
          requests:
            cpu: 20m
            memory: 16Mi
`
