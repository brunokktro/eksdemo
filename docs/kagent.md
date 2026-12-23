# AI agents that operate the cluster, with kagent and Amazon Bedrock

Show an AI agent that runs inside the cluster, reads it with real tools and explains what is wrong, with a model
of Amazon Bedrock. [kagent](https://kagent.dev/) is the CNCF framework for that: an agent is a Kubernetes
object, its tools are MCP servers, and a controller runs it.

* `eksdemo install kagent` runs the installer of kagent, the `kagent` CLI, the way `eksdemo create cluster` runs
  eksctl. kagent 1.1.0 is eight Helm releases in order, a PostgreSQL database and a set of certificate
  authorities, and its own installer is the one that knows that order.
* What eksdemo adds is the AWS part: the agents answer with a model of Amazon Bedrock, through a short-term
  Bedrock API key that eksdemo makes from the credentials you install with. Nothing is created in IAM.
* The key goes into the Secret `kagent-bedrock` of the namespace `kagent`. It never appears in the output.

Everything below was run on 2026-12-23 on a real cluster (us-east-2, Kubernetes 1.37, kagent 1.1.0, Claude
Haiku 4.5 on Amazon Bedrock). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

![eksdemo stores a short-term Bedrock API key in a Secret and runs the installer of kagent. The agents read the cluster through the Kubernetes API and call a model of Amazon Bedrock.](images/eksdemo-kagent.png)

*Drawn from what `describe_architecture` of the [MCP server](mcp.md#draw-the-architecture-of-an-application) returns for this application. Source: [`architecture/eksdemo-kagent.drawio`](architecture/eksdemo-kagent.drawio).*

1. [Before you start](#before-you-start)
2. [Install](#install)
3. [Ask the agent](#ask-the-agent)
4. [What to point out during the demo](#what-to-point-out-during-the-demo)
5. [Clean up](#clean-up)
6. [Good to know](#good-to-know)

## Before you start

The install checks five things and stops with a message that says what to do when one is missing:

| What | Why |
|---|---|
| A cluster with node groups | kagent 1.1.0 runs each agent in a gVisor sandbox. On the nodes of EKS Auto Mode the sandbox does not start (`runsc create: exit status 128`), and the agents never get ready. The install refuses a cluster that runs EKS Auto Mode |
| The `kagent` CLI on the `PATH` | It is the installer. Get it from the [releases of kagent](https://github.com/kagent-dev/kagent/releases) |
| Helm 3, version 3.17 or later | The installer of kagent 1.1.0 fails with Helm 4. If your `helm` is version 4, put a Helm 3 first on the `PATH` for this command |
| `kubectl` pointing to the cluster of `-c` | The `kagent` CLI installs in the current context |
| A default StorageClass | The database of kagent needs a volume. On a cluster with node groups, `eksdemo install storage-ebs-csi -c demo` creates one |

Your account also needs access to the model in Amazon Bedrock, in the Region of the cluster.

## Install

```
eksdemo create cluster demo
eksdemo install storage-ebs-csi -c demo
eksdemo install kagent -c demo
```

`--dry-run` prints the three steps and the Helm values that eksdemo gives to the installer:

```
providers:
  default: bedrock
  bedrock:
    provider: Bedrock
    model: us.anthropic.claude-haiku-4-5-20251001-v1:0
    apiKeySecretRef: kagent-bedrock
    config:
      region: us-east-2
```

In the run the install took 161 seconds and the first agent was ready 5 seconds later. It created six Helm
releases: `kagent`, `kagent-crds`, and four of Substrate, the runtime that kagent uses for its agents.

```
$ kubectl -n kagent get pods
kagent-controller-6dc4848985-lm6dz   1/1   Running
kagent-default-7f45ff9c4c-gf24l      1/1   Running
kagent-postgresql-5c587c98bc-qd24s   2/2   Running
kagent-tools-8646c75488-9rfjn        1/1   Running
kagent-ui-6c888866cf-wl5vr           1/1   Running
```

## Ask the agent

Break something on purpose, a Deployment with an image tag that does not exist:

```
kubectl create deployment broken --image=public.ecr.aws/docker/library/busybox:no-such-tag
```

Open the UI and ask the `platform-agent` why it is not becoming available:

```
kubectl -n kagent port-forward service/kagent-ui 8080:8080
```

Or ask from the terminal, with the controller forwarded:

```
kubectl -n kagent port-forward service/kagent-controller 8083:8083 &
kagent agent session create --agent platform-agent
kagent agent invoke --session <session-id> --task "The Deployment 'broken' in the namespace 'default' is not becoming available. Find out why with your tools and tell me the cause in two sentences."
```

In the run the agent answered in 9 seconds. It looked at the Deployment, then at the status of the Pod, then at
the details of the Pod, and said that the image tag does not exist, so the kubelet cannot pull it and the Pod
stays in `ErrImagePull` and `ImagePullBackOff`.

## What to point out during the demo

* **The agent reads the cluster, it does not guess.** The `platform-agent` sends the question to a Kubernetes
  specialist, an agent whose tools describe resources and read events and logs. Those tools are an MCP server,
  the `kagent-tools` Pod.
* **Reading is free, changing asks first.** In the agents that come with kagent the tools that read run on
  their own, and each call of a tool that changes the cluster waits for your approval.
* **An agent is a Kubernetes object.** `kubectl -n kagent get agents,modelconfigs` lists the agents and the
  model they use. A new agent is a manifest in Git, like a Deployment.
* **The model is in your account.** The prompts and the answers go to Amazon Bedrock in the Region of the
  cluster, not to a service of somebody else.

## Clean up

```
eksdemo uninstall kagent -c demo
```

In the run the uninstall took 95 seconds and left no Helm release, no custom resource definition, no volume and
no namespace of Substrate. The namespace `kagent` stays, empty: delete it with
`kubectl delete namespace kagent`.

## Good to know

* **The key is the weak point of this demo, on purpose.** kagent 1.1.0 sends a bearer token to Amazon Bedrock
  and cannot sign with an IAM role, so EKS Pod Identity is not an option yet. A
  [short-term Bedrock API key](https://docs.aws.amazon.com/bedrock/latest/userguide/api-keys-how.html) works
  for 12 hours at most, or until the credentials that made it expire, only in the Region it was made for, and
  only for Amazon Bedrock. For Bedrock it has the permissions of whoever ran the install. That is fine for a
  demo that is deleted the same day, and it is not how to run agents in production.
* **When the key expires, run the install again.** The agent then answers
  `AccessDeniedException: Bearer Token has expired`. `eksdemo install kagent -c demo` writes a new key in the
  same Secret, and the agents use it at once, with no restart. In a run with `--key-hours 1`, the agent failed
  that way 62 minutes after the install, the second install took 128 seconds, kept the same Pods, and the agent
  answered again in 9 seconds.
* `--key-hours` makes the key shorter, from 1 to 12.
* `--bedrock-model` takes any model or inference profile of Amazon Bedrock that your account can call.
* With your approval the agents can change the cluster, not only read it. Keep the demo on a cluster that
  exists for it.
