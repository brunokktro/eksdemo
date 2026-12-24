# Canary release with Argo Rollouts

Show a new version that takes over one step at a time instead of all at once.
[Argo Rollouts](https://argoproj.github.io/rollouts/) replaces the Deployment with a `Rollout`: the same Pod
template, plus a list of steps. The example moves 25% of the Pods to the new version, waits, moves 50%, waits,
and then finishes.

* `eksdemo install argo-rollouts` installs the controller, with one replica.
* `eksdemo install example-rollout` creates a `Rollout` of [podinfo](https://github.com/stefanprodan/podinfo)
  7.0.0 with 4 Pods, a Service `demo` in front of them, and the steps `25%, pause 30s, 50%, pause 30s`.
* `eksdemo install example-rollout --analysis` replaces the first pause with a question to Prometheus: is the
  new version answering well? A good version is promoted and a bad one is rolled back, with nobody watching.
  See [Let the metric decide](#let-the-metric-decide).

Everything below was run on a real cluster in us-east-2 with Argo Rollouts v1.11.0: the canary by time on
2026-12-14 (Kubernetes 1.35, podinfo 6.16.0 to 6.17.0) and again on 2026-12-24 (Kubernetes 1.37, podinfo 7.0.0
to 7.1.0), the canary with analysis on 2026-12-24. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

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
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"ghcr.io/stefanprodan/podinfo:7.1.0"}]'
```

What the run of 2026-12-14 measured, with 40 requests to the Service at each moment. On 2026-12-24, with
podinfo 7.0.0 to 7.1.0, the steps came at 12, 38 and 71 seconds:

| After | Pods (old + new) | Step | Answers of 40 (old / new) |
|---|---|---|---|
| 0 s | 4 + 0 | | 40 / 0 |
| 25 s | 3 + 1 | 25%, pause | 25 / 15 |
| 44 s | 2 + 2 | 50%, pause | 17 / 23 |
| 72 s | 0 + 4 | done | 0 / 40 |

The [kubectl plugin](https://argoproj.github.io/argo-rollouts/installation/#kubectl-plugin-installation) shows
the same steps live, if you have it: `kubectl argo rollouts get rollout demo -n rollout --watch`.

## Let the metric decide

A pause gives a person time to look. An analysis looks by itself. With `--analysis` the example has, next to the
`Rollout`:

* an `AnalysisTemplate` that asks Prometheus for the share of the answers of the new version that are a 2xx,
  three times, 20 seconds apart, after a first wait of 45 seconds for the samples. Every answer must be 95% or
  more.
* a `PodMonitor`, so that Prometheus scrapes the Pods and keeps the hash of their Pod template as a label. That
  label is how the query tells the new version from the old one.
* a small Deployment `load` that calls the Service all the time, because a success rate needs requests.

It needs a Prometheus Operator in the cluster, and says so when there is none:

```
eksdemo install kube-prometheus-stack -c demo -P <grafana-password>
eksdemo install argo-rollouts -c demo
eksdemo install example-rollout -c demo --analysis
```

If the example is already installed with no analysis, uninstall it first. Wait about a minute for the first
samples, then release a good version, the same change of image as above:

```
kubectl -n rollout patch rollout demo --type json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"ghcr.io/stefanprodan/podinfo:7.1.0"}]'
kubectl -n rollout get analysisrun
```

| After | Pods (old + new) | What happened |
|---|---|---|
| 7 s | 4 + 1 | the first Pod of the new version starts, the analysis runs |
| 19 s | 3 + 1 | 25% |
| 93 s | 3 + 2 | the analysis ended `Successful` with the values 1, 1, 1 and the release went on |
| 105 s | 2 + 2 | 50%, pause |
| 129 s | 0 + 4 | done, `Healthy` |

Now release a bad version. podinfo has a switch that makes one answer in three an error, so the "new version"
is the same image with that switch on:

```
kubectl -n rollout patch rollout demo --type json \
  -p '[{"op":"add","path":"/spec/template/spec/containers/0/env","value":[{"name":"PODINFO_RANDOM_ERROR","value":"true"}]}]'
```

| After | Pods (good + bad) | What happened |
|---|---|---|
| 6 s | 4 + 1 | the first Pod of the bad version starts, the analysis runs |
| 18 s | 3 + 1 | 25% of the Pods answer with errors |
| 55 s | 4 + 0 | the first answer of Prometheus was 0.77, below 0.95: the analysis ended `Failed`, the release was aborted and the bad Pod removed |

```
kubectl -n rollout get rollout demo -o jsonpath='{.status.message}'
```

```
RolloutAborted: Rollout aborted update to revision 3: Step-based analysis phase error/failed: Metric
"success-rate" assessed Failed due to failed (1) > failureLimit (0)
```

The `Rollout` stays `Degraded`, with the four Pods of the good version serving, until somebody changes it
again: the bad release was stopped, and the reason is written in the object. Both releases were run twice and
ended the same way.

## What to point out during the demo

* **Two versions answer at the same time.** For about a minute both are in production, and only part of the
  users get the new one.
* **The gate is a query.** With `--analysis`, what decides is a number that the team already has in Prometheus,
  and the threshold is in Git next to the steps. The same template can ask Amazon CloudWatch or Amazon Managed
  Service for Prometheus.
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
* With `--analysis`, the 25% that got the bad version for about 50 seconds did get errors. An analysis limits
  the damage of a bad release to the first step, it does not remove it. Traffic splitting, with a service mesh
  or an ingress controller, makes that first step as small as 1% of the requests.
* `--prometheus` is the address the analysis reads, `http://prometheus-operated.monitoring.svc:9090` if not
  given, which is the Prometheus of `eksdemo install kube-prometheus-stack`. The `PodMonitor` carries the label
  `release: kube-prometheus-stack`, which that Prometheus asks for.
* The analysis fails when the query returns nothing, so a release is not promoted on no data.
