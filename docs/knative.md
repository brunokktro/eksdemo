# Functions that scale to zero: Knative Serving

Show a service that has no Pod while nobody calls it: the first request starts one in one to four seconds, a
burst of requests brings more, and half a minute after the last request there is none again.

[Knative Serving](https://knative.dev/docs/serving/) runs containers the serverless way on Kubernetes. A
`Service` of Knative is an image and a few lines. Knative makes the Deployment, the routing and the autoscaling
from requests, down to zero.

* `eksdemo install knative-serving` installs the operator of Knative from its chart and asks it for Knative
  Serving with [Kourier](https://github.com/knative-extensions/net-kourier), the small ingress of the project.
* `eksdemo install example-knative` creates, in the namespace `knative-demo`, a Knative `Service` called
  `hello` and a `client` Pod to call it from inside the cluster.

Everything below was run on 2026-12-24 on real clusters (us-east-2, Kubernetes 1.37, Knative operator 1.24.2,
Knative Serving 1.24.0). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install knative-serving -c demo
kubectl -n knative-serving get knativeserving
eksdemo install example-knative -c demo
kubectl -n knative-demo get ksvc hello
```

The install returns when Knative Serving is `Ready`: 52 and 55 seconds after the command in the runs, so the
example can be installed right after it.
Knative starts one Pod to check a new revision and removes it. Once it is gone, the service has no Pod:

```
kubectl -n knative-demo get pods -l serving.knative.dev/service=hello
```

```
No resources found in knative-demo namespace.
```

Call it, with the time each request takes:

```
kubectl -n knative-demo exec deploy/client -- \
  curl -s -o /dev/null -w '%{http_code} %{time_total}\n' http://hello.knative-demo.svc.cluster.local/
```

| Request | Answer | Time |
|---|---|---|
| The first, with no Pod | 200 | 2.25 s. In four other runs, on three clusters: 1.26, 2.07, 2.83 and 4.05 s |
| The second | 200 | 0.006 s |
| The third | 200 | 0.013 s |

The first request waited for a Pod to start. Nothing was lost: Knative held the request and delivered it.

Then a burst: 200 requests that take two seconds each, 40 at a time.

```
kubectl -n knative-demo exec deploy/client -- sh -c \
  'for i in $(seq 1 40); do (for j in 1 2 3 4 5; do curl -s -o /dev/null http://hello.knative-demo.svc.cluster.local/delay/2; done) & done; wait'
kubectl -n knative-demo get pods -l serving.knative.dev/service=hello
```

In the run the service had 6 Pods right after the burst, and none 35 seconds after the last request.

## What to point out during the demo

* **Zero is the resting state.** A service nobody calls costs no CPU and no memory, and with Karpenter or EKS
  Auto Mode the nodes follow.
* **Scaling is about requests, not CPU.** The service asks for one Pod for every ten requests in flight. That
  target is one annotation.
* **The cold start is measured, not guessed.** One to four seconds here, with a small image. A bigger image or a new
  node makes it longer: measure yours.
* **The developer writes very little.** `kubectl -n knative-demo get ksvc hello -o yaml` is the image, the port
  and three annotations.

## Build a function of your own

Knative has a command line for functions, [`func`](https://knative.dev/docs/functions/), which creates a
function from a template, builds its image and deploys it as a Knative `Service`:

```
func create -l go hello-func && cd hello-func
func deploy --registry <your registry>
```

It needs a container registry to push to, such as Amazon ECR. This step was not run for this page.

## Clean up

```
eksdemo uninstall example-knative -c demo
eksdemo uninstall knative-serving -c demo
```

In the runs the uninstall returned after 76 seconds on a cluster with node groups and 86 on EKS Auto Mode, with
the namespace `knative-serving` gone and nothing left in the other two.

It took three versions to get there, and each one is a thing to know about deleting a namespace. The first
deleted the object and its namespace at once: more than five minutes, and an error. The second deleted the
namespace as soon as the operator had removed the object, with a Pod of Knative still ending: in the runs on EKS Auto
Mode the namespace then stayed in `Terminating` for four to nine minutes with nothing in it, because Kubernetes waits for a part of the
grace period of the Pod, ten minutes for the activator of Knative, before it looks again. The third waits for
the Pods to end and then deletes the namespace, which takes seconds.

## Good to know

* Kourier is a `ClusterIP` Service: nothing is exposed to the internet. The address of a service,
  `hello.knative-demo.svc.cluster.local`, resolves inside the cluster. From your machine, use
  `kubectl -n knative-serving port-forward service/kourier-internal 8080:80` and
  `curl -H 'Host: hello.knative-demo.svc.cluster.local' http://localhost:8080/`, which answered 200 in the run.
  The Service `kourier` is for addresses outside the cluster, and answered 404 to that name.
* `--window` is how long with no request before the Pods go away, 30 seconds if not given, and `--max-scale`
  the most Pods under load.
* The uninstall leaves the 12 custom resource definitions of Knative, as Helm does with the definitions of any
  chart. To remove them: `kubectl get crd -o name | grep knative.dev | xargs kubectl delete`.
* The uninstall goes in an order: the `KnativeServing` object, then what the operator created for it, then the
  Pods that are still ending, then the namespace, and the operator last. An operator removed first leaves the object and its namespace stuck in
  deletion.
* For functions as a managed service, see [AWS Lambda](https://docs.aws.amazon.com/lambda/latest/dg/welcome.html),
  and for containers that scale on events on Amazon EKS, the demo
  [Scale to zero on an SQS queue with KEDA](autoscaling-keda.md).
