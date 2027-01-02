# An event that creates an object, with Argo Events

Show event-driven automation in a cluster: an HTTP request arrives, and a Kubernetes object is created from it.
[Argo Events](https://argoproj.github.io/argo-events/) has three objects. An **EventSource** receives events
(a webhook, an SQS queue, a schedule, and about twenty more). An **EventBus** carries them. A **Sensor** waits
for the events it names and runs a trigger.

Two commands:

* `eksdemo install argo events` installs the controller of Argo Events.
* `eksdemo install example-argo-events` creates an EventBus, an EventSource that listens for `POST /example`
  on port 12000, and a Sensor that creates a ConfigMap for each request, with the `message` of its body.

The trigger creates a ConfigMap, and not a workflow, so that the demo needs nothing else installed. The trigger
of a real pipeline is an Argo Workflow, a Job or a call to another service.

Everything below was run on 2027-01-02 on a cluster with EKS Auto Mode (us-east-2, Kubernetes 1.37), with the
chart 2.5.1 and Argo Events v1.9.14. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo install argo events -c demo
eksdemo install example-argo-events -c demo
```

In the run the controller was installed in 46 seconds, and the event bus, the event source and the sensor were
running 35 seconds after the example. The event bus is three Pods of NATS JetStream:

```
» kubectl -n argo-events get pods
argo-events-controller-manager-6b49575569-w42zs   1/1   Running
eventbus-default-js-0                             3/3   Running
eventbus-default-js-1                             3/3   Running
eventbus-default-js-2                             3/3   Running
webhook-eventsource-nqwzl-6c59fdb65d-2wtlk        1/1   Running
webhook-sensor-tb2w5-6554dc89fc-cmvw2             1/1   Running
```

Send an event:

```
kubectl -n argo-events port-forward service/webhook-eventsource-svc 12000 &
curl -X POST -H 'Content-Type: application/json' -d '{"message":"hello"}' http://localhost:12000/example
kubectl -n argo-events get configmap -l eksdemo.io/argo-event
```

The event source answered `success`, and the ConfigMap was there 2 seconds later, with the message of the
request in `data.message`. A second request created a second ConfigMap. A `GET`, which the event source does
not take, got a 400 and created nothing.

## What to point out during the demo

* **Three objects, three Pods.** `kubectl -n argo-events get eventbus,eventsource,sensor`. The controller
  starts a Deployment for the event source and one for the sensor.
* **The sensor has its own rights.** It runs with the service account `example-sensor`, whose Role only lets it
  create ConfigMaps in its namespace. What a trigger may do is what its service account may do.
* **The body of the event fills the object.** The Sensor copies `body.message` of the request into
  `data.message` of the ConfigMap.

## Clean up

```
eksdemo uninstall example-argo-events -c demo
eksdemo uninstall argo events -c demo
```

The uninstall of the example deletes the ConfigMaps of the events too. The uninstall of Argo Events is refused
while the cluster still has an EventBus, an EventSource or a Sensor, and names them: the definitions of those
kinds go with the controller, and the objects would be deleted with them. In the run nothing was left in the
namespace, and the definitions were gone.

## Good to know

* The example is refused when Argo Events is not installed, with the command that installs it.
* The event source has no authentication. It is a Service of type ClusterIP, reached with a port-forward.
* On a cluster with a managed node group the demo was brought up and down through the [MCP server](mcp.md):
  both installs in 50 seconds, 7 Pods ready, and nothing left after it. The requests above were sent on EKS
  Auto Mode.
* Not run: a Sensor that starts an Argo Workflow.
