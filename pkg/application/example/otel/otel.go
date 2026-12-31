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
// Repo: public.ecr.aws/docker/library/node, public.ecr.aws/docker/library/eclipse-temurin,
//       public.ecr.aws/docker/library/python, mcr.microsoft.com/dotnet/samples, quay.io/jaegertracing/jaeger
// Version: Latest and Previous are the tags of the Node.js image. The other images are in the options below.

type Options struct {
	application.ApplicationOptions

	JaegerVersion string

	// The images of the three other languages. The Java one is a JDK, since the service is one source file that
	// the java command compiles when it starts. The .NET one is the ASP.NET Core sample of Microsoft, as it is.
	JavaImage   string
	PythonImage string
	DotnetImage string
	// Flask is the one thing that is not in an image: the Python agent makes a span for a request that a web
	// framework serves, and the standard library of Python has none that it knows.
	FlaskVersion string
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
		JavaImage:     "public.ecr.aws/docker/library/eclipse-temurin:21-jdk",
		PythonImage:   "public.ecr.aws/docker/library/python:3.12-slim",
		DotnetImage:   "mcr.microsoft.com/dotnet/samples:aspnetapp-10.0",
		FlaskVersion:  "3.1.0",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "otel",
			Description: "Traces with no code change: four services in four languages with no OpenTelemetry in them, a collector and Jaeger",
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

// Four services in a chain, one language each: a frontend in Node.js calls a catalog in Java, which calls a
// pricing service in Python, which calls a stock service in .NET. The first three are a few lines in a ConfigMap,
// written with what the language has for HTTP (and Flask for Python): no OpenTelemetry package, no tracing code.
// The fourth is the ASP.NET Core sample image of Microsoft, as it is published. What makes each one send traces
// is one annotation on its Pods. The operator sees it, and puts the OpenTelemetry agent of that language into the
// Pod with the settings of the Instrumentation object: where to send, and what to call the service. Each agent
// passes the trace on in the HTTP headers, so one request is one trace across the four.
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
      http.get('http://catalog:8080/item', (r) => {
        let body = '';
        r.on('data', (d) => body += d);
        r.on('end', () => {
          if (r.statusCode !== 200) { res.writeHead(502); return res.end('the catalog answered ' + r.statusCode); }
          res.writeHead(200, {'Content-Type': 'application/json'}); res.end(JSON.stringify({page: 'home', item: JSON.parse(body)}));
        });
      }).on('error', (e) => { res.writeHead(502); res.end(e.message); });
    }).listen(8080);
  Catalog.java: |
    import com.sun.net.httpserver.HttpServer;
    import java.net.InetSocketAddress;
    import java.net.URI;
    import java.net.http.HttpClient;
    import java.net.http.HttpRequest;
    import java.net.http.HttpResponse;
    import java.util.concurrent.Executors;

    public class Catalog {
      public static void main(String[] args) throws Exception {
        HttpClient client = HttpClient.newHttpClient();
        HttpServer server = HttpServer.create(new InetSocketAddress(8080), 0);
        server.createContext("/item", exchange -> {
          try {
            HttpResponse<String> price = client.send(
                HttpRequest.newBuilder(URI.create("http://pricing:8080/price")).build(), HttpResponse.BodyHandlers.ofString());
            byte[] body = ("{\"name\":\"book\",\"price\":" + price.body() + "}").getBytes();
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(price.statusCode(), body.length);
            exchange.getResponseBody().write(body);
          } catch (Exception e) {
            exchange.sendResponseHeaders(502, -1);
          }
          exchange.close();
        });
        server.setExecutor(Executors.newFixedThreadPool(4));
        server.start();
      }
    }
  pricing.py: |
    import json
    import random
    import time
    import urllib.request

    from flask import Flask, jsonify

    app = Flask(__name__)


    @app.route("/price")
    def price():
        wait = random.randint(20, 100)
        time.sleep(wait / 1000)
        with urllib.request.urlopen("http://stock:8080/Environment", timeout=3) as answer:
            stock = json.load(answer)
        return jsonify(amount=42, waited_ms=wait, stock_runs_on=stock.get("runtimeVersion"))


    app.run(host="0.0.0.0", port=8080)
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
  # One section for each language. The agents come from the images that the operator was installed with.
  # Traces only: the demo has no place for the metrics and the logs that the agents can also send.
{{- range $language := list "nodejs" "java" "python" "dotnet" }}
  {{ $language }}:
    env:
    - name: OTEL_METRICS_EXPORTER
      value: none
    - name: OTEL_LOGS_EXPORTER
      value: none
    {{- if eq $language "java" }}
    # The exporter of the Instrumentation is the HTTP port of the collector. An agent that would use gRPC by
    # default, as the Java one did before its version 2, sends nothing there.
    - name: OTEL_EXPORTER_OTLP_PROTOCOL
      value: http/protobuf
    {{- end }}
{{- end }}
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

// The three services that are a file of the ConfigMap differ in the image, the command and the annotation that
// names the agent. The Python one installs Flask when it starts, which needs the node to reach pypi.org.
const servicesTemplate = `
{{- $services := list
  (dict "name" "frontend" "agent" "nodejs" "image" (print "public.ecr.aws/docker/library/node:" .Version) "command" "exec node /app/frontend.js" "memory" "96Mi")
  (dict "name" "catalog" "agent" "java" "image" .JavaImage "command" "exec java /app/Catalog.java" "memory" "256Mi")
  (dict "name" "pricing" "agent" "python" "image" .PythonImage "command" (print "pip install --quiet --no-cache-dir --disable-pip-version-check --root-user-action=ignore flask==" .FlaskVersion " && exec python /app/pricing.py") "memory" "96Mi")
}}
{{- range $service := $services }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ $service.name }}
  namespace: {{ $.Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: {{ $service.name }}
  template:
    metadata:
      labels:
        app: {{ $service.name }}
      annotations:
        instrumentation.opentelemetry.io/inject-{{ $service.agent }}: "true"
    spec:
      containers:
      - name: {{ $service.name }}
        image: {{ $service.image }}
        command: ["sh", "-c", {{ $service.command | quote }}]
        ports:
        - name: http
          containerPort: 8080
        readinessProbe:
          tcpSocket:
            port: http
        resources:
          requests:
            cpu: 50m
            memory: {{ $service.memory }}
        volumeMounts:
        - name: app
          mountPath: /app
      volumes:
      - name: app
        configMap:
          name: app
{{- end }}
---
# The .NET service is an image that someone else built: nothing of it is in the ConfigMap. Its image is Alpine,
# so the operator is told to use the agent that was built for musl.
apiVersion: apps/v1
kind: Deployment
metadata:
  name: stock
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: stock
  template:
    metadata:
      labels:
        app: stock
      annotations:
        instrumentation.opentelemetry.io/inject-dotnet: "true"
        instrumentation.opentelemetry.io/otel-dotnet-auto-runtime: linux-musl-x64
    spec:
      containers:
      - name: stock
        image: {{ .DotnetImage }}
        ports:
        - name: http
          containerPort: 8080
        readinessProbe:
          httpGet:
            path: /healthz
            port: http
        resources:
          requests:
            cpu: 50m
            memory: 96Mi
{{- range $name := list "frontend" "catalog" "pricing" "stock" }}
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
