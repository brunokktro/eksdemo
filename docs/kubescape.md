# Security posture with Kubescape

Show what a security scanner says about a workload written in a hurry, fix it, and show the score change: 27
failed controls, then 11, and the list of what made the difference.

[Kubescape](https://kubescape.io/) checks the objects of a cluster against published hardening guides, such as
the NSA and CISA Kubernetes Hardening Guidance, MITRE ATT&CK and the CIS Benchmarks. Each rule is a control with an
id, and the result is kept in the cluster as objects that `kubectl` reads.

* `eksdemo install kubescape` installs the operator of Kubescape with the configuration scan only: no agent on
  the nodes, no volume, and nothing sent outside the cluster.
* The workload to scan is two files of this repository:
  [`risky.yaml`](https://github.com/brunokktro/eksdemo/blob/main/examples/kubescape/risky.yaml), a Deployment as
  a first draft often is, and
  [`hardened.yaml`](https://github.com/brunokktro/eksdemo/blob/main/examples/kubescape/hardened.yaml), the same
  Deployment after the findings were dealt with.

Everything below was run on 2026-12-24 on real clusters (us-east-2, Kubernetes 1.37, Kubescape 1.43.0). The
numbers are from a cluster with managed node groups. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install kubescape -c demo
kubectl -n kubescape get pods
```

In the run the three Pods of Kubescape were ready 53 seconds after the command.

Create the risky workload and ask for a scan. Kubescape scans on a schedule, once a day, and a Job made from
that schedule runs one right away:

```
kubectl apply -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/kubescape/risky.yaml
kubectl -n kubescape create job --from=cronjob/kubescape-scheduler scan-1
```

The result of the Deployment, 30 seconds later in the run:

```
kubectl -n scan-me get workloadconfigurationscansummaries deployment-web -o jsonpath='{.spec.severities}'
```

```
{"critical":0,"high":11,"low":6,"medium":10,"unknown":0}
```

27 of the 64 controls that apply to it failed. Their ids:

```
kubectl -n scan-me get workloadconfigurationscansummaries deployment-web -o json \
  | jq -r '.spec.controls | to_entries[] | select(.value.status.status=="failed") | .key'
```

Now apply the hardened version of the same Deployment and scan again:

```
kubectl apply -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/kubescape/hardened.yaml
kubectl -n kubescape create job --from=cronjob/kubescape-scheduler scan-2
kubectl -n scan-me get workloadconfigurationscansummaries deployment-web -o jsonpath='{.spec.severities}'
```

The new result was there 39 seconds after the scan was asked for:

| | Failed controls | High | Medium | Low |
|---|---|---|---|---|
| `risky.yaml` | 27 of 64 | 11 | 10 | 6 |
| `hardened.yaml` | 11 of 64 | 3 | 5 | 3 |

The 16 controls that stopped failing, with the names Kubescape gives them, and the part of `hardened.yaml` that
each one is about:

| Control | Name | In `hardened.yaml` |
|---|---|---|
| C-0057 | Privileged container | `privileged: false` |
| C-0041 | HostNetwork access | no `hostNetwork` |
| C-0016 | Allow privilege escalation | `allowPrivilegeEscalation: false` |
| C-0017 | Immutable container filesystem | `readOnlyRootFilesystem: true` |
| C-0055 | Linux hardening | `capabilities.drop: ["ALL"]` and a seccomp profile |
| C-0210 | Ensure that the seccomp profile is set to docker/default in your pod definitions | `seccompProfile.type: RuntimeDefault` |
| C-0034, C-0190, C-0261 | Automatic mapping of service account, service account tokens only mounted where necessary, ServiceAccount token mounted | `automountServiceAccountToken: false` |
| C-0004, C-0009, C-0050, C-0268, C-0269, C-0270, C-0271 | Requests and limits for CPU and memory | `resources.requests` and `resources.limits` |

The 11 that still fail are work that a manifest of one Deployment does not do, and a good list to talk about:
readiness and liveness probes (C-0018, C-0056), a network policy for the namespace (C-0030, C-0260), labels
(C-0076, C-0077), a signed image (C-0236, C-0237), external secret storage (C-0234), and two about the security
context of the Pod (C-0013, C-0211).

The whole namespace, in one object for each namespace of the cluster:

```
kubectl get configurationscansummaries scan-me -o jsonpath='{.spec.severities}'
```

It went from `{"critical":0,"high":12,"low":6,"medium":11,"unknown":0}` to
`{"critical":0,"high":4,"low":3,"medium":6,"unknown":0}`.

## What to point out during the demo

* **The findings are objects.** There is no report to export and no console to open: `kubectl get` reads the
  result, per workload and per namespace, so a pipeline or a dashboard can read it too.
* **A finding is a control with an id.** C-0057 means the same in every cluster and is documented in the
  [control library](https://hub.armosec.io/docs/controls), with the reason and the fix.
* **The fix is verified, not assumed.** The same scan that found the problem says it is gone.
* **It scans the whole cluster.** `kubectl get configurationscansummaries` has one line for each namespace,
  including the ones of the system. Start with your own.

## Clean up

```
kubectl delete -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/kubescape/risky.yaml
eksdemo uninstall kubescape -c demo
```

In the run nothing was left in the namespace `kubescape` 48 seconds later.

## Good to know

* A scan covers the whole cluster, so how long it takes depends on the cluster. On the cluster with node groups,
  with little else on it, the two results showed 30 and 39 seconds after the Job. On the EKS Auto Mode cluster of
  the same run, which had 49 namespaces after twenty other demos, the same two scans gave the same numbers after
  4 minutes and 17 seconds and after 12 minutes. On a busy cluster, ask for the scan before you start talking.
* A change to a workload does not show until the next scan. In the first runs of this demo, with the continuous
  scan of the chart turned on, a changed Deployment had no new result two and a half minutes later, so `eksdemo`
  leaves it off and the demo asks for a scan with a Job.
* This install does the configuration scan only. The chart of Kubescape also scans images for vulnerabilities
  and watches the containers at run time with an agent on every node. To try them, set the capabilities of the
  chart, for instance `--set capabilities.vulnerabilityScan=enable`.
* The results are in memory, in the storage component of Kubescape. They are gone when its Pod restarts, and
  the next scan writes them again.
* The chart keeps a Secret, `storage-tls-ca`, when it is uninstalled. `eksdemo uninstall kubescape` deletes it,
  so that the namespace is left empty.
* The uninstall leaves the 11 custom resource definitions of Kubescape. To remove them:
  `kubectl get crd -o name | grep kubescape.io | xargs kubectl delete`.
* A scanner in the cluster reports. To stop a risky workload from being created, see
  [Policy guardrails](policy-guardrails.md) and [Policy guardrails with OPA Gatekeeper](opa-gatekeeper.md). For
  findings across accounts, see
  [AWS Security Hub](https://docs.aws.amazon.com/securityhub/latest/userguide/what-is-securityhub.html) and
  [Amazon Inspector](https://docs.aws.amazon.com/inspector/latest/user/scanning-ecr.html) for the images in
  Amazon ECR.
