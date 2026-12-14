# Platform demo: your own API with Crossplane

Show how a platform team builds one simple API on top of Kubernetes and AWS resources with
[Crossplane](https://www.crossplane.io/). A developer asks for a `WebApp` in a few lines of YAML and gets a
Deployment, a Service and, when they ask for it, an Amazon S3 bucket.

It is the same API as in the [kro and ACK demo](platform-demo-kro-ack.md), built with another tool, so the two
can be shown side by side. And it comes in two styles:

* **Crossplane 2**, the default: a namespaced `WebApp`, with the Deployment, the Service and the bucket as
  namespaced resources next to it. No claim, and no extra provider for the Kubernetes resources.
* **Crossplane 1 style**, with `--api-style v1`: a namespaced claim in front of a cluster-scoped composite
  resource and a cluster-scoped bucket. Crossplane 2 keeps running APIs built this way, which is what an upgrade
  from Crossplane 1 relies on.

> **Not in a release yet:** the commands of this page are on `main` and come with the release after v0.22.0.
> Until then, [build this fork](https://github.com/brunokktro/eksdemo#build-this-fork) from `main`.

Everything below was run on 2026-12-13 on a real cluster (us-east-2, Kubernetes 1.35, Crossplane 2.5.0, AWS
providers 2.10.0). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Install Crossplane and the API](#install-crossplane-and-the-api)
2. [Play the developer](#play-the-developer)
3. [Change it, break it, delete it](#change-it-break-it-delete-it)
4. [The Crossplane 1 style](#the-crossplane-1-style)
5. [Clean up](#clean-up)
6. [What to point out during the demo](#what-to-point-out-during-the-demo)
7. [Good to know](#good-to-know)

## Install Crossplane and the API

1. Create a cluster, or reuse one.

```
eksdemo create cluster demo
```

2. Install Crossplane and the S3 provider. `eksdemo` creates the IAM role the provider uses to call Amazon S3.

```
eksdemo install crossplane-core -c demo
eksdemo install crossplane-s3-provider -c demo
kubectl get providers.pkg.crossplane.io
```

Both providers are `HEALTHY` after about a minute and a half:

```
NAME                          INSTALLED   HEALTHY   PACKAGE
provider-aws-s3               True        True      xpkg.crossplane.io/crossplane-contrib/provider-aws-s3:v2.10.0
upbound-provider-family-aws   True        True      xpkg.crossplane.io/crossplane-contrib/provider-family-aws:v2.10.0
```

3. Install the `WebApp` API. Add `--dry-run` to read what it applies first.

```
eksdemo install example-crossplane-webapp -c demo
kubectl get xrd,composition,functions.pkg.crossplane.io
```

It applies what a platform team would write:

| Object | What it is for |
|---|---|
| `CompositeResourceDefinition` `webapps.eksdemo.io` | The new API: kind `WebApp`, namespaced, with `image`, `replicas`, `port` and `bucket.enabled` |
| `Composition` `webapp.eksdemo.io` | What a `WebApp` becomes: a Deployment, a Service and, when asked for, a `Bucket` |
| Two `Function` packages | `function-go-templating` renders the resources from a template, `function-auto-ready` marks the result ready |
| A `ClusterRole` | Lets Crossplane manage Deployments and Services |

## Play the developer

Ask for a web app with no bucket, and for one that needs storage:

```
cat <<EOF | kubectl apply -f -
apiVersion: eksdemo.io/v1alpha1
kind: WebApp
metadata:
  name: site
spec: {}
---
apiVersion: eksdemo.io/v1alpha1
kind: WebApp
metadata:
  name: shop
spec:
  replicas: 3
  bucket:
    enabled: true
EOF
```

```
kubectl get webapps.eksdemo.io,deployments,services,buckets.s3.aws.m.upbound.io
```

In the run both were `READY` 10 seconds after the `apply`:

```
NAME   SYNCED   READY   RESPONSIVE   COMPOSITION         AGE
shop   True     True    True         webapp.eksdemo.io   8s
site   True     True    True         webapp.eksdemo.io   9s

deployment.apps/shop   3/3   3     3     11s
deployment.apps/site   2/2   2     2     11s
service/shop   ClusterIP   10.100.154.239   <none>   80/TCP   11s
service/site   ClusterIP   10.100.39.230    <none>   80/TCP   11s

NAME          SYNCED   READY   EXTERNAL-NAME                        AGE
shop-assets   True     True    shop-assets-<account>-us-east-2   13s
```

The bucket exists in Amazon S3, and only `shop` has one. The `WebApp` reports what was created:

```
$ kubectl get webapps.eksdemo.io shop -o jsonpath='{.status}'
{"availableReplicas":3,"bucketName":"shop-assets-<account>-us-east-2","clusterIP":"10.100.154.239", ...}
```

Open the page of one of them:

```
kubectl port-forward service/site 8080:80
```

## Change it, break it, delete it

Change the request, and the Deployment follows:

```
kubectl patch webapps.eksdemo.io shop --type merge -p '{"spec":{"replicas":1}}'
```

Delete something that Crossplane created. It is back one second later:

```
kubectl delete deployment site
kubectl get deployment site
```

Delete the instances. The Deployments, the Services and the S3 bucket go with them (the `delete` returned in 3
seconds, and the bucket was gone from Amazon S3 right after):

```
kubectl delete webapps.eksdemo.io --all
```

## The Crossplane 1 style

Install the example again with `--api-style v1`, after uninstalling the other style:

```
eksdemo uninstall example-crossplane-webapp -c demo
eksdemo install example-crossplane-webapp -c demo --api-style v1
```

The API is now in the group `legacy.eksdemo.io`. A developer creates a claim in their namespace:

```
kubectl create namespace team-a
cat <<EOF | kubectl apply -f -
apiVersion: legacy.eksdemo.io/v1alpha1
kind: WebApp
metadata:
  name: blog
  namespace: team-a
spec:
  bucket:
    enabled: true
EOF
```

```
kubectl get webapps.legacy.eksdemo.io -n team-a
kubectl get xwebapps.legacy.eksdemo.io
kubectl get deployments,services -n team-a
kubectl get buckets.s3.aws.upbound.io
```

The claim was `READY` 4 seconds after the `apply`. Behind it there is a cluster-scoped composite resource and a
cluster-scoped bucket, which is the difference to show:

```
NAME   SYNCED   READY   CONNECTION-SECRET   AGE          <- the claim, in the namespace team-a
blog   True     True                        4s

NAME         SYNCED   READY   RESPONSIVE   COMPOSITION                 AGE   <- the composite resource, cluster-scoped
blog-9hbkc   True     True    True         xwebapp.legacy.eksdemo.io   5s

NAME                SYNCED   READY   EXTERNAL-NAME                               AGE   <- the bucket, cluster-scoped
blog-9hbkc-assets   True     True    blog-team-a-assets-<account>-us-east-2   10s
```

Delete the claim and everything behind it goes away:

```
kubectl delete webapps.legacy.eksdemo.io blog -n team-a
kubectl delete namespace team-a
```

## Clean up

Delete the instances first, so that the provider deletes the bucket while it is still running. Then uninstall
in the reverse order:

```
eksdemo uninstall example-crossplane-webapp -c demo
eksdemo uninstall crossplane-s3-provider -c demo --delete-dependencies
eksdemo uninstall crossplane-core -c demo
eksdemo delete cluster demo
```

## What to point out during the demo

* **The developer never sees AWS.** They write `bucket.enabled: true`. The bucket name, the Region and the
  credentials are decisions of the platform team, kept in the Composition.
* **One object reports the whole thing.** `kubectl get webapps.eksdemo.io` says whether the Deployment, the
  Service and the bucket are ready, and the status carries the bucket name.
* **It is reconciled.** A deleted Deployment comes back, and a changed `replicas` is applied. This is the
  difference to a template that runs once.
* **Crossplane 2 composes any Kubernetes resource.** The Deployment and the Service are plain resources in the
  namespace of the `WebApp`. Crossplane 1 needed a provider for them.
* **Compared with kro and ACK.** Same API, same result. kro writes the resources with CEL expressions in one
  object, Crossplane with a pipeline of functions, and it has its own AWS providers where kro uses ACK.

## Good to know

* The two styles are not installed together by `eksdemo`: uninstall one before installing the other.
* `eksdemo install crossplane-core` creates two provider configurations with the same job. `ProviderConfig`
  serves the cluster-scoped managed resources (Crossplane 1 style), `ClusterProviderConfig` serves the namespaced
  ones (Crossplane 2). Both use the IAM role of the provider.
* The AWS provider packages come from `xpkg.crossplane.io/crossplane-contrib`, version 2.10.0.
* `eksdemo uninstall crossplane-core` leaves the Pod of the AWS provider family and the Crossplane custom
  resource definitions in the cluster. They go away with the cluster.
* Crossplane 1 itself is not part of this demo. `eksdemo install crossplane-core --use-previous` still installs
  1.16.0, from 2024, which was not run with these providers.
