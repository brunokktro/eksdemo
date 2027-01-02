# Platform demo: your own API with kro and ACK

Show how a platform team turns Kubernetes and AWS resources into one simple API. A developer asks for a `WebApp`
in ten lines of YAML and gets a Deployment, a Service and, when they ask for it, an Amazon S3 bucket.

* [kro](https://kro.run/) (Kube Resource Orchestrator) defines the new API and creates the resources behind it,
  in dependency order.
* [AWS Controllers for Kubernetes (ACK)](https://aws-controllers-k8s.github.io/community/) creates the AWS
  resources. Here it is the S3 controller.

![A developer applies a WebApp. kro reads the ResourceGraphDefinition and creates a Deployment, a Service and, when requested, an ACK Bucket. The ACK S3 controller turns the Bucket into an Amazon S3 bucket.](images/eksdemo-kro-ack.png)

*How the pieces fit. Source: [`architecture/eksdemo-kro-ack.drawio`](architecture/eksdemo-kro-ack.drawio).*

This is the second kind of demo `eksdemo` covers. The quick demos install one application with Helm and show it.
This one shows how a platform is assembled, so it takes three installs and a short story.

## Steps

1. Create a cluster, or reuse one.

```
eksdemo create cluster demo
```

2. Install kro and the ACK S3 controller. `eksdemo` creates the IAM role the controller uses to call Amazon S3.

```
eksdemo install kro -c demo
eksdemo install ack-s3-controller -c demo
```

3. Install the `WebApp` API. This applies one kro `ResourceGraphDefinition`. Add `--dry-run` to read it first.

```
eksdemo install example-kro-webapp -c demo
kubectl get resourcegraphdefinition
```

The state is `Active` when kro has registered the new `WebApp` kind.

4. Play the developer. Ask for a web app with no bucket:

```
cat <<EOF | kubectl apply -f -
apiVersion: kro.run/v1alpha1
kind: WebApp
metadata:
  name: hello
spec:
  replicas: 2
EOF
```

```
kubectl get webapp,deployment,service
kubectl port-forward service/hello 8080:80
```

Browse to `http://localhost:8080`. No S3 bucket was created, because nobody asked for one.

5. Ask for one that needs storage:

```
cat <<EOF | kubectl apply -f -
apiVersion: kro.run/v1alpha1
kind: WebApp
metadata:
  name: shop
spec:
  bucket:
    enabled: true
EOF
```

```
kubectl get buckets.s3.services.k8s.aws
aws s3api head-bucket --bucket shop-assets-<account-id>-<region>
```

The bucket name carries the account ID and Region because S3 bucket names are global.

6. Clean up. Delete the instances first, so that ACK deletes the bucket while its controller is still running.

```
kubectl delete webapp hello shop
eksdemo uninstall example-kro-webapp -c demo
eksdemo uninstall ack-s3-controller -c demo
eksdemo uninstall kro -c demo
```

## A second API: a queue that receives events

`WebApp` creates Kubernetes objects and, at most, one AWS resource. `eksdemo install example-kro-event-queue`
is the same idea with AWS resources that depend on each other: one `EventQueue` object becomes an Amazon SQS
queue, an Amazon EventBridge rule that sends the events of one source to it, and the policy of the queue that
lets that rule, and no other, write to it. kro reads the ARN of the queue from the status that ACK writes, and
gives it to the rule as its target.

```
eksdemo install kro -c demo
eksdemo install ack sqs-controller -c demo
eksdemo install ack eventbridge-controller -c demo
eksdemo install example-kro-event-queue -c demo
```

The example is refused while kro or one of the two controllers is missing, and names the commands that install
them. It looks for the controllers, not only for their APIs: Helm leaves the APIs of a chart in the cluster when
the chart is uninstalled, and on such a cluster the example would be installed with nothing to act on it. It installs the definition, waits until kro serves the new API, and creates an `EventQueue` named `demo`,
for the events whose source is `eksdemo.demo` (`--queue` gives it another name).

```
» kubectl get eventqueue demo -o jsonpath='{.status.queueURL}'
https://sqs.us-east-2.amazonaws.com/<account>/eksdemo-demo-demo-events

» aws events put-events --entries '[{"Source":"eksdemo.demo","DetailType":"test","Detail":"{\"hello\":\"world\"}"}]'
» aws sqs receive-message --queue-url <the URL above> --wait-time-seconds 20 --query 'Messages[].Body' --output text
{"version":"0","id":"f35d2389-...","detail-type":"test","source":"eksdemo.demo", ... ,"detail":{"hello":"world"}}
```

A second queue is one more object:

```yaml
apiVersion: kro.run/v1alpha1
kind: EventQueue
metadata:
  name: orders
spec:
  source: shop.orders
```

The run of 2027-01-02, on a cluster with EKS Auto Mode (us-east-2, Kubernetes 1.37, kro v0.10.0 and the two
controllers at v1.11.0):

| Check | Result |
|---|---|
| The three installs before the example | 107 to 114 seconds in three runs, with the three Deployments rolled out |
| `install example-kro-event-queue` | 9 to 11 seconds. The URL of the queue and the ARN of the rule were in the status of the object 11 and 12 seconds after the command |
| An event of the source of the object | In the queue 3 seconds after it was sent, with the rule two minutes old. Sent in the first seconds of the rule it was lost, in two runs. An event of another source never reached the queue |
| A second `EventQueue`, applied by hand | Its queue and its rule 3 and 4 seconds later |
| `kubectl delete eventqueue orders` | 7 and 8 seconds, and its queue and its rule were gone in AWS |
| `uninstall example-kro-event-queue` | 12 seconds: the object, a wait until the queue and the rule are deleted in AWS, the definition, and the API that kro made from it. No queue and no rule left |

Three things the runs showed:

* **An event sent in the first seconds is lost.** In two runs an event sent right after the install, once the
  object had its status, did not reach the queue. In one of them the same event, sent again, was in the queue
  23 seconds after the first one. In a third run, with the rule two minutes old, it took 3 seconds. A new rule
  takes a moment to start matching: wait half a minute after the install before the first event.
* **The order of the uninstall matters, and the command keeps it.** The object goes first, and the definition
  stays until kro and the controllers have deleted the queue and the rule. Uninstall the example before the
  controllers and kro.
* **kro leaves the API of a definition in the cluster** when the definition is deleted: its chart has
  `config.allowCRDDeletion` off. The uninstall of this example deletes the `EventQueue` API too, once no object
  of it is left. The uninstall of `example-kro-webapp` only deletes the definition, so with that default the
  `WebApp` API stays: `kubectl delete crd webapps.kro.run`.

The roles of the two controllers have `AmazonSQSFullAccess` and `AmazonEventBridgeFullAccess`, the policies
that the ACK project recommends: wide, for a demo account.

## What to point out during the demo

* The developer never sees a Deployment, a Service or an IAM detail. The contract is the `WebApp` schema: `image`,
  `replicas`, `port` and `bucket.enabled`, each with a default.
* The bucket is conditional. `includeWhen` in the definition keeps it out of the graph unless it is requested.
* Changing the platform is one edit. Add a resource to the `ResourceGraphDefinition` and every `WebApp` gets it.
* `kubectl get webapp` shows status that kro collects from the resources it created.

## Good to know

* **Order matters when you delete.** If you delete the cluster or the ACK controller while a `WebApp` with a bucket
  still exists, the S3 bucket stays in your account with nothing left to manage it. Delete the instances first.
* **Permissions are wide, on purpose, for a demo.** The kro chart runs with its default unrestricted access to the
  cluster, and the ACK S3 controller role has `AmazonS3FullAccess`. Scope both down before using this pattern
  outside a demo account.
* **The managed alternative.** Amazon EKS can run kro, ACK and Argo CD for you as
  [EKS Capabilities](https://docs.aws.amazon.com/eks/latest/userguide/capabilities.html), with nothing to install or
  upgrade in the cluster. This tutorial uses the open source installs so that you can show and change every piece.
  The `ResourceGraphDefinition` and the `WebApp` instances are the same in both.
