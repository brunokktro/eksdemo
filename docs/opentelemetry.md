# Traces with no code change: OpenTelemetry

Show the path of a request through two services that have no tracing code in them: one annotation on their
Pods, and each request is a trace with the time spent in each service.

[OpenTelemetry](https://opentelemetry.io/) is the CNCF standard for traces, metrics and logs. Its operator for
Kubernetes can put the OpenTelemetry agent of a language into a Pod when the Pod is created, so the application
image and its source stay as they are.

* `eksdemo install adot-operator` installs the operator, in the build of the
  [AWS Distro for OpenTelemetry](https://aws-otel.github.io/).
* `eksdemo install example-otel` creates, in the namespace `otel-demo`:
    * a `frontend` and a `backend`, a few lines of Node.js each, written with the `http` module of the language
      and nothing else. The frontend calls the backend. A `load` Pod calls the frontend once a second;
    * an `Instrumentation` object, which says where the agent sends the traces;
    * a collector, declared as an `OpenTelemetryCollector` object, which receives them and sends them on;
    * [Jaeger](https://www.jaegertracing.io/), where they are kept, in memory, and seen.

Everything below was run on 2026-12-24 on real clusters (us-east-2, Kubernetes 1.37, OpenTelemetry Operator
0.158.0, the Node.js agent 0.78.0, Jaeger 2.23.0), one with managed node groups and one with EKS Auto Mode. The
results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install adot-operator -c demo
eksdemo install example-otel -c demo
kubectl -n otel-demo get pods
```

In the run the operator was ready in about a minute, and Jaeger had traces of both services 27 seconds after
the install of the example. Open Jaeger and search for the service `frontend`:

```
kubectl -n otel-demo port-forward service/jaeger 16686:16686
```

and <http://localhost:16686>. Every trace has three spans, across the two services:

```
   +  0.0 ms  frontend  server  GET     101.9 ms
   +  0.0 ms  frontend  client  GET     101.2 ms
   +  1.0 ms  backend   server  GET      99.4 ms
```

The request took 101.9 ms in the frontend, and 99.4 of them were the backend. Nobody wrote that measurement.

Now look at why it works. The source of the two services has no mention of tracing:

```
kubectl -n otel-demo get configmap app -o jsonpath='{.data.frontend\.js}'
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

All of it came from one line in the Pod template of the Deployment:

```
annotations:
  instrumentation.opentelemetry.io/inject-nodejs: "true"
```

## What to point out during the demo

* **No change to the application.** Not to its source and not to its image. The same annotation exists for
  Java, Python and .NET.
* **The trace crosses services.** The frontend passes the identity of the trace to the backend in a header,
  which the agent adds and reads. That is why the two services end up in one trace.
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

In the run nothing was left in the two namespaces 46 seconds later, and no custom resource definition of
OpenTelemetry.

## Good to know

* The example is two releases, installed in order: first the `Instrumentation`, the collector and Jaeger, then
  the services. The agent is added when a Pod is created, from the `Instrumentation` that exists at that
  moment, so a Pod that starts before it sends nothing.
* The agent of Node.js sends its traces over HTTP, to port 4318 of the collector. With port 4317, which is the
  one for gRPC, the first run of this demo had the services running and no trace in Jaeger, with no error
  anywhere.
* Jaeger keeps the traces in memory and has no login. It is a `ClusterIP` Service reached with
  `kubectl port-forward`. A Pod that restarts starts empty.
* `eksdemo install adot-operator` creates an IAM role for collectors that send to AWS X-Ray, Amazon CloudWatch
  and Amazon Managed Service for Prometheus. The collector of this example does not use it.
* For traces as a managed service, see [AWS X-Ray](https://docs.aws.amazon.com/xray/latest/devguide/aws-xray.html)
  and [Amazon CloudWatch Application Signals](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/CloudWatch-Application-Signals.html).
