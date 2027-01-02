# The demos and the AWS Well-Architected Framework

`eksdemo` builds demo environments: one cluster, created for a presentation and deleted the same day. That is a
different job from running production, and this page says where the two meet and where they part.

Every demo of the [README](../README.md#demo-recipes) was read against the
[AWS Well-Architected Framework](https://docs.aws.amazon.com/wellarchitected/latest/framework/welcome.html) and,
for the demos with AI agents, against its
[Agentic AI Lens](https://docs.aws.amazon.com/wellarchitected/latest/agentic-ai-lens/agentic-ai-lens.html), as
both were published on 2026-12-23. Each line names the best practice by its id, so that you can read the
practice and judge for yourself.

This is a review, not a certificate. Where a demo does not follow a practice, it is listed, with the reason and
with what to do for a workload that stays.

1. [What every demo follows](#what-every-demo-follows)
2. [Where every demo deviates, on purpose](#where-every-demo-deviates-on-purpose)
3. [Demo by demo](#demo-by-demo)
4. [What this review changed](#what-this-review-changed)
5. [Before you keep a demo running](#before-you-keep-a-demo-running)

## What every demo follows

| Practice | What `eksdemo` does |
|---|---|
| [FND01-BP04] Establish a strategy for experimental and temporary environments | The unit of work is a cluster that is created, shown and deleted. `eksdemo delete cluster` was run and what it left was listed: nothing, see [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md) |
| [COST03-BP02] Implement efficient resource lifecycle management | Every `install` has an `uninstall` that was run on a real cluster, and `--delete-dependencies` removes the IAM roles, queues, buckets and workspaces that the install created. What an uninstall leaves is treated as a defect and fixed |
| [SUS02-BP02] Provision development, build, and test resources dynamically | No long-lived lab account: capacity exists while the demo does |
| [SEC05-BP01] Create network layers | The nodes are in private subnets with no public address. An application is a `ClusterIP` Service by default and is reached with `kubectl port-forward`. `--public`, `--nlb` and `--ingress-host` expose it, and only when you ask. With `--internal` the load balancer of any of them has private addresses only |
| [SEC03-BP01] Grant least privilege access in workload components, [FND02-BP10] Establish workload and machine identity federation | A controller that calls AWS gets an IAM role of its own, through IAM roles for service accounts or EKS Pod Identity, with the policy its project documents. No access key is created or stored |
| [SEC08-BP02] Enforce encryption at rest | The volumes of the nodes are encrypted, and so are the volumes of the default StorageClass, on node groups and on EKS Auto Mode. EKS [encrypts the data of the Kubernetes API](https://docs.aws.amazon.com/eks/latest/userguide/envelope-encryption.html), Secrets included, with a key it owns, and `--encrypt-secrets` uses a KMS key of yours |
| [SEC06-BP02] Provision compute from hardened images | The nodes run the EKS optimized image that EKS recommends on the day the node group is created, Amazon Linux 2023 or Bottlerocket, with IMDSv2 required |
| [REL06-BP01] Monitor all components for the workload | The five log types of the control plane are on. The observability demos add metrics for the cluster |
| [OPS03-BP02] Test and validate any and all changes | Every command has `--dry-run`, which prints what it would create. Every chart version in the catalog was installed on a real cluster before it was released |
| [PERF05-BP04] Keep your workload and services up-to-date | The default Kubernetes version is the newest one that EKS offers, and [`CATALOG-STATUS.md`](CATALOG-STATUS.md) lists every chart that is behind its upstream |

## Where every demo deviates, on purpose

| Practice | What the demos do instead | Why | For a workload that stays |
|---|---|---|---|
| [REL10-BP01] Deploy the workload to multiple locations | One replica of each workload, one cluster, one Region. The nodes are in more than one Availability Zone, the application is not spread over them, and the VPC has one NAT gateway, in one zone | A demo shows a mechanism, and one replica shows it with fewer Pods on the screen. One NAT gateway is the cheapest way out to the internet | `--replicas`, a PodDisruptionBudget and a topology spread constraint. `eksdemo create cluster --regional-nat` for a VPC where [no zone is the way out of the others](zone-outage.md#the-same-outage-with-a-regional-nat-gateway) |
| [SEC05-BP02] Control traffic flow within your network layers | The API endpoint of the cluster is public and open to any address | It is reached from the laptop of the presenter | `eksdemo create cluster --public-access-cidrs`, which also turns on the private endpoint |
| [SEC02-BP03] Store and use secrets securely | Passwords of Grafana, Argo CD, Rancher and the sample stores are given on the command line with `-P` and kept in a Kubernetes Secret | One command, and the password dies with the cluster | AWS Secrets Manager with the Secrets Store CSI driver, which is in the catalog (`secrets-store-csi-driver` and its AWS provider) |
| [SEC09-BP02] Enforce encryption in transit | `kubectl port-forward` carries plain HTTP inside the encrypted tunnel of the Kubernetes API. `--public` and `--nlb` are plain HTTP on the load balancer | No domain name is needed | `--ingress-host` with a certificate from AWS Certificate Manager or cert-manager, as in the [2048 tutorial](install-game-2048.md) |
| [REL09-BP01] Identify and back up all data that needs to be backed up | No backup. The data of a demo is sample data | It is created again by the install | The [Velero demo](backup-restore.md) shows a backup to Amazon S3 and a restore |
| [COST07-BP01] Perform pricing model analysis | On-Demand capacity | Nothing is interrupted in the middle of a presentation | Spot for what can be interrupted, a Savings Plan for what always runs |

## Demo by demo

"Follows" names what the demo is a good example of. "Deviates" adds to the table above, it does not repeat it.

| Demo | Follows | Deviates, on purpose | For a workload that stays |
|---|---|---|---|
| Karpenter scaling | [PERF02-BP04]: nodes follow the Pods that are waiting, and go when they are empty. The node role joins the cluster through an EKS access entry | | Limits on the NodePool, and a disruption budget |
| Sample app without a public URL | [SEC05-BP01]: nothing is exposed | | |
| Sample app behind a load balancer | The exposure is a flag, not a default | Plain HTTP on an internet-facing load balancer | The [tutorial with a certificate](install-game-2048.md) |
| Online store with microservices | The store is private by default | The databases run in Pods, with the data in the cluster | Managed databases, as the Retail Store Sample App documents |
| Modern .NET on Linux, Graviton and Windows | [SUS03-BP04]: the same image on Graviton. The Pod has a memory limit and .NET reads it | | |
| A complete .NET store | The volume of the database is encrypted | The password of the administrator is on the command line. One PostgreSQL Pod on one volume, in one Availability Zone | Amazon RDS |
| Observability with Prometheus and Grafana | [REL06-BP01] | One replica of Prometheus, and the password of Grafana on the command line | Amazon Managed Service for Prometheus, which the catalog installs with `kube-prometheus-stack-amp` |
| Cost by namespace with OpenCost | [COST02-BP02]: cost by namespace and workload | The UI and the API have no login. They are not exposed | An Ingress with authentication in front, or the API only inside the cluster |
| Cost with Kubecost | [COST02-BP02]: cost by namespace and workload | The UI has no login. It is not exposed. The cost data is on volumes in the cluster, in one Availability Zone | `kubecost-eks-amp`, which keeps the metrics in Amazon Managed Service for Prometheus, and an Ingress with authentication in front |
| GitOps | [REL08-BP05]: changes come from Git | The password of the administrator is on the command line | Single sign-on |
| Graviton nodes | [SUS03-BP04], [PERF02-BP01] | | |
| Windows containers | The Windows nodes have a taint, so a Linux Pod cannot land on them by accident | | |
| EKS Hybrid Nodes | The role of the hybrid nodes gets an access entry of the type made for it | Only the AWS side is created. No machine is joined, so the network between the sites is not exercised | A VPN or AWS Direct Connect, and the checks of the [EKS Hybrid Nodes documentation](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-overview.html) |
| EKS Auto Mode | [SEC06-BP02], [PERF02-BP04]: AWS runs the nodes, replaces them and adds them when Pods need them. The volumes are encrypted by default | | |
| In-place Pod resize and rightsizing | [PERF02-BP03]: requests follow what the Pod uses | Resource optimization of Auto Mode is a preview | Start in the mode that only recommends |
| Nitro Sandbox for a Pod | [SEC05-BP02]: a Pod that should not reach the network has no network, and each sandbox has a kernel of its own | | |
| Sandboxes for AI agents in a second | [SEC05-BP02]: code written by an agent runs in a sandbox of the pool, which has no network | | |
| Rancher | TLS from the first minute | The certificate is signed by Rancher itself, so the browser warns. The first password is on the command line | A host name of your own with a public certificate |
| Write your own operator | [COST03-BP02]: a workspace is deleted when its time is over, with everything in it. [REL12-BP05]: a troubleshooting lab that breaks an application on purpose and checks the fix | The database of a workspace keeps its data on the disk of its Pod. No admission webhook | A managed database for anything that has to last, and the manager in the cluster with the roles of the project |
| An AI agent drives eksdemo | [AGENTSEC04-BP02], [AGENTREL02-BP05]: the server only reads and plans. It changes something only when started with the flag that allows it, and a plan is always a dry run. [AGENTSEC02-BP01]: a tool cannot leave its command | The server runs with your AWS credentials, not with a role of its own ([AGENTREL02-BP02]) | Start it with a profile that can do only what the agent should do |
| AI agents that operate the cluster | [AGENTSEC04-BP02]: in the agents that come with kagent, each call of a tool that changes the cluster waits for your approval. [SEC02-BP02]: the Bedrock key is temporary, 12 hours at most | The key has, for Amazon Bedrock, the permissions of whoever ran the install ([AGENTREL02-BP02]), because kagent 1.1.0 cannot use an IAM role | A role for the agents, when kagent can sign with one |
| An open LLM on a GPU node | [PERF02-BP05]: the GPU exists while the model does. [SEC05-BP01]: the API is a `ClusterIP` and no flag makes it public | The API has no authentication. The model comes from Hugging Face at every start, and the `kimi` preset runs code that comes with the model | A gateway with authentication, and the model in a bucket or a volume of yours |
| Distributed training on GPU nodes | [PERF02-BP05], [PERF02-BP04]: the GPU nodes exist while the job does. [COST03-BP02] | On-Demand GPU instances. The data is downloaded by each Pod, and the model is not saved | Spot for training that can restart from a checkpoint, and the data and the checkpoints on Amazon S3 |
| Your own API with kro and ACK | The API hides the AWS details from who uses it | The ACK controller of Amazon S3 has the managed policy `AmazonS3FullAccess`, which is what its project recommends | A policy limited to the buckets of the platform |
| Your own API with Crossplane | The uninstall stops while a bucket still exists, so nothing is orphaned | The Amazon S3 provider has the managed policy `AmazonS3FullAccess` | A policy limited to the buckets of the platform |
| OpenTofu from Git | [SEC03-BP01]: the role of the runner can only touch resources named `eksdemo-tofu-*`. A change made by hand is undone, and `--manual-approval` waits for a person | The state is a Secret in the cluster | A remote state with locking |
| Promotion from stage to stage with Kargo | [OPS03-BP02]: a version reaches production only after it ran in dev and in staging, and a promotion that skips a stage is refused. [REL08-BP05]: a promotion is one call, the same for every stage | The promotion changes the Application in the cluster, with no Git commit. The API has no TLS and is reached with `kubectl port-forward` | A promotion that commits to Git, a verification between stages, and single sign-on |
| Policy guardrails | [SEC01-BP05]: a control that is code, applied by the cluster to everyone | One policy, as an example | The policy set of your organization, in audit mode first |
| Backup and restore | [REL09-BP01], [REL09-BP04]: the restore is part of the demo, not a promise. The role reaches one bucket | | A schedule, and a restore test on a calendar |
| Scale to zero on a queue | [SUS02-BP01], [PERF02-BP04]. [SEC03-BP01]: the operator and the workers have a role each, and neither can do what the other does | | |
| Canary release with Argo Rollouts | [OPS04-BP01]: a new version takes traffic in steps, with a pause at each | The steps are promoted by time, not by a metric | An analysis step that reads a metric and rolls back |
| A canary that rolls itself back | [OPS04-BP02]: the rollback is automatic, decided by a metric of the new version. [OPS04-BP01]: both a good and a bad release were run | The 25% of the first step got the errors of the bad version for about 50 seconds | Traffic splitting, so that the first step is 1% of the requests, and more than one metric |
| A service mesh with no sidecar | [SEC09-BP02], [SEC09-BP03]: the traffic between the Pods is encrypted and each end proves who it is. [SEC05-BP02]: who may call the backend is a rule about identity | One namespace, and rules at the connection level only | The mesh for every namespace with workloads, and a certificate authority of your own in place of the one `istiod` creates |
| Network policy and flows with Cilium and Hubble | [SEC05-BP02]: who may call a service is a rule about the identity of the caller, not about an address. [SEC05-BP03]: the traffic that is allowed is inspected, by HTTP request and by DNS name | One namespace. Hubble keeps the last flows in the memory of each node and exports nothing. Cilium runs next to the VPC CNI, so its gateway and its mesh are not there | Policies for every namespace with workloads, a default that denies, and the flows of Hubble exported to where the logs of the cluster go |
| Policy guardrails with OPA Gatekeeper | [SEC01-BP05], [FND05-BP01]: the control is code, and a rule in dry run lists what already breaks it before it refuses anything | Two constraints, as an example | The policy set of your organization, each rule in dry run first |
| Runtime security with Falco | [FND05-BP07]: what a container does after it starts is watched, and an alert names the Pod, the file and the process | The web UI has no login and is reached with `kubectl port-forward`. The alerts stay in memory, in the cluster | The alerts sent to where the team already looks, and Amazon GuardDuty Runtime Monitoring for detection as a managed service |
| Break it on purpose with Chaos Mesh | [REL12-BP04]: a fault is injected on a schedule and its effect on the users is counted | The dashboard has no login and is reached with `kubectl port-forward`. One kind of fault | Experiments with a stop condition, and AWS Fault Injection Service for faults on AWS resources |
| Functions that scale to zero | [SUS02-BP01], [PERF02-BP04]: capacity follows the requests, down to no Pod at all. [COST03-BP02] | The first request after a pause waits for a Pod, one to four seconds in the runs | A minimum of one Pod for the services where that wait is not acceptable |
| A virtual machine next to the Pods | [PERF02-BP01]: a workload that cannot be a container yet runs as a virtual machine, on the same cluster and behind the same Services | The machine has no persistent disk and no live migration. The node with nested virtualization runs for as long as its node group exists | Amazon EC2 for a virtual machine that does not need to be next to the Pods |
| Linux and Windows virtual machines next to the Pods | [PERF02-BP01]: a Windows workload that cannot be a container yet runs as a virtual machine, on the same cluster and behind the same Services | An evaluation image of Windows Server, good for 180 days. The password of the Administrator is in a Secret of the cluster. One disk on one EBS volume, in one Availability Zone, and no live migration | Amazon EC2 for Windows, with a license and with patches by AWS Systems Manager, unless the machine has to be next to the Pods |
| Security posture with Kubescape | [SEC01-BP02], [FND05-BP06]: the workloads are checked against published hardening frameworks, and a fix is verified by scanning again | Configuration scans only: no image vulnerability scan and no node agent. The results are in memory | The scans on a schedule with the results kept, and the vulnerability scan |
| A volume that survives its node | [REL11-BP03]: the Pod and its volume move to another node with no hand on them, and the lost copy is rebuilt | The uninstall is allowed from the start, and it deletes every volume. Volumes on the root disk of the nodes | Amazon EBS or Amazon EFS for data that has to outlive the cluster. Dedicated disks for Longhorn |
| Traces with no code change | [OPS01-BP04], [REL06-BP07]: every request is traced across the two services, with no change to their code | Jaeger keeps the traces in memory and has no login. Every request is sampled | The collector sending to AWS X-Ray or a managed backend, and a sampling rate |
| An IAM role for one Pod | [SEC03-BP01], [FND02-BP10]: two Pods on the same node, and only one can call AWS | | |
| Browser IDE for the demo | No inbound access: the IDE is reached through AWS Systems Manager. IMDSv2, an encrypted volume, a password kept in AWS Secrets Manager ([SEC02-BP03]), and it stops when idle | `--policy-arn` gives the IDE the AWS permissions you choose, and a broad policy is your decision | The narrowest policy the demo needs |
| Clean up | [FND01-BP04], [COST03-BP02] | | |

## What this review changed

Two things were cheap to fix and were fixed in v0.25.0:

* **The default StorageClass on node groups was not encrypted.** `eksdemo install storage-ebs-csi` created `gp3`
  as the default class with no encryption, next to `gp3-encrypted`. On EKS Auto Mode the default class was already
  encrypted. Now both are ([SEC08-BP02]).
* **An uninstall that left workloads running.** After `eksdemo uninstall kube-prometheus-stack` the Prometheus
  and the Alertmanager could stay in `Terminating`, with their Pods running, when the operator was gone before it
  released them. The uninstall now releases them and removes the certificate of the admission webhook
  ([COST03-BP02]).

## Before you keep a demo running

A demo that is still there a week later is no longer a demo. If that is the plan, start here:

1. `eksdemo create cluster --public-access-cidrs <your address>/32 --encrypt-secrets <key alias>`.
2. More than one replica, and a PodDisruptionBudget, for what must stay up.
3. No password on the command line: AWS Secrets Manager and the Secrets Store CSI driver.
4. A certificate and a host name for what is exposed.
5. A backup, and a restore that was tried.
6. Read the IAM policy of each role that the installs created, with `eksdemo get iam-role`, and narrow the broad
   ones.

[FND01-BP04]: https://docs.aws.amazon.com/wellarchitected/latest/framework/fnd01-bp04.html
[FND02-BP10]: https://docs.aws.amazon.com/wellarchitected/latest/framework/fnd02-bp10.html
[FND05-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/fnd05-bp01.html
[FND05-BP07]: https://docs.aws.amazon.com/wellarchitected/latest/framework/fnd05-bp07.html
[COST02-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/cost02-bp02.html
[COST03-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/cost03-bp02.html
[COST07-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/cost07-bp01.html
[OPS01-BP04]: https://docs.aws.amazon.com/wellarchitected/latest/framework/ops01-bp04.html
[OPS03-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/ops03-bp02.html
[OPS04-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/ops04-bp01.html
[OPS04-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/ops04-bp02.html
[PERF02-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/perf02-bp01.html
[PERF02-BP03]: https://docs.aws.amazon.com/wellarchitected/latest/framework/perf02-bp03.html
[PERF02-BP04]: https://docs.aws.amazon.com/wellarchitected/latest/framework/perf02-bp04.html
[PERF02-BP05]: https://docs.aws.amazon.com/wellarchitected/latest/framework/perf02-bp05.html
[PERF05-BP04]: https://docs.aws.amazon.com/wellarchitected/latest/framework/perf05-bp04.html
[REL06-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/rel06-bp01.html
[REL08-BP05]: https://docs.aws.amazon.com/wellarchitected/latest/framework/rel08-bp05.html
[REL09-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/rel09-bp01.html
[REL09-BP04]: https://docs.aws.amazon.com/wellarchitected/latest/framework/rel09-bp04.html
[REL10-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/rel10-bp01.html
[SEC01-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec01-bp02.html
[SEC01-BP05]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec01-bp05.html
[SEC02-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec02-bp02.html
[SEC02-BP03]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec02-bp03.html
[SEC03-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec03-bp01.html
[SEC05-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec05-bp01.html
[SEC05-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec05-bp02.html
[SEC05-BP03]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec05-bp03.html
[SEC06-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec06-bp02.html
[SEC08-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec08-bp02.html
[SEC09-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec09-bp02.html
[SEC09-BP03]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sec09-bp03.html
[SUS02-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sus02-bp01.html
[SUS02-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sus02-bp02.html
[SUS03-BP04]: https://docs.aws.amazon.com/wellarchitected/latest/framework/sus03-bp04.html
[AGENTREL02-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/agentic-ai-lens/agentrel02-bp02.html
[AGENTREL02-BP05]: https://docs.aws.amazon.com/wellarchitected/latest/agentic-ai-lens/agentrel02-bp05.html
[AGENTSEC02-BP01]: https://docs.aws.amazon.com/wellarchitected/latest/agentic-ai-lens/agentsec02-bp01.html
[AGENTSEC04-BP02]: https://docs.aws.amazon.com/wellarchitected/latest/agentic-ai-lens/agentsec04-bp02.html
