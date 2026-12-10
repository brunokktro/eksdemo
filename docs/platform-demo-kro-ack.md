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
