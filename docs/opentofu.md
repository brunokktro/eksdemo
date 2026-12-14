# OpenTofu from Git, applied by the cluster

Show infrastructure as code that nobody runs by hand. An [OpenTofu](https://opentofu.org/) module lives in a Git
repository, and a controller in the cluster plans it, applies it, keeps the result as it was written, and
destroys it when the request is deleted.

* [Flux](https://fluxcd.io/) fetches the module from Git.
* [tofu-controller](https://flux-iac.github.io/tofu-controller/) runs `tofu plan` and `tofu apply` in a Pod, with
  an IAM role of its own, and keeps the state in a Secret of the cluster.
* The module of the example creates one Amazon S3 bucket. It is in this repository:
  [`examples/opentofu/bucket/main.tofu`](https://github.com/brunokktro/eksdemo/blob/main/examples/opentofu/bucket/main.tofu).

> **Not in a release yet:** the commands of this page are on `main` and come with the release after v0.22.0.
> Until then, [build this fork](https://github.com/brunokktro/eksdemo#build-this-fork) from `main`.

Everything below was run on 2026-12-13 on a real cluster (us-east-2, Kubernetes 1.35, Flux v2.10.0,
tofu-controller v0.17.0, OpenTofu v1.12.1). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Install](#install)
2. [Apply the module](#apply-the-module)
3. [Drift](#drift)
4. [Approve a plan by hand](#approve-a-plan-by-hand)
5. [Clean up](#clean-up)
6. [What to point out during the demo](#what-to-point-out-during-the-demo)
7. [Good to know](#good-to-know)

## Install

1. Create a cluster, or reuse one.

```
eksdemo create cluster demo
```

2. Install Flux and tofu-controller. `eksdemo` creates the IAM role of the Pods that run OpenTofu.

```
eksdemo install flux-controllers -c demo
eksdemo install flux-tofu-controller -c demo
```

## Apply the module

```
eksdemo install example-opentofu -c demo
```

This creates two objects. Add `--dry-run` to read them first.

| Object | What it is for |
|---|---|
| `GitRepository` `example-opentofu` | Where the module is: this repository, branch `main` |
| `Terraform` `example-opentofu` | The request: plan and apply `./examples/opentofu/bucket` with these variables, and write the outputs to a Secret |

```
kubectl -n flux-system get gitrepository,terraform
```

In the run the bucket existed 36 seconds after the install:

```
NAME               URL                                     AGE   READY   STATUS
example-opentofu   https://github.com/brunokktro/eksdemo   32s   True    stored artifact for revision 'main@sha1:cecfba66...'

NAME               READY   STATUS                                     AGE
example-opentofu   True    Outputs written: main@sha1:cecfba66...     32s
```

The outputs of the module are in a Secret, and the state in another one:

```
$ kubectl -n flux-system get secret example-opentofu-outputs -o jsonpath='{.data.bucket_arn}' | base64 -d
arn:aws:s3:::eksdemo-tofu-<account>-us-east-2-demo

$ kubectl -n flux-system get secrets | grep tfstate
tfstate-default-example-opentofu
```

And the bucket is in Amazon S3, with the tags that the module gives it:

```
$ aws s3api get-bucket-tagging --bucket eksdemo-tofu-<account>-<region>-demo
eksdemo.io/example=opentofu   eksdemo.io/cluster=demo
```

## Drift

Change the bucket behind the back of the module, for example by removing its tags:

```
aws s3api delete-bucket-tagging --bucket eksdemo-tofu-<account>-<region>-demo
```

The controller plans again every minute, sees the difference and applies the module. In the run the tags were
back 45 seconds later.

## Approve a plan by hand

With `--manual-approval` the controller stops after the plan:

```
eksdemo uninstall example-opentofu -c demo
eksdemo install example-opentofu -c demo --manual-approval
kubectl -n flux-system get terraform
```

```
NAME               READY     STATUS                                                                        AGE
example-opentofu   Unknown   Plan generated: set approvePlan: "plan-main-cecfba6625" to approve this plan.   25s
```

No bucket is created while the plan waits. Approve it by writing its name into the request:

```
kubectl -n flux-system patch terraform example-opentofu --type merge -p '{"spec":{"approvePlan":"plan-main-cecfba6625"}}'
```

In the run the bucket existed 27 seconds after the approval.

## Clean up

```
eksdemo uninstall example-opentofu -c demo
```

The uninstall deletes the request first and waits for the controller to run the destroy, about half a minute.
Only then it removes the Git source and the state. Then uninstall the rest:

```
eksdemo uninstall flux-tofu-controller -c demo --delete-dependencies
eksdemo uninstall flux-controllers -c demo
eksdemo delete cluster demo
```

## What to point out during the demo

* **Nobody ran `tofu apply`.** The request is a Kubernetes object, the plan and the apply run in a Pod, and
  the history is in Git.
* **It is OpenTofu.** The module file ends in `.tofu`, which only OpenTofu reads, and the image of the runner
  has the `tofu` binary and no `terraform` binary.
* **Drift is corrected.** A change made by hand in the console is undone at the next plan.
* **A plan can wait for a person.** With `--manual-approval`, nothing is created until someone approves the
  plan by name.
* **Least privilege.** The Pods that run OpenTofu have an IAM role that only allows S3 buckets whose name
  starts with `eksdemo-tofu-`.

## Good to know

* A module of your own: `--git-url`, `--git-branch` and `--module-path` point the example to it. The IAM role
  of the runner only covers the bucket of the example, so a module that creates anything else needs a role with
  more permissions.
* The repository must be public, or the `GitRepository` needs a Secret with credentials, which the example
  does not create.
* The module receives three variables: `bucket_name`, `region` and `cluster`.
* The object that tofu-controller reconciles is of kind `Terraform`, a name it keeps from before OpenTofu
  existed.
* After `eksdemo uninstall flux-tofu-controller`, a Secret named `terraform-runner.tls-...` stays in the
  `flux-system` namespace. It goes away with the namespace or the cluster.
