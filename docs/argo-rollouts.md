# Canary release with Argo Rollouts

Show a new version that takes over one step at a time instead of all at once.
[Argo Rollouts](https://argoproj.github.io/rollouts/) replaces the Deployment with a `Rollout`: the same Pod
template, plus a list of steps. The example moves 25% of the Pods to the new version, waits, moves 50%, waits,
and then finishes.

* `eksdemo install argo-rollouts` installs the controller, with one replica.
* `eksdemo install example-rollout` creates a `Rollout` of [podinfo](https://github.com/stefanprodan/podinfo)
  6.16.0 with 4 Pods, a Service `demo` in front of them, and the steps `25%, pause 30s, 50%, pause 30s`.

Everything below was run on 2026-12-14 on a real cluster (us-east-2, Kubernetes 1.35, Argo Rollouts chart
2.44.1, v1.11.0). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install argo-rollouts -c demo
eksdemo install example-rollout -c demo
kubectl -n rollout get rollout demo
```

To see which version answers, open a Pod that calls the Service in a loop, in a second terminal:

```
kubectl -n rollout run probe --rm -it --image=public.ecr.aws/docker/library/busybox:stable -- \
  sh -c 'while true; do wget -q -O- http://demo/version; echo; sleep 1; done'
```

Then release the new version by changing the image:

```
kubectl -n rollout patch rollout demo --type json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"ghcr.io/stefanprodan/podinfo:6.17.0"}]'
```

What the run measured, with 40 requests to the Service at each moment:

| After | Pods (old + new) | Step | Answers of 40 (old / new) |
|---|---|---|---|
| 0 s | 4 + 0 | | 40 / 0 |
| 25 s | 3 + 1 | 25%, pause | 25 / 15 |
| 44 s | 2 + 2 | 50%, pause | 17 / 23 |
| 72 s | 0 + 4 | done | 0 / 40 |

The [kubectl plugin](https://argoproj.github.io/argo-rollouts/installation/#kubectl-plugin-installation) shows
the same steps live, if you have it: `kubectl argo rollouts get rollout demo -n rollout --watch`.

## What to point out during the demo

* **Two versions answer at the same time.** For about a minute both are in production, and only part of the
  users get the new one.
* **The steps are data.** They are in the `Rollout`, next to the Pod template, and are reviewed like the rest
  of the manifest.
* **Stop or go back.** `kubectl -n rollout patch rollout demo --type merge -p '{"spec":{"paused":true}}'` holds
  the release where it is, and `kubectl argo rollouts abort demo -n rollout` returns every Pod to the old
  version.

## Clean up

```
eksdemo uninstall example-rollout -c demo
eksdemo uninstall argo-rollouts -c demo
```

In the run no Pod and no custom resource definition of Argo Rollouts were left.

## Good to know

* Without a service mesh or an ingress controller that splits traffic, the share of the requests follows the
  share of the Pods, so 25% means one Pod of four. With traffic splitting, Argo Rollouts can send 5% of the
  requests to one Pod.
* `--replicas` and `--pause` change the example, for example `--pause 2m` to have time to talk at each step.
