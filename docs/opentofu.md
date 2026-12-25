# OpenTofu from Git, applied by the cluster

Show infrastructure as code that nobody runs by hand. An [OpenTofu](https://opentofu.org/) module lives in a Git
repository, and a controller in the cluster plans it, applies it, keeps the result as it was written, and
destroys it when the request is deleted.

* [Flux](https://fluxcd.io/) fetches the module from Git.
* [tofu-controller](https://flux-iac.github.io/tofu-controller/) runs `tofu plan` and `tofu apply` in a Pod, with
  an IAM role of its own, and keeps the state in a Secret of the cluster.
* The module of the example is a small serverless application: an HTTP API in Amazon API Gateway, an AWS Lambda
  function in Python, and an Amazon DynamoDB table. Each call saves a message in the table and answers with it
  and with the number of items the table has. The module is in this repository:
  [`examples/opentofu/serverless/`](https://github.com/brunokktro/eksdemo/tree/main/examples/opentofu/serverless).

Everything below was run on 2026-12-14 on a real cluster (us-east-2, Kubernetes 1.35, Flux v2.10.0,
tofu-controller v0.17.0). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Install](#install)
2. [Apply the module](#apply-the-module)
3. [Call the API](#call-the-api)
4. [Drift](#drift)
5. [Approve a plan by hand](#approve-a-plan-by-hand)
6. [Clean up](#clean-up)
7. [What to point out during the demo](#what-to-point-out-during-the-demo)
8. [Good to know](#good-to-know)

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
| `GitRepository` `example-opentofu` | Where the module is: this repository, branch `main`, only the directory of the module |
| `Terraform` `example-opentofu` | The request: plan and apply `./examples/opentofu/serverless` with these variables, and write the outputs to a Secret |

```
kubectl -n flux-system get gitrepository,terraform
```

In the run the request was Ready 55 seconds after the install, with the table, the function, its role, its log
group and the API in the account:

```
NAME               READY   STATUS                                                        AGE
example-opentofu   True    Outputs written: main@sha1:7f8f08b2ca48869ca6d71faadc3bf022ba169eea   55s
```

## Call the API

The address of the API is one of the outputs, in a Secret:

```
URL=$(kubectl -n flux-system get secret example-opentofu-outputs -o jsonpath='{.data.api_url}' | base64 -d)
curl "$URL/?message=hello"
```

```
{"saved": {"id": "75fdfee8-...", "message": "hello", "created": 1797272698, "expires": 1797359098},
 "items_in_table": 1, "answered_by": "AWS Lambda, created by OpenTofu"}
```

Call it again with other messages and `items_in_table` grows. In the run, four calls left four items in the
table, which the DynamoDB console shows as well.

## Drift

Change the function behind the back of the module, for example its memory:

```
aws lambda update-function-configuration --function-name eksdemo-tofu-demo --memory-size 512
```

The controller plans again every minute, sees the difference and applies the module. In the run the memory was
back to 128 MB 91 seconds later.

## Approve a plan by hand

With `--manual-approval` the controller stops after the plan:

```
eksdemo uninstall example-opentofu -c demo
eksdemo install example-opentofu -c demo --manual-approval
kubectl -n flux-system get terraform
```

```
NAME               READY     STATUS                                                                         AGE
example-opentofu   Unknown   Plan generated: set approvePlan: "plan-main-7f8f08b2ca" to approve this plan.   25s
```

Nothing is created in AWS while the plan waits. Approve it by writing its name into the request:

```
kubectl -n flux-system patch terraform example-opentofu --type merge -p '{"spec":{"approvePlan":"plan-main-7f8f08b2ca"}}'
```

In the run the application was created and answered 41 seconds after the approval.

## Clean up

```
eksdemo uninstall example-opentofu -c demo
```

The uninstall deletes the request first and waits for the controller to run the destroy. Only then it removes
the Git source and the state. In the run it took 46 seconds, and the table, the function, its role, its log
group and the API were gone. Then uninstall the rest:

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
* **A real application.** Three managed services wired together, and `curl` proves that they work.
* **Drift is corrected.** A change made by hand in the console is undone at the next plan.
* **A plan can wait for a person.** With `--manual-approval`, nothing is created until someone approves the
  plan by name.
* **Least privilege.** The Pods that run OpenTofu have an IAM role that only allows a table, a function, a role
  and a log group whose names start with `eksdemo-tofu-`, and HTTP APIs of API Gateway.

## Good to know

* The API has no authentication, so that `curl` works in a demo. It is throttled to 2 requests per second
  with bursts of 5, and the items expire from the table after a day. Delete the application after the demo.
* A module of your own: `--git-url`, `--git-branch` and `--module-path` point the example to it. Only the
  directory of the module is fetched, so a module that reads files outside it (`../modules`) does not work. The
  IAM role of the runner only covers what the example creates, so a module that creates anything else needs a
  role with more permissions.
* The repository must be public, or the `GitRepository` needs a Secret with credentials, which the example
  does not create.
* The module receives three variables: `name`, `region` and `cluster`.
* The code of the function is `handler.py`, packed in `lambda.zip` by `build-zip.py`. A test of the repository
  fails when the two differ.
* The object that tofu-controller reconciles is of kind `Terraform`, a name it keeps from before OpenTofu
  existed.
* A request whose plan failed, or that still waits for an approval, is removed by the uninstall without a
  destroy, since nothing was applied: 14 and 27 seconds in the run.
* An uninstall that comes while the controller is still applying waits for the apply to end, and then for the
  destroy: 45 seconds in the run, with nothing left in the account. Before v0.27.0 it read the request as never
  applied and removed it without a destroy, and what the apply had already created stayed in the account: the
  function, the API, the table, the role and the log group. It was found by an agent that brought the demo up and
  down with no pause in between.
