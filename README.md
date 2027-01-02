# `eksdemo` - kubectl-like CLI for Amazon EKS

> **About this fork.** This is a maintained fork of `awslabs/eksdemo`, kept current for live EKS demos. The original repository is archived.
> Upstream has had no feature commit since February 2025 (last release v0.18.2), while EKS moved to Kubernetes 1.37
> and stopped publishing Amazon Linux 2 AMIs after 1.32. See [What changed in this fork](#what-changed-in-this-fork).

The easy button for learning, testing, and demoing Amazon EKS:
* Install complex applications and dependencies with a single command
* Extensive application catalog with over 70 options (includes CNCF, open source and related projects)
* Customize application installs easily with simple command line flags
* Query and search AWS resources with over 60 kubectl-like get commands
* Let an AI agent drive it, through the MCP server built into the CLI

**Website: [brunokktro.github.io/eksdemo](https://brunokktro.github.io/eksdemo/)**, with a searchable application catalog, the tutorials and the demo recipes.

> Note: `eksdemo` is in beta and is intended for demo and test environments only.

![The eksdemo browser IDE: VS Code in dark mode with a terminal that opens on an "EKS Demos" banner, the cluster in use and the preinstalled tools, followed by the output of kubectl get nodes and eksdemo get cluster.](docs/images/ide-welcome.png)

*A demo environment in two commands: `eksdemo create cluster demo` and `eksdemo create vscode demo-ide -c demo`. The IDE opens signed in, in dark mode, with the Kubernetes tools installed. More in [Screenshots](#screenshots).*

## Table of Contents
- [Quick start](#quick-start)
- [What changed in this fork](#what-changed-in-this-fork)
- [Demo recipes](#demo-recipes)
- [Why `eksdemo`?](#why-eksdemo)
  - [No Magic](#no-magic)
  - [`eksdemo` vs EKS Blueprints](#eksdemo-vs-eks-blueprints)
- [Screenshots](#screenshots)
- [Install `eksdemo`](#install-eksdemo)
  - [Prerequisites](#prerequisites)
  - [Install using Homebrew](#install-using-homebrew)
  - [Troubleshoot Homebrew Install](#troubleshoot-homebrew-install)
  - [Install on AWS CloudShell](#install-on-aws-cloudshell)
  - [Install Manually](#install-manually)
  - [Set the AWS Region](#set-the-aws-region)
  - [Validate Install](#validate-install)
- [Application Catalog](#application-catalog)
- [Kubectl-like get commands](#kubectl-like-get-commands)
- [Tutorials](#tutorials)
  - [Basics](#basics)
  - [Advanced](#advanced)
- [Workshops and learning resources](#workshops-and-learning-resources)
- [Support \& Feedback](#support--feedback)
- [Security](#security)
- [License](#license)

## Quick start

```bash
brew tap brunokktro/tap && brew trust brunokktro/tap && brew install brunokktro/tap/eksdemo
export AWS_REGION=us-east-1

eksdemo create cluster demo                            # about 17 minutes
eksdemo install karpenter -c demo                      # IAM roles, SQS queue, Helm chart, default NodePool
eksdemo install example-inflate -c demo --replicas 12  # more pods than the nodes can hold
kubectl get nodeclaims                                 # Karpenter adds a node in about a minute
eksdemo delete cluster demo
```

You need `kubectl` and AWS credentials with administrator access to a demo account. Homebrew installs `eksctl` for you.
Without Homebrew, see [Install `eksdemo`](#install-eksdemo). Add `--dry-run` to any command to see every step before it runs.

## What changed in this fork

| Area | Upstream v0.18.2 | This fork |
|---|---|---|
| Default Kubernetes version | 1.32 (extended support since March 2026) | **1.37** |
| `--version` choices | 1.24 to 1.32 | **1.32 to 1.37**, the versions EKS supports today |
| Default node OS | Amazon Linux 2 | **Amazon Linux 2023** |
| Amazon Linux 2 on 1.33+ | AMI lookup fails with an SSM `ParameterNotFound` | Clear error that tells you to use `--os AmazonLinux2023` |
| `--os` choices | AL2, AL2023, Bottlerocket, Ubuntu 20.04, Ubuntu 18.04 | AL2023, Bottlerocket, **Ubuntu 24.04, Ubuntu 22.04**, AL2 (1.32 only) |
| Cluster Autoscaler image map | up to 1.32 | up to **1.37** |
| CI | Go 1.21 pinned, below `go.mod` (1.24) | Dependabot for Go modules and Actions |
| Windows containers | `--os` has no Windows option | Windows Server 2022 and 2025 node groups with a taint that keeps Linux Pods off them, plus the `example-windows-iis` app ([tutorial](docs/windows-containers.md)) |
| EKS Auto Mode | no flag for it | `create cluster --auto-mode`: no node group, and the IngressClass and StorageClass the catalog expects. Karpenter, the AWS Load Balancer Controller and the EBS CSI driver stop at install, because Auto Mode does their job ([tutorial](docs/auto-mode.md)) |
| Pod rightsizing and Nitro Sandboxes | not in the catalog | `install autoscaling rightsizing` (resource optimization of Auto Mode, preview), `example-nitro-sandbox` (a regular Pod next to sandboxed ones, with an optional warm pool), `agent-sandbox` and `example-game-2048 --runtime-class isolated-sandbox` ([tutorial](docs/nitro-sandbox.md)) |
| AI agents | no integration | `eksdemo mcp`: a Model Context Protocol server in the CLI. An agent reads the catalog and the cluster, plans an install with `--dry-run` and, when allowed, creates and installs. It also knows the demos of this page: it lists them, brings one or several up with your options, and brings them down ([tutorial](docs/mcp.md#demos-one-or-several-as-they-are-or-changed)) |
| Real applications for a demo | the 2048 game and other single-container examples | `example-retail-store` (the Retail Store Sample App, 10 Pods), `example-dotnet` (ASP.NET Core on Linux x86, Graviton and Windows) and `example-nopcommerce` (a complete .NET store that installs itself) ([tutorial](docs/example-apps.md)) |
| Rancher | not in the catalog | `install rancher`, on the DNS name of a load balancer, with no domain name of your own, and an uninstall that also removes what the chart of Rancher leaves in the cluster ([tutorial](docs/install-rancher.md)) |
| `delete cluster` leftovers | the log group of the control plane stays in the account, and the Karpenter cleanup uses the current `kubectl` context | deletes the log group after the control plane is gone, and the log groups that Fluent Bit and Container Insights wrote for the cluster (`--keep-logs` keeps them), deletes the EBS volumes of the claims that were alive, which nothing else would delete (`--keep-volumes` keeps them), and cleans up in the cluster it deletes |
| EKS Hybrid Nodes | not supported | `--hybrid-node-cidrs`, `--hybrid-pod-cidrs` and `--hybrid-gateway` on `create cluster` ([tutorial](docs/hybrid-nodes.md)) |
| Browser IDE | instructions for AWS Cloud9, which no longer accepts new customers | `eksdemo create vscode`: VS Code in the browser with the Kubernetes tools preinstalled, no inbound access, stops when idle ([tutorial](docs/vscode-ide.md)) |
| Karpenter | 1.0.5, with an Amazon Linux 2 node class: the install fails on 1.33 and later | **1.15.4**, Amazon Linux 2023 node class, controller permissions from the current Karpenter documentation, and the node role joins the cluster through an EKS access entry, not the retired `aws-auth` ConfigMap |
| Exposure of apps | internet-facing load balancer by default | **`ClusterIP` by default**, reached with `kubectl port-forward`. `--public`, `--nlb` or `--ingress-host` expose an app on purpose |
| 2048 sample | its image is no longer published, the pod stays in `ImagePullBackOff` | the open source game on the official NGINX image, also on Graviton |
| Platform demo | not in the catalog | Your own API on top of Kubernetes and AWS resources, built twice: with kro and ACK ([tutorial](docs/platform-demo-kro-ack.md)) and with Crossplane 2 ([tutorial](docs/platform-demo-crossplane.md)) |
| Infrastructure as code | not in the catalog | `flux-tofu-controller` and `example-opentofu`: an OpenTofu module in Git, planned and applied by the cluster, that creates a serverless application ([tutorial](docs/opentofu.md)) |
| Crossplane | 1.16.0 with AWS providers 1.9.0 | **2.5.0** with AWS providers 2.10.0, which have the namespaced resources of Crossplane 2 |
| Scaling and delivery demos | not in the catalog | `example-keda-sqs` (workers from zero on an SQS queue, [tutorial](docs/autoscaling-keda.md)), `argo-rollouts` and `example-rollout` (a canary in steps, [tutorial](docs/argo-rollouts.md)), `example-pod-identity` (an IAM role for one Pod, [tutorial](docs/pod-identity.md)) |
| Security and service mesh demos | `falco`, `policy opa-gatekeeper`, `istio base` and `istio istiod` in the catalog, with no demo | `falco --ui` (alerts in a web UI, [tutorial](docs/falco.md)), `istio ambient` and `example-ambient` (a mesh with no sidecar, [tutorial](docs/istio-ambient.md)), guardrails with OPA Gatekeeper ([tutorial](docs/opa-gatekeeper.md)), `example-rollout --analysis` (a canary that Prometheus promotes or rolls back, [tutorial](docs/argo-rollouts.md#let-the-metric-decide)) |
| Tracing, chaos, posture, serverless and storage demos | `adot-operator` in the catalog, with no demo. The others are not in the catalog | `example-otel` (traces of two services with no change to their code, [tutorial](docs/opentelemetry.md)), `chaos-mesh` and `example-chaos` (a Pod killed on a schedule while a probe counts what the users see, [tutorial](docs/chaos-mesh.md)), `kubescape` (a workload scanned before and after it is hardened, [tutorial](docs/kubescape.md)), `knative-serving` and `example-knative` (a service that scales to zero, [tutorial](docs/knative.md)), `longhorn` and `example-longhorn` (a volume that survives the node of its Pod, [tutorial](docs/longhorn.md)) |
| Promotion, virtual machines, training and operators | not in the catalog | `kargo` and `example-kargo` (a version promoted from dev to staging to production, [tutorial](docs/kargo.md)), `kubevirt`, `example-kubevirt` and `create nodegroup --nested-virtualization` (a virtual machine next to the Pods, [tutorial](docs/kubevirt.md)), `kubeflow-trainer` and `example-trainjob` (a model trained on two GPU nodes that come and go with the job, [tutorial](docs/kubeflow-trainer.md)), and [`examples/operators`](examples/operators), two operators to build with the Operator SDK ([tutorial](docs/operators.md)) |
| Network policy, Windows virtual machines, and where each demo runs | `cilium` in the catalog, with no demo | `cilium --hubble` and `example-cilium` (policies by identity, by HTTP request and by DNS name, and the flows in Hubble, [tutorial](docs/cilium.md)), `kubevirt-cdi` and `example-kubevirt-windows` (Windows Server 2025 or 2022 as a virtual machine, [tutorial](docs/kubevirt.md#a-windows-virtual-machine)), `example-operators` (the two operators from a public image), and [one table](docs/compatibility.md) of which demo runs on EKS with node groups and on EKS Auto Mode |
| A Service across clusters | not in the catalog | `create vpc-peering` (the VPCs of two clusters, with routes and security group rules), `cloud-map-mcs-controller` and `example-multi-cluster-service` (a Service of one cluster answers in the other through AWS Cloud Map, [tutorial](docs/multi-cluster-service.md)) |
| AI on the cluster | `k8sgpt-operator` | `kagent` (agents that operate the cluster with a model of Amazon Bedrock, [tutorial](docs/kagent.md)), `example-llm` (DeepSeek, GLM or Kimi served by vLLM on a GPU node that scales from zero, [tutorial](docs/llm-inference.md)), and the MCP server describes the architecture of an install so that an agent can draw it ([tutorial](docs/mcp.md#draw-the-architecture-of-an-application)) |
| Cost | Kubecost 1.103.3 | `opencost` (the CNCF project, with no Prometheus by default, [tutorial](docs/opencost.md)) next to Kubecost 3.3.2, which can read the Cost and Usage Report and the Spot data feed of the account ([tutorial](docs/install-kubecost.md#the-bill-of-the-account-in-kubecost)) |
| Bitnami images | `docker.io/bitnami` images, which Bitnami removed in 2025 | `example-wordpress` and `example-ghost` on Docker Official Images, `ingress-contour` on the chart of the Contour project. `keycloak-amg` stays on the frozen `bitnamilegacy` images |
| API endpoint of the cluster | open to the internet | `create cluster --public-access-cidrs` limits it to the addresses you list, and turns on the private endpoint for the nodes |
| NAT gateway of the cluster | one NAT gateway in one zone, which every zone goes out through | `create cluster --regional-nat` creates one regional NAT gateway and no zonal one, so an outage of a zone stays in that zone ([what it does](docs/create-cluster.md#a-regional-nat-gateway), [measured](docs/zone-outage.md#the-same-outage-with-a-regional-nat-gateway)) |
| The command line | `-c` is required by every command, and a dry run has one color | `-c` is optional: the only cluster of the Region, or the one of the current kubeconfig context, and never a guess for a `delete` or an `uninstall`. The YAML of `--dry-run` has colors on a terminal. An install waits for what an uninstall is still deleting. `get subnet --show-prefix-count` counts the /28 blocks that prefix delegation needs ([page](docs/command-line.md)) |
| A load balancer inside the VPC | no flag for it | `--internal` on every application that can be exposed: an internal ALB or NLB, reached from the VPC and the networks connected to it ([tutorial](docs/install-game-2048.md#an-internal-load-balancer)) |
| IAM role and install path of an application | IAM roles for service accounts, and charts | `--pod-identity` on four applications gives the role through EKS Pod Identity ([tutorial](docs/pod-identity.md#an-application-of-the-catalog-with-eks-pod-identity)), and `--addon` installs the EKS managed add-on of eight applications in the place of the chart ([tutorial](docs/install-ebs-csi-driver.md#as-an-eks-add-on)) |
| Metrics with no agent | Prometheus in the cluster | `create amp-scraper`: the managed collector of Amazon Managed Service for Prometheus, with nothing installed in the cluster ([tutorial](docs/amp-scraper.md)) |
| Git, events, certificates and secrets | not in the catalog, and Vault over plain HTTP | `gitea` (a Git server in the cluster for a GitOps demo, [tutorial](docs/gitea.md)), `argo events` and `example-argo-events` (a request that creates an object, [tutorial](docs/argo-events.md)), `aws-privateca-issuer` (certificates of AWS Private CA and mutual TLS, [tutorial](docs/aws-private-ca.md)), `example-kro-event-queue` (an SQS queue and an EventBridge rule from one object, [tutorial](docs/platform-demo-kro-ack.md#a-second-api-a-queue-that-receives-events)), `vault --tls` ([README](pkg/application/vault/README.md#vault-over-tls)) and `example-nitro-sandbox --confidential` ([tutorial](docs/nitro-sandbox.md#a-confidential-sandbox)) |
| Leftovers after `uninstall` | the Cilium CNI file on the nodes, the Crossplane providers, the Velero bucket, the objects of the hook Jobs of Argo CD and ADOT, the volumes of Kubecost 3, the ACL token and the volumes of Consul | removed: the Cilium file by a short-lived DaemonSet, the providers before the chart, the bucket when it is empty (kept with the command to delete it when it has backups), and the rest by a step that runs after the Helm uninstall |
| Build | needs a Go module proxy that still caches a dependency whose repository is gone | the dependency is kept in `third_party/`, the build also works with `GOPROXY=direct` |
| Catalog drift | not tracked | [`scripts/check-chart-pins.py`](scripts/check-chart-pins.py), [`scripts/check-images.py`](scripts/check-images.py), [`scripts/check-links.py`](scripts/check-links.py) and [`docs/CATALOG-STATUS.md`](docs/CATALOG-STATUS.md) |

**Known gap:** [`docs/CATALOG-STATUS.md`](docs/CATALOG-STATUS.md) lists the chart pins that are behind upstream, 2 of the
51 that the script can resolve on 2026-12-23, and [`docs/VALIDATED-DEMOS.md`](docs/VALIDATED-DEMOS.md) lists what was run on a real
cluster and what was not. Bump charts one app at a time and test the install, because `values` keys change between major
versions.

### Build this fork

Release binaries and a Homebrew formula are in [Install `eksdemo`](#install-eksdemo). To build from source, use Go (version from `go.mod`) and keep `eksctl` 0.205.0 or later on your path.
`make build` stamps the version and commit into the binary. A plain `go build` also works and reports the version `dev`.

```bash
git clone https://github.com/brunokktro/eksdemo.git && cd eksdemo
make build            # writes ./eksdemo
./eksdemo version
```

## Demo recipes

Short, repeatable demos. Each one starts and ends with an empty account. Add `--dry-run` to any command to see every step first.

An AI agent can run them for you. With [`eksdemo mcp`](docs/mcp.md#demos-one-or-several-as-they-are-or-changed) the agent lists these demos, shows what one would do, brings one or several up with the options you ask for, and takes them down.

Some demos need nodes that you run, and a few need the ones that AWS runs. [One table](docs/compatibility.md) says, for every demo, whether it runs on EKS with node groups, on EKS Auto Mode or on both, from a run on a real cluster of each kind.

![Demo lifecycle: create the cluster, install the apps, present with get commands, then delete the cluster; compared with a long-lived lab account that bills every hour and drifts out of date.](docs/images/eksdemo-demo-lifecycle.png)

*Ephemeral demos instead of long-lived lab accounts. Source: [`docs/architecture/eksdemo-demo-lifecycle.drawio`](docs/architecture/eksdemo-demo-lifecycle.drawio).*

### Start here

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Sample app without a public URL | The 2048 game in your browser through `kubectl port-forward`, with nothing exposed to the internet | `eksdemo install example-game-2048 -c demo` then `kubectl -n game-2048 port-forward service/service-2048 8080:80` | Yes |
| Sample app behind a load balancer | The AWS Load Balancer Controller creates a Network Load Balancer for the game | `eksdemo install aws-lb-controller -c demo` then `eksdemo install example-game-2048 -c demo --nlb` ([tutorial](docs/install-game-2048.md) for an ALB with TLS) | Yes |
| Browser IDE for the demo | VS Code in the browser with `kubectl` and the Kubernetes tools, with no inbound access to the instance | `eksdemo create vscode demo-ide -c demo` then `eksdemo connect vscode demo-ide` ([tutorial](docs/vscode-ide.md)) | Yes |
| Clean up | Nothing of the demo is left in the account | `eksdemo delete vscode demo-ide` then `eksdemo delete cluster demo` | Yes |

### Compute and scaling

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Karpenter scaling | 12 pods do not fit on the nodes, Karpenter adds a node in about a minute and removes it when the pods are gone | `eksdemo install karpenter -c demo` then `eksdemo install example-inflate -c demo --replicas 12`. Watch it with [`eks-node-viewer`](https://github.com/awslabs/eks-node-viewer), preinstalled in the [browser IDE](docs/vscode-ide.md) ([tutorial](docs/install-karpenter.md)) | Yes |
| EKS Auto Mode | A cluster with no node group: a node appears when Pods need it, a load balancer and a volume are created with nothing installed for them | `eksdemo create cluster demo --auto-mode`, `eksdemo install example-inflate -c demo --replicas 5`, `eksdemo install example-game-2048 -c demo --public` ([tutorial](docs/auto-mode.md)) | Yes |
| Graviton nodes | arm64 nodes next to the x86 ones | `eksdemo create nodegroup graviton -c demo -i m7g.large`, or a whole cluster with `eksdemo create cluster demo -i m7g.large` | Yes (node group) |
| Windows containers | A Windows Server node group and IIS answering inside a pod. Linux Pods stay off the Windows nodes | `eksdemo create nodegroup windows -c demo --os WindowsServer2022FullContainer -i m5.large` then `eksdemo install example-windows-iis -c demo` ([tutorial](docs/windows-containers.md)) | Yes |
| EKS Hybrid Nodes | A cluster ready for on-premises nodes: the remote node and pod networks and the IAM role for the nodes. A machine joins with `nodeadm init` as it is | `eksdemo create cluster hybrid-demo --hybrid-node-cidrs 10.80.0.0/16 --hybrid-pod-cidrs 10.85.0.0/16 --hybrid-gateway tgw-...` ([tutorial](docs/hybrid-nodes.md)) | Yes, a machine joined |
| In-place Pod resize and rightsizing | The CPU request of a running Pod changes with the same Pod, no restart. Resource optimization of Auto Mode (preview) does it from observed usage | `eksdemo install example-inflate -c demo --replicas 1`, `kubectl patch --subresource resize`, then `eksdemo install autoscaling rightsizing -c demo` ([tutorial](docs/auto-mode.md#resize-a-running-pod-in-place)) | Yes, on Kubernetes 1.36 and 1.37. The recommendation comes after about 12 hours of usage |
| Scale to zero on a queue | No worker runs while an SQS queue is empty. 60 messages bring up the first worker in about 20 seconds and 10 at most, and they go back to zero when the work is done | `eksdemo install autoscaling-keda -c demo`, `eksdemo install example-keda-sqs -c demo`, then send messages to the queue ([tutorial](docs/autoscaling-keda.md)) | Yes |
| Functions that scale to zero | A Knative service with no Pod until a request comes: the first request starts one in one to four seconds, a burst brings six, and half a minute after the last request there is none | `eksdemo install knative-serving -c demo`, `eksdemo install example-knative -c demo`, then call it from the `client` Pod ([tutorial](docs/knative.md)) | Yes |
| A virtual machine next to the Pods | A virtual machine created with `kubectl`, on a node that can run one: it gets an address of the Pod network, answers behind a Service, and stops and starts in seconds | `eksdemo create nodegroup kvm -c demo -i c8i.xlarge --nested-virtualization`, `eksdemo install kubevirt -c demo`, `eksdemo install example-kubevirt -c demo` ([tutorial](docs/kubevirt.md)) | Yes (node groups) |
| Linux and Windows virtual machines next to the Pods | Windows Server from the evaluation image of Microsoft, as a virtual machine created with `kubectl` next to a Linux one: it sets itself up with no hand on its console, answers with IIS behind a Service, and takes Remote Desktop through `kubectl port-forward` | The commands of the demo above with `-i c8i.2xlarge`, then `eksdemo install storage-ebs-csi -c demo`, `eksdemo install kubevirt-cdi -c demo` and `eksdemo install example-kubevirt-windows -c demo -P <password>` ([tutorial](docs/kubevirt.md#a-windows-virtual-machine)) | Yes (node groups) |

### Applications

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Online store with microservices | The Retail Store Sample App: a storefront, 5 services in Java, Go and Node.js, and their databases, 10 Pods in all. Browse, fill the cart and place an order | `eksdemo install example-retail-store -c demo` then `kubectl -n retail-store port-forward service/ui 8080:80`, or add `--public` for a load balancer ([tutorial](docs/example-apps.md#retail-store-sample-app)) | Yes |
| Modern .NET on Linux, Graviton and Windows | The same ASP.NET Core application on three kinds of node. Its page shows the operating system, the architecture and the memory limit that .NET reads from the Pod | `eksdemo install example-dotnet -c demo`, with `--arch arm64` for Graviton or `--os windows` for Windows nodes ([tutorial](docs/example-apps.md#aspnet-core-on-linux-graviton-and-windows)) | Yes |
| A complete .NET store | nopCommerce with a PostgreSQL database and sample products. It fills its own installation form, so the store is ready when the Pod is | `eksdemo install example-nopcommerce -c demo -P <admin-password>` then `kubectl -n nopcommerce port-forward service/nopcommerce 8080:80` ([tutorial](docs/example-apps.md#nopcommerce)) | Yes |

### Delivery and GitOps

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| GitOps | Argo CD running, with the admin login you chose | `eksdemo install argo-cd -c demo -P <admin-password>` | Yes |
| Canary release with Argo Rollouts | A new version takes over 25%, then 50%, then all of the Pods, with a pause at each step and both versions answering in between | `eksdemo install argo-rollouts -c demo`, `eksdemo install example-rollout -c demo`, then change the image ([tutorial](docs/argo-rollouts.md)) | Yes |
| A canary that rolls itself back | The same canary, and Prometheus decides: a good version is promoted after three readings of its success rate, and a version that answers with errors is rolled back 55 seconds after its release, with nobody watching | `eksdemo install kube-prometheus-stack -c demo -P <grafana-password>`, `eksdemo install argo-rollouts -c demo`, `eksdemo install example-rollout -c demo --analysis`, then change the image ([tutorial](docs/argo-rollouts.md#let-the-metric-decide)) | Yes |
| OpenTofu from Git | An OpenTofu module in Git becomes a serverless application, an API Gateway HTTP API, a Lambda function and a DynamoDB table, that answers `curl` and saves each call: the cluster plans it, applies it, undoes a change made by hand and destroys it on uninstall. A plan can wait for an approval | `eksdemo install flux-controllers -c demo`, `eksdemo install flux-tofu-controller -c demo`, `eksdemo install example-opentofu -c demo` ([tutorial](docs/opentofu.md)) | Yes |
| Promotion from stage to stage with Kargo | The same version of an application moves through dev, staging and production: dev takes it by itself, the other two wait for a person, and a version that was not in staging is refused in production | `eksdemo install cert-manager -c demo`, `eksdemo install argo-cd -c demo -P <password>`, `eksdemo install kargo -c demo -P <password>`, `eksdemo install example-kargo -c demo` ([tutorial](docs/kargo.md)) | Yes |
| GitOps with a Git server in the cluster | Gitea in one Pod, and Argo CD deploying from a repository in it. No account on a Git host, and nothing leaves the cluster | `eksdemo install gitea -c demo -P <admin-password>`, `eksdemo install argo-cd -c demo -P <admin-password>`, then a repository and an Application ([tutorial](docs/gitea.md)) | Yes |
| An event that creates an object | An HTTP request arrives at a webhook of Argo Events, and 2 seconds later a sensor has created a ConfigMap with the message of the request | `eksdemo install argo events -c demo`, `eksdemo install example-argo-events -c demo`, then `curl` ([tutorial](docs/argo-events.md)) | Yes |

### Platform engineering

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Your own API with kro and ACK | A `WebApp` kind of your own: one manifest becomes a Deployment, a Service and, when asked for, an S3 bucket | `eksdemo install kro -c demo`, `eksdemo install ack-s3-controller -c demo`, `eksdemo install example-kro-webapp -c demo` ([tutorial](docs/platform-demo-kro-ack.md)) | Yes |
| A queue that receives events, from one object | One `EventQueue` object becomes an SQS queue, an EventBridge rule and the policy between them, 12 seconds after the apply. An event of its source lands in the queue | `eksdemo install kro -c demo`, `eksdemo install ack sqs-controller -c demo`, `eksdemo install ack eventbridge-controller -c demo`, `eksdemo install example-kro-event-queue -c demo` ([tutorial](docs/platform-demo-kro-ack.md#a-second-api-a-queue-that-receives-events)) | Yes |
| Your own API with Crossplane | The same `WebApp` kind built with Crossplane 2, with no claim: a Deployment, a Service and, when asked for, an S3 bucket in 10 seconds. `--api-style v1` builds it the Crossplane 1 way, with a claim | `eksdemo install crossplane-core -c demo`, `eksdemo install crossplane-s3-provider -c demo`, `eksdemo install example-crossplane-webapp -c demo` ([tutorial](docs/platform-demo-crossplane.md)) | Yes |
| Rancher | Rancher managing the cluster it runs on, with no domain name of your own | `eksdemo install ingress nginx -c demo`, `eksdemo install cert-manager -c demo`, `eksdemo install rancher -c demo -P <password>` ([tutorial](docs/install-rancher.md)) | Yes |
| Write your own operator | Two small operators built with the Operator SDK: one breaks an application on purpose and knows when you fixed it, the other gives a team a namespace for a few hours and takes it back | `eksdemo install example-operators -c demo`, then `kubectl -n labs get challengescenarios` and `kubectl get ephemeralworkspaces`. To read and change the code: `make install run` in [`examples/operators`](examples/operators) ([tutorial](docs/operators.md)) | Yes |

### Networking and service mesh

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| A service mesh with no sidecar | A namespace joins Istio ambient mode with its Pods running: no sidecar, no restart, mutual TLS between them, and a policy that lets only the frontend call the backend | `eksdemo install istio ambient -c demo`, `eksdemo install example-ambient -c demo`, then one label on the namespace ([tutorial](docs/istio-ambient.md)) | Yes |
| Network policy and flows with Cilium and Hubble | Cilium next to the Amazon VPC CNI: a policy says who may call a service by its labels, which HTTP requests it may make and which DNS name it may reach, and Hubble shows every flow that was let through or dropped, with the reason | `eksdemo install cilium -c demo --hubble`, `eksdemo install example-cilium -c demo`, then `kubectl -n kube-system port-forward service/hubble-ui 12000:80` ([tutorial](docs/cilium.md)) | Yes (node groups) |
| A Service across two clusters | A Service of one cluster answers in another one. Two clusters with peered VPCs export the same Service through AWS Cloud Map, and a client in each asks one name and gets answers from both. When one cluster loses every Pod of the Service, 2 calls fail and the other cluster answers all of them from then on | `eksdemo install cloud-map-mcs-controller -c demo`, `eksdemo install example-multi-cluster-service -c demo`, then a second cluster, `eksdemo create vpc-peering demo2 -c demo` and the same two installs on it ([tutorial](docs/multi-cluster-service.md)) | Yes (node groups) |

### Observability and cost

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Observability with Prometheus and Grafana | Grafana with the dashboards of the cluster, the nodes, the namespaces and the Pods, and the Prometheus that feeds them. Both stay inside the cluster and you open Grafana through `kubectl port-forward`, as `admin` with the password you chose. With Karpenter installed, one more command adds its two dashboards | `eksdemo install kube-prometheus-stack -c demo -P <grafana-password>` then `kubectl -n monitoring port-forward service/grafana 3000:80`. For Karpenter: `eksdemo install kube-prometheus-karpenter-dashboards -c demo` ([tutorial](docs/install-kube-prometheus.md)) | Yes |
| Cost by namespace with OpenCost | What each namespace costs, a few minutes after the install, with no Prometheus, no volume and no IAM role. The same Pod has an API and an MCP server for an AI agent | `eksdemo install opencost -c demo` then `kubectl -n opencost port-forward service/opencost 9090`. For an application to price: `eksdemo install example-retail-store -c demo` ([tutorial](docs/opencost.md)) | Yes |
| Cost with Kubecost | Kubecost 3 in its own UI: cost by namespace 17 to 20 minutes after the install, kept on volumes of its own. `kubecost-eks-amp` is the variant that keeps the metrics in Amazon Managed Service for Prometheus. It takes longer than OpenCost, the demo above, because it does more: savings recommendations, budgets, alerts and your own rates | On node groups, `eksdemo install storage-ebs-csi -c demo` first, for the default StorageClass. Then `eksdemo install kubecost-eks -c demo` and `kubectl -n kubecost port-forward service/kubecost-eks-frontend 9090`. For an application to price: `eksdemo install example-retail-store -c demo` ([tutorial](docs/install-kubecost.md), and [what OpenCost and Kubecost each bring](docs/opencost.md#opencost-or-kubecost)) | Yes |
| Traces with no code change | Four services in Node.js, Java, Python and .NET with no tracing code in them: one annotation on their Pods and every request is one trace across the four, with the time spent in each, in Jaeger | `eksdemo install adot-operator -c demo`, `eksdemo install example-otel -c demo`, then `kubectl -n otel-demo port-forward service/jaeger 16686:16686` ([tutorial](docs/opentelemetry.md)) | Yes |
| Metrics with no agent in the cluster | The metrics of the cluster in a workspace of Amazon Managed Service for Prometheus, read by a managed collector, with no Prometheus and no Pod in the cluster | `eksdemo create amp-scraper -c demo --enable-private-endpoint` ([tutorial](docs/amp-scraper.md)) | Yes |

### Security and resilience

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Policy guardrails | A Pod that asks for privileged mode is refused with a message that says what to change, also when it comes from a Deployment. The Pod without it runs | `eksdemo install policy kyverno -c demo`, then `kubectl apply` of one policy file ([tutorial](docs/policy-guardrails.md)) | Yes |
| Policy guardrails with OPA Gatekeeper | The same guardrail with constraint templates of the Gatekeeper Library, a rule in dry run that lists the namespaces that already break it, and a comparison with Kyverno and with the admission policy that Kubernetes has built in | `eksdemo install policy opa-gatekeeper -c demo`, then `kubectl apply` of two templates and one file of constraints ([tutorial](docs/opa-gatekeeper.md)) | Yes |
| Runtime security with Falco | A shell in a container reads a file of passwords, and four seconds later there is an alert with the Pod, the file and the process, in the log and in a web UI | `eksdemo install falco -c demo --ui`, then `kubectl exec` into any Pod ([tutorial](docs/falco.md)) | Yes |
| Security posture with Kubescape | Every workload scanned against the hardening frameworks: a first draft of a Deployment fails 27 controls, the same Deployment hardened fails 11, and the difference is a list of what to change | `eksdemo install kubescape -c demo`, then `kubectl apply` of a risky workload and of its hardened version ([tutorial](docs/kubescape.md)) | Yes |
| An IAM role for one Pod | Two Pods with the same image on the same node: the one with an EKS Pod Identity association can call AWS, the other one cannot | `eksdemo install example-pod-identity -c demo` then read the logs of both ([tutorial](docs/pod-identity.md)) | Yes |
| Certificates of AWS Private CA and mutual TLS | cert-manager gets certificates from a certificate authority of AWS Private CA, and two Pods prove who they are to each other with them | `eksdemo install cert-manager -c demo`, `eksdemo install aws-privateca-issuer -c demo --create-ca`, then two Certificates ([tutorial](docs/aws-private-ca.md)) | Yes |
| Nitro Sandbox for a Pod | Three Pods with the same command: the regular one sees the node, the sandboxed ones see a small machine of their own with a kernel that booted seconds ago, and one of them has no network | `eksdemo install example-nitro-sandbox -c demo` then `kubectl -n nitro-sandbox logs sandboxed` ([tutorial](docs/nitro-sandbox.md)) | Yes |
| Break it on purpose with Chaos Mesh | A Pod killed every 30 seconds while a probe counts what the users see: with one replica requests fail, with three none does | `eksdemo install chaos-mesh -c demo`, `eksdemo install example-chaos -c demo`, then `kubectl -n chaos scale deploy/web --replicas 3` ([tutorial](docs/chaos-mesh.md)) | Yes |
| A zone goes down | AWS Fault Injection Service takes one zone of the cluster off the network for ten minutes while probes in every zone count what the users see: the application spread over the zones loses under 1% of its calls, the one with every Pod in that zone answers nothing for six minutes. A second experiment terminates half of the nodes, and Chaos Mesh runs the same zone fault on the Pods | `eksdemo install example-zone-outage -c demo`, then `eksdemo create fis-experiment zone-outage -c demo` and `kubectl -n zone-outage logs -l app=probe --tail=1` ([tutorial](docs/zone-outage.md)) | Yes |

### Storage and data

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| Backup and restore | A namespace is backed up to Amazon S3, deleted, and restored 15 seconds later with what was in it | `eksdemo install velero -c demo`, `eksdemo install example-podinfo -c demo`, then a `Backup` and a `Restore` ([tutorial](docs/backup-restore.md)) | Yes |
| A volume that survives its node | A Longhorn volume with a copy on three nodes: the node of the Pod is terminated, the Pod starts on another node and reads what it had written | `eksdemo install longhorn -c demo`, `eksdemo install example-longhorn -c demo`, then terminate the instance of the Pod ([tutorial](docs/longhorn.md)) | Yes (node groups) |

### AI on the cluster

| Demo | What it shows | Commands | Run on a real cluster |
|---|---|---|---|
| An AI agent drives eksdemo | An agent lists the catalog and the demos, reads the cluster and shows what an install would do. When you allow it, it brings a demo up, or several, and takes them down | `eksdemo mcp config`, pasted into the agent ([tutorial](docs/mcp.md)) | Yes |
| AI agents that operate the cluster | An agent that runs in the cluster reads it with its tools and explains why a Deployment is broken, with a model of Amazon Bedrock | `eksdemo install storage-ebs-csi -c demo`, `eksdemo install kagent -c demo`, then ask the `platform-agent` ([tutorial](docs/kagent.md)) | Yes |
| An open LLM on a GPU node | DeepSeek, GLM or Kimi from Hugging Face answering inside the cluster with the API of OpenAI. The GPU node appears for the model and goes away with it | `eksdemo install example-llm -c demo --model glm` then `kubectl -n llm port-forward service/vllm 8000` ([tutorial](docs/llm-inference.md)) | Yes |
| Distributed training on GPU nodes | A PyTorch model trained by two Pods on two GPU nodes, which appear for the job and go away after it, with Kubeflow Trainer | `eksdemo install kubeflow-trainer -c demo`, `eksdemo install example-trainjob -c demo`, then `kubectl -n training logs -f -l app=fashion-mnist` ([tutorial](docs/kubeflow-trainer.md)) | Yes |
| Sandboxes for AI agents in a second | A pool of sandboxes without network, booted ahead of time. A claim gets one in about 1.4 seconds and runs code in it | `eksdemo install agent-sandbox -c demo` then `eksdemo install example-nitro-sandbox -c demo --warm-pool 5` ([tutorial](docs/nitro-sandbox.md#a-warm-pool-a-sandbox-in-about-a-second)) | Yes |

"Run on a real cluster" means the commands were executed on a real cluster and the result was checked, not only installed.
Every row was run again on Kubernetes 1.37 on 2026-12-23, except Kubecost, run on 2026-12-16. The details, versions and dates are in [`docs/VALIDATED-DEMOS.md`](docs/VALIDATED-DEMOS.md).

Every demo was also read against the AWS Well-Architected Framework: what it follows, where it deviates on purpose, and what
to change before you keep it running. See [`docs/well-architected.md`](docs/well-architected.md).

Delete the demo cluster the same day. A cluster that is not running cannot drift, collect security findings or bill by the hour.

## Why `eksdemo`?

![How eksdemo builds a demo: you, or an AI agent through eksdemo mcp, run the CLI on a laptop or CloudShell. eksctl and CloudFormation build the VPC and the Amazon EKS cluster, with node groups or EKS Auto Mode. The Helm library of the CLI installs the building blocks, such as Karpenter, the AWS Load Balancer Controller, Argo CD, Prometheus, Grafana, kro, ACK and Rancher. What an application needs in AWS (IAM roles, an SQS queue, a certificate, DNS records) is created first. The controllers then create load balancers, nodes and other AWS resources, and the get and delete commands read and remove everything.](docs/images/eksdemo-how-it-works.png)

*How eksdemo builds a demo. Source: [`docs/architecture/eksdemo-how-it-works.drawio`](docs/architecture/eksdemo-how-it-works.drawio).*

While creating an EKS cluster is fairly easy thanks to [`eksctl`](https://docs.aws.amazon.com/eks/latest/eksctl/what-is-eksctl.html), manually installing and configuring applications on EKS is complex, time consuming and error-prone. One of the most powerful feature of `eksdemo` is its extensive application catalog. An application can be installed (including dependencies) with a single command.

For example, the command: **`eksdemo install karpenter -c <cluster-name>`** will:
1. Create the EC2 Spot Service Linked Role (if it doesn't already exist)
2. Create the Karpenter Controller IAM Role (IRSA)
3. Create the Karpenter Node IAM Role
4. Create an SQS Queue and EventBridge rules for native Spot Termination Handling
5. Create an EKS access entry for the Karpenter Node IAM Role, in the same CloudFormation stack as the role
6. Install the Karpenter Helm Chart
7. Create default Karpenter `NodePool` and `EC2NodeClass` Custom Resources

### No Magic
Application installs are:
* Transparent
    * The `--dry-run` flag prints out all the steps `eksdemo` will take to create dependencies and install the application
* Customizable
    * Each application has optional flags for common configuration options
    * The `--set` flag is available to override any settings in a Helm chart's values file 
* Managed by Helm
    * `eksdemo` embeds Helm as a library and it's used to install all applications, even those that don't have a Helm chart

### `eksdemo` vs EKS Blueprints

Both `eksdemo` and [EKS Blueprints](https://aws.amazon.com/blogs/containers/bootstrapping-clusters-with-eks-blueprints/) automate the creation of EKS clusters and install commonly used applications. Why would you use `eksdemo` for learning, testing, and demoing EKS?

| `eksdemo` | EKS Blueprints |
------------|-----------------
Use cases: learning, testing, and demoing EKS | Use cases: customers deploying to prod and non-prod environments
Kubectl-like CLI installs apps with single command | Infrastructure as Code (IaC) built on Terraform or CDK
Imperative tooling is great for iterative testing | Declarative IaC tooling is not designed for iterative testing
Used to get up and running quickly | Used to drive standards and communicate vetted architecture patterns  for utilizing EKS within customer organizations

## Screenshots

All taken from a real cluster created with the commands on this page.

**Karpenter at work.** `eks-node-viewer` in the IDE terminal while `example-inflate` asks for more capacity.

![eks-node-viewer in the IDE terminal listing the nodes of the cluster with their CPU usage bars, instance types and prices, including a node added by Karpenter.](docs/images/ide-node-viewer.png)

**Cluster at a glance.** `k9s` runs in the same terminal.

![k9s in the IDE terminal listing the pods of all namespaces with their status.](docs/images/ide-k9s.png)

**Your own API.** A `WebApp` kind built with kro: two instances, their Deployments and Services, and the S3 bucket that ACK created for the one that asked for it.

![The IDE terminal showing kubectl get for the ResourceGraphDefinition, two WebApp instances, their Deployments and Services, and one ACK Bucket.](docs/images/ide-kro.png)

**A real application.** `example-retail-store`: an online store with 5 services and their databases, reached through `kubectl port-forward`.

![The home page of the retail store in a browser at localhost: a banner that reads "The most public Secret Shop", an Explore button and the first products.](docs/images/retail-store-home.jpg)

**Its catalog.** Pick a product, add it to the cart and go through the checkout: an order goes through the five services.

![The catalog page of the retail store with product categories on the left and six products with their prices and an "Add to Loadout" button.](docs/images/retail-store-catalog.jpg)

**What is behind the store.** The topology page of the same application shows each service, whether it is healthy and the database it uses.

![The topology page of the retail store listing the Catalog, Carts, Checkout and Orders services, each one marked healthy, with MySQL, DynamoDB, Redis, PostgreSQL and RabbitMQ as their data stores.](docs/images/retail-store-topology.png)

## Install `eksdemo`

> The commands in this section install the releases of this fork, starting with v0.19.0. [CHANGELOG.md](CHANGELOG.md) lists what each one changes.
> The upstream release (v0.18.2) is still available from `aws/tap` and does not include the changes in this fork.

`eksdemo` is a Golang binary and releases include support for Mac, Linux and Windows running on x86 or arm64. There are a number of ways you can install:

* [Install using Homebrew](#install-using-homebrew) - Install locally for Mac and Linux users.
* [Install on AWS CloudShell](#install-on-aws-cloudshell) - Easiest way to use `eksdemo`.
* [Install Manually](#install-manually) - This method is required for Windows users.

### Prerequisites

1. AWS Account with Administrator access
2. Route53 Public Hosted Zone (Optional but strongly recommended)
    1. You can update the domain registration of your existing domain (using any domain registrar) to [change the name servers for the domain to use the four Route 53 name servers](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/migrate-dns-domain-inactive.html#migrate-dns-update-domain-inactive). 
    2. You can still use `eksdemo` if you don’t have a Route53 Hosted Zone. Most applications that expose an Ingress resource default to a Service of type ClusterIP, reached with `kubectl port-forward`, if you don't use the `--ingress-host` flag and your connection to the application will be unencrypted.


### Install using Homebrew

[Homebrew](https://brew.sh/) installation method is supported for Mac and Linux. Using the Terminal, enter the following commands:

```
brew tap brunokktro/tap
brew trust brunokktro/tap
brew install brunokktro/tap/eksdemo
```

`brew trust` is needed from Homebrew 7 on, which does not load a formula from a third-party tap until you trust the tap. On an older Homebrew the command does not exist: skip it, or run `brew update` first.

The formula lives in [brunokktro/homebrew-tap](https://github.com/brunokktro/homebrew-tap). It installs `eksctl` from Homebrew when you do not have it. An `eksctl` you already installed with Homebrew is kept, including the one from `aws/tap` that the [eksctl documentation](https://docs.aws.amazon.com/eks/latest/eksctl/installation.html) describes.

To remove it: `brew uninstall eksdemo`, and `brew untap brunokktro/tap` if you no longer want the tap.

### Troubleshoot Homebrew Install

**`Refusing to load formula from untrusted tap brunokktro/tap`.** Trust the tap and install again:

```
brew trust brunokktro/tap
brew install brunokktro/tap/eksdemo
```

**You installed the upstream formula from `aws/tap` before.** Both formulas provide the same `eksdemo` binary, and the upstream one brought `eksctl` from `weaveworks/tap`. Remove both, then install. `eksctl` comes back from Homebrew as a dependency:

```
brew uninstall aws/tap/eksdemo
brew uninstall eksctl
brew tap brunokktro/tap
brew trust brunokktro/tap
brew install brunokktro/tap/eksdemo
```

**`Refusing to load formula weaveworks/tap/eksctl from untrusted tap weaveworks/tap`** (or the same message for `aws/tap/eksctl`). Your `eksctl` came from a tap that Homebrew does not trust yet, and `eksdemo` depends on `eksctl`. Either trust that tap, for example `brew trust aws/tap`, or run `brew uninstall eksctl` and install `eksdemo` again so that `eksctl` comes from Homebrew.

### Install on AWS CloudShell

AWS CloudShell environments are mostly ephemeral and software you install is lost the next time you reconnect. There is [persistent storage available](https://docs.aws.amazon.com/cloudshell/latest/userguide/limits.html#persistent-storage-limitations) in the home directory that is retained for 120 days after the end of your last session. Use the following commands to install `eksdemo` on AWS CloudShell:

```
curl -s -L "https://github.com/eksctl-io/eksctl/releases/latest/download/eksctl_Linux_amd64.tar.gz" | tar xz -C /tmp
curl -s -L "https://github.com/brunokktro/eksdemo/releases/latest/download/eksdemo_Linux_x86_64.tar.gz" | tar xz -C /tmp
mkdir -p ~/.local/bin && mv /tmp/eksctl ~/.local/bin && mv /tmp/eksdemo ~/.local/bin
```

To configure Bash completion, first install the bash-completion package:

```
sudo dnf install bash-completion -y
```

Once that completes, run the following commands that will configure bash completion to work across CloudShell sessions by installing everything needed in the home directory:

```
mkdir -p ~/.bashrc.d
cp /usr/share/bash-completion/bash_completion ~/.bashrc.d/
echo '. <(eksdemo completion bash)' >> ~/.bashrc
source ~/.bashrc
```

### Install Manually

Navigate to [Releases](https://github.com/brunokktro/eksdemo/releases/latest), look under Assets and locate the binary that matches your operation system and platform. Download the file, uncompress and copy to a location of your choice that is in your path. A common location on Mac and Linux is `/usr/local/bin`. Note that `eksctl` is required and [must be installed](https://docs.aws.amazon.com/eks/latest/userguide/eksctl.html) as well.

### Set the AWS Region

Most `eksdemo` commands require that you have configured a default AWS region or use the `--region` flag. There are 2 ways to configure a default region, either:

* Set in the the [AWS CLI Configuration file](https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-files.html). On Linux and MacOS this file is located in ~/.aws/config. You can use the `aws configure` command to set the region.
* Set the [`AWS_REGION` environment variable](https://docs.aws.amazon.com/sdkref/latest/guide/environment-variables.html) to the desired default region. An example is `export AWS_REGION=us-west-2`. Unless you set the environment variable in your `~/.bashrc` or `~/.zshrc`, you will need to set this every time you open a new terminal.

### Validate Install

To validate installation you can run the **`eksdemo version`** command and confirm you are running the latest version. The output will be similar to below:

```
» eksdemo version
eksdemo: version.Info{Version:"0.19.0", Date:"2026-12-11T00:30:00-03:00", Commit:"1dbf7c2"}
```

To validate the AWS region is set, you can run **`eksdemo get cluster`** which will list running EKS clusters in the default region. If you don’t have any EKS clusters in the region, you will get the response: `No resources found.`

```
» eksdemo get cluster
+------------+--------+--------------+---------+----------+----------+
|    Age     | Status |   Cluster    | Version | Platform | Endpoint |
+------------+--------+--------------+---------+----------+----------+
| 43 minutes | ACTIVE | *demo        |    1.35 | eks.29   | Public   |
+------------+--------+--------------+---------+----------+----------+
* Indicates current context in local kubeconfig
```

## Application Catalog

`eksdemo` comes with an extensive application catalog. Each application can be installed with a single command:
**`eksdemo install <application> -c <cluster-name> [flags]`**

To install applications under a group, you can use either a space or a hyphen. For example, each of the following are valid:
**`eksdemo install ingress nginx`** or **`eksdemo install ingress-nginx`**

The application catalog includes:

* `ack` - AWS Controllers for Kubernetes (ACK)
    * `apigatewayv2-controller` - ACK API Gateway v2 Controller
    * `ec2-controller` - ACK EC2 Controller
    * `ecr-controller` - ACK ECR Controller
    * `efs-controller` - ACK EFS Controller
    * `eks-controller` - ACK EKS Controller
    * `eventbridge-controller` - ACK EventBridge Controller
    * `iam-controller` - ACK IAM Controller
    * `prometheusservice-controller` - ACK Prometheus Service Controller
    * `rds-controller` - ACK RDS Controller
    * `s3-controller` - ACK S3 Controller
    * `sqs-controller` - ACK SQS Controller
* `adot-operator` - AWS Distro for OpenTelemetry (ADOT) Operator
* `agent-sandbox` - Kubernetes SIG agent-sandbox: Sandbox API, warm pools and claims for AI agent workloads
* `argo` - Get stuff done with Kubernetes!
    * `cd` - Declarative continuous deployment for Kubernetes
    * `events` - Event-driven workflow automation: event sources, sensors and triggers
    * `rollouts` - Progressive delivery for Kubernetes: canary and blue-green
    * `workflows` - Workflow engine for Kubernetes
    * `workflows-cognito` - Workflow engine for Kubernetes using Cognito for authentication
* `autoscaling` - Kubernetes Autoscaling Applications
    * `cluster-autoscaler` - Kubernetes Cluster Autoscaler
    * `keda` - Kubernetes-based Event Driven Autoscaling
    * `rightsizing` - EKS Auto Mode resource optimization policy (preview)
    * `vpa` - Vertical Pod Autoscaler
* `aws-fluent-bit` - AWS Fluent Bit
* `aws-lb-controller` - AWS Load Balancer Controller
* `aws-privateca-issuer` - cert-manager issuer for AWS Private CA: certificates of a private authority, for mutual TLS
* `cert-manager` - Cloud Native Certificate Management
* `chaos-mesh` - Chaos engineering for Kubernetes: break things on purpose, as objects
* `cilium` - eBPF-based Networking, Observability, Security
* `cloud-map-mcs-controller` - AWS Cloud Map MCS Controller (a Service of one cluster answers in the others)
* `consul` - HashiCorp Consul Service-Mesh
* `container-insights` - CloudWatch Container Insights
    * `adot-collector` - Container Insights ADOT Collector Metrics
    * `cloudwatch-agent` - Container Insights CloudWatch Agent Metrics
    * `fluent-bit` - Container Insights Fluent Bit Logs
    * `prometheus` - Container Insights monitoring for Prometheus
* `crossplane` - The Cloud Native Control Plane
    * `core` - Crossplane Core Components
    * `ec2-provider` - Crossplane EC2 Provider
    * `iam-provider` - Crossplane IAM Provider
    * `s3-provider` - Crossplane S3 Provider
* `example` - Example Applications
    * `ambient` - Three small services to put in a service mesh: a client, a frontend and a backend
    * `argo-events` - An HTTP request becomes an object in the cluster: event bus, webhook event source and sensor
    * `ascp` - Example for AWS Secrets Manager and Config Provider for Secret Store CSI Driver
    * `chaos` - A web application whose Pod is killed on a schedule, and a probe that counts what the users see
    * `cilium` - Three small services under Cilium network policies: by identity, by HTTP request and by DNS name
    * `crossplane-webapp` - WebApp API built with Crossplane: Deployment, Service and an optional S3 bucket
    * `dotnet` - ASP.NET Core sample app on Linux (x86 or Graviton) or Windows nodes
    * `eks-workshop` - EKS Workshop Example Microservices
    * `game-2048` - Example Game 2048
    * `ghost` - Turn your audience into a business
    * `inflate` - Example Deployment for Karpenter autoscaling
    * `kargo` - A Kargo project with three stages (dev, staging, prod) that promotes podinfo through three Argo CD Applications
    * `keda-sqs` - Workers that KEDA scales from zero on the length of an SQS queue
    * `knative` - A Knative Service that has no Pod until a request comes, and a client to call it
    * `kro-event-queue` - One object creates an SQS queue, an EventBridge rule and the policy between them: kro with ACK
    * `kro-webapp` - WebApp API built with kro: Deployment, Service and an optional S3 bucket through ACK
    * `kubevirt` - A small virtual machine that answers HTTP behind a Service, and a Pod that calls it
    * `kubevirt-windows` - A Windows Server virtual machine with IIS behind a Service, from the evaluation image of Microsoft
    * `kube-ops-view` - Kubernetes Operational View
    * `llm` - An open LLM from Hugging Face (DeepSeek, GLM, Kimi) served by vLLM on a GPU node that scales from zero
    * `longhorn` - A Pod that writes a line a second to a Longhorn volume, to lose its node and keep its data
    * `multi-cluster-service` - A Service exported to the other clusters of a cluster set, and a client that shows which cluster answers
    * `nitro-sandbox` - Three Pods side by side: regular, in a Nitro Sandbox, and in a Nitro Sandbox without network
    * `nopcommerce` - nopCommerce online store (.NET) with a PostgreSQL database and sample products
    * `operators` - Two small operators: one breaks an application for you to fix, the other lends a namespace for a few hours
    * `opentofu` - Serverless app (API Gateway, Lambda, DynamoDB) that OpenTofu creates from a module in Git
    * `otel` - Traces with no code change: four services in four languages with no OpenTelemetry in them, a collector and Jaeger
    * `pod-identity` - Two Pods side by side: one with an IAM role of its own through EKS Pod Identity, one without
    * `podinfo` - Go app w/microservices best practices
    * `retail-store` - Retail Store Sample App (online store with 5 microservices)
    * `rollout` - Canary release with Argo Rollouts: a new version takes over one step at a time
    * `spark-pi` - Apache Spark SparkPi Example
    * `trainjob` - A PyTorch model trained on two GPU nodes that appear for the job and go away after it
    * `windows-iis` - Example IIS web server on Windows nodes
    * `wordpress` - WordPress Blog
    * `zone-outage` - A zone that goes off the network, or half of the nodes gone at once, and what the users of two applications see
* `external-dns` - ExternalDNS
* `falco` - Cloud Native Runtime Security
* `falco-event-generator` - Suspicious actions on purpose, in a loop, for Falco to detect
* `flux` - GitOps family of projects
    * `controllers` - Flux Controllers
    * `sync` - Flux GitRepository to sync with
    * `tofu-controller` - Flux controller that plans and applies OpenTofu modules from Git
* `gitea` - Git service in the cluster: repositories for a GitOps demo with no account anywhere
* `goldilocks` - Get your resource requests "Just Right"
* `harbor` - Cloud Native Registry
* `headlamp` - An easy-to-use and extensible Kubernetes web UI
* `ingress` - Ingress Controllers
    * `contour` - Ingress Controller using Envoy proxy
    * `emissary` - Open Source API Gateway from Ambassador
    * `nginx` - Ingress NGINX Controller
* `istio` - Istio Service Mesh
    * `ambient` - Istio ambient mode: a service mesh with no sidecar (base, istiod, CNI and ztunnel)
    * `base` - Istio Base (includes CRDs)
    * `istiod` - Istio Control Plane
* `k8sgpt-operator` - K8sGPT Operator
* `kagent` - CNCF framework for AI agents that operate the cluster, with a model of Amazon Bedrock
* `kargo` - Promotion of the same artifact from stage to stage (dev, staging, production), next to Argo CD
* `karpenter` - Karpenter Node Autoscaling
* `keycloak-amg` - Keycloak SAML iDP for Amazon Managed Grafana
* `kro` - Kube Resource Orchestrator (kro)
* `knative-serving` - Serverless containers that scale to zero (Knative Serving with the Kourier ingress)
* `kubescape` - Security posture of the cluster: every workload scanned against the hardening frameworks
* `kubevirt` - Virtual machines as Kubernetes objects, next to the Pods, on nodes that can run a hypervisor
* `kubevirt-cdi` - Containerized Data Importer: fills a volume with the disk image of a virtual machine, from a URL
* `kubeflow-trainer` - Kubeflow Trainer: distributed training jobs (PyTorch and others) as Kubernetes objects
* `kube-prometheus` - End-to-end Cluster Monitoring with Prometheus
    * `karpenter-dashboards` - Karpenter Dashboards and ServiceMonitor
    * `stack` - Kube Prometheus Stack
    * `stack-amp` - Kube Prometheus Stack using Amazon Managed Prometheus
* `kube-state-metrics` - Kube State Metrics
* `kubecost` - Visibility Into Kubernetes Spend
    * `eks` - EKS optimized bundle of Kubecost
    * `eks-amp` - EKS optimized Kubecost using Amazon Managed Prometheus
    * `vendor` - Vendor distribution of Kubecost
* `linkerd` - Linkerd Service Mesh
    * `control-plane` - Linkerd Service Mesh Control Plane
    * `crds` - Linkerd Service Mesh Custom Resource Definitions
* `longhorn` - Distributed block storage on the disks of the nodes: volumes with replicas on several nodes
* `metrics-server` - Kubernetes Metric Server
* `neuron` - AWS Neuron for Inferentia and Trainium Support
    * `device-plugin` - Neuron SDK Device Plugin
* `opencost` - CNCF cost monitoring for Kubernetes, by namespace and workload
* `policy` - Kubernetes Policy Controllers
    * `kyverno` - Kubernetes Native Policy Management
    * `opa-gatekeeper` - Policy Controller for Kubernetes
* `prometheus-node-exporter` - Prometheus Node Exporter
* `rancher` - Rancher, Multi-Cluster Kubernetes Management
* `secrets` - Secrets Management Solutions for Kubernetes
    * `store-csi-driver` - Integrates secrets stores with K8s via a CSI volume
    * `store-csi-driver-provider-aws` - AWS Secrets Manager and Config Provider for Secret Store CSI Driver
* `spark-operator` - Kubeflow Spark Operator
* `storage` - Kubernetes Storage Solutions
    * `ebs-csi` - Amazon EBS CSI driver
    * `efs-csi` - Amazon EFS CSI driver
    * `fsx-lustre-csi` - Amazon FSx for Lustre CSI Driver
    * `openebs` - Kubernetes storage simplified
* `vault` - HashiCorp Vault Secrets and Encryption Management System
* `velero` - Backup and Migrate Kubernetes Applications
* `vpc-lattice-controller` - Amazon VPC Lattice (Gateway API) Controller

## Kubectl-like get commands
`eksdemo` makes it easy to view AWS resources from the command line with commands that are very similar to how `kubectl get` works. Output defaults to a table, but raw AWS API output can be viewed with `-o yaml` and `-o json` flag options.

Almost all of the command have shorthand alaises to make it easier to type. For example, `get ec2` is an alias for `get ec2-instance`. You can find the aliases using the help command, `eksdemo get ec2-instance -h`.

* `access-entry` - EKS Access Entry
* `acm-certificate` - ACM Cerificate
* `addon` - EKS Managed Addon
* `addon-versions` - EKS Managed Addon Versions
* `alarm` - CloudWatch Alarm
* `amg-workspace` - Amazon Managed Grafana Workspace
* `ami` - Amazon Machine Image (AMI)
* `amp-rule` - Amazon Managed Prometheus Rule Namespace
* `amp-scraper` - Amazon Managed Prometheus collector (scraper) of a cluster: metrics with no agent in the cluster
* `amp-workspace` - Amazon Managed Prometheus Workspace
* `application` - Installed Applications
* `auto-scaling-group` - Auto Scaling Group
* `availability-zone` - Availability Zone
* `cloudformation-stack` - CloudFormation Stack
* `cloudtrail-event` - CloudTrail Event History
* `cloudtrail-trail` - CloudTrail Trail
* `cluster` - EKS Cluster
* `cognito` - Amazon Cognito Resources
    * `app-client` - Cognito User Pool App Client
    * `domain` - Cognito User Pool Domain
    * `user-pool` - Cognito User Pool
* `dns-record` - Route53 Resource Record Set
* `ec2-instance` - EC2 Instance
* `ecr-repository` - ECR Repository
* `efs-filesystem` - EFS File Systems
* `elastic-ip` - Elastic IP Address
* `event-rule` - EventBridge Rule
* `fargate-profile` - EKS Fargate Profile
* `fis-experiment` - AWS Fault Injection Service Experiment
* `hosted-zone` - Route53 Hosted Zone
* `iam-oidc` - IAM OIDC Identity Provider
* `iam-policy` - IAM Policy
* `iam-role` - IAM Role
* `internet-gateway` - Internet Gateway
* `kms-key` - KMS Key
* `listener` - Load Balancer Listener
* `listener-rule` - Load Balancer Listener Rule
* `load-balancer` - Elastic Load Balancer
* `log-event` - CloudWatch Log Events
* `log-group` - CloudWatch Log Group
* `log-stream` - CloudWatch Log Stream
* `logs-insights` - CloudWatch Logs Insights
    * `query` -  Logs Insights Query History
    * `results` -  Logs Insights Query Results
    * `stats` -  Logs Insights Query Statistics
* `metric` - CloudWatch Metric
* `nat-gateway` - NAT Gateway
* `network-acl` - Network ACL
* `network-acl-rule` - Network ACL
* `network-interface` - Elastic Network Interface
* `node` - Kubernetes Node
* `nodegroup` - EKS Managed Nodegroup
* `organization` - AWS Organization
* `prefix-list` - Managed Prefix List
* `route-table` - Route Table
* `s3-bucket` - Amazon S3 Bucket
* `sagemaker` - Amazon SageMaker Resources
    * `domain` - SageMaker Domain
    * `user-profile` - SageMaker User Profile
* `security-group` - Security Group
* `security-group-rule` - Security Group Rule
* `sqs-queue` - SQS Queue
* `ssm-node` - SSM Managed Node
* `ssm-parameter` - SSM Parameter
* `ssm-session` - SSM Session
* `subnet` - VPC Subnet
* `target-group` - Target Group
* `target-health` - Target Health
* `volume` - EBS Volume
* `vpc` - Virtual Private Cloud
* `vpc-endpoint` - VPC Endpoint
* `vpc-lattice` - VPC Lattice Resources
    * `service` -  VPC Lattice Service
    * `service-network` -  VPC Lattice Service Network
    * `target-group` -  VPC Lattice Target Group
* `vpc-peering` - VPC Peering between two clusters, with routes and security group rules
* `vpc-summary` - VPC Summary

## Tutorials

The Basics tutorials provide detailed knowledge on how `eksdemo` works. It's recommended you review the Basics tutorials before proceeding to Advanced tutorial as they assume this knowlege.

### Basics
* [Create an Amazon EKS Cluster with Bottlerocket Nodes](/docs/create-cluster.md)
* [Request and Validate a Public Certificate with AWS Certificate Manager (ACM)](/docs/create-acm-cert.md)
* [Install AWS Load Balancer Controller](/docs/install-awslb.md)
* [Install ExternalDNS](/docs/install-edns.md)
* [Install Game 2048 Example Application with TLS using an ACM Certificate](/docs/install-game-2048.md)
* [Install Ingress NGINX](/docs/install-ingress-nginx.md)
* [Install cert-manager](/docs/install-cert-manager.md)
* [Install EBS CSI Driver](/docs/install-ebs-csi-driver.md)
* [Create a VS Code IDE in the browser for your demo](/docs/vscode-ide.md)

### Advanced
* [Install Karpenter autoscaler and test node provisioning and consolidation](/docs/install-karpenter.md)
* [Cost with Kubecost, with Amazon Managed Prometheus](/docs/install-kubecost.md)
* [Prometheus and Grafana with kube-prometheus-stack, with Amazon Managed Prometheus](/docs/install-kube-prometheus.md)
* [Install Amazon VPC Lattice (Gateway API) Controller](/docs/install-vpc-lattice-controller.md)
* [Install HashiCorp Consul Application with Consul self-signed TLS](/docs/install-hashicorp-consul.md)
* [Run Windows containers with a Windows node group and an IIS sample](/docs/windows-containers.md)
* [Create a cluster for Amazon EKS Hybrid Nodes](/docs/hybrid-nodes.md)
* [EKS Auto Mode: compute, load balancers, storage, Pod resize and Nitro Sandboxes](/docs/auto-mode.md)
* [Nitro Sandboxes: a Pod in a small virtual machine of its own](/docs/nitro-sandbox.md)
* [Real applications for a demo: an online store and .NET](/docs/example-apps.md)
* [Install Rancher on Amazon EKS](/docs/install-rancher.md)
* [Drive eksdemo from an AI agent (MCP server)](/docs/mcp.md)
* [Platform demo: your own API with kro and ACK](/docs/platform-demo-kro-ack.md)
* [Platform demo: your own API with Crossplane](/docs/platform-demo-crossplane.md)
* [OpenTofu from Git, applied by the cluster](/docs/opentofu.md)
* [Policy guardrails with Kyverno](/docs/policy-guardrails.md)
* [Backup and restore with Velero](/docs/backup-restore.md)
* [Scale to zero on an SQS queue with KEDA](/docs/autoscaling-keda.md)
* [Canary release with Argo Rollouts](/docs/argo-rollouts.md)
* [A service mesh with no sidecar: Istio ambient mode](/docs/istio-ambient.md)
* [Network policy and flows with Cilium and Hubble](/docs/cilium.md)
* [Policy guardrails with OPA Gatekeeper](/docs/opa-gatekeeper.md)
* [Runtime security with Falco](/docs/falco.md)
* [Distributed training on GPU nodes with Kubeflow Trainer](/docs/kubeflow-trainer.md)
* [Write your own operator with the Operator SDK](/docs/operators.md)
* [Linux and Windows virtual machines next to the Pods with KubeVirt](/docs/kubevirt.md)
* [Promotion from stage to stage with Kargo](/docs/kargo.md)
* [Traces with no code change with OpenTelemetry](/docs/opentelemetry.md)
* [A volume that survives its node with Longhorn](/docs/longhorn.md)
* [Security posture with Kubescape](/docs/kubescape.md)
* [Functions that scale to zero with Knative](/docs/knative.md)
* [Chaos engineering with Chaos Mesh](/docs/chaos-mesh.md)
* [A zone goes down with AWS Fault Injection Service](/docs/zone-outage.md)
* [A Service across two clusters with AWS Cloud Map](/docs/multi-cluster-service.md)
* [EKS Pod Identity: an IAM role for one Pod](/docs/pod-identity.md)
* [Cost by namespace with OpenCost](/docs/opencost.md)
* [A Git server in the cluster with Gitea](/docs/gitea.md)
* [An event that creates an object, with Argo Events](/docs/argo-events.md)
* [Certificates of AWS Private CA, and mutual TLS between two Pods](/docs/aws-private-ca.md)
* [Metrics with no agent in the cluster: the managed collector of Amazon Managed Service for Prometheus](/docs/amp-scraper.md)
* [The command line: the cluster of a command, colors, and what a command waits for](/docs/command-line.md)
* [AI agents that operate the cluster, with kagent and Amazon Bedrock](/docs/kagent.md)
* [Serve an open LLM on a GPU node that scales from zero](/docs/llm-inference.md)

## Workshops and learning resources

### Workshops by the maintainers

A demo shows one idea in a few minutes. These self-paced workshops, published in the AWS workshop catalog, go deeper.
You run them in your own AWS account.

| Workshop | What it covers |
|---|---|
| [Platform Engineering Foundations on AWS](https://catalog.workshops.aws/psp-platform-foundations) | Platform engineering foundations on Amazon EKS |
| [Amazon EKS Hybrid Nodes: On-Premises Resilience and GPU Cloud Bursting](https://catalog.workshops.aws/eks-hybrid-resilience) | Keeping on-premises workloads running through a network disconnection, and bursting GPU workloads to the cloud with EKS Hybrid Nodes |
| [Modernizing Kubernetes Platforms on Amazon EKS with AWS Transform custom and Kiro](https://catalog.workshops.aws/modernize-eks-transform) | Modernizing Kubernetes platforms on Amazon EKS with AWS Transform custom and Kiro |

Find more public workshops in the [AWS Builder Center workshop catalog](https://builder.aws.com/build/workshops).

### Documentation

* [Amazon EKS Best Practices Guide](https://docs.aws.amazon.com/eks/latest/best-practices/introduction.html)
* [Amazon EKS Workshop](https://www.eksworkshop.com/)
* [EKS Auto Mode](https://docs.aws.amazon.com/eks/latest/userguide/automode.html)
* [EKS Capabilities: managed Argo CD, ACK and kro](https://docs.aws.amazon.com/eks/latest/userguide/capabilities.html)
* [EKS Pod Identity](https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html)
* [Amazon EKS add-ons](https://docs.aws.amazon.com/eks/latest/userguide/eks-add-ons.html)
* [EKS Hybrid Nodes](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-overview.html)
* [eksctl](https://docs.aws.amazon.com/eks/latest/eksctl/what-is-eksctl.html), [Karpenter](https://karpenter.sh/docs/), [kro](https://kro.run/docs/overview/) and [AWS Controllers for Kubernetes (ACK)](https://aws-controllers-k8s.github.io/community/docs/community/overview/)

## Support & Feedback

The original `eksdemo` was created and maintained by AWS Solutions Architects in the `awslabs/eksdemo` repository, which is archived.
This fork is maintained by the community. It is not an AWS service or an official AWS project, and support is best-effort.

Everyone is welcome to contribute: report a bug, propose an app for the catalog, update a chart version or improve a tutorial.
Open an [issue](https://github.com/brunokktro/eksdemo/issues) or a pull request, and see the [Contribution guide](CONTRIBUTING.md).

## Security

See [CONTRIBUTING](CONTRIBUTING.md#security-issue-notifications) for more information.

## License

This library is licensed under the MIT-0 License. See the LICENSE file.
