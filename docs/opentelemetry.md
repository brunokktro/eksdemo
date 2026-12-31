# Traces with no code change: OpenTelemetry

Show the path of a request through four services, written in Node.js, Java, Python and .NET, that have no
tracing code in them: one annotation on their Pods, and each request is one trace with the time spent in each
service.

[OpenTelemetry](https://opentelemetry.io/) is the CNCF standard for traces, metrics and logs. Its operator for
Kubernetes can put the OpenTelemetry agent of a language into a Pod when the Pod is created, so the application
image and its source stay as they are.

* `eksdemo install adot-operator` installs the operator, in the build of the
  [AWS Distro for OpenTelemetry](https://aws-otel.github.io/).
* `eksdemo install example-otel` creates, in the namespace `otel-demo`:
    * four services in a chain, one language each. A `frontend` in Node.js calls a `catalog` in Java, which
      calls a `pricing` service in Python, which calls a `stock` service in .NET. The first three are a few
      lines each, written with what the language has for HTTP, and Flask for Python. The fourth is the
      [ASP.NET Core sample image](https://mcr.microsoft.com/artifact/mar/dotnet/samples/about) of Microsoft, as
      it is published. A `load` Pod calls the frontend once a second;
    * an `Instrumentation` object, which says where the agent sends the traces;
    * a collector, declared as an `OpenTelemetryCollector` object, which receives them and sends them on;
    * [Jaeger](https://www.jaegertracing.io/), where they are kept, in memory, and seen.

Everything below was run on 2026-12-31 on real clusters (us-east-2, Kubernetes 1.37, OpenTelemetry Operator
0.158.0, Jaeger 2.23.0), one with managed node groups and one with EKS Auto Mode. The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install adot-operator -c demo
eksdemo install example-otel -c demo
kubectl -n otel-demo get pods
```

In the run the install of the operator took 73 seconds on the node group cluster and 39 on EKS Auto Mode, and
the install of the example 13 and 12. The four services were ready 40 and 43 seconds after it, and Jaeger had
a trace across the four of them 67 and 74 seconds after it. Open Jaeger and search for the service `frontend`:

```
kubectl -n otel-demo port-forward service/jaeger 16686:16686
```

and <http://localhost:16686>. Every trace has seven spans, across the four services, each made by the agent
of its language:

```
frontend [nodejs]  server  GET                79.5 ms
frontend [nodejs]  client  GET                78.9 ms
  catalog [java]   server  GET /item          76.1 ms
  catalog [java]   client  GET                75.3 ms
    pricing [python]  server  GET /price      70.4 ms
    pricing [python]  client  GET              2.1 ms
      stock [dotnet]  server  GET /Environment  0.6 ms
```

The request took 79.5 ms in the frontend. 70.4 of them were the pricing service, and 2.1 of those were its call
to the stock service. Nobody wrote that measurement, and it crosses four languages.

Now look at why it works. The source of the services has no mention of tracing:

```
kubectl -n otel-demo get configmap app -o jsonpath='{.data.frontend\.js}'
kubectl -n otel-demo get configmap app -o jsonpath='{.data.Catalog\.java}'
kubectl -n otel-demo get configmap app -o jsonpath='{.data.pricing\.py}'
```

and the Pod has what the operator added: an init container that brings the agent, and the settings that load it.

```
kubectl -n otel-demo get pod -l app=frontend -o jsonpath='{range .items[0].spec.containers[0].env[*]}{.name}={.value}{"\n"}{end}'
```

```
NODE_OPTIONS= --require /otel-auto-instrumentation-nodejs/autoinstrumentation.js
OTEL_SERVICE_NAME=frontend
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector.otel-demo.svc:4318
```

All of it came from one line in the Pod template of the Deployment, with the name of the language:

| Service | Language | Annotation | What the agent does |
|---|---|---|---|
| `frontend` | Node.js | `instrumentation.opentelemetry.io/inject-nodejs: "true"` | Loaded with `NODE_OPTIONS --require`, before the first line of the application |
| `catalog` | Java | `instrumentation.opentelemetry.io/inject-java: "true"` | A Java agent in `JAVA_TOOL_OPTIONS`, which rewrites the classes of the JDK as they load |
| `pricing` | Python | `instrumentation.opentelemetry.io/inject-python: "true"` | A directory added to `PYTHONPATH`, which wraps Flask and `urllib` |
| `stock` | .NET | `instrumentation.opentelemetry.io/inject-dotnet: "true"` | A profiler of the .NET runtime, named in `CORECLR_PROFILER` |

The same question to each Pod shows what its language got:

```
kubectl -n otel-demo get pod -l app=catalog -o jsonpath='{range .items[0].spec.containers[0].env[*]}{.name}={.value}{"\n"}{end}'
```

## What to point out during the demo

* **No change to the application.** Not to its source and not to its image. The .NET service is an image of
  somebody else, run as it is published.
* **The trace crosses languages.** Each service passes the identity of the trace to the next one in an HTTP
  header, which the agent of one language adds and the agent of the next one reads. The header is a
  [W3C standard](https://www.w3.org/TR/trace-context/), which is why four agents written by different people
  end up in one trace.
* **A team is not asked to adopt a library.** The platform team installs the operator once. Each team adds one
  annotation, whatever it writes its services in.
* **The agent knows where it ran.** Each span carries the Pod, the Deployment, the node, the Region and the
  Availability Zone, which the agent read from Kubernetes and from the instance.
* **The collector is the switch.** The applications send to the collector, and the collector decides where the
  traces go. To send them to AWS X-Ray or to a managed service, only the collector changes.

## Trace an application of your own

With the operator and the `Instrumentation` in place, any Deployment of the namespace gets traces with the
annotation of its language, for example the Java services of the
[online store](example-apps.md#retail-store-sample-app) installed in the same namespace:

```
kubectl -n otel-demo patch deployment <name> --type merge \
  -p '{"spec":{"template":{"metadata":{"annotations":{"instrumentation.opentelemetry.io/inject-java":"true"}}}}}'
```

This step was not run for this page.

## Clean up

```
eksdemo uninstall example-otel -c demo
eksdemo uninstall adot-operator -c demo --delete-dependencies
```

In the run nothing was left in the two namespaces 56 and 57 seconds later, and no custom resource definition
or webhook of OpenTelemetry.

## Good to know

* The example is two releases, installed in order: first the `Instrumentation`, the collector and Jaeger, then
  the services. The agent is added when a Pod is created, from the `Instrumentation` that exists at that
  moment, so a Pod that starts before it sends nothing.
* The agents send their traces over HTTP, to port 4318 of the collector. With port 4317, which is the one for
  gRPC, the first run of this demo had the services running and no trace in Jaeger, with no error anywhere.
* An agent that does not load says nothing, so the check that tells is the trace, not the Pod. Two of the four
  did not load on the first run, with the images that the operator had before v0.30.0. The services answered
  as if nothing was wrong, and `kubectl get pods` showed four of them running:
    * Java, with the agent 1.33.0 of the AWS Distro for OpenTelemetry: it sent with gRPC to the HTTP port, and
      made no span for a server written with the HTTP server of the JDK. `eksdemo install adot-operator` now
      installs the agent 2.33.0.
    * .NET, with the agent image 1.16.0 of the AWS Distro: the operator points the runtime at a directory that
      the image does not have, and the only sign was one line in the log of the application,
      `CLR profiler (64bit) is not found`. `eksdemo install adot-operator` now installs the agent image 1.20.0
      of the OpenTelemetry project.
* The .NET sample image is built on Alpine, so its Deployment has one more annotation,
  `instrumentation.opentelemetry.io/otel-dotnet-auto-runtime: linux-musl-x64`. An image built on Debian or
  Ubuntu does not need it.
* The Python service installs Flask when it starts, with `pip`, so its first start needs the internet and is
  the slowest of the four. The agent makes a span for a request that a web framework serves, and the standard
  library of Python has no server that it knows.
* Go is not one of the four. Its agent works in another way, with eBPF from a privileged container next to the
  application, and the operator has it behind a feature gate.
* Jaeger keeps the traces in memory and has no login. It is a `ClusterIP` Service reached with
  `kubectl port-forward`. A Pod that restarts starts empty.
* `eksdemo install adot-operator` creates an IAM role for collectors that send to AWS X-Ray, Amazon CloudWatch
  and Amazon Managed Service for Prometheus. The collector of this example does not use it.
* For traces as a managed service, see [AWS X-Ray](https://docs.aws.amazon.com/xray/latest/devguide/aws-xray.html)
  and [Amazon CloudWatch Application Signals](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/CloudWatch-Application-Signals.html).
