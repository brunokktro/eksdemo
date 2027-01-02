# Which cluster for which demo

An EKS cluster comes in two kinds, and not every demo runs on both. This page says, for every demo, where it runs,
from a run on a real cluster of each kind.

* **EKS with node groups** is what many call EKS Standard. You choose the nodes, and you run what manages them:
  managed node groups, Karpenter, the AWS Load Balancer Controller, the EBS CSI driver.
  `eksdemo create cluster demo` creates one.
* **EKS Auto Mode** is the cluster where AWS runs the nodes. They appear when Pods need them, and load balancers and
  volumes are created with nothing installed for them. `eksdemo create cluster demo --auto-mode` creates one. In
  exchange, the nodes are closed: nothing is installed on them, and what needs a place on the node, such as the
  agent of KubeVirt or the iSCSI of Longhorn, does not run there.

Most demos run on both. A few need the nodes to be yours, and a few are about what Auto Mode has that a node group
does not.

## The table

The cells are words, so that the table reads the same in any color:

* **Yes, run** means the demo was brought up on a real cluster of that kind, its Pods got ready, and it was taken
  down with nothing left. Most of those runs went through the [MCP server](mcp.md), the way an agent does it.
* **Yes, not run yet** means nothing in the demo is specific to the other kind, and no run was made there.
* **No** means the demo is not for that kind of cluster. The note says why, and what to use.

<!-- compatibility:start -->
| Demo | Category | EKS with node groups | EKS Auto Mode | Note |
|---|---|---|---|---|
| [Sample app without a public URL](install-game-2048.md) | Start here | Yes, run | Yes, run |  |
| [Sample app behind a load balancer](install-game-2048.md) | Start here | Yes, run | No | On EKS Auto Mode the load balancer is built in. Use the demo auto-mode, which installs the game with --public. |
| [Browser IDE for the demo](vscode-ide.md) | Start here | Yes, run | Yes, run |  |
| Clean up | Start here | Yes, run | Yes, run |  |
| [Karpenter scaling](install-karpenter.md) | Compute and scaling | Yes, run | Yes, run | On EKS Auto Mode the install of Karpenter is skipped, since the cluster does its job, and the Pods bring the node. |
| [EKS Auto Mode](auto-mode.md) | Compute and scaling | No | Yes, run | The demo is EKS Auto Mode itself, a cluster created with --auto-mode. |
| Graviton nodes | Compute and scaling | Yes, run | No | The demo adds a managed node group. On a cluster created with --auto-mode, create nodegroup stops, since the nodes of a node group join and do not get ready there. Auto Mode adds an arm64 node when a Pod asks for one. For a whole cluster on Graviton, create cluster -i m7g.large. |
| [Windows containers](windows-containers.md) | Compute and scaling | Yes, run | No | The demo adds a managed node group with Windows Server nodes. On a cluster created with --auto-mode, create nodegroup stops, since the nodes of a node group join and do not get ready there. |
| [EKS Hybrid Nodes](hybrid-nodes.md) | Compute and scaling | Yes, run | No | The demo is the cluster itself. Replace the networks and the gateway with yours. A machine joins with nodeadm init. |
| [In-place Pod resize and rightsizing](auto-mode.md#resize-a-running-pod-in-place) | Compute and scaling | No | Yes, run | The resize by hand works on any cluster on Kubernetes 1.33 or later. The rightsizing step is for EKS Auto Mode, and its recommendation comes after about 12 hours of usage. |
| [Scale to zero on a queue](autoscaling-keda.md) | Compute and scaling | Yes, run | Yes, run |  |
| [Functions that scale to zero](knative.md) | Compute and scaling | Yes, run | Yes, run |  |
| [A virtual machine next to the Pods](kubevirt.md) | Compute and scaling | Yes, run | No | The agent that KubeVirt runs on every node does not start on the nodes of EKS Auto Mode, so the install stops there. |
| [Linux and Windows virtual machines next to the Pods](kubevirt.md#a-windows-virtual-machine) | Compute and scaling | Yes, run | No | The agent that KubeVirt runs on every node does not start on the nodes of EKS Auto Mode, so the install stops there. |
| [Online store with microservices](example-apps.md#retail-store-sample-app) | Applications | Yes, run | Yes, run |  |
| [Modern .NET on Linux, Graviton and Windows](example-apps.md#aspnet-core-on-linux-graviton-and-windows) | Applications | Yes, run | Yes, run | Add --arch arm64 for Graviton nodes or --os windows for Windows nodes, which the demos graviton and windows create. |
| [A complete .NET store](example-apps.md#nopcommerce) | Applications | Yes, run | Yes, run |  |
| GitOps | Delivery and GitOps | Yes, run | Yes, run |  |
| [Canary release with Argo Rollouts](argo-rollouts.md) | Delivery and GitOps | Yes, run | Yes, run |  |
| [A canary that rolls itself back](argo-rollouts.md#let-the-metric-decide) | Delivery and GitOps | Yes, run | Yes, run |  |
| [OpenTofu from Git](opentofu.md) | Delivery and GitOps | Yes, run | Yes, run |  |
| [Promotion from stage to stage with Kargo](kargo.md) | Delivery and GitOps | Yes, run | Yes, run |  |
| [GitOps with a Git server in the cluster](gitea.md) | Delivery and GitOps | Yes, run | Yes, run |  |
| [An event that creates an object](argo-events.md) | Delivery and GitOps | Yes, run | Yes, run |  |
| [Your own API with kro and ACK](platform-demo-kro-ack.md) | Platform engineering | Yes, run | Yes, run |  |
| [A queue that receives events, from one object](platform-demo-kro-ack.md#a-second-api-a-queue-that-receives-events) | Platform engineering | Yes, run | Yes, run |  |
| [Your own API with Crossplane](platform-demo-crossplane.md) | Platform engineering | Yes, run | Yes, run |  |
| [Rancher](install-rancher.md) | Platform engineering | Yes, run | Yes, run |  |
| [Write your own operator](operators.md) | Platform engineering | Yes, run | Yes, run |  |
| [A service mesh with no sidecar](istio-ambient.md) | Networking and service mesh | Yes, run | Yes, run |  |
| [Network policy and flows with Cilium and Hubble](cilium.md) | Networking and service mesh | Yes, run | No | Cilium installs on EKS Auto Mode, and the rules by identity and by HTTP request held there. The rule by DNS name did not, since Auto Mode answers DNS from the node and not from Pods that a policy can name, so the example stops there. |
| [A Service across two clusters](multi-cluster-service.md) | Networking and service mesh | Yes, run | No | The install adds a zone to the Corefile of the coredns add-on. On EKS Auto Mode CoreDNS is part of the nodes and has no Corefile to change, so the install stops there. The image of the controller is built for amd64 nodes. |
| [Observability with Prometheus and Grafana](install-kube-prometheus.md) | Observability and cost | Yes, run | Yes, run |  |
| [Cost by namespace with OpenCost](opencost.md) | Observability and cost | Yes, run | Yes, run |  |
| [Cost with Kubecost](install-kubecost.md) | Observability and cost | Yes, run | Yes, run |  |
| [Traces with no code change](opentelemetry.md) | Observability and cost | Yes, run | Yes, run |  |
| [Metrics with no agent in the cluster](amp-scraper.md) | Observability and cost | Yes, run | Yes, run |  |
| [Policy guardrails](policy-guardrails.md) | Security and resilience | Yes, run | Yes, run |  |
| [Policy guardrails with OPA Gatekeeper](opa-gatekeeper.md) | Security and resilience | Yes, run | Yes, run |  |
| [Runtime security with Falco](falco.md) | Security and resilience | Yes, run | Yes, run |  |
| [Security posture with Kubescape](kubescape.md) | Security and resilience | Yes, run | Yes, run |  |
| [An IAM role for one Pod](pod-identity.md) | Security and resilience | Yes, run | Yes, run |  |
| [Certificates of AWS Private CA and mutual TLS](aws-private-ca.md) | Security and resilience | Yes, run | Yes, run |  |
| [Nitro Sandbox for a Pod](nitro-sandbox.md) | Security and resilience | No | Yes, run | Nitro Sandboxes run on the nodes of EKS Auto Mode. A node group has no runtime for them. |
| [Break it on purpose with Chaos Mesh](chaos-mesh.md) | Security and resilience | Yes, run | Yes, run |  |
| [A zone goes down](zone-outage.md) | Security and resilience | Yes, run | Yes, run | On EKS Auto Mode the experiment half-the-nodes is not created, since Amazon EC2 lets no one but EKS terminate the instances of Auto Mode. The tutorial deletes half of the NodeClaims in its place. The zone outage and the Chaos Mesh fault are the same on both. |
| [Backup and restore](backup-restore.md) | Storage and data | Yes, run | Yes, run |  |
| [A volume that survives its node](longhorn.md) | Storage and data | Yes, run | No | Longhorn attaches volumes with iSCSI, which its install puts on Amazon Linux 2023 nodes. The nodes of EKS Auto Mode do not take packages, so the install stops there. |
| [An AI agent drives eksdemo](mcp.md) | AI on the cluster | Yes, run | Yes, run |  |
| [AI agents that operate the cluster](kagent.md) | AI on the cluster | Yes, run | No | kagent runs each agent in a sandbox that does not start on the nodes of EKS Auto Mode, so its install stops there. |
| [An open LLM on a GPU node](llm-inference.md) | AI on the cluster | Yes, run | Yes, run | The GPU node is added by EKS Auto Mode, or by Karpenter on a cluster with node groups, where this demo installs it first. |
| [Distributed training on GPU nodes](kubeflow-trainer.md) | AI on the cluster | Yes, run | Yes, run | The GPU nodes are added by EKS Auto Mode, or by Karpenter on a cluster with node groups, where this demo installs it first. |
| [Sandboxes for AI agents in a second](nitro-sandbox.md#a-warm-pool-a-sandbox-in-about-a-second) | AI on the cluster | No | Yes, run | Its sandboxes are Nitro Sandboxes, which run on the nodes of EKS Auto Mode. |
<!-- compatibility:end -->

The runs are in [What was run and checked](VALIDATED-DEMOS.md), with the date, the versions and the times. The same
table is data for an agent: `list_demos` and `describe_demo` of the MCP server return the kind of cluster of each
demo, its note and where it was run.

## How a demo behaves on the other kind

A demo for both kinds does not always run the same commands on both.

* A step that the cluster already does the job of is skipped, and the job says so. On EKS Auto Mode the installs of
  Karpenter, of the AWS Load Balancer Controller and of the EBS CSI driver end with "the cluster already does the
  job of this application", and the demo goes on with what Auto Mode has.
* An install that cannot work on a kind of cluster stops before it creates anything, and says which cluster to
  use. KubeVirt, Longhorn, kagent and the policies of the Cilium example stop on Auto Mode this way. None of them
  starts and then waits for something that will not come.

## Keep it true

The table is written from `pkg/demo/demos.yaml`: the field `cluster` of a demo, its `cluster_note`, and `checked`,
the kinds of cluster it was run on. A test fails when this page and the registry differ, and another one fails
when a demo is meant for a kind of cluster and has no run on it. To write the table again after a change:

```
EKSDEMO_UPDATE_DOCS=1 go test ./cmd -run TestTheCompatibilityPage
```
