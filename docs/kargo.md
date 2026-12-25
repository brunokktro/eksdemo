# Promote the same version from stage to stage with Kargo

Show a release moving through dev, staging and production: dev takes a new version by itself, the other two wait
for a person, and a version that was not in staging cannot go to production.

[Kargo](https://kargo.io/) sits next to Argo CD. Argo CD makes a cluster match what an Application says. Kargo
decides **which version** each Application gets, and in which order: it watches a registry, calls each new version
a piece of *Freight*, and promotes that Freight from one *Stage* to the next.

* `eksdemo install kargo` installs Kargo with its API and UI as a `ClusterIP` Service, reached with
  `kubectl port-forward`, and the admin account with the password you give.
* `eksdemo install example-kargo` creates the project `kargo-demo`: a Warehouse that watches the image of
  [podinfo](https://github.com/stefanprodan/podinfo), three Stages (`dev`, `staging`, `prod`), and one Argo CD
  Application with podinfo for each stage, in the namespaces `kargo-demo-dev`, `kargo-demo-staging` and
  `kargo-demo-prod`.

A promotion of this example changes the Application in the cluster. It writes to no Git repository, so the
example needs no credential. Kargo documents this as the simple way to start, and a promotion that commits to Git
as the one for real use.

Everything below was run on 2026-12-25 on real clusters (us-east-2, Kubernetes 1.37, Kargo 1.12.10, Argo CD and
cert-manager from the catalog), one with managed node groups and one with EKS Auto Mode. The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

Kargo needs cert-manager, for the certificates of its webhooks, and the example needs Argo CD:

```
eksdemo create cluster demo
eksdemo install cert-manager -c demo
eksdemo install argo-cd -c demo -P <password>
eksdemo install kargo -c demo -P <password>
eksdemo install example-kargo -c demo
```

In the runs cert-manager and Argo CD took 200 to 233 seconds together, and the install of Kargo returned in 50 to
83 seconds with its four Pods running.

Look at what the example created:

```
kubectl -n kargo-demo get warehouse,freight,stages,promotions
```

In the runs the Warehouse had found the newest version of podinfo, 7.1.0, 15 to 19 seconds after the install, and
`dev` was running it 23 to 33 seconds after the install, with nobody asking: `dev` is the one Stage with automatic
promotion. `staging` and `prod` had no Pod:

```
dev       3cb1cb00e50f8cd3933383b5759701714b99cac1   Healthy   True    Freight has been verified      24s
prod      0/1 Fulfilled                                        False   Stage has no current Freight   24s
staging   0/1 Fulfilled                                        False   Stage has no current Freight   24s
```

```
kubectl get deploy -n kargo-demo-dev
kubectl get deploy -n kargo-demo-staging
kubectl get deploy -n kargo-demo-prod
```

## Promote

Open the API and the UI of Kargo, and log in as admin with the password of the install:

```
kubectl -n kargo port-forward service/kargo-api 8443:80
```

and <http://localhost:8443>. The project `kargo-demo` shows the image that is watched, the Warehouse, the Freight
at the top and the three Stages in a row. This is the page at the end of this tutorial, with the same version in
the three of them:

![The UI of Kargo 1.12.10 with the project kargo-demo: the Freight 7.1.0 at the top and, in a row, the image of podinfo, the Warehouse and the Stages dev, staging and prod, each one Ready and Healthy with podinfo 7.1.0 and the time of its last promotion.](images/eksdemo-kargo.png)

*The project after the two promotions of this tutorial, in the run on EKS Auto Mode.*

The same from a terminal, with the API of Kargo. Log in and keep the token:

```
TOKEN=$(curl -s -X POST -H "Authorization: Bearer <password>" http://localhost:8443/v1beta1/login | jq -r .idToken)
FREIGHT=$(kubectl -n kargo-demo get freight -o jsonpath='{.items[0].metadata.name}')
```

**Try to skip a stage.** Ask for the version in production, when it was only in dev:

```
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d "{\"freight\":\"$FREIGHT\"}" http://localhost:8443/v1beta1/projects/kargo-demo/stages/prod/promotions
```

```
{"error":"Freight \"3cb1cb00e50f8cd3933383b5759701714b99cac1\" is not available to Stage \"prod\""}
```

Kargo refused, with HTTP 400, and `prod` stayed empty. A Stage takes only what the Stage before it has verified.

**Promote to staging, then to production:**

```
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d "{\"freight\":\"$FREIGHT\"}" http://localhost:8443/v1beta1/projects/kargo-demo/stages/staging/promotions
kubectl get deploy -n kargo-demo-staging
```

In the runs podinfo 7.1.0 was ready in `staging` 9 and 8 seconds after the call, and `prod` was still empty. The
same call with `prod` in the address, now accepted, had it ready in production 4 and 9 seconds later:

```
kubectl -n kargo-demo get stages,promotions
```

```
dev       3cb1cb00e50f8cd3933383b5759701714b99cac1   Healthy   True   Freight has been verified
prod      3cb1cb00e50f8cd3933383b5759701714b99cac1   Healthy   True   Freight has been verified
staging   3cb1cb00e50f8cd3933383b5759701714b99cac1   Healthy   True   Freight has been verified
```

Ask production what it runs, from inside the cluster. The answer has the name of the Pod and `"version":"7.1.0"`:

```
kubectl -n kargo-demo-prod run probe --rm -i --restart=Never --image=public.ecr.aws/docker/library/busybox:stable \
  -- wget -q -O- http://podinfo-prod:9898/
```

## Who can promote

A Promotion is an object, so `kubectl create` can make one. On the test clusters Kargo refused it from the
identity that created the cluster:

```
admission webhook "promotion.kargo.akuity.io" denied the request: ... subject
"arn:aws:sts::123456789012:assumed-role/admin/..." is not permitted to create Promotions for Stage "staging"
```

Kargo asks Kubernetes whether the caller may **promote** to that Stage, a permission of its own, apart from the
right to create objects. The admin account of Kargo, used by the UI and by the calls above, has it. That is the
point to make in a demo: who writes manifests and who releases to production can be different people.

## What it leaves out

* One version only. The Warehouse watches a public image, so a new version shows up when podinfo publishes one.
* No verification between stages: a Stage is `Healthy` when its Application is. Kargo can run an analysis, as
  [the canary that rolls itself back](argo-rollouts.md#let-the-metric-decide) does, before a version is offered to the next Stage.
* No Git. The promotion changes the Application in the cluster, and the next sync of a real GitOps setup would
  put it back.
* No TLS and no single sign-on on the API: it is a `ClusterIP` Service behind `kubectl port-forward`.

## Clean up

In this order, the example first, so that Kargo removes its project:

```
eksdemo uninstall example-kargo -c demo
eksdemo uninstall kargo -c demo
eksdemo uninstall argo-cd -c demo
eksdemo uninstall cert-manager -c demo --delete-dependencies
```

In the runs the four uninstalls took 102 to 114 seconds and left no object in the namespaces `kargo`, `argocd`,
`cert-manager` and `kargo-demo-*`, no webhook configuration and no cluster role. The custom resource definitions
stay, as Helm leaves them.

Two things the uninstall does that the chart does not, both seen in the first run of this demo:

* Kargo puts a finalizer on the service account of its controller, and the component that takes it away is
  removed by the same uninstall. The service account stayed in deletion for ever. `eksdemo` releases it.
* cert-manager keeps the Secret of a Certificate that is deleted, and the two Secrets it writes for itself.
  `eksdemo` deletes them, and the ClusterIssuer that its install of cert-manager creates.
