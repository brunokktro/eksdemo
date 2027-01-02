# Validated demos

What was run on a real cluster, what was checked, and what was not run. "Validated" here means the commands
were executed and an observable result was checked, for example an HTTP response or a node becoming Ready.
An install that only finishes without error does not count.

## Environment of the run of 2026-12-10

| | |
|---|---|
| Date | 2026-12-10 |
| Region | us-east-1 |
| Kubernetes | 1.35 (platform version eks.29), created with `eksdemo create cluster` |
| Nodes | 3 x t3.large, Amazon Linux 2023, plus the nodes added during the run |
| `eksdemo` | this fork, built from the commits of 2026-12-10 |

## Validated

| Demo | Version installed | What was checked |
|---|---|---|
| `create cluster` | Kubernetes 1.35, AL2023 | 3 nodes Ready in about 17 minutes |
| `install karpenter` | Karpenter 1.15.4 | Controller running. `example-inflate --replicas 12` made Karpenter add a node (Spot) and all 12 pods ran. Removing the workload removed the NodeClaim |
| `install aws-lb-controller` | chart 1.9.0, controller v2.9.0 | Controller running. It provisioned the NLB of the next row |
| `install example-game-2048` | NGINX stable, game at a pinned commit | Default: Service type `ClusterIP`, HTTP 200 through `kubectl port-forward`, the game plays in a browser. With `--nlb`: an internet-facing NLB answered HTTP 200. With `--public`: Service type `LoadBalancer`, and the internet-facing load balancer answered HTTP 200. Uninstall removed the load balancers |
| `install kube-prometheus-stack -P ...` | chart 51.2.0 | All pods running. Grafana `/api/health` and Prometheus `/-/ready` answered 200 through port-forward. Services are `ClusterIP` |
| `install argo-cd -P ...` | chart 7.5.2, Argo CD v2.12.3 | All pods running. The server answered 200 on `/healthz` over HTTPS through port-forward. Service is `ClusterIP` |
| `create nodegroup graviton -i m7g.large` | AL2023 arm64 | arm64 node Ready |
| `install kro` | kro v0.10.0 | Controller running |
| `install ack-s3-controller` | chart 1.0.16 | Controller running, with its IAM role for service accounts |
| `install example-kro-webapp` | | The `ResourceGraphDefinition` became Active. A `WebApp` without a bucket got 2 replicas and answered HTTP 200, and no bucket was created. A `WebApp` with `bucket.enabled: true` got an S3 bucket. Deleting both removed the Deployments and the bucket |
| `create vscode -c ... --policy-arn ...` | code-server 4.149.1 and the tools pinned in the template | Stack complete in about 13 minutes. `kubectl get nodes` and `eksdemo get cluster` worked in the IDE terminal. Dark theme, no notification, no dialog. The welcome banner prints in an interactive shell and nothing prints in a non-interactive one |
| `connect vscode` | | The printed URL opened the IDE with no login page and the password left the address bar. A wrong or missing token got the login page. A stopped IDE was started by `connect` |
| IDE idle stop | | The instance stopped itself after the idle timeout with no browser connected |
| `create nodegroup windows` and `install example-windows-iis` | Windows Server 2022 | Windows node Ready, `enableWindowsIpam` set in the `vpc-cni` add-on, IIS answered HTTP 200 inside the pod |
| `create cluster --hybrid-node-cidrs ...` | | The cluster reports the remote node and pod networks, and the IAM role for hybrid nodes exists. No on-premises node was joined |
| `delete vscode`, `delete cluster` | | No cluster and no CloudFormation stack left. With a Karpenter node still running a workload, the node is terminated first |

## Chart versions validated on 2026-12-11

Each application below was installed alone on a Kubernetes 1.35 cluster (3 x t3.large, Amazon Linux 2023, us-east-1),
checked and uninstalled. The check for every row: the Helm release has the chart version of the table, every
Deployment, DaemonSet and StatefulSet of the release rolled out, a container runs the image tag of the table, and
`uninstall` leaves no Helm release. The last column is the extra check, when there is one.

| Demo | Chart | Image tag | Extra check |
|---|---|---|---|
| `install aws-lb-controller` | 3.7.1 | v3.7.1 | `example-game-2048 --nlb` got an internet-facing NLB that answered HTTP 200, and the uninstall removed it |
| `install storage ebs-csi` | 2.69.0 | v1.69.0 | A pod with a `PersistentVolumeClaim` on the default `gp3` storage class became Ready and the claim was Bound |
| `install metrics-server` | 3.14.0 | v0.9.0 | `kubectl top nodes` returned the 3 nodes. Run after removing the `metrics-server` add-on and its objects, see below |
| `install cert-manager` | 1.21.3 | v1.21.3 | |
| `install external-dns` | 1.24.0 | v0.24.0 | |
| `install ingress nginx` | 4.15.1 | v1.15.1 | |
| `install autoscaling keda` | 2.21.1 | 2.21.1 | |
| `install cluster-autoscaler` | 9.61.0 | v1.35.3 | |
| `install kube-state-metrics` | 9.2.0 | v2.21.0 | |
| `install prometheus-node-exporter` | 6.0.0 | v1.13.1 | |

What this run found:

* **`install external-dns` fails with chart 1.24.0 unless `policy` is set.** The chart no longer has a default for
  it. The application now sets `policy: upsert-only`, the default of the earlier chart.
* **`install metrics-server` fails on a cluster created by a current `eksctl`.** Such a cluster already runs
  `metrics-server` as an EKS managed add-on, and Helm refuses to adopt its objects. The install now stops at once
  with a message that names the add-on. The same check covers the other applications that exist as EKS add-ons:
  the EBS, EFS and FSx CSI drivers, `cert-manager`, `external-dns`, `kube-state-metrics` and
  `prometheus-node-exporter`.
* **The AWS Load Balancer Controller needs eight more IAM actions in v3.7.1.** The policy of the application is
  now the one published with that version.
* **Argo CD chart 10.20.9 did not install on that day.** Two attempts failed while Helm created the release
  secret and the custom resource definitions (`http2: client connection lost` and a request timeout). These are
  the largest requests of the install: the ApplicationSet definition alone is 1.5 MB. The run of 2026-12-12
  installed the same chart four times out of four, and it is the default since then.
* **Uninstalling the AWS Load Balancer Controller right after the application that used it leaves two security
  groups in the VPC**: the one of the load balancer and the shared backend one. Measured with v2.9.0 and with
  v3.7.1, so it does not come from the new version. When the controller stayed installed for two minutes after
  the application was removed, it deleted both, and `delete cluster` with v3.7.1 still installed left no stack,
  security group or IAM role. Remove the applications first and give the controller time, or delete the cluster
  with the controller in place.
* **`delete cluster` failed on a network interface that the VPC CNI left unattached.** It happened in one of
  the four cluster deletions of the two runs: the cluster stack ended in `DELETE_FAILED` on a subnet. Deleting the `available` interface
  tagged with the cluster name, then the stack again, finished the cleanup. Since the run of 2026-12-12
  `delete cluster` deletes such an interface itself.

## Chart versions validated on 2026-12-12

Same kind of cluster and the same checks for every row as on 2026-12-11. The rows from `install kro` down were run
with a binary built on the Helm 3.22.2 library, which reads HTTP repositories and OCI registries through new code.

| Demo | Chart | Image tag | Extra check |
|---|---|---|---|
| `install headlamp` | 0.46.0 | v0.46.0 | The page answered HTTP 200 through `kubectl port-forward`. Installed again with the Helm 3.22.2 library and listed by `get application` |
| `install istio base` | 1.32.1 | | Installed before `istiod`, as its custom resource definitions |
| `install istio istiod` | 1.32.1 | 1.32.1 | A pod in a namespace labeled `istio-injection=enabled` got the `istio-proxy` sidecar and became Ready. The same pod in a namespace without the label got none |
| `install kro` | v0.10.0 | v0.10.0 | Chart from an OCI registry |
| `install karpenter` | 1.15.4 | 1.15.4 | Chart from an OCI registry. The default NodePool was created, and `example-inflate --replicas 12` made Karpenter add a node with 12 of 12 pods running |
| `install argo-cd -P ...` | 10.20.9 | v3.6.6 | Installed three times in a row, 35 to 41 seconds each. Every time `/healthz` answered 200 over HTTPS, the admin login worked with the password of the install and was refused with a wrong one, and the Service was `ClusterIP`. `--use-previous` (chart 7.5.2, v2.12.3) passed the same checks |

## Chart versions validated on 2026-12-13

One cluster in us-east-2 with a managed node group (Kubernetes 1.35, three `m5.large` on Amazon Linux 2023). Each
application was installed alone with the new pin, every workload of its Helm release had to roll out with the image
tag of the pin, and the uninstall had to leave no release. Before each bump, every key that the application sets
was checked against the default values of the new chart version and of its subcharts.

| Demo | Chart | Image tag | Extra check |
|---|---|---|---|
| `install policy opa-gatekeeper` | 3.24.0 | v3.24.0 | The `psp.enabled` value was removed: the chart no longer has it |
| `install secrets store-csi-driver` | 1.6.2 | v1.6.2 | |
| `install secrets store-csi-driver-provider-aws` | 3.2.0 | 3.2.0 | The new chart brings the CSI driver as a subchart, which chart 0.3.9 did not. It is turned off, because the driver is an application of its own here |
| `install storage ebs-csi` | 2.70.0 | v1.70.0 | A pod with a volume claim on the `gp3` class became Ready |
| `install storage efs-csi` | 5.0.0 | v4.0.0 | `replicaCount` moved to `controller.replicaCount` |
| `install storage fsx-lustre-csi` | 1.20.0 | v1.12.0 | |
| `install autoscaling vpa` | 5.2.1 | 1.7.1 | |
| `install goldilocks` | 11.3.2 | v4.16.3 | |
| `install policy kyverno` | 3.10.0 | v1.20.0 | Chart 3 has one section for each controller. The service account name moved to `admissionController.rbac.serviceAccount.name`, and the images are the ones of the chart |
| `install example-podinfo` | 7.0.0 | 7.0.0 | |
| `install argo workflows` | 2.0.21 | v4.1.7 | |
| `install velero` | 12.2.5 | v1.18.2 | The default of `--plugin-version` is now v1.14.5, the AWS plugin for Velero 1.18 |
| `install kube-prometheus stack -P ...` | 96.2.1 | v0.95.2 | From chart 51.2.0. The 5 workloads of the release rolled out |
| `install vault` | 0.35.0 | 2.2.2 | With `install storage ebs-csi` first: the Pod ran with its volume bound, `vault status` showed version 2.2.2, sealed and not initialized, and after `vault operator init` and `unseal` the Pod was Ready |

Three things this run showed that are not about the charts:

- Vault needs a volume. On a cluster without the EBS CSI driver its Pod stays `Pending`, with the old chart
  (0.28.0) as with the new one. A fresh Vault is sealed, so its Pod is not Ready until it is initialized.
- `install karpenter` and every other chart from `public.ecr.aws` failed with `403 ... Your authorization token has
  expired` because of an old Docker login for `public.ecr.aws` on the workstation. A new login
  (`aws ecr-public get-login-password --region us-east-1 | helm registry login public.ecr.aws -u AWS --password-stdin`)
  or `docker logout public.ecr.aws` fixes it. `eksdemo` now recognizes this error, logs out and tries again by
  itself. The check of the error text has a unit test; the retry was not run again against an expired login.
- `uninstall karpenter` left the NodePool and the EC2NodeClass in the cluster. With `--delete-dependencies` the
  node role stayed in the account, and a later `delete cluster` stopped after 5 minutes
  ([issue 40](https://github.com/brunokktro/eksdemo/issues/40)). Fixed and run again, see the next section.

Not bumped, because the new chart needs more than new values: `falco` (the event generator is a chart of its own
now) and `k8sgpt-operator` (the service account values are gone). The list of what is still behind is in
[CATALOG-STATUS.md](CATALOG-STATUS.md).

## Chart versions validated on 2026-12-13, second run

A second cluster of the same kind (us-east-2, Kubernetes 1.35, three `m5.large`), with the same checks as above.

| Demo | Chart | Image tag | Extra check |
|---|---|---|---|
| `install aws-fluent-bit` | 0.59.0 | 3.5.12 | From chart 0.24.0 and image 2.31.5. The image is the AWS for Fluent Bit one, so its tag is not the application version of the chart. It created its two log groups in CloudWatch Logs, with 11 and 13 log streams, one per Pod. The uninstall keeps the log groups |
| `install container-insights-adot-collector` | 0.22.0 | v0.37.0 | The `fluentbit.enabled` value was removed: the chart no longer has it |
| `install consul` | 2.1.1 | 2.1.1 | With `install storage ebs-csi` first, for the volume of the server |
| `install crossplane-core` | 2.5.0 | v2.5.0 | From major 1 to 2. The AWS provider family package was installed after the chart and its Pod ran |
| `install spark-operator` | 2.6.1 | 2.6.1 | `install example-spark-pi` ran to `COMPLETED` in 65 seconds and the driver printed `Pi is roughly 3.144035720178601` |
| `install storage-openebs` | 3.10.0 | | |
| `install linkerd-crds` | 2026.12.3 | | |
| `install linkerd-control-plane` | 2026.12.3 | edge-26.12.3 | With `linkerd-crds` installed first |
| `install flux-controllers` | 2.20.0 | | The 6 controllers of Flux v2.10.0 rolled out |
| `install flux-sync --git-url ...` | 1.16.0 | | With the controllers installed: the kustomization of a public repository was applied, its Deployment had 1 available replica, and the uninstall pruned it |
| `install ingress-emissary` | 8.12.2 | 3.12.2 | On a cluster that never had Emissary: the install now waits for the Deployment that serves the CRDs |
| `install kube-prometheus-stack-amp -P ...` | 96.2.1 | v0.95.2 | The 5 workloads rolled out and the workspace of Amazon Managed Service for Prometheus was created. That metrics reach the workspace was not checked |
| `install cilium` | 1.20.5 | v1.20.5 | Chained to the VPC CNI, with the values the Cilium guide gives for this version (`routingMode: native`, `cni.exclusive: false`). A new Pod resolved a Service name and the agent reported `OK` |

What this run showed besides the versions:

- `install flux-controllers` could not run at all: it stopped with `version is locked and cannot be changed` even
  without the version flag. `install flux-sync` had a tab character in its values. Both are fixed.
- `install example-spark-pi` right after `install spark-operator` fails with `x509: certificate signed by unknown
  authority`: the webhook of the operator is not ready yet. Wait for the Pods of the operator, run
  `uninstall example-spark-pi` to remove the failed release, and install again.
- After `uninstall cilium`, new Pods on the same nodes stay in `ContainerCreating`. The uninstall leaves the file
  `/etc/cni/net.d/05-cilium.conflist` on every node, and it still sends new Pods to the Cilium plugin. On a node
  where the file was removed a new Pod ran, and on a node that still had it a new Pod did not. Remove it with
  `kubectl debug node/<node> --image=public.ecr.aws/docker/library/busybox:stable -- rm /host/etc/cni/net.d/05-cilium.conflist`
  for each node, or replace the nodes.
- `uninstall crossplane-core` left the Pod of the AWS provider family in the `crossplane` namespace.
- The Bitnami applications cannot start as they are: `example-wordpress`, `ingress-contour`, `keycloak-amg` and
  `example-ghost`. Their charts point to images under `docker.io/bitnami`, which answer 404 now (checked for
  `bitnami/wordpress:6.0.1` and `bitnami/mariadb:10.6.8-debian-11-r20`, the two images of `example-wordpress`; the
  same tags exist under `bitnamilegacy`). See [issue 42](https://github.com/brunokktro/eksdemo/issues/42).

Not bumped, with the reason: `falco` and `k8sgpt-operator` (above), `kubecost-vendor` (8 of the 11 values it sets
are gone in chart 2.9.7), `adot-operator` (the operator image of ADOT is at 0.158.0, behind the chart, and 8 image
tags move together), `harbor` (its test needs an Ingress with a host name) and the three Bitnami charts.

## Karpenter uninstall validated on 2026-12-13

On the cluster of the second run of chart versions, with the fix of
[issue 40](https://github.com/brunokktro/eksdemo/issues/40):

| What was run | Result |
|---|---|
| `install karpenter`, 5 Pods that only fit on a new node, then `uninstall karpenter --delete-dependencies` with the node of Karpenter still running | Returned in 66 seconds. The NodePool, the NodeClaim, the EC2NodeClass, the EC2 instance, the instance profile, the node role, the controller role, the queue, the 4 rules and the 3 stacks were gone |
| `install karpenter` again, then `helm uninstall karpenter` by hand, which leaves the EC2NodeClass with its finalizer and no controller, then `delete cluster` | `delete cluster` printed that the controller was not running, removed the finalizer, deleted the instance profile and went on, with no 5-minute wait. It returned in 721 seconds, and the check of the account found no stack, role, instance profile, instance, volume or VPC of the cluster |
| On the cluster of the third run: `install karpenter`, a node of Karpenter running, then `helm uninstall karpenter` by hand, then `delete cluster` | It stopped after 2 seconds with `the Karpenter controller is not running and 1 NodeClaim(s) exist`, and marked nothing for deletion. After `eksdemo install karpenter` again, `delete cluster` went through |

## Validated on 2027-01-02, v0.32.0: the command line, load balancers inside the VPC, Pod Identity, add-ons, and five new things to install

Two clusters in us-east-2 on Kubernetes 1.37, created with the binary of v0.31.1: `eksdemo-a` with a managed
node group of three `m5.xlarge`, `--regional-nat` and `--prefix-assignment` (1228 seconds), and `eksdemo-b`
with `--auto-mode` (802 seconds). Every install, uninstall and delete was done with binaries built from the
source of v0.32.0 as it was written, the last runs with the code that was released. A step that failed for a
reason of the test was run again, and the row has the run that counted. A step that found a defect has the
defect in its row.

**The command line.**

| What | Result |
|---|---|
| A command with no `-c`, two clusters in the Region | `get node` used the cluster of the current kubeconfig context, said so on the standard error, and printed what `-c` prints. With a context of neither cluster it stopped and named both. An `uninstall` and a `delete` stopped whatever the context, before anything was read. `get subnet`, whose `-c` was optional before, listed the subnets of the Region and chose no cluster. 14 checks |
| A command with no `-c`, one cluster in the Region | After the other cluster was deleted: `get node` used the only cluster with a kubeconfig that had no current context. An install, an uninstall and a `delete nodegroup` of a name that does not exist went ahead without `-c`, each with `Using cluster "eksdemo-a", the only one in us-east-2`. A first check used an empty kubeconfig and failed as it fails with `-c`: the cluster has to be in the kubeconfig |
| Colors of `--dry-run` | Five dry runs (ExternalDNS, the game, cert-manager, Kubecost, the zone outage example) through a pseudo-terminal and through a pipe: colors on the terminal, no color code in the pipe, and the text of the terminal with the codes taken out was the text of the pipe. `--no-color`, `NO_COLOR=1` and `TERM=dumb` gave no code. `get -o yaml` has no color. 20 checks |
| `get subnet --show-prefix-count` | The assigned prefixes were the ones that Amazon EC2 lists on the network interfaces, subnet by subnet: 6 in the VPC. An empty `/19` had 510 free blocks. On a `/26` made for the test: empty, 59 free addresses and 2 free blocks. With one address in each of the two, 57 free addresses and 0 blocks, and EC2 answered `InsufficientCidrBlocks` to a request for a prefix. With one address released, 1 block, and EC2 gave that block, `192.168.192.32/28`. Then 0 free and 1 assigned, and EC2 refused again |
| An install right after an uninstall | The defect: an uninstall of the game and, 40 seconds later, an install with `--internal` ended with no Ingress and no error. With the fix the install printed `Waiting for what an uninstall is still deleting (Ingress ingress-2048)...done`, took 27 seconds, and its Ingress was there |

**Load balancers inside the VPC, and Vault over TLS.**

| What | Result |
|---|---|
| `install example-game-2048 -I <host>`, as a control | An internet-facing ALB, 200 from outside the VPC |
| `install example-game-2048 -I <host> --internal` | An internal ALB. The name resolved to private addresses only, 200 from a Pod of the VPC and no answer from outside |
| `install example-podinfo --internal` | An internal NLB, 200 from a Pod of the VPC and no answer from outside |
| `install example-kube-ops-view --internal --nlb` | An internal NLB, 200 from a Pod of the VPC |
| `install argo cd --internal` | An internal load balancer. Its Service had no annotation before |
| `install harbor -I <host> --internal` | An internal ALB. The API of Harbor answered 200 over HTTPS from a Pod of the VPC, with the certificate checked, and did not answer from outside. Run after the EBS CSI driver was installed: the first run, before it, had the volumes of Harbor pending |
| `--internal` with `--public`, and with `--ingress-class nginx` | Both refused before anything was created |
| `install vault --tls` | Node groups and Auto Mode. Install in 9 to 11 seconds. From another Pod: 200 over HTTPS with the authority, curl exit 60 without it, and `Client sent an HTTP request to an HTTPS server` with a 400 for plain HTTP. A Pod answered by its own name. A secret was written and read. The certificate: `CN=vault.vault.svc`, issuer `CN=eksdemo Vault CA`, one year. The uninstall left nothing, the Secret and the volume claim included |
| `install vault --tls --replicas 3` | Install in 11 and 12 seconds. The three Pods joined by themselves, with `vault-0` as the leader. The Service `vault` answered 200 or 429, since it also reaches the standbys. The first run, on Auto Mode, found that the uninstall left the volume claims of Vault: fixed, and run again on the node group cluster |

**Pod Identity, add-ons, and the collector.**

`install <application> --pod-identity`, on the node group cluster, run twice. A Pod with the service account of
the application and a Pod of the same namespace without it each asked AWS who it is:

| Application | A Pod with its service account | A Pod of the namespace without it | At work |
|---|---|---|---|
| `aws-lb-controller` | The role of the association | The role of the node | It created the ALB of an Ingress |
| `external-dns` | The role of the association | The role of the node | It created the DNS record of that Ingress, and the game answered 200 over HTTPS on its name |
| `storage ebs-csi` | The role of the association | The role of the node | A volume was created for a claim and written to |
| `karpenter` | The role of the association | The role of the node | 24 Pods that did not fit: a NodeClaim was ready 46 seconds later, and the log of Karpenter had no denied call |

The first run found that the name of a role longer than 64 characters lost its ending, `.pod-id`, when it was
cut: fixed, and the second run has the names with it. `uninstall --delete-dependencies` of each application deleted its association and its role: at the end the cluster had no association, and the account no role and no stack of them.

`install <application> --addon`, on the node group cluster. After each install the add-on was `ACTIVE` with no
Helm release of the application, and after each uninstall it was gone:

| Application | Add-on | Install | What was checked | Uninstall |
|---|---|---|---|---|
| `metrics-server` | v0.9.2-eksbuild.1 | 42 s | `kubectl top nodes` listed the three nodes. The cluster had it as an add-on since it was created: an install over it was refused, with what to do, and the uninstall removed it | 8 s |
| `kube-state-metrics` | v2.21.0-eksbuild.3 | 26 s | Its Pod ready | 8 s |
| `prometheus-node-exporter` | v1.13.1-eksbuild.1 | 21 s | A Pod ready on each of the three nodes | 8 s |
| `cert-manager` | v1.22.0-eksbuild.1 | 135 s, the role included | A certificate issued, and the service account with the role | 30 s, the role included |
| `external-dns` | v0.24.0-eksbuild.3 | 106 s, the role included | It read the hosted zones with its role | 8 s |
| `storage ebs-csi` | v1.70.0-eksbuild.1 | 72 s, the role included | A volume created on the class of the add-on, `ebs-csi-default-sc`, and written to | 28 s |
| `storage efs-csi` | v4.0.1-eksbuild.1 | 91 s, the role included | The add-on active. No file system was created | 26 s, the role included |
| `storage fsx-lustre-csi` | v1.12.0-eksbuild.2 | 116 s, the role included | The add-on active. No file system was created | 15 s, the role included |
| `storage ebs-csi --addon --pod-identity` | v1.70.0-eksbuild.1 | | The add-on had no role of its own, and a volume was created with the role of the association | 70 s, with the association and the role |

| What | Result |
|---|---|
| `create amp-scraper` on a cluster with the public endpoint only | Refused, with the flag to add. With `--enable-private-endpoint`: 923 seconds, the change of the endpoint included. Both endpoints on after it, and `kubectl` still worked from outside the VPC. The collector had an access entry in the cluster, and no Pod of it ran there |
| The metrics in the workspace | `count(up)` was 15 targets in 6 jobs. `apiserver_request_total` had 617 series, and the namespace of a sample application 151. The metrics that the application itself exposes were not there with the default configuration |
| `create amp-scraper` again | Refused, with the collector that exists |
| `delete amp-scraper --delete-workspace` | 595 seconds. No collector, no workspace and no network interface of the collector left |
| `create amp-scraper` with the private endpoint already on | No flag needed. The collector was active about 10 minutes after the command |
| `delete cluster` with a collector | The collector was deleted first and waited for, 12 minutes, and then the cluster: 905 seconds in all. No collector and no network interface was left, and the workspace stayed, as the command says |

**Five new things to install.** All on the cluster with EKS Auto Mode.

| What | Version | Result |
|---|---|---|
| `install gitea` | chart 12.7.0, Gitea 1.27.0 | 39 seconds, one Pod and one volume claim. A password of 5 characters was refused before the install. A repository was created with the API, cloned and pushed to from a Pod, and a wrong password got a 401. `install argo cd` and an Application on that repository: the ConfigMap of the repository was in the cluster 13 seconds later, `Synced Healthy`, and a second push changed it. The uninstall left nothing, the volume claim included |
| `install argo events` | chart 2.5.1, v1.9.14 | 46 seconds. The uninstall was refused while the example was there, with the objects named. After the example it left nothing, and the definitions were gone |
| `install example-argo-events` | | Refused without Argo Events, with the command that installs it. Event bus, event source and sensor running 35 seconds after the install. A `POST` got `success`, and its ConfigMap was there 2 seconds later with the message of the request. A second request made a second ConfigMap, and a `GET` got a 400. The uninstall deleted the ConfigMaps of the events too |
| `install aws-privateca-issuer --create-ca` | chart v1.14.0 | Refused with no authority, with both flags, and without cert-manager, and the refused install created nothing. Install in 133 seconds, the stack included: an active root authority in short-lived mode, and the issuer `Ready`. Two certificates ready one second after the apply, signed by the authority, for one day. Mutual TLS between two Pods: `hello CN=client.mtls-demo.svc` with the client certificate, 400 without it, curl exit 60 without the authority. The role may use the authorities with the tag of the cluster. `uninstall --delete-dependencies` in 13 seconds left no object, no definition and no role, and the authority was `DELETED`, restorable for 30 days |
| `install ack sqs-controller`, `install ack eventbridge-controller` | v1.11.0 | 43 to 47 seconds each, after `install kro` in 4 to 9. Their uninstall, and the one of kro, leave the definitions of the charts in the cluster, as Helm does: 10 of them |
| `install example-kro-event-queue` | kro v0.10.0 | Three runs. Refused without kro and the two controllers, with the three commands. Install in 9 to 11 seconds, and the URL of the queue and the ARN of the rule in the status of the object 11 and 12 seconds after the command. An event of the source of the object reached the queue, and one of another source did not. Sent right after the install the event was lost in two runs: sent again it was there 23 seconds after the first, and with the rule two minutes old in 3. A second object, applied by hand, had its queue and its rule 3 and 4 seconds later, and they went with it in 7 and 8. The uninstall took 12 seconds and left no queue and no rule. Two defects found and fixed: the uninstall left the API that kro makes from the definition, and on a cluster where the controllers had been uninstalled, and their APIs were still there, the example was installed with nothing to act on it |
| `install example-nitro-sandbox --confidential` | | The four Pods ready 51 and 88 seconds after the install, in two runs. `kubectl exec` worked in the isolated sandbox and was refused in the confidential one: `policy denied Agent::Action::"Exec"`. Its logs were readable. The same Pod with one word of its command changed, and the same policy: the container never started, `policy denied Agent::Action::"CreateContainer"`, while the phase of the Pod read `Running`. The same Pod in another namespace started: the policy does not name the namespace. The uninstall left nothing |

**Through the MCP server.** 22 checks on each cluster, with the real server over stdio: the new applications in
the catalog, `amp-scraper` among the resources, the plan of each new install and of each new flag, the Secret of
`vault --tls` in the architecture of the install, and `get subnet --show-prefix-count` as JSON. The plans of
`aws-lb-controller --pod-identity` and `storage ebs-csi --addon` were refused on Auto Mode, which does their
job, and printed on the node group cluster.

**The five new demos, on the node group cluster, through the MCP server**: `plan_demo`, `run_demo`, a wait for
the Pods, `cleanup_demo`. By hand they were run on EKS Auto Mode, in the tables above.

| Demo | Commands | Pods ready | Clean up |
|---|---|---|---|
| `kro-event-queue` | 4 in 110 seconds | 4, 188 seconds after the call | 4 commands in 59 seconds, nothing left, and no queue or rule in AWS |
| `argo-events` | 2 in 50 seconds | 7, 143 seconds after the call | 2 commands in 25 seconds, nothing left |
| `private-ca-mtls` | 2 in 270 seconds | 6, 309 seconds after the call | 2 commands in 44 seconds, nothing left, and the authority `DELETED` |
| `gitea` | 3 in 250 seconds: the EBS CSI driver, Gitea, Argo CD | 8, 300 seconds after the call | 3 commands in 76 seconds, nothing left |
| `managed-collector` | 1 in 951 seconds: the private endpoint turned on, the workspace and the collector | No Pod: nothing runs in the cluster | Kept, for `delete cluster` to remove |

**`delete cluster`.**

| What | Result |
|---|---|
| The Auto Mode cluster, with a collector | 905 seconds, 12 minutes of it the collector. Nothing of the cluster left in the account. The workspace of the collector stays, as the command says |
| The node group cluster, with `--regional-nat` and a collector | 1632 seconds: the collector 703, the stack of the gateway 60, the node group 643, and then the cluster. Nothing of the cluster left in the account |
| The order of the delete with a regional NAT gateway | In the run of v0.31.1 the node group took 792 seconds to go with the gateway deleted before it, against 582 and 634 on clusters with no regional gateway. Here, with the gateway deleted before it again, it took 643: inside that range. So the order stays. The binary of this run first tried to delete the node group before the gateway and CloudFormation refused, since `eksctl` protects its stacks from deletion. It went on in the order of v0.31.1, which is what the release does, with no such try |

**Changed logic, checked by mutation.** 21 changes to the new logic (the rule of `-c`, the count of blocks, the
decision to color, the refusals of `--internal`, the wait after an uninstall, the flags of the add-on, the API
that kro leaves, the names in the certificate of Vault, the applications with `--pod-identity`), each applied
alone to a copy of the source: the unit tests failed for all 21.

**Not run.** `--pod-identity` on an application other than the four that have the flag, and on EKS Auto Mode, which
does the job of three of them. `--addon` on EKS Auto Mode, a file system behind the add-ons of EFS and of FSx
for Lustre, and `--addon-config` with values other than the ones the install sets. `--internal` on EKS Auto
Mode. `vault --tls` behind an Ingress. `create amp-scraper --scrape-config` with a file. `install gitea -I`.
`install aws-privateca-issuer --ca-arn`, and a subordinate authority. A Sensor of Argo Events that starts a
workflow. An attestation of a confidential sandbox, and a confidential Pod with a volume or an IAM role. The
colors of `--dry-run` on a Windows terminal. Subnet CIDR reservations in the count of blocks.

## Validated on 2027-01-02, v0.31.1: a cluster with a regional NAT gateway

Two clusters in us-east-2 on Kubernetes 1.37, three zones each, created with `--regional-nat` by a binary built
from the source of v0.31.1: one with a managed node group of three `m5.xlarge` and `--fargate`, one with
`--auto-mode`.

| What | Node group and Fargate | EKS Auto Mode |
|---|---|---|
| `create cluster --regional-nat` | 1245 seconds. The node group was created after the gateway, in 3 minutes | 931 seconds |
| The stack of the gateway | 124 seconds: one NAT gateway and three routes | 109 seconds: one NAT gateway and three routes |
| The VPC | One regional NAT gateway, no zonal one, no Elastic IP address of `eksctl`. The three private route tables had their default route to it, `active` | The same |
| What `eksctl` created before there was a way out | The add-ons `vpc-cni`, `coredns`, `kube-proxy` and `metrics-server`, and the Fargate profile. Once the nodes were there, no Pod of `kube-system` was not running | The cluster, with no node group |
| The nodes | 3 `Ready`, one in each zone | One for each zone that a Pod asked for |
| A Pod in each zone asks which address it goes out as | All three answered. Two zones went out as the address of one of them, the third as its own: the gateway had an address in two zones, 5 minutes after it was created. It had one in the third zone when read again, 16 minutes after it was created | 12 of 12 calls answered, four from each zone, with the same two addresses for three zones |
| A Pod on Fargate | Pulled its image and went out | Not run: Auto Mode has no Fargate profile here |
| `get nat-gateway -c` | Lists it, as `eksdemo-<cluster>-regional` | The same |
| `delete cluster` | The stack of the gateway deleted and waited for, `eksctl` started 80 seconds after the command, which returned in 1083 seconds: 129 for the Fargate profile and 792 for the node group and the rest, against 582 and 634 for the two node group clusters of 2027-01-01. The nodes lose their way to the API server when the gateway goes, before `eksctl` deletes them, which may be the difference: one run, not settled. Nothing of the cluster was left | The stack of the gateway deleted and waited for, `eksctl` started 79 seconds after the command, which returned in 215 seconds. Nothing of the cluster was left: no stack, VPC, network interface, security group, instance, volume, load balancer, role or log group |

**The zone outage on the cluster created with the flag.** The node group cluster, zone us-east-2a off the
network for four minutes with `example-zone-outage --duration 4m`. The install had no note about the zone of a
NAT gateway.

| What | Result |
|---|---|
| Nodes `NotReady` a minute in | 1 of 3, the one of the zone |
| Pods of `web-spread` ready a minute in | 4 of 6 |
| Calls to `web-spread` from the two zones that stayed up | 9 of 636 failed, from second 23 to second 65. In each of the four minutes: 8 of 70, 1 of 54, 0 of 55, 0 of 60 |
| Calls to `web-onezone`, whose Pods are all in the zone, from the two zones that stayed up | 214 of 636 failed, from second 21 to second 265 |
| After the experiment | `completed`, the network ACLs as before, 3 nodes `Ready` |

It is the result of the regional gateway of 2027-01-01, whose routes were changed by hand: 1 of 3 nodes, 4 of 6
Pods, the last call that failed 63 seconds in.

**Not run, or refused.**

| What | Result |
|---|---|
| `--regional-nat` with `--private`, and with `--ipv6` | Refused before anything is created, each with its reason |
| A cluster with no flag | The configuration that `eksdemo` gives `eksctl` is the one of v0.31.0, in seven combinations of flags, but for the version tag |
| An outage of the zone whose address another zone goes out as | Not run. In the outage above the two zones that stayed up had their own address |
| `--regional-nat` with `--hybrid-gateway`, `--capacity-reservation-id` or `--enable-efa` | Not run |
| A create that fails between the steps | Not run on a cluster. The error of the second step says that the cluster is up with no NAT gateway and how to delete it, the one of the third that the node group is missing and the command that creates it |

## Validated on 2027-01-01, v0.31.0: a Service across two clusters, the bill in Kubecost, a regional NAT gateway

Three clusters in us-east-2 on Kubernetes 1.37, created with `eksdemo` 0.30.0: two with a managed node group
(three `m5.xlarge` each), the second one with `--vpc-cidr 10.80.0.0/16`, and one with EKS Auto Mode. The installs
and uninstalls were done with binaries built from the source of v0.31.0 as it was written, the last ones with the
code that was released.

**A Service across two clusters.** `eksdemo create vpc-peering`, `install cloud-map-mcs-controller` and
`install example-multi-cluster-service`, on the two clusters with node groups.

| What | Result |
|---|---|
| `create vpc-peering` | One CloudFormation stack, created in 23 seconds, the peering `active`. `get vpc-peering` showed it from both clusters |
| What it refuses | Two clusters with the same address range, with the flag that gives the second one another. A cluster peered with itself. A peering with a cluster that it is not peered with, on `get` |
| `install cloud-map-mcs-controller` | 131, 110 and 125 seconds in three runs. The controller and the two Pods of the CoreDNS for the cluster set running, with no restart. The Corefile of the `coredns` add-on had the block for `clusterset.local`, through the configuration values of the add-on, which was active again 12 seconds after the update |
| The role of the controller | Nine calls of AWS Cloud Map. The controller registered, discovered and deregistered with it, and its log had no call that was denied |
| `install example-multi-cluster-service`, one cluster | The client was answered by its own cluster, through `hello.mcs-demo.svc.clusterset.local`, 41 seconds after it started. AWS Cloud Map had the namespace `mcs-demo`, the service `hello` and the two Pods as instances |
| The same on the second cluster | The second cluster was in the answers of the first 19 seconds after the install. In one minute a client had from 19 to 26 answers of one cluster and from 34 to 41 of the other, in four measurements. Each cluster called the Pods of the other by their addresses, over the peering. The client of the first cluster had 10 calls that failed in the 20 seconds after the second one exported, and none after |
| Without `loadbalance` in the CoreDNS of the cluster set | Every client had answers of one cluster only, 120 of 120: the name has an address for each cluster, always in the same order, and a client takes the first. The install has the plugin |
| One cluster with no Pod of the Service | 2 calls failed in each client in the first 11 seconds, when AWS Cloud Map had only the endpoints of the other cluster. From second 28 every answer was of the other cluster. With the Pods back, the cluster answered again 11 seconds later in the other client and 27 in its own |
| Two clusters that export in the same seconds | With the two installs of the example 20 seconds apart, the controller of the second cluster got `DuplicateRequest` on `CreateHttpNamespace` and registered its endpoints 2 minutes and 13 seconds later. Its client was answered by the first cluster meanwhile |
| `uninstall cloud-map-mcs-controller` with the example installed | Refused, with the `ServiceExport` that the cluster still has |
| `uninstall example-multi-cluster-service`, first cluster | The endpoints of the cluster were out of AWS Cloud Map, and the service stayed, with the ones of the other cluster, which the uninstall said |
| The same, last cluster | The service and the namespace of AWS Cloud Map deleted by the uninstall |
| `uninstall cloud-map-mcs-controller --delete-dependencies` | The block out of the Corefile and the add-on with the configuration it had. Nothing left: no object in the namespace, no definition of the API, no cluster role, no release, no IAM role. A new Pod resolved a name of the cluster |
| On EKS Auto Mode | Refused before anything is created: CoreDNS has no Corefile to change there |
| The example with no controller, a name of a cluster set that is not a name | Both refused |
| The clean up of the tutorial, the two uninstalls with no wait between them | The example in 10 seconds and the controller in 19 and 20, on both clusters, and nothing left in either or in AWS Cloud Map |
| `delete vpc-peering`, and `create vpc-peering` again | The stack and the peering gone, `get vpc-peering` with nothing to show, and the peering created again in 22 seconds |
| Through the MCP server | `run_demo multi-cluster-service`: two commands in 120 and 130 seconds, the Pods ready 137 and 136 seconds after the call, and `cleanup_demo` of two commands in 41 seconds with nothing left |
| The first build, through the MCP server | `cleanup_demo` failed: it runs the two uninstalls back to back, the `ServiceExport` took 11 seconds to go, and the uninstall of the controller found it and refused. And the namespace that the controller had asked AWS Cloud Map for, less than a minute before, was created after the uninstall had looked, so it was left, empty. The uninstall of the example now waits for the `ServiceExport` to be gone, and for a namespace that is on its way |

**The bill in Kubecost.** The Cost and Usage Report of an organization, in its payer account, read from a
cluster of a member account, and the Spot data feed of that account.

| What | Result |
|---|---|
| The stack of `examples/kubecost/cur-athena-access.yaml`, in the payer account | Created in 38 seconds. The crawler made one table of the Parquet files of the report in 43 seconds: 339 columns, partitioned by year and month |
| `install kubecost eks` with the flags of the report and of the feed | Two roles: the service account `kubecost` may assume the role of the payer account, the one of the agent may read the bucket of the feed. The cluster controller, which the chart gives the annotations of the first one, has no role |
| The report in Kubecost | `/model/cloudCost/status`: `Connection Successful`, with the role it assumed. The first pass took 3 minutes and 26 seconds, one Athena query of about 19 seconds for each week, and covered 92 days. `/model/cloudCost` had the seven accounts of the organization, 28 services of the account of the cluster, and each instance and NAT gateway of it. Amazon EKS of that account had a Kubernetes share of 1, the account 0.10 |
| The Spot data feed, with the chart as it is | The agent logged `no such field: SpotDataBucket` and kept public prices: chart 3.3.2 writes `spotDataBucket` and agent 1.0.34 reads `awsSpotDataBucket` |
| The same with the patch of the install | The ConfigMap of the agent had `awsSpotDataBucket`, `awsSpotDataRegion` and `awsSpotDataPrefix`, the agent logged its configuration as updated, and no key was refused |
| A Spot node priced from the feed | Not seen. A Spot node of Karpenter was in the cluster, and the feed had delivered no file yet when the run ended: it delivers about once an hour |
| The same cluster with no flag, as a control | No role on any service account, no key of the feed in the ConfigMap of the agent, `/model/cloudCost/status` an empty list, and no patch in the dry run |
| Flags that do not go together | Refused: a table with no database, and a report of another account with no role to assume |
| `uninstall kubecost eks --delete-dependencies` | Both roles deleted, nothing left in the namespace |
| A report in the account of the cluster, with `--cur-bucket` | Not run. The policy of that case is covered by the unit tests only |

**The zone outage with a regional NAT gateway.** On the EKS Auto Mode cluster, with a node in each of three
zones: the zone of the one NAT gateway that `eksctl` created, off the network for four minutes, with the routes
on that gateway and then on a regional one.

| What | One NAT gateway, in the zone that goes down | Regional NAT gateway |
|---|---|---|
| Nodes `NotReady` a minute in | 3 of 3 | 1 of 3 |
| Pods of `web-spread` ready a minute in | 0 of 6 | 4 of 6 |
| Calls to `web-spread` that failed from the zones that stayed up, in each of the four minutes | 10 of 68, 13 of 30, 8 of 33, 12 of 31 | 6 of 62, 1 of 52, 0 of 60, 0 of 55 |
| The last call that failed | 262 seconds in | 63 seconds in |

The regional gateway was `available` 137 seconds after `aws ec2 create-nat-gateway --availability-mode regional`,
in two zones, and in the third 969 seconds after it. One request from the third zone failed 20 seconds after the
routes changed. Its three addresses did not count for the quota of Elastic IP addresses. With the routes back on
the first gateway it was deleted in 59 seconds, and the VPC was as `eksctl` made it. The install of the example
reads the routes: with them on the regional gateway it had no note about the zone of a NAT gateway, and the
released v0.30.0 still had it. The minute before the outage with one gateway had failed calls of probes that
had just started, which the numbers above leave out.

**Half of the nodes on EKS Auto Mode.** Three ways to terminate an instance of Auto Mode, all refused. The
experiment of v0.30.0, which finds the nodes by tag: `Target resolution returned empty set`. The same with the ARN
of an instance as its target: `Not enough privileges to perform the required action`. `aws ec2 terminate-instances`
with the administrator role: `explicit deny in a resource-based policy`. Then two of the three NodeClaims of the
`general-purpose` pool deleted at the same moment: `web-spread` had 2 of 6 Pods ready at 2 seconds and 6 of 6 at
24, with six nodes in the cluster, and four nodes at 58 seconds. 2 of 865 calls failed for each application,
between second 36 and second 37.

**The install test without Docker.** `brew install` of the released v0.30.0 and the upgrade from the upstream
formula, in a clean Homebrew image, as four AWS CodeBuild builds on x86_64 and on Arm: 4 of 4 passed in 74
seconds.

## Validated on 2026-12-31, v0.30.0: a zone that goes down, traces in four languages, the network costs of Kubecost

Two clusters in us-east-2 on Kubernetes 1.37: one with a managed node group (three `m5.xlarge`, one in each zone,
created in 1217 seconds) and one with EKS Auto Mode (823 seconds). Both have the VPC that `eksdemo create cluster`
makes, with one NAT gateway, and the API server on its public endpoint. The installs and uninstalls were done with
binaries built from the source of v0.30.0 as it was written, the last ones with the code that was released. Where
two numbers are given, the first is of the node group cluster and the second of EKS Auto Mode.

**A zone goes down.** `eksdemo install example-zone-outage`, then the experiments of AWS Fault Injection Service
through `eksdemo create fis-experiment`. The probes are the ones of the example, in the zones that stayed up.

| What | Result |
|---|---|
| `install example-zone-outage` | The command in 42 and 74 seconds, every Pod ready 51 and 93 seconds after it. The zone it chose was not the one of the NAT gateway, and it said which one that is. `web-spread` had 2 Pods in each zone, `web-onezone` its 3 Pods in the zone that goes down, and each zone a probe. Auto Mode had no node in two of the zones before the install, and one in each after it |
| `create fis-experiment zone-outage`, to the end | The experiment ran for 613 seconds and ended `completed`. The node of the zone was `NotReady` at 57 and 58 seconds, its Pods were given up at 363 and 364, and everything was ready at 633 and 638. `web-spread` lost 4 of 1330 and 10 of 1324 calls, all in the first 67 seconds. `web-onezone` lost 293 of 1330 and 314 of 1324, every call until 365 and 368 seconds. The network ACLs of the VPC were the same after it as before |
| Auto Mode during the outage | It asked for a new node in the zone that was down, which joined when the zone came back |
| `delete fis-experiment`, 166 seconds in | The experiment was `stopped`, the network ACLs as before and every node `Ready` 19 seconds later. Node groups |
| A second experiment while one runs, and a name with a typo | Both refused: the first with the experiment that runs and how to stop it, the second with the names that the cluster has |
| `create fis-experiment half-the-nodes` | Node groups: one node of three terminated, the experiment `completed` in 24 seconds, a new node in the cluster at 73 seconds and three `Ready` at 89. 1 call of 823 failed for `web-spread`, none for `web-onezone` |
| `half-the-nodes` on Auto Mode | With the first build the experiment was created, started, and ended `failed` in 22 seconds with `Target resolution returned empty set`: the instances of Auto Mode are hidden from a search of the instances of the account. The install now leaves the experiment out on Auto Mode and says so, and the stack had one template there |
| `--chaos-mesh` | The fault was created paused: 45 seconds later no Pod was cut and no call had failed. With the pause taken away, `web-spread` had 4 of 6 Pods ready and `web-onezone` none at 11 and 12 seconds, no node was `NotReady` and no Pod was moved. It was held for 180 seconds: `web-spread` lost 2 of 413 and 2 of 405 calls, `web-onezone` 179 of 413 and 174 of 405, every call while it lasted. Every Pod was ready 11 and 7 seconds after the pause was put back |
| `--chaos-mesh` on a cluster with no Chaos Mesh | Refused before anything is created, with the install that is missing. Auto Mode |
| `uninstall example-zone-outage --delete-dependencies` | 8 and 9 seconds, the stack gone 24 and 25 seconds after the command. Nothing left: no Pod, stack, experiment template or role |
| The same, 75 seconds into a zone outage | The uninstall stopped the experiment and waited: the network ACLs were as before when it returned, 12 seconds later, and the stack was gone at 27 seconds. Node groups |
| Through the MCP server | `run_demo zone-outage`: one command in 50 seconds on node groups, Pods ready 68 seconds after the call, and `cleanup_demo` left nothing in 11 seconds. On Auto Mode: 70, 83 and 11 seconds |

**Three things that the first build got wrong, found on the clusters.** The stack was refused by CloudFormation,
`all resources and parameters must have unique names`, after a parameter got the name of a resource. On Auto Mode
with no node in the zone that goes down, the scheduler put no Pod of the two applications there, so the outage
showed nothing: the probes are now a release of their own, one for each zone, installed first and waited for.
And `half-the-nodes` on Auto Mode, in the table above.

**The zone of the NAT gateway.** A run of four minutes on the node group cluster with the zone of the only NAT
gateway: all three nodes were `NotReady` at 132 seconds, `web-spread` lost 49 of 641 calls, and `web-onezone`, which
was in that zone, 131 of 641. That run started the experiment with the AWS CLI, before the command existed.

**Traces in four languages.**

| What | Result |
|---|---|
| `install adot-operator` | 73 and 39 seconds. The operator has the Java agent 2.33.0 and the .NET agent image 1.20.0 |
| `install example-otel` | 13 and 12 seconds, the four services ready 40 and 43 seconds after the command, each with the init container of the agent of its language and no restart |
| One trace across the four | In Jaeger 67 and 74 seconds after the command: seven spans, one root, the four services, made by the agents of Node.js 2.9.0, Java 1.67.0, Python 1.43.0 and .NET 1.21.0 |
| No tracing code | The three source files of the ConfigMap have no mention of OpenTelemetry. The .NET service is the sample image of Microsoft with its own command |
| With the agents that the operator had before | Java: `Failed to export spans. Server responded with gRPC status`, and with HTTP set, no span for the server. .NET: `CLR profiler (64bit) is not found`, with the directory that the image does not have. The services ran and answered in both cases. Auto Mode |
| `uninstall example-otel`, `uninstall adot-operator` | 7 and 8 seconds, 11 and 11. Nothing left in the two namespaces 56 and 57 seconds after the first command, no definition and no webhook |
| Through the MCP server | `run_demo opentelemetry`: two commands in 50 seconds on node groups, 18 Pods ready 124 seconds after the call, cleanup of two commands in 32 seconds with nothing left. On Auto Mode: 60 seconds, 11 Pods at 107 seconds, cleanup in 31 |

**Kubecost.**

| What | Result |
|---|---|
| `install kubecost eks`, what runs | Node groups, with the EBS CSI driver and the retail store. The nine workloads of Kubecost 3.3.2 were running about three minutes after the install: frontend, agent, local store, aggregator, network costs on 3 of 3 nodes, forecasting, cluster controller, cloud cost and the MCP server |
| What each part shows | The allocation by namespace had the store, `kube-system`, Kubecost and what is idle. Every namespace had its bytes sent and received, and `kube-system` and `kubecost` a network cost, for traffic to the internet. Forecasting answered `healthy`. The cloud cost part answered an empty list, with no report configured |
| `uninstall kubecost eks` | 9 seconds, nothing left in the namespace, and no EBS volume of its claims in the account |
| `install kubecost eks-amp --network-costs` | The command in 98 and 97 seconds, everything ready 135 and 146 seconds after it. The agent was on every node, 3 of 3 and 2 of 2, privileged and on the network of the host. The Prometheus of the chart had 38 and 6 series of `kubecost_pod_network_egress_bytes_total` at 150 and 160 seconds, with the labels `internet`, `same_region` and `same_zone`. Eight minutes after the install, on node groups, the allocation had a network cost for `kube-system` and `kubecost`, for traffic to the internet |
| The same with no flag, as a control | Node groups, read 487 seconds after the install: no DaemonSet, no series of the agent in Prometheus, and the allocation had the bytes of each namespace and no network cost |
| `uninstall kubecost eks-amp --delete-dependencies` | Nothing left in the namespace, no EBS volume of its claims, no workspace of Amazon Managed Service for Prometheus and no role, on both clusters |
| `--network-costs --no-prometheus` | Refused, with what to leave out |

## Validated on 2026-12-26, v0.29.0: Cilium, a Windows virtual machine, the operators from an image, and every demo on both kinds of cluster

Three clusters in us-east-2 on Kubernetes 1.37.3: two with a managed node group (three `m5.xlarge`, Amazon Linux
2023, Amazon VPC CNI v1.23.4, created in 908 and 912 seconds) and one with EKS Auto Mode (823 seconds). The installs,
uninstalls and deletes were done with binaries built from the source of v0.29.0 as it was written, the last ones
with the code that was released (the registry of the demos got its `checked` values after them, from these runs). Where two numbers are given, the first is of a node group cluster and the second
of EKS Auto Mode.

**Every demo on the kind of cluster it had no run on.** The compatibility table has a cell for each demo and each
kind of cluster. The runs of v0.27.0 and v0.28.0 had covered each demo on one kind, some on both. This run did the
other kind, through the MCP server: `plan_demo`, `run_demo`, a wait until every Pod was ready, `cleanup_demo`, and a
check that nothing was left in the namespaces of the demo.

| Demos | Cluster | What the run measured |
|---|---|---|
| The 2048 game, canary, canary with analysis, Istio ambient mode | Auto Mode | Commands in 10, 30, 140 and 70 seconds. Pods ready 41, 39, 176 and 113 seconds after the call. Cleanup in 14, 27, 35 and 37 seconds |
| Prometheus and Grafana, OpenCost, each with the store it brings | Auto Mode | Two commands each, in 130 and 20 seconds. 17 and 11 Pods ready 338 and 130 seconds after the call, the nodes for the store included |
| OPA Gatekeeper, Falco with its event generator, the browser IDE, an open LLM on a GPU node | Auto Mode | Pods ready 90, 83 and 441 seconds after the call. The IDE took 840 seconds, as on node groups. The LLM demo skipped the install of Karpenter |
| The 2048 game behind a load balancer | Auto Mode | The install of the AWS Load Balancer Controller was skipped with "the cluster already does the job of this application", and the game was ready 48 seconds after the call. The demo stays one for node groups: on Auto Mode the demo `auto-mode` is the one that shows it |
| Retail store, .NET, Argo CD, OpenTofu, kro and ACK, Crossplane | node groups | Commands in 30, 10, 70, 170, 70 and 90 seconds. Cleanup in 49, 12, 39, 104, 47 and 72 seconds, nothing left |
| Kyverno, Pod Identity, backup and restore, KEDA on a queue, OpenCost with the store | node groups | Commands in 80, 50, 140, 320 and 40 seconds. Cleanup in 90, 19, 32, 68 and 40 seconds, nothing left |
| Write your own operator | both | One command in 30 and 50 seconds, cleanup in 18 and 19 |
| Network policy with Cilium | node groups | Two commands in 40 and 50 seconds in two runs, Pods ready 50 and 59 seconds after the call, cleanup in 25 and 32 |
| Longhorn | Auto Mode | The install stopped in 10 seconds, as its note says |
| Graviton nodes | Auto Mode | The node group was created and its node stayed `NotReady`. See the defects below |

**Cilium, by hand.**

| What | Result |
|---|---|
| `install cilium --hubble` | Returned in 17 and 18 seconds. One agent on each node, Hubble Relay and the Hubble UI ready |
| The Pods that started before | The install named them: 2 in a namespace made before it and 2 in `kube-system`. They had no endpoint of Cilium, and the 4 Pods of the example had one each |
| `install example-cilium` | Pods ready 12 and 14 seconds after the command |
| By identity | The client to the frontend to the backend: `200`. The client to the backend: a timeout |
| By HTTP request | The frontend, `GET /version`: `200`. `GET /env`: `403` |
| By DNS name | The frontend to `aws.amazon.com`: `200`. To `example.com`: a timeout. The client, which has no policy, to `example.com`: `200` |
| Hubble | 34 and 37 dropped flows of the namespace through the relay: denied by policy, an HTTP request dropped with its path, and an egress denied to an address of the internet. The UI answered `200` through `kubectl port-forward` |
| `--no-policy` | The client reached the backend and the frontend read `/env`, both `200` |
| Uninstall of both | 35 and 40 seconds. Before the fix 13 CRDs stayed, and a Pod was still stopping when the command returned. After it: no Pod, CRD, release, ConfigMap, Secret or cluster role |
| The cluster after the uninstall | Three new Pods ready, 12 of 12 requests to a new Service by name, the internet reached. Three Pods that had started under Cilium: the same Pods, no restart, 12 of 12 |
| Negative control | Each check above has a request that must fail next to one that must pass, from the same Pod |

**Cilium, what was tried and is not in the release.**

| What | Result |
|---|---|
| Kube-proxy replacement and the Gateway API, next to the VPC CNI | The GatewayClass was accepted and a `Gateway` with an `HTTPRoute` was programmed, with a `NodePort` Service and no load balancer. With one backend on another node than the caller: 0 of 12 requests through the gateway, 12 of 12 straight to the Service. With a backend on each of the three nodes: 2 and 3 of 12. The identity of the traffic of the gateway is `ingress`, which the policy of the backend has to name |
| The policies after that upgrade, and the cluster after its uninstall | The three rules held. After the uninstall, new Pods started and answered, 12 of 12 |
| Cilium on EKS Auto Mode | The chart installed in 149 seconds by hand and 22 with `eksdemo`. The agents ran on the three nodes, and the rules by identity and by HTTP request held. With the policy of the frontend, the frontend resolved no name: the cluster has no `kube-dns` Service or Pods for the rule to name. The uninstall removed its file from the 3 nodes, and the cluster worked after it |

**A Windows virtual machine.**

| What | Result |
|---|---|
| `install kubevirt-cdi` | 24 seconds for the importer, 75 with the wait for KubeVirt. Four Pods |
| The download of the image | Windows Server 2025, 11.7 GB: 252, 285, 287, 448 and 1,117 seconds in five runs, and 504 in the run through the MCP server. Windows Server 2022, 10.2 GB: 240, 219 and 267 seconds |
| Windows Server 2025 | The machine was running 21 seconds after the download ended (37 in the run that checked the zone), and its page answered 464 seconds after the install command: `Microsoft Windows Server 2025 Datacenter Evaluation, host VM-WINDOWS`. Remote Desktop port open |
| Windows Server 2022, `--use-previous` | The download ended after 219 seconds, the machine was running 2 seconds later, and its page answered 413 seconds after the install command: `Microsoft Windows Server 2022 Datacenter Evaluation, host VM-WINDOWS`. The stop took 13 seconds, the page answered again 24 seconds after the start, and the uninstall left nothing |
| The volume and the node | The rows above this one were measured with the volume asked for at once. After the change, three runs, and in each one the claim was created for the node that runs machines and the volume in the zone of that node: us-east-2c by hand (Windows Server 2025, image imported after 287 seconds, machine running after 324), us-east-2b through the MCP server (Windows Server 2025), and us-east-2a by hand with `--use-previous` (Windows Server 2022, image imported after 267 seconds, machine running after 269, page after 451, Remote Desktop port open). The node group was created again before each run, so the node was in a different zone each time |
| Stop and start | The machine was gone 13 seconds after the stop, and the page answered again 23 seconds after the start |
| Uninstall | The example in 13 seconds, the importer in 75. Nothing left in the namespace, no namespace, CRD or cluster role of the importer, and the EBS volume not in the account |
| What is refused | The example with no importer, and a password of one kind of character, each before anything is created |
| The demo from nothing, through the MCP server | `run_demo` ran its 6 commands in 470 seconds: the node group, the storage driver, KubeVirt, the importer and the two machines. The download ended 504 seconds after the example was installed, and the Windows machine started on the node that runs machines. Both machines answered, with the Remote Desktop port open, at a check made 768 seconds after the example was installed. `cleanup_demo` ran its 6 commands in 484 seconds and left nothing in the namespaces of the demo. The first run of this demo failed, with the defect of the zone of the volume (below) |

**The operators from the image.** The image `ghcr.io/brunokktro/eksdemo-labs-operator:0.1.0` was pulled by a node
with no credential: an anonymous request for its manifest answered `200`, with `linux/amd64` and `linux/arm64`, and
the same request for an image that does not exist answered `403`. `install example-operators` returned in 28
seconds. The scenario went through its three faults and was `Solved` after the three fixes, the last one 3 seconds after
its fix. The workspace with a TTL of 4
minutes was `Expired` with its namespace gone, and the manager logged no error. `uninstall` took 8 seconds and left
no CRD, namespace or cluster role.

**`delete cluster` with a claim alive.** A Pod with a 2 GiB claim was left running, and the cluster deleted.

| Binary | Cluster | The EBS volume after the delete |
|---|---|---|
| v0.28.0 | node groups | `available`, in the account, with no tag of the cluster. The check of the account, which looked for volumes by that tag, passed. Deleted by hand |
| v0.29.0 | Auto Mode | The delete said `Deleted EBS volume vol-... (2 GiB) of the claim keep-data/data`, and the volume was not in the account. The delete took 1,467 seconds, most of them for the node group of the Graviton run, which EKS was still deleting |
| v0.29.0 | node groups | The cluster was deleted with the Windows Server 2022 machine running and a Pod with a 2 GiB claim. The delete said `Deleted EBS volume vol-... (48 GiB) of the claim vms/windows` and `Deleted EBS volume vol-... (2 GiB) of the claim keep-data/data`. The delete took 691 seconds, and neither volume was in the account after it |

**Defects found by the runs, fixed before the release.**

- `delete cluster` left the EBS volumes of the claims that were alive (the table above).
- `uninstall cilium` left 13 CRDs, and returned with a Pod still stopping.
- The install of Cilium, on a cluster with no CRD of Cilium, could not say which Pods had started before: the kind
  of its endpoints is created by its operator a few seconds later. It waits for it. And it counted the Pods of
  Hubble, created by the install itself, as started before.
- The example of Cilium, run by the MCP server right after the install of Cilium, was refused because the agents
  were not ready yet. It waits for them.
- The samples of the operators were in a second Helm release that tried to own the namespace of the first:
  `exists and cannot be imported into the current release`. They do not create it.
- The importer picked a raw block volume and could not open it, and its import waited for a volume that waited
  for a Pod. Its uninstall returned with its namespace still going away, and the next install lost its operator.
  KubeVirt restarted its API after the install of the importer, and a machine created then was refused.
- The first fix for the volume that waited was to ask for it at once. The volume was then created before KubeVirt
  had chosen a node, in any zone. Six runs passed, and none of them recorded the zone of the volume. The
  run of the demo from nothing did not pass: the volume was created in us-east-2a, the only node that runs machines was in
  us-east-2c, and the Windows machine stayed `ErrorUnschedulable` with its image imported. The example no longer
  asks for the volume at once. The machine names the DataVolume, so KubeVirt picks the node first and the volume
  is created in its zone (the row "The volume and the node" above).
- Windows Server 2025 booted with no network on the card that KubeVirt emulates for Windows.
- `create nodegroup` on a cluster created with `--auto-mode` kept waiting for a node that never got ready, and was
  stopped by hand after 10 minutes. It stops in 5 seconds now, with no stack created.

**Still open.** The Gateway API of Cilium, its mesh and Cluster Mesh are not in the fork: they need Cilium as the
only CNI of the cluster, and Cluster Mesh needs two clusters.

## Validated on 2026-12-25, v0.28.0: Kargo, KubeVirt, Kubeflow Trainer, two operators, Rancher from nothing

Three clusters in us-east-2 on Kubernetes 1.37: two with a managed node group (three `m5.xlarge`, Amazon Linux
2023) and one with EKS Auto Mode, created with the binary of v0.27.0 in 14 to 16 minutes each. Two more with a
managed node group were created after those were deleted, for the volumes that the check of the account found. Every install,
uninstall and delete was done with a binary built from the source of v0.28.0. Where two numbers are given, the
first is of a node group cluster and the second of EKS Auto Mode.

**The four new demos, each one run by hand.**

| Demo | Version installed | What was checked |
|---|---|---|
| `install kargo`, `install example-kargo` | Kargo 1.12.10, podinfo 7.1.0 | cert-manager and Argo CD in 200 to 233 seconds, Kargo in 50 to 83. The Warehouse had the Freight of podinfo 7.1.0 after 15 to 19 seconds, and `dev` was running it after 23 to 33, with nobody asking. A promotion straight to `prod` was refused by the API with HTTP 400, `Freight ... is not available to Stage "prod"`, and `prod` stayed empty. Promoted through the API: `staging` ready 9 and 8 seconds after the call with `prod` still empty, then `prod` 4 and 9 seconds after its call. The admin login was accepted and a wrong password got HTTP 403. The UI showed the three Stages `Ready` and `Healthy` with the version |
| A Promotion created with `kubectl` | same | Refused by the webhook of Kargo for the identity that created the cluster: `is not permitted to create Promotions for Stage "staging"`. Promoting is a permission of its own |
| `uninstall example-kargo`, `kargo`, `argo-cd`, `cert-manager` | same | 102 to 114 seconds for the four. No object left in the namespaces `kargo`, `argocd`, `cert-manager` and `kargo-demo-*`, no webhook configuration, no cluster role |
| `create nodegroup --nested-virtualization` | `c8i.xlarge`, Amazon Linux 2023 | `m5.xlarge`, Bottlerocket and the default `t3.large` refused, each with what to use, and no stack, launch template or node group created. With `c8i.xlarge`: the node group in 153 seconds, the instance with `NestedVirtualization: enabled`, IMDSv2 required, an 80 GiB encrypted gp3 volume, and `/dev/kvm` on the node. The same command again did not fail |
| `delete nodegroup` | same | The node group, its two stacks and its launch template gone 178 seconds after the command |
| `install kubevirt`, `install example-kubevirt` | KubeVirt v1.10.0 | Returned in 130 seconds with `1 of 4 nodes can run virtual machines with hardware virtualization`. The machine was `Running` 16 seconds after the install of the example, on the c8i node, and answered a Pod through its Service after 26 seconds, from a 5.3 kernel on a node with a 6.18 one. The domain type was `kvm`. Stopped in 9 seconds, answered again 13 seconds after the start |
| KubeVirt with `--emulation` | same | On three `m5.xlarge` and no other node: returned in 195 seconds with `None of the 3 nodes offers hardware virtualization`. The machine answered after 27 seconds, with the domain type `qemu`, and 25 seconds after a start that followed a stop |
| KubeVirt with no node that can, and no `--emulation` | same | The install said that no node offers hardware virtualization and gave the command that adds one. The machine stayed `ErrorUnschedulable`, its Pod `Pending` with `Insufficient devices.kubevirt.io/kvm` |
| `uninstall example-kubevirt`, `uninstall kubevirt` | same | 343 and 351 seconds for KubeVirt, most of them the wait for the kubelet of each node. Nothing left: no namespace, custom resource definition, webhook, API service or cluster role, and no label, annotation or device of KubeVirt on the nodes |
| `install kubeflow-trainer`, `install example-trainjob` | Kubeflow Trainer 2.4.0, PyTorch 2.15.0 with CUDA 13.4, `g6.xlarge` | Trainer in 63 to 177 seconds. Two GPU nodes 59 and 74 seconds after the install of the example, the two Pods running after 135 and 125, the job complete after 165 and 155. Both ranks on `cuda (NVIDIA L4)`, 30,000 images on each node for every pass, 3 passes in 10.8 seconds, accuracy on the 10,000 test images 87.4% and 88.2% |
| The GPU nodes after the job | same | Gone 502 and 480 seconds after the job ended, with the TrainJob still in the cluster as `Complete` |
| `uninstall example-trainjob`, `kubeflow-trainer` (and `karpenter` on node groups) | same | 105 and 82 seconds. Nothing left in the namespaces `training` and `kubeflow-system`, no NodePool, webhook configuration or cluster role, and no GPU instance |
| `examples/operators`, manager on a laptop (`make run`), twice, and in the cluster (`make deploy`) | Operator SDK 1.42.3, controller-runtime 0.21.0 | `ChallengeScenario`: three faults, each one seen from a Pod, then fixed with `kubectl`. A step was solved 3 to 9 seconds after its fix, once 21, and was not solved while left alone for 28 seconds nor by a `rollout restart` that keeps the fault. `EphemeralWorkspace`: namespace, quota, LimitRange and PostgreSQL ready in 10 to 15 seconds, a query with the Secret of the workspace answered, the namespace gone 256 to 260 seconds after the apply with a TTL of 4 minutes. The end of the working day won over a TTL of 2 hours. A workspace deleted early took its namespace in 9 to 12 seconds. A time zone that does not exist is said in the status and creates nothing, and `25:00` is refused by the API server. In the cluster, under the service account and the roles of the project, the log of the manager had no error |
| The image of the manager | `linux/amd64` and `linux/arm64` | Built on an Apple Silicon laptop with the Dockerfile of the example and `GOPROXY=direct`. The one for `linux/amd64` is 33 MB and took 212 seconds, and 89 after a change of the code only |

**The same demos through the MCP server**, with `plan_demo`, `run_demo`, a wait for the Pods, `cleanup_demo` and a
check that nothing was left in the namespaces of the demo:

| Demo | Cluster | What the run measured |
|---|---|---|
| A virtual machine next to the Pods | node groups | 3 commands in 350 seconds, the node group included. 16 Pods ready 360 seconds after the call, and the machine answered from the c8i node. Cleanup: 3 commands in 372 seconds, the node group and its launch template included |
| Promotion from stage to stage with Kargo | both | Node groups: 4 commands in 290 seconds, then `dev` running podinfo 7.1.0 by itself with `staging` and `prod` empty. Cleanup: 4 commands in 52 seconds. Auto Mode: 310 seconds, the same result, cleanup in 42 seconds, and no ClusterIssuer left |
| Distributed training on GPU nodes | both | Node groups: 3 commands in 360 seconds, Karpenter included, and the job complete 177 seconds after it was created. Auto Mode: 100 seconds, with the install of Karpenter skipped as `the cluster already does the job of this application`, and the job complete after 144 seconds. Cleanup: 3 commands in 432 seconds on node groups, where the uninstall of Karpenter waits for the GPU nodes to go, and 42 seconds on Auto Mode |
| Write your own operator | none | `describe_demo` gives its seven commands and its tutorial. `run_demo` refuses it: `the demo "operators" has no command to run on a cluster` |

**Rancher on a new cluster, twice.** The demo was brought up and down through the MCP server on the Auto Mode
cluster, which had never had Rancher.

| Run | What was measured |
|---|---|
| Up, both runs | 3 commands in 220 and 240 seconds. The Pods of Rancher ready 465 and 376 seconds after the call. `ping` answered 200, the login was accepted, a wrong password got 401, and the cluster `local` was `active` |
| Down with the uninstall of v0.27.0 | Left: 16 namespaces, 97 custom resource definitions, the Helm releases `fleet-crd` and `rancher-turtles`, 2 webhook configurations and 27 cluster roles |
| The cleanup job of Rancher, by hand | 457 seconds. Left: the namespaces `cattle-local-user-passwords` and `cattle-ui-plugin-system`, 5 cluster roles and 9 cluster role bindings |
| Down with the uninstall of v0.28.0 | 3 commands in 612 seconds. Left: nothing. No namespace, custom resource definition, Helm release, webhook configuration, cluster role or binding of Rancher |

**The demos that read the cluster.** With the Retail Store sample brought by the optional step of the demo,
through the MCP server:

| Demo | Cluster | What the run measured |
|---|---|---|
| Cost by namespace with OpenCost | both | 2 commands in 30 and 20 seconds. The store had a cost 82 and 203 seconds after the install: on Auto Mode the nodes of the store come first. Cleanup in 28 seconds on both |
| Observability with Prometheus and Grafana | node groups | 2 commands in 100 seconds. Prometheus had the CPU of the store 90 seconds after the install. Cleanup in 35 seconds |
| Cost with Kubecost | both | 3 commands in 60 seconds on node groups, the EBS CSI driver first, and its 4 volumes bound. Kubecost completed its first derivation with data 17 minutes and 27 seconds after the install, and the allocation of the day then had the store. Until then the API answered with no namespace. Cleanup in 50 seconds. On EKS Auto Mode: 3 commands in 40 seconds, with the EBS CSI driver skipped as `the cluster already does the job of this application`, 4 volumes bound, the store with a cost 20 minutes and 5 seconds after the install, cleanup in 50 seconds |
| Kubecost (`kubecost-eks`, `kubecost-vendor`) with no default StorageClass | node groups | Both stopped with `the cluster has no default StorageClass` and the command that installs one. No release, Pod or volume created |

**Found by these runs, and fixed in v0.28.0:**

* The uninstall of Rancher left most of what Rancher installs, and a second install over it did not get ready. It
  runs the cleanup job of Rancher and removes what that job leaves.
* Kubecost on a cluster with node groups installed and stayed with four volumes `Pending`: there is no default
  StorageClass there. The install stops and says which command creates one, and the demo starts with it.
* The manifest of KubeVirt v1.10.0 asks for nodes with the role of control plane, which an EKS cluster does not
  have: the operator, and then the job that installs the components, stayed `Pending`. The install removes that
  requirement and places the components on any Linux node.
* On EKS Auto Mode the agent of KubeVirt did not start, with and without emulation: `error relabeling file
  /dev/net/tun ... operation not supported`. The install stops there and says so.
* The uninstall of KubeVirt left 1,607 labels and 8 annotations on four nodes, and five devices at zero in the
  capacity of each. It removes them.
* The uninstall of Kargo left the service account of its controller in deletion for ever, held by a finalizer
  whose owner the same uninstall removes, and the Secret of the certificate of its webhooks.
* The uninstall of cert-manager left the two Secrets it writes for itself and the ClusterIssuer that the install
  creates.
* The cleanup of the Kubecost demo left two EBS volumes in the account, 32 GiB and 1 GiB, `available` and with
  no object in the cluster. The demo uninstalls the EBS CSI driver after Kubecost, and the driver was gone before
  it had deleted the volumes of the claims that the uninstall of Kubecost had just deleted. The check of the
  account after the clusters were deleted found them. The uninstall of the driver now waits for the volumes on
  their way out. Run again on a new cluster through the MCP server: with the demo up the account had the 4 volumes of Kubecost, the uninstall of the driver waited for the 4 before it deleted its IAM role, and no volume was in the account after the cleanup, at once and two minutes later.
* Kubeflow Trainer refused the TrainJob of the example, created in the same release as its runtime: `specified
  trainingRuntime must be created before the TrainJob is created`. The example creates the runtime, waits until
  the webhook would accept the job, and creates it.
* The examples that need Karpenter looked for its custom resource definitions, which an uninstall of Karpenter
  leaves. On such a cluster the training example installed and its Pods waited for nodes that nobody would add.
  The training example and `example-llm` look for a Karpenter that is running.
* Three defects in the operators that their unit tests had not found: a status write refused as a conflict left a
  scenario waiting for ever with the fault injected, the PostgreSQL of a workspace with a quota got no Pod because
  it did not state its requests, and the short name `challenge` belongs to cert-manager.

**What these runs did not cover.** KubeVirt was run with one small machine, with no live migration and no
persistent disk. The training example was run with its default flags only. Kargo was run with one version of
podinfo, the only one the Warehouse made Freight of. The node group with nested virtualization was run with
`c8i.xlarge` only. Two test runs of Kargo at the same time used the same local port, so the calls of one went to
the other: the numbers above are from the runs after that was fixed.

## Validated on 2026-12-24, v0.27.0: every demo through the MCP server, and five new demos

Four clusters in us-east-2 on Kubernetes 1.37.4: two with a managed node group (three `m5.xlarge`, Amazon
Linux 2023, created in 16 minutes each) and two with EKS Auto Mode (13 and 14 minutes), the second one in the
first hours of 2026-12-25, for the first defect of the list below. Every install, uninstall and delete was done with a binary built from the source
of v0.27.0. Where two numbers are given, the first
is of a node group cluster and the second of EKS Auto Mode.

**The demos through the MCP server.** A client spoke to `eksdemo mcp --allow-changes` over stdio and, for each
demo: `plan_demo`, `run_demo`, a wait until the job ended and every Pod outside the system namespaces was ready,
then `cleanup_demo` and a check that nothing was left in the namespaces of the demo. Of the 37 demos that have
commands to run on a cluster, 36 passed the three checks, some of them after the fixes listed below. The other
one is Rancher: its first run passed the first two, its cleanup passed after the fix, on a second install, and
that second install did not have every Pod ready (see the end of this section). The three demos left (the clean
up, EKS Hybrid Nodes and the MCP server itself) have nothing to run on a cluster, and `run_demo` refuses them.

| Demos | Cluster | What the run measured |
|---|---|---|
| The 2048 game, the 2048 game behind a load balancer, the browser IDE | node groups | Commands in 10, 130 and 830 seconds, cleanup in 23, 22 and 11 |
| Karpenter scaling, Graviton nodes, Windows containers | node groups | 13 Pods ready 225 seconds after the call for Karpenter. The Graviton node group took 210 seconds and the Windows one 711 |
| Canary, canary with analysis, Istio ambient mode | node groups | Commands in 30, 100 and 60 seconds, Pods ready 62, 138 and 101 seconds after the call, cleanup in 31, 36 and 51 |
| Prometheus and Grafana, OPA Gatekeeper, Falco with its event generator as an optional step | node groups | Pods ready 112, 171 and 116 seconds after the call |
| Three demos in one call: Prometheus and Grafana, canary with analysis, OpenCost | node groups | 4 commands in 100 seconds, with Prometheus installed once for the first two. 15 Pods ready 202 seconds after the call. Cleanup: 5 commands in 46 seconds |
| kagent, an open LLM on a GPU node | node groups | kagent: 2 commands in 200 seconds, 19 Pods ready 258 seconds after the call, cleanup in 116. The LLM: its Pod ready 971 and 733 seconds after the call in two runs, cleanup in 402 |
| EKS Auto Mode, Karpenter scaling, in-place Pod resize, Nitro Sandbox, sandboxes for agents | Auto Mode | The Karpenter demo skipped its install with `the cluster already does the job of this application`, and its 12 Pods were ready 42 seconds after the call |
| Retail store, .NET, nopCommerce, Argo CD, OpenTofu, kro and ACK, Crossplane, Rancher | Auto Mode | The 10 Pods of the store were ready 81 seconds after the call. OpenTofu: 3 commands in 130 seconds. Rancher: 3 commands in 180 seconds and 15 Pods ready 762 seconds after the call |
| OpenCost, Kubecost, Kyverno, Pod Identity, backup and restore, KEDA on a queue | Auto Mode | Cleanup in 16, 46, 55, 15, 28 and 49 seconds, nothing left |
| Chaos Mesh, OpenTelemetry, Knative, Kubescape | both | Commands in 40, 80, 60 and 30 seconds on the node group cluster, the same on Auto Mode except Kubescape, 40. Cleanup in 22, 31, 92 and 49 seconds, and 22, 22, 82 and 12 |
| Longhorn | node groups | 2 commands in 60 seconds, 25 Pods ready 192 seconds after the call, cleanup in 111 seconds |

**The five new demos, each one also run by hand.**

| Demo | Version installed | What was checked |
|---|---|---|
| `install chaos-mesh` | chart 2.8.10 | Controller and dashboard ready in 35 seconds. The dashboard answered 200 through `kubectl port-forward` |
| `install example-chaos` | same | One Pod killed every 30 seconds for 150 seconds: with one replica the probe counted `answered=845 failed=5` and `answered=846 failed=4`, with three replicas no request failed on either cluster (`answered=900 failed=0` on the node group one) |
| `uninstall example-chaos`, `uninstall chaos-mesh` | same | Nothing left in the two namespaces after 56 and 59 seconds. The 23 definitions stay |
| `install adot-operator`, `install example-otel` | operator chart of ADOT, agent image for Node.js 0.78.0, Jaeger 2.23.0 | Operator ready in 62 seconds. Jaeger had both services 27 seconds after the install of the example, and 20 traces of 3 spans across the frontend and the backend on both clusters. The first try sent the traces to port 4317 and Jaeger stayed empty with no error: the agent speaks HTTP, on port 4318 |
| `uninstall example-otel`, `uninstall adot-operator` | same | Nothing left after 46 and 57 seconds, no definition |
| `install knative-serving` | operator chart v1.24.2, Knative Serving 1.24.0 | The install returns with Knative Serving ready: 52 and 55 seconds |
| `install example-knative` | podinfo 7.1.0 | No Pod before a request. The first request answered 200 in 1.26 to 4.05 seconds in five runs on three clusters, the next in 0.006 to 0.013. 200 requests, 40 at a time, brought 6 Pods, and there was none 30 to 38 seconds after the last one |
| `uninstall example-knative`, `uninstall knative-serving` | same | 76 and 86 seconds, the namespace of Knative Serving gone and nothing left in the other two. The 12 definitions stay |
| `install kubescape` | chart 1.43.0 | Three Pods ready in 53 seconds, no DaemonSet and no volume |
| `examples/kubescape/risky.yaml` and `hardened.yaml` | same | A scan asked for with a Job showed 30 seconds later: 27 of 64 controls failed (11 high, 10 medium, 6 low). The hardened Deployment, 39 seconds after the second scan: 11 failed (3 high, 5 medium, 3 low). On the EKS Auto Mode cluster, which had 49 namespaces after twenty other demos, the same two results came 257 and 718 seconds after their scans were asked for. |
| `uninstall kubescape` | same | Nothing left in the namespace after 48 and 46 seconds. The 11 definitions stay |
| `install longhorn` | chart 1.13.1 | Returned in 42 seconds, with `iscsid` active on the three nodes. On EKS Auto Mode the install stopped with the reason and created nothing |
| `install example-longhorn` | busybox | A volume with three replicas, `healthy`. The instance of the Pod was terminated: a new Pod was on another node about a minute later and running after 399 seconds, and it read the 43 lines written on the node that was gone. The volume was `healthy` again, with a third replica on the node that replaced it, 1,011 seconds after the termination |
| `uninstall example-longhorn`, `uninstall longhorn` | same | With the Longhorn node of a terminated instance still there: returned in 87 seconds, nothing left in the two namespaces, no definition and no StorageClass of Longhorn |

Found by the run and fixed before the release:

* The cleanup of the OpenTofu demo left a Lambda function, an API, a DynamoDB table, a role and a log group in
  the account. The check of each cleanup looked at the namespaces of the demo, which were empty: the leftovers
  were found by the check of the account after the cluster was deleted. The role had been created less than a
  minute before the cleanup ended: the apply was in flight, the uninstall read the module as never applied and
  removed it without a destroy. The uninstall waits for the controller to settle now. On a new cluster, the
  uninstall at four moments of the module, each with nothing left in the account or the cluster: during the
  apply (45 seconds), with a plan that waits for an approval (27), with a plan that failed (14) and after the
  apply (36). The demo through the server again, with the same timing as the run that leaked: cleanup in 91
  seconds, where it had been 43, and nothing in the account.
* `eksdemo install aws-lb-controller` returned before its webhook had a Pod, and the install of the 2048 game
  right after it failed. Six installs wait for their Pods now, and the same demo passed.
* `eksdemo uninstall crossplane core` failed with `failed to list bucketrequestpaymentconfigurations` right
  after the uninstall of the provider. A definition that goes away between two calls is skipped now.
* `eksdemo uninstall rancher` ended with the error of the job that its chart runs afterwards, which stopped the
  cleanup of the demo before the ingress controller and cert-manager. It ends without an error now: 3 commands
  in 112 seconds.
* `eksdemo uninstall karpenter` gave up after 5 minutes with the GPU node of the LLM demo still going away. The
  node was gone 67 seconds later. With a wait of 10 minutes the same cleanup passed in 402 seconds.
* The demo of kagent failed on a cluster with node groups: `the cluster has no default StorageClass`. Its first
  step installs one now.
* The install of Knative returned in 22 seconds, 47 seconds before Knative Serving was ready, and the example
  installed right after it found no Knative. The install waits now.
* The uninstall of Knative, three versions: the object and the namespace deleted together took more than five
  minutes and ended with an error. The namespace deleted as soon as the object was gone was fine on a node group
  cluster (118 seconds) and took 297 seconds and more than 319 on EKS Auto Mode, where a Pod was still ending and
  the namespace stayed in `Terminating` with nothing in it. An empty namespace on the same cluster was deleted in
  9 seconds. The uninstall waits for the Pods before it deletes the namespace now: 76 and 86 seconds.
* The uninstall of Longhorn after a node was terminated ran for 916 seconds and failed: Longhorn keeps the node
  object of the instance and refuses to delete it while it takes replicas. The uninstall removes those objects
  first now. It also left the StorageClass `longhorn-static`, which Longhorn creates at run time, and the
  uninstall of Kubescape left the Secret `storage-tls-ca`, which its chart keeps. Both are deleted now.
* The first install of Kubescape failed because the chart refuses an application version that is not its own,
  and the first DaemonSet of Longhorn failed because the image had no `nsenter` for the mount namespace of the
  node. With the continuous scan of Kubescape on, a changed Deployment had no new result two and a half minutes
  later, so it is off and the demo asks for a scan.

Not clean, and said in the tutorial: a second install of Rancher on the same cluster, over what its uninstall
leaves, had `helm-operation` Pods in `Error` 15 minutes later.

`delete cluster`, with the binary built from v0.27.0: the two node group clusters returned in 658 and 663 seconds and the two EKS Auto Mode ones in 141 and 125. After each one no stack, instance, volume, VPC, network interface, security group, load balancer, target group, role, policy, log group or instance profile of the cluster was left, with one exception: after the first EKS Auto Mode cluster, the role and the log group of the OpenTofu leftovers described above. They were deleted by hand, with the function, the API and the table.

## Validated on 2026-12-24, v0.26.0: Falco with a UI, Istio ambient mode, OPA Gatekeeper, a canary with analysis

Two clusters in us-east-2 on Kubernetes 1.37.4: one with a managed node group (three `m5.xlarge`, Amazon Linux
2023, created in 15 minutes with the binary of v0.25.2) and one with EKS Auto Mode (12 minutes, with a binary
built from the source of v0.26.0, which also installed every demo). Where two numbers are given, the first is of
the node group cluster and the second of EKS Auto Mode.

| Demo | Version installed | What was checked |
|---|---|---|
| `install falco --ui` | chart 9.2.2, Falco 0.45.2, Falcosidekick 2.35.1, UI 2.2.0 | Ready in 55 and 69 seconds. `cat /etc/shadow` inside a Pod was the alert `Read sensitive file untrusted` in the log of Falco 4 seconds later, on both, with the names of the Pod and the namespace, and it was in the API of the UI. No PersistentVolumeClaim |
| `install falco-event-generator` | chart 0.4.0, 0.13.0 | After 60 seconds the UI had 84 and 74 alerts of 19 rules |
| `uninstall falco`, `uninstall falco-event-generator` | same | Nothing left in the namespace after 30 seconds, no custom resource definition |
| `install istio ambient` | Istio 1.32.2, four charts | Returned in 50 and 75 seconds on the node group cluster (two runs) and in 50 on Auto Mode, with `istiod`, and `istio-cni-node` and `ztunnel` ready on every node |
| `install example-ambient` | podinfo 7.1.0 | Outside the mesh the three calls answered 200. After the label `istio.io/dataplane-mode=ambient` on the namespace: the same three Pods, by UID, with one container and no restart. `ztunnel` logged 12 to 14 connections from the client to the frontend with the identity of both service accounts, on port 15008 |
| An `AuthorizationPolicy` by identity | same | Client to backend: no answer, `curl` error 56, and `ztunnel` logged `connection closed due to policy rejection`. Client to frontend to backend: 200 |
| `uninstall istio ambient` | same | First run, before the fix: the namespace kept the Secret `istio-ca-secret` and three ConfigMaps of leader elections. With the fix, on both clusters: the four objects deleted, nothing left in the namespace in 35 and 30 seconds, no DaemonSet, webhook configuration or cluster role. The 15 definitions of Istio stay, as the `base` chart asks |
| `install policy opa-gatekeeper` | chart 3.24.0, v3.24.0 | Ready in 57 and 76 seconds. The two library templates created their kinds in 5 seconds |
| The constraint `no-privileged-containers` | Gatekeeper Library at `ed70ef0` | A privileged Pod was refused by the webhook with the name of the constraint, a Pod without it ran. A Deployment patched to ask for privileged mode kept its old Pod, and the Pod of its new ReplicaSet was refused by a `ValidatingAdmissionPolicy` that Gatekeeper had generated |
| The constraint `namespaces-must-have-an-owner` in dry run | same | The audit listed the four namespaces with no `owner` label, two lines each. After the switch to `deny`, a namespace with no owner was refused and one with the label was created |
| `uninstall policy opa-gatekeeper` | same | Namespace empty in 31 and 30 seconds, no webhook configuration. The 18 definitions and the namespace stay |
| `examples/admission-policy/disallow-privileged.yaml` | Kubernetes 1.37 | With no engine installed, a privileged Pod was refused with the message of the policy and a Pod without it ran |
| `install example-rollout --analysis` with no Prometheus | podinfo 7.0.0 | The install stopped and named the command that installs `kube-prometheus-stack`. No Rollout was created |
| A good release with analysis | Argo Rollouts v1.11.0, kube-prometheus-stack | Image 7.0.0 to 7.1.0: the analysis ended `Successful` with the values 1, 1, 1 between 90 and 99 seconds after the change, and the Rollout was `Healthy` with four Pods of 7.1.0 at about 130 seconds. Run three times, twice on the node group cluster and once on Auto Mode |
| A bad release with analysis | same | The same image with `PODINFO_RANDOM_ERROR=true`: the first reading was 0.77 and 0.78, the analysis ended `Failed`, the Rollout was aborted 55 and 54 seconds after the change, and the four Pods of the good version kept serving |
| `install example-rollout`, with no analysis | podinfo 7.0.0 to 7.1.0 | The steps of 25%, 50% and all came at 12, 38 and 71 seconds |
| `uninstall example-rollout`, `argo-rollouts`, `kube-prometheus-stack` | same | Nothing left in the three namespaces, no definition of Argo Rollouts |
| `delete cluster` | built from v0.26.0 | The node group cluster: returned in 680 seconds and left no stack, instance, volume, VPC, network interface, security group, load balancer, role, policy, log group or instance profile |

Found by the run and fixed before the release:

* The uninstall of `istiod` left four objects in its namespace (the row above).
* The first manifest of `--analysis` failed to install: `function "args" not defined`. The manifest is rendered
  twice, and the argument that Argo Rollouts writes between double braces has to survive both passes.
* The second analysis failed on a good release with an empty answer of Prometheus: the Prometheus of
  `kube-prometheus-stack` reads only the PodMonitors with the label `release: kube-prometheus-stack`. The
  PodMonitor of the example has it now. That an empty answer fails the analysis is kept on purpose.
* The first query counted only the 5xx as errors. podinfo answers its random errors with 400, 409 and 500, so
  the reading of a bad release was 0.91, too close to the threshold of 0.95. The query counts the 2xx now, and
  the reading is 0.77.

Not run: the waypoint proxy of Istio ambient mode (rules about HTTP), which needs `istioctl` and the Gateway API
definitions. The tutorial says so.

## Validated on 2026-12-24: the recommendation of resource optimization on Kubernetes 1.37

One EKS Auto Mode cluster in us-east-2 on Kubernetes 1.37, created with the binary of v0.25.0 and deleted with
the one of v0.25.2. It ran six `example-inflate` Pods, each asking for 1 CPU, with the policy of
`install autoscaling rightsizing --target-namespace inflate` in `Recommend` mode from 2026-12-23 19:35 UTC.

| Demo | Version installed | What was checked |
|---|---|---|
| Recommendation of `autoscaling rightsizing` | API `eks.amazonaws.com/v1beta1` (preview) | Read 19 hours and 23 minutes after the policy was created: CPU request 500m, memory request 20Mi, the same as on Kubernetes 1.36. The object holds only its newest recommendation, and that one was made 18 hours and 4 minutes after the policy. It said that the memory part is a recommendation only, because the container declares no memory request |
| The policy switched to `Apply` | same | 51 seconds later the six Pods had a CPU request of 500m. Same UID and restart count 0 for the six, before and after |
| The nodes follow | n/a | Within 8 minutes Auto Mode replaced the `c6a.2xlarge` of the Pods by a `c6a.xlarge`, and the Pods moved to it |
| `delete cluster` | v0.25.2 | It returned in 125 seconds. Five minutes after it started, the cluster, its stacks, its VPC, its instances and its log groups were gone |

The recommendation was meant to be read 12 hours after the policy. The job that was to read it could not reach
AWS, so the first moment a recommendation existed on Kubernetes 1.37 was not measured: on Kubernetes 1.36 it
was there after 12 hours and 2 minutes (2026-12-12, below).

## Validated on 2026-12-23, v0.25.2: a hybrid node joins with no flag, and DNS from its Pods

One hybrid cluster in us-east-2 on Kubernetes 1.37, created in 943 seconds with the binary of this version and
deleted at the end.

| What | Version | What was checked |
|---|---|---|
| `create cluster --hybrid-node-cidrs` | v0.25.2 | The role of the hybrid nodes had the inline policy `eksdemo-list-access-entries`: `eks:ListAccessEntries`, on this cluster only |
| A machine joins | nodeadm for Kubernetes 1.37, Ubuntu 24.04, Cilium 1.20.6 | `nodeadm init` with no flag. The machine registered as a node 102 seconds after it started and was `Ready` 50 seconds after Cilium. With the role that eksctl creates, the same join had stopped at `cluster-access-validation` (the row of v0.25.1 below) |
| DNS from a Pod on the hybrid node | CoreDNS on the node in AWS | No name resolved. After port 53, UDP and TCP, was opened to the node network in the security group of the cluster, `kubernetes.default.svc.cluster.local` resolved and an HTTPS request to the internet worked |
| `delete cluster` | v0.25.2 | It removed the inline policy first. 742 seconds, and no stack, role, policy, VPC or log group was left |

Mistake of a check, not of `eksdemo`: the HTTPS request was marked as failed because the client printed a note
before the word the check waited for.

## Validated on 2026-12-23, v0.25.1: a hybrid node, kagent on Auto Mode and with an expired key, Ingress, secrets store

Three more clusters in us-east-2, all on Kubernetes 1.37, created with the binary of v0.25.0 and deleted at the
end: `eksdemo-n` (3 x `m5.xlarge`, 941 seconds), `eksdemo-a` (EKS Auto Mode, 822 seconds) and `eksdemo-h`
(hybrid, 986 seconds). They ran what the run of the morning, in the next section, had left out.

| What | Version | What was checked |
|---|---|---|
| A machine joins the hybrid cluster | nodeadm for Kubernetes 1.37, Ubuntu 24.04, Cilium 1.20.6 | With `nodeadm init` as is, the join stopped at `cluster-access-validation`: the role of the hybrid nodes has `eks:DescribeCluster` and not `eks:ListAccessEntries`. With `--skip cluster-access-validation` the machine registered as a node 100 seconds after it started and was `Ready` 38 seconds after Cilium. A Pod ran on it with an address of the Pod network, and `kubectl logs` and `kubectl exec` worked. The network of the test did not route the Pod network back to the VPC, and DNS from that Pod did not answer. `delete cluster` then took 639 seconds and left nothing |
| `install kagent` on EKS Auto Mode | kagent 1.1.0 | It does not work. The install ended without an error in 187 seconds and the `platform-agent` was not ready 552 seconds later: `golden build failed (GoldenActorCrashed) ... while running runsc create: exit status 128`, four times. The UI answered behind an Ingress written by hand, with an internal load balancer. v0.25.1 refuses the cluster and says why |
| `install kagent --key-hours 1`, and the key after it expires | kagent 1.1.0, Claude Haiku 4.5 | On node groups: installed in 170 seconds, the agent answered in 10 seconds. 62 minutes later it failed with `AccessDeniedException: Bearer Token has expired`. A second `install kagent` took 128 seconds, wrote a new key in the same Secret and kept the same Pods, and the agent answered again in 9 seconds, with no restart. The key was in the output of neither install. The uninstall left no release, no custom resource definition and no volume |
| `install opencost --ingress-host` | chart 2.5.37, AWS Load Balancer Controller, ExternalDNS, ACM | The page answered 200 over HTTPS, with the certificate checked, 132 seconds after the install; port 80 answered 301. After the uninstall the load balancer was gone and the namespace empty. The four records of the Ingress stayed in the hosted zone, as ExternalDNS of eksdemo never deletes: `delete dns-record` removed them |
| `install secrets store-csi-driver` and `example-ascp` | driver 1.6.2, provider 3.2.0 and 4.0.0 | The secret of the example was mounted in the Pod with the driver of v0.25.1, with provider 3.2.0 and with chart 4.0.0. With the driver of v0.25.0 the Pods of the example stayed in `ContainerCreating` for 6 minutes: "serviceAccount.tokens not provided" |
| `install autoscaling vpa` | chart 5.2.3, VPA 1.7.1 | A recommendation of 1168m of CPU for a container that asks for 50m and uses one core, 81 seconds after the install |
| `delete cluster` with the log collectors installed | `container-insights fluent-bit`, after `aws-fluent-bit` | The delete of v0.25.0 took 633 seconds and deleted the five log groups of the cluster: the one of the control plane, `/aws/fluentbit/<cluster>/application` and `dataplane`, and `/aws/containerinsights/<cluster>/application` and `dataplane`. No stack, instance, volume, VPC, role, policy or log group was left |
| `get nodes` | v0.25.1 | The nodes of EKS Auto Mode and the hybrid node are listed by their name, and the nodes of a node group keep the `.*` and the footnote with the domain |

Mistakes of the checks, not of `eksdemo`: `aws-fluent-bit` and `container-insights fluent-bit` were installed
together, and the second one could not open port 2020 on the host network until the first was removed; a check
for "no record left" counted the validation record of the certificate, which `delete acm-certificate` keeps;
the first try of chart 4.0.0 of the provider had no run of the pin beside it, so it could not tell the chart
from the driver; a script was edited while it ran and wrote a line that was not a measurement. The test network
of the hybrid node was made three times: the first hit the limit of five VPCs of the Region, and the second
passed the output of `nodeadm` through a filter that failed.

Not validated:

* The recommendation of resource optimization on Kubernetes 1.37: read the day after, in the first section of
  this page.
* Kimi-K2 and the other models of hundreds of billions of parameters: described in
  [llm-inference.md](llm-inference.md#the-large-models), not run.
* A hybrid node with the Pod network routed to the VPC, and more than one hybrid node.
* kagent on Bottlerocket node groups: only EKS Auto Mode was measured.

## Validated on 2026-12-23: every demo again on Kubernetes 1.37, OpenCost, kagent, LLM inference, 21 chart bumps

Three clusters in us-east-2, created with `eksdemo` and deleted at the end, all on Kubernetes 1.37. `eksdemo-n`:
3 x `m5.xlarge` on Amazon Linux 2023, created in 906 seconds. `eksdemo-a`: EKS Auto Mode, created in 812
seconds. `eksdemo-h`: the cluster of the EKS Hybrid Nodes tutorial, created in 1,120 seconds. Every demo of the
[README](../README.md#demo-recipes) was run on one of them with the binary of v0.25.0.

The new applications:

| Demo | Versions | What was checked |
|---|---|---|
| `install opencost` | chart 2.5.37, OpenCost 1.122.0 | Ready in 48 seconds. UI 200 and allocation API 200 through port-forward, 3 namespaces with a cost 455 seconds after the install. The MCP server answered `initialize` as `opencost-mcp-server 1.122.0`. The uninstall left nothing in the namespace and no cluster role |
| `install opencost --prometheus-url ...` | same, with `kube-prometheus-stack` | 5 namespaces with a cost on the first call, and the `ServiceMonitor` was created |
| `install kagent` | kagent 1.1.0, Claude Haiku 4.5 on Amazon Bedrock | Installed in 161 seconds, 6 Helm releases, the agent ready 5 seconds later. The key is not in the output. The `platform-agent` was asked why a Deployment with an image tag that does not exist was not available, and answered in 9 seconds with the cause. UI 200. With Helm 4 on the `PATH`, and with `--key-hours 13`, the install stopped with the message that says what to do. The uninstall left no release, no custom resource definition and no volume |
| `install example-llm` (`deepseek`) | vLLM v0.35.0, EKS Auto Mode | A `g6e.xlarge` node with one NVIDIA L40S, `Ready` in about a minute. The model answered 387 seconds after the install, with the reasoning in a field of its own. The Service is a `ClusterIP`. The node was gone 383 seconds after the uninstall and no GPU instance was left in the Region |
| `install example-llm --model glm` | same | Ready after 416 seconds, answered in 1 second. On a cluster with node groups and Karpenter 1.15.4: a `g6e.xlarge` with Bottlerocket `Ready` in 66 seconds, the model ready after 671 seconds, the node gone 398 seconds after the uninstall |
| `install example-llm --model kimi` | same | Ready after 527 seconds, answered in 1 second |
| `install example-llm --model deepseek-ai/DeepSeek-R1-Distill-Qwen-32B --gpus 2 --max-model-len 32768` | same | A `g6e.12xlarge`, after `InsufficientInstanceCapacity` events. The model answered, with about 43 GiB used on each of two GPUs. Without `--max-model-len` vLLM stopped: the cache of the 131,072 tokens of the model did not fit |
| MCP `describe_architecture` | `eksdemo mcp` of v0.25.0 | Called through the MCP protocol for `opencost`, `example-llm` and `kagent` on the clusters: 1, 3 and 1 components. The figures of the three tutorials were drawn from those answers. `example-llm` and `autoscaling-keda`, with a dash, are accepted |

The demos of the README, again:

| Demo | Cluster | What was checked |
|---|---|---|
| Karpenter scaling | `eksdemo-n` | Karpenter 1.15.4. 12 `inflate` Pods: 1 NodeClaim, nodes 3 to 4, all Pods Running. NodeClaims removed after the workload left |
| Sample app without a public URL | `eksdemo-n` | `ClusterIP`, HTTP 200 through port-forward |
| Sample app behind a load balancer | `eksdemo-n` | AWS Load Balancer Controller v3.8.0: the NLB of `--nlb` answered 200 and was removed by the uninstall. `--public` answered 200 too |
| Online store with microservices | both | 10 Pods ready in 60 seconds (75 on Auto Mode), `ClusterIP`, an order placed through the web pages. The uninstall left nothing |
| Modern .NET on Linux, Graviton and Windows | both | The page reported `X64`, `Arm64` on a Graviton node group and `Microsoft Windows 10.0.20348` on a Windows Server 2022 node, with the memory limit of the Pod on Linux. `--public` answered through its load balancer. On Auto Mode `--arch arm64` stayed `Pending` until a node pool allowed `arm64`, as the tutorial says, and then ran |
| A complete .NET store | `eksdemo-n` | The store installed itself in 70 seconds, 4 products on the home page, the administrator logged in. A replaced Pod came back in 63 seconds with the same store |
| Observability | `eksdemo-n` | kube-prometheus-stack 96.9.4: Grafana health and login 200, Prometheus ready, 26 targets up |
| GitOps | `eksdemo-n` | Argo CD chart 10.20.13 (v3.6.7): `/healthz` 200 and a session token for the admin password |
| Graviton nodes | `eksdemo-n` | An `m7g.large` node group, the arm64 node `Ready` |
| Windows containers | `eksdemo-n` | The node group was created in 652 seconds, with the taint and the label. 0 of 12 Linux Pods without a selector landed on it. IIS ready after 112 seconds and 200 through port-forward |
| EKS Hybrid Nodes | `eksdemo-h` | Kubernetes 1.37. The cluster reports both remote networks, and the role of the nodes has an access entry of type `HYBRID_LINUX`. No machine was joined |
| EKS Auto Mode | `eksdemo-a` | 5 `inflate` Pods ready in 24 seconds on a new node, which was removed 70 seconds after the uninstall. `--public` gave an NLB and an Ingress of class `alb` gave an ALB, both answered 200 and were deleted. A claim on the default class got an encrypted `gp3` volume. A node pool of your own, Graviton on Spot, launched a `c8gn.large` |
| In-place Pod resize and rightsizing | `eksdemo-a` | The CPU request went from 1 to 250m with the same Pod and no restart. `install autoscaling rightsizing` was Ready in `Recommend` mode and its uninstall left no object. The recommendation, which comes after about 12 hours, was not waited for again |
| Nitro Sandbox for a Pod | `eksdemo-a` | The sandboxed Pods reported a machine of their own and a kernel that had booted 2 seconds before, and the one without network had no route. With `--cpu 2 --memory 1Gi` the sandbox had 2 CPUs and 1,149 MiB |
| Sandboxes for AI agents in a second | `eksdemo-a` | agent-sandbox v1.0.15. A pool of 5 ready in 10 seconds, three claims Ready in 1.36, 1.54 and 1.54 seconds, code ran in the sandbox, and the network was unreachable |
| Rancher | `eksdemo-n` | Rancher v2.16.0 on a cluster with node groups, which had not been run before. `/ping` 200 after 107 seconds, login 201, the `local` cluster active. The uninstall ended with the error of the chart and the note that says what is left, and the cleanup job removed it |
| An AI agent drives eksdemo | both | The live test of the MCP server passed against both clusters: read, plan, and a change that needs the flag |
| Your own API with kro and ACK | `eksdemo-n` | kro v0.10.0 and the ACK S3 controller 1.0.16. A `WebApp` without a bucket: 2 replicas, 200, no bucket. With `bucket.enabled`: the bucket was created, and deleting the `WebApp` removed it |
| Your own API with Crossplane | `eksdemo-n` | Providers v2.10.0. The uninstall of `crossplane-core` stopped while the bucket existed, and removed the providers and their 55 definitions after it was gone |
| OpenTofu from Git | `eksdemo-n` | Ready in 51 seconds. Four calls saved four items. The memory of the function, changed by hand, was back to 128 after 94 seconds. The uninstall destroyed everything in 47 seconds. With `--manual-approval` nothing was created before the approval, and the apply took 40 seconds after it |
| Policy guardrails | `eksdemo-n` | Kyverno refused a privileged Pod and a Deployment made privileged, with the message of the policy, and the regular Pod ran |
| Backup and restore | `eksdemo-n` | Velero chart 12.2.6. A backup `Completed` with 9 objects in the bucket. The uninstall kept the bucket while it held a backup and deleted it when it was empty |
| Scale to zero on a queue | `eksdemo-n` | KEDA chart 2.21.2. No worker with an empty queue, the first one 17 seconds after 60 messages, 10 at most, back to zero after 109 seconds |
| Canary release | `eksdemo-n` | Argo Rollouts chart 2.44.2. 1 of 4, then 2 of 4, then all, in 84 seconds, with both versions answering in between. The uninstall removed its custom resource definitions |
| An IAM role for one Pod | `eksdemo-n` | Only the Pod with the association had the role and could list the Availability Zones |
| Browser IDE for the demo | `eksdemo-n` | Two IDEs, created in 766 and 827 seconds, each with no inbound rule in its security group, IMDSv2 required and an encrypted volume. From inside, `kubectl get nodes` listed the 4 nodes and the tools ran, with `kubectl` v1.37.4 in the second one. The tunnel of `connect vscode` answered 200. The delete left no stack and no secret, see the note below for one of the three deletes |
| Clean up | all | `delete cluster` on `eksdemo-h` and `eksdemo-a` left no stack, instance, volume, VPC, network interface, security group, load balancer, role, policy or log group. On `eksdemo-n`, where `aws-fluent-bit` had been installed, the two log groups that Fluent Bit creates were still there: found and fixed, see below |

The chart versions, each one installed and removed on `eksdemo-n`, with the chart and the image tag checked:

| Chart | Version | Also checked |
|---|---|---|
| Argo CD | 10.20.13 (v3.6.7) | The GitOps row above |
| Argo Rollouts | 2.44.2 (v1.11.0) | The canary row above |
| Argo Workflows | 2.0.23 (v4.1.8) | |
| KEDA | 2.21.2 | The queue row above |
| AWS Load Balancer Controller | 3.8.0 | The load balancer row above |
| Fluent Bit | 0.59.1, image 3.5.12 | |
| cert-manager | 1.22.0 | Issued the certificate of Rancher |
| podinfo | 7.1.0 | |
| Goldilocks | 11.3.3 (v4.16.3) | |
| Headlamp | 0.47.0 | |
| Contour | 0.10.0 (1.34.0) | Ghost answered behind it: the home page, the admin login, 404 for an unknown host |
| Istio base and istiod | 1.32.2 | A new Pod in a labelled namespace got the `istio-proxy` container and became Ready |
| Linkerd CRDs and control plane | 2026.12.4 (edge-26.12.4) | A new Pod in an annotated namespace got the `linkerd-proxy` container and became Ready |
| kube-prometheus-stack | 96.9.4 (v0.96.0) | The observability row above |
| kube-prometheus-stack with Amazon Managed Prometheus | 96.9.4 | The targets were read from the workspace. The uninstall with `--delete-dependencies` left no workspace, no role and nothing in the namespace |
| Prometheus Node Exporter | 6.0.1 (1.13.1) | |
| EFS CSI driver | 5.0.1 (4.0.1) | |
| Velero | 12.2.6 (1.18.2) | The backup row above |
| Cilium | 1.20.6 | After the uninstall no node had the CNI file of Cilium, and a new Pod ran on each of the 4 nodes |

Nitro Sandboxes, three things that had not been tried: a volume claim in a sandbox works, EKS Pod Identity in a
sandbox works, and a Pod with only `runtimeClassName: confidential-sandbox` does not start, because that class
requires a policy annotation. See [nitro-sandbox.md](nitro-sandbox.md#volumes-iam-roles-and-confidential-mode).

Found and fixed by this run:

* **`uninstall kube-prometheus-stack` could leave Prometheus running.** The chart deletes the `Prometheus` and
  the `Alertmanager` objects and the operator at the same time. When the operator was gone first, its finalizer
  stayed, the objects stayed in `Terminating` and their Pods kept running. It happened in this run and broke the
  next install in the namespace. Control: with the operator stopped on purpose, the binary without the fix left
  both objects in `Terminating`, and the binary of v0.25.0 released them and left the namespace empty. The Secret
  `prometheus-admission` is also removed now.
* **`install storage-ebs-csi` twice left no default StorageClass.** On a cluster that already had the driver, the
  install took the default from its own class `gp3` and then stopped at Helm. The next volume claims without a
  class stayed `Pending`, which is how it was found: WordPress and Ghost did not start. After the fix, a second install left `gp3` as the default class, and a claim without a class got an encrypted `gp3` volume with the key `aws/ebs`.
* **The default StorageClass on node groups was not encrypted.** It is now, like on EKS Auto Mode.
* **`uninstall istio istiod` left a ConfigMap in every namespace**, 17 of them in this run. After the fix the uninstall left none.
* **MCP: `describe_architecture` answered `"components": null` for `kagent`**, which its own installer installs,
  and the name of an application with a dash, the way the documentation writes it, was "unknown". Both fixed,
  with tests.
* **A second vLLM argument was needed for a larger model**, hence `--max-model-len`.
* **`delete cluster` left the log groups of Fluent Bit.** `aws-fluent-bit` and CloudWatch Container Insights
  create their log groups when the first log arrives, so no stack and no Helm release owns them. `delete cluster`
  deletes them now, after the control plane is gone, unless `--keep-logs` is set. The new step was run against
  the two groups that `eksdemo-n` had left, with a group of a cluster named `eksdemo-n2` as the control: the two
  were deleted and the control stayed. A whole `delete cluster` with Fluent Bit installed was not run again.

Seen once and not reproduced: one of three deletes of the IDE left its CloudFormation stack in
`DELETE_IN_PROGRESS` for 23 minutes. CloudFormation had asked EC2 to terminate the instance 38 seconds after the
IDE was ready, and the instance ended `stopped` and not `terminated`. A second `aws ec2 terminate-instances` on
it let the stack finish in under a minute. The same delete, 30 seconds after a new IDE was ready, took 68
seconds. The [IDE tutorial](vscode-ide.md) says what to do.

Kubecost `cost-analyzer` 2.9 was looked at again. 2.9.6 is the newest version on the public registry of the
chart, and it does not install without a federated store in an object bucket: its message is "Kubecost 2.9.x
is only used for preparing agents to upgrade to 3.0". It is a migration release, so `kubecost-eks-amp` stays on
2.8.4.

Mistakes of the checks, not of `eksdemo`, kept here so that they are not repeated: a check that counted every
`argoproj.io` definition blamed Argo Rollouts for the ones of Argo CD and Argo Workflows; a check for "no arm64
node" found the `system` node of Auto Mode; an install started seconds after the uninstall of the same
namespace had its Service deleted with the namespace. Each one was run again with the check corrected.

Not validated in this run, and run later the same day (the section before this one): a machine joining the
hybrid cluster, kagent with a second key and on EKS Auto Mode, OpenCost behind an Ingress, and chart 4.0.0 of
`secrets-store-csi-driver-provider-aws`. The recommendation of resource optimization on Kubernetes 1.37 was read the
day after (the first section of this page). Still not run: Kimi-K2 and the other models of hundreds of billions
of parameters, described in
[llm-inference.md](llm-inference.md#the-large-models).

## Validated on 2026-12-14: KEDA, Argo Rollouts, Pod Identity, OpenTofu serverless, official images, Kubernetes 1.37

Two clusters in us-east-2, created with `eksdemo` and deleted at the end. `eksdemo-a`: Kubernetes 1.35, three
`m5.xlarge` on Amazon Linux 2023. `eksdemo-b`: Kubernetes 1.37, created with `--public-access-cidrs` set to the
address of the workstation.

| Demo | Versions | What was checked |
|---|---|---|
| `create cluster --public-access-cidrs` | Kubernetes 1.37 | 3 nodes Ready in 18 minutes. The endpoint had public access for the one address given and private access on, and the nodes joined |
| `install example-keda-sqs` | KEDA chart 2.21.1 | No worker with the queue empty. After 60 messages: the first worker after 19 seconds, 10 at most, and none again after 134 seconds with the queue empty. The uninstall left no queue, no IAM role and no custom resource definition of KEDA |
| `install argo-rollouts` | chart 2.44.1, v1.11.0 | One controller replica. The uninstall left no Pod and no custom resource definition |
| `install example-rollout` | podinfo 6.16.0 to 6.17.0 | Four Pods moved 3 + 1, then 2 + 2, then 0 + 4 in 72 seconds. At 2 + 2, 17 of 40 requests to the Service were answered by the old version and 23 by the new one |
| `install example-pod-identity` | add-on `eks-pod-identity-agent` | Install in 50 seconds, the add-on included. The Pod with the association was `assumed-role/eksdemo-<cluster>-pod-identity` and listed the zones. The other one, on the same image, was the node role and got `UnauthorizedOperation`. No IAM annotation on the service account. The uninstall removed the association and the role |
| `install example-opentofu` | module `examples/opentofu/serverless`, tofu-controller 0.17.0 | Ready 55 seconds after the install. Four `curl` calls to the API answered with the saved item, and DynamoDB had 4 items. Memory of the function changed by hand from 128 to 512 MB was back to 128 after 91 seconds. With `--manual-approval` nothing existed in AWS until the approval, then the API answered 41 seconds after it. `uninstall` took 46 seconds and left no table, function, role, log group or API |
| `install example-wordpress -P ...` | WordPress 7.2.0, WP-CLI 3.0.1, MariaDB 11.8.10, from `public.ecr.aws/docker/library` | Ready 34 seconds after the install. The login form answered 200, the right password led to the dashboard and a wrong one showed the form again. The uninstall left nothing in the namespace |
| `install ingress-contour` | chart 0.9.0, Contour v1.33.8, Envoy v1.38.9 | Routed the Ingress of Ghost by host name, and answered 404 for an unknown host. The uninstall left nothing in the namespace and no load balancer |
| `install example-ghost -I ... --ingress-class contour` | Ghost 6.83.0, MySQL 8.4.13, from `public.ecr.aws/docker/library` | Ready 75 seconds after the install, with the administrator created by the setup Job. Through Contour: the home page with the blog title, admin login 201, wrong password 422. The uninstall left nothing in the namespace |
| `create nodegroup --os WindowsServer2022FullContainer` | | The node had the taint `os=windows:NoSchedule` and the label `node.kubernetes.io/exclude-from-external-load-balancers=true`. None of 12 Linux Pods without a node selector went to it |
| `install example-windows-iis` | | Ran on the Windows node with the taint, and IIS answered 200 through `kubectl port-forward` |
| `uninstall cilium` | | Before: `05-cilium.conflist` on the nodes. After: only `10-aws.conflist`, and a DaemonSet with a Pod network got a ready Pod with an IP address on every node. The cleanup DaemonSet was gone |
| `uninstall crossplane-core` | Crossplane 2.5.0 | With a bucket of `example-crossplane-webapp` in the account: the uninstall stopped, named `Bucket/shop-assets` and deleted nothing. With the bucket being deleted: it waited, then removed the providers in 34 seconds. Afterwards no provider, no custom resource definition of the AWS providers and no Pod in `crossplane`. The 21 definitions of Crossplane itself stay, as Helm does with the definitions of a chart |
| `uninstall velero --delete-dependencies` | Velero 1.18.2 | With a backup in the bucket (9 objects): the bucket was kept and the command that deletes it was printed. With the bucket empty: it was deleted |
| `install kube-prometheus-stack`, `install argo-cd` | | On Kubernetes 1.37: Grafana health and login 200, Prometheus ready with 31 targets up, Argo CD health 200 and an admin session token |

The demos of [the validation script](#how-to-run-it-again) also passed on Kubernetes 1.37: the AWS Load Balancer
Controller with the 2048 game behind a Network Load Balancer, Karpenter adding and removing a node, kro with ACK
and its S3 bucket, a public Service, and a Graviton node group. After that, the default version of
`create cluster` became 1.37.

The Bitnami applications ([issue 42](https://github.com/brunokktro/eksdemo/issues/42)):

| Application | Now |
|---|---|
| `example-wordpress` | Docker Official Images, see above |
| `example-ghost` | Docker Official Images, see above |
| `ingress-contour` | The chart of the Contour project, see above |
| `keycloak-amg` | Still the frozen images of `docker.io/bitnamilegacy`. An official image exists (`quay.io/keycloak/keycloak`), but the application relies on the Bitnami chart and its configuration job to create the SAML link with Amazon Managed Grafana. Moving it means writing that configuration again for current Keycloak and checking the login with a Grafana workspace |

What this run found and fixed:

- `uninstall example-opentofu` of a request whose plan failed waited 10 minutes and failed: the controller cannot
  destroy what it never applied. The uninstall now reads whether a revision was applied, and when none was it
  removes the request without a destroy. The state Secret is no signal: the controller writes it even when the
  plan fails.
- Flux leaves archives out of what it fetches, so `lambda.zip` was missing. With it, the artifact of the whole
  repository was 4.3 MB, over the 4 MB that tofu-controller can send to its runner. The source now holds only the
  directory of the module, with its archives.
- `uninstall argo-rollouts` left 5 custom resource definitions, and `uninstall ingress-contour` the Secrets
  `contourcert` and `envoycert`. Both are removed now.
- `uninstall crossplane-core` refused while a managed resource was still being deleted after its `WebApp` was
  gone. It now waits for it.
- An uninstall with `--delete-dependencies` returns before CloudFormation has deleted the IAM role. An install of
  the same application started right after sees the role as existing and skips it, and the application then
  runs without a role. Wait a minute between the two.

## Validated on 2026-12-16: the tutorials, five chart bumps, and Karpenter with access entries

Two clusters in us-east-2. `blue` was created the way the [Create a cluster](create-cluster.md) tutorial says:
Bottlerocket, 3 x `t3.xlarge`, and every tutorial below was run on it from the first command to the last, with the
outputs of that run now in the tutorial. `eksdemo-c`: Kubernetes 1.37, 3 x `m5.xlarge` on Amazon Linux 2023, for
the chart bumps. The hosts were under a test sub-domain of a public hosted zone, and the records and the
certificate were removed at the end.

The tutorials ([issue 36](https://github.com/brunokktro/eksdemo/issues/36)):

| Tutorial | What was checked |
|---|---|
| Create a cluster | The cluster was created in 966 seconds with the command of the page |
| ACM certificate | Requested, validated through the hosted zone and `ISSUED` when the command returned. Before the fix it returned at `PENDING_VALIDATION` |
| `install aws-lb-controller`, `install external-dns` | Controller running, records written to the hosted zone |
| `install example-game-2048` with TLS | An ALB with the ACM certificate: HTTPS 200 with the certificate checked, HTTP 301 to HTTPS |
| `install ingress nginx`, `install cert-manager` | An NLB with two target groups of type `ip`. A Let's Encrypt certificate issued in 93 seconds. Game 2048 behind both answered HTTPS 200 |
| `install storage ebs-csi` | A PersistentVolumeClaim of `gp3` became `Bound` |
| `install karpenter` | 10 Pods ran 35 seconds after the scale up, with 1 NodeClaim (a Spot `c8i.xlarge`). 118 seconds after the scale down there were 0. The node role has an EKS access entry and no entry in `aws-auth` |
| `install kube-prometheus stack-amp`, `install kube-prometheus karpenter-dashboards` | Grafana over HTTPS: health 200, login 200, wrong password 401. The workspace held `kube_pod_info` of 8 namespaces. The two Karpenter dashboards were in Grafana |
| `install kubecost eks-amp` | Over HTTPS 401 without the password and 200 with it. 9 namespaces with cost in the allocation API and 9 in the workspace |
| `install vpc-lattice-controller` | `/parking` and `/review` through the Lattice service went to the right Pods |
| `install consul` | UI over HTTPS 200, 3 server peers and a leader |

The chart bumps ([issue 1](https://github.com/brunokktro/eksdemo/issues/1)), each one installed, checked and uninstalled:

| Application | Versions | What was checked |
|---|---|---|
| `install argo cd` | chart 10.20.12, v3.6.6 | Health 200, an admin session token, a wrong password 401. The uninstall now leaves nothing |
| `install argo workflows` | chart 2.0.22, v4.1.7 | UI answered, a workflow ran to `Succeeded`, the uninstall left nothing |
| `install falco`, `install falco-event-generator` | chart 9.2.2 (0.45.2), generator chart 0.4.0 | 0 alerts before the generator and 94 after 75 seconds |
| `install adot-operator` | chart 0.122.1, operator 0.158.0 | The operator ran a collector with the IAM role in the Pod. The uninstall left no object, no CRD and no webhook |
| `install k8sgpt-operator --bedrock-model` | chart 0.2.29, K8sGPT 0.4.41 | A Pod with an image that does not exist got an explanation from Claude Haiku 4.5 on Amazon Bedrock (271 characters). The IAM role trusts the service account the operator creates |
| `install harbor` | chart 1.20.0, Harbor 2.16.0 | Over HTTPS: ping `Pong`, admin login 200, wrong password 401, a project created 201, the registry answered 401 without a login |
| `install kubecost vendor` | chart 3.3.2 | UI 200. The allocation API had data about 19 minutes after the install (`kubecost`, `kube-system` and idle cost) |
| `install kubecost eks` | chart 3.3.2 | UI 200. 14 namespaces with cost 17 minutes after the install |
| `install kubecost eks-amp` | chart 2.8.4 | Behind Ingress NGINX: 401 without the password and 200 with it. 9 namespaces with cost in the allocation API and 9 in the Amazon Managed Prometheus workspace. The uninstall deleted the workspace and both IAM roles |

Found and fixed by this run:

* `create acm-certificate` returned at `PENDING_VALIDATION`.
* `get iam-policy -o yaml` printed the first managed policy in front of the second one.
* The uninstall of Argo CD left the Redis Secret and the objects of a hook Job. The uninstall of ADOT left a Secret
  and a service account. The uninstall of the Kubecost 3 applications left four EBS volumes, two of 32 GiB.
* The uninstall of Consul left the ACL token and the volumes of the servers, and a second install in the same
  namespace never finished: the `acl-init` Job retried for ever.
* Argo Workflows could not run a workflow (`workflowtaskresults` forbidden), and K8sGPT could not read its IAM
  role, because the operator names the service account `k8sgpt-<namespace>`.
* K8sGPT operator 0.2.29 panics when the `K8sGPT` object has `extraOptions` and no `backstage` block, and no
  result is ever created. The object that `eksdemo` creates sets it.
* The Gateway API examples of the VPC Lattice tutorial on the `main` branch do not apply to the controller
  version `eksdemo` installs. The tutorial uses the files of the `v1.0.6` tag.
* Kubecost `cost-analyzer` 2.9.7 did not install: it needs a federated store and the `finopsagent`, and it stopped
  with "Cluster ID is set in two places". `kubecost-vendor` and `kubecost-eks` moved to the `kubecost` chart
  3.3.2, and `kubecost-eks-amp` stays on 2.8.4.

## Validated on 2026-12-13, third run: Crossplane, OpenTofu, guardrails, backup

One cluster in us-east-2 with a managed node group (Kubernetes 1.35, three `m5.xlarge` on Amazon Linux 2023),
created with the released `eksdemo` 0.22.0 and deleted at the end.

| Demo | Versions | What was checked |
|---|---|---|
| `install crossplane-core` | Crossplane 2.5.0, provider family 2.10.0 | The provider family became healthy, and both provider configurations were created: `ProviderConfig` for cluster-scoped managed resources and `ClusterProviderConfig` for the namespaced ones |
| `install crossplane-s3-provider` | provider-aws-s3 2.10.0 | Healthy 41 seconds after the install, with its IAM role. `uninstall --delete-dependencies` removed the role |
| `install example-crossplane-webapp` | function-go-templating 0.13.3, function-auto-ready 0.7.5 | Two `WebApp` objects were Ready 10 seconds after the `apply`: Deployments with 2 and 3 replicas, Services that served the page, and an S3 bucket only for the one that asked for it. A change of `replicas` was applied, a deleted Deployment was back after 1 second, and deleting the objects removed the bucket from Amazon S3. With `--api-style v1`, a claim in a namespace was Ready after 4 seconds, with a cluster-scoped composite resource and bucket behind it, and deleting the claim removed everything |
| `install flux-tofu-controller` | tofu-controller 0.17.0, OpenTofu 1.12.1 | The controller rolled out and the service account of its runner Pods had the IAM role. The runner image has the `tofu` binary and no `terraform` binary |
| `install example-opentofu` | module `examples/opentofu/bucket` | The bucket existed 36 seconds after the install, with the tags of the module, and the outputs were in a Secret. Tags removed by hand were back after 45 seconds. With `--manual-approval` no bucket was created until the plan was approved, then it existed after 27 seconds. `uninstall` waited for the destroy (34 seconds) and left no bucket, no object and no state |
| `install policy kyverno` | Kyverno 1.20.0 | With the policy of `examples/kyverno/disallow-privileged.yaml`: a privileged Pod was refused with the message of the policy, a Deployment patched to privileged was refused, and a regular Pod ran. `uninstall` left no webhook configuration |
| `install velero` | Velero 1.18.2 | A backup of the `podinfo` namespace was Completed after 14 seconds with 18 items and 9 files in the bucket. The namespace was deleted, and a restore was Completed after 15 seconds: the Deployment ran again and a ConfigMap created by hand had its content |
| `install example-wordpress -P ...` | chart 15.0.13, images from `bitnamilegacy` | The home page and the login form were served through the Service |
| `install kube-prometheus-stack-amp -P ...` | 96.2.1 | 150 seconds after the install, a query to the workspace of Amazon Managed Service for Prometheus returned `kube_pod_info` for 22 Pods |

The Bitnami applications with the frozen images of `docker.io/bitnamilegacy`
([issue 42](https://github.com/brunokktro/eksdemo/issues/42)):

| Application | Result |
|---|---|
| `example-wordpress` | Works, see the table above |
| `ingress-contour` | The Contour Deployment and the Envoy DaemonSet ran with no restart and no error line in the log. No route was sent through it |
| `example-ghost` | The Ghost and MySQL Pods became Ready. Ghost refuses a password it considers insecure and then restarts in a loop, with `Sorry, you cannot use an insecure password` only visible with `--set image.debug=true`. The page was not reached from another Pod in the test, and the Ingress was not tested |
| `keycloak-amg` | Keycloak and PostgreSQL ran, the job that configures the realm ended, and the master realm answered 200. The last step of the install reads the SAML descriptor through the public host name, which the test did not have, so the SAML link with Amazon Managed Grafana was not completed |

These images are WordPress 6.0.1, Contour 1.22.0, Ghost 5.62.0 and Keycloak 18.0.2, from 2022 and 2023, and
they get no fixes.

What this run showed besides the demos:

- `uninstall example-opentofu` used to remove the Git source together with the request. The controller could
  not run the destroy without the module, and the bucket stayed in the account. The uninstall now deletes the
  request first and waits.
- After `uninstall policy kyverno`, two webhook configurations of the cleanup controller stayed in the
  cluster, one of them called for every create and update. The uninstall deletes them now.
- `uninstall velero --delete-dependencies` says that the bucket must be deleted by hand, and returns 0.
- `uninstall crossplane-core` leaves the Pod of the AWS provider family and 26 custom resource definitions.
- After `uninstall flux-tofu-controller`, a Secret named `terraform-runner.tls-...` stays in `flux-system`.

## A new cluster, looked at the way a security scanner does, on 2026-12-13

`eksdemo create cluster` with no flags, right after it returned:

| What | Found |
|---|---|
| Node image | The nodes ran `amazon-eks-node-al2023-x86_64-standard-1.35-v20261210`, the image that EKS recommended at that moment, built 3 days before. `eksdemo` reads the recommended image when it creates a node group, and Karpenter does the same when it is installed. A node group is not updated afterwards |
| Pending updates on a node | None, security or other |
| Instance metadata | IMDSv2 required, hop limit 2 |
| Public addresses on nodes | None |
| Node volumes | Not encrypted. Fixed: a node group now has an encrypted volume, checked on a new node group of the same cluster |
| Kubernetes version | 1.35, the default of `eksdemo`. EKS also offered 1.36 and 1.37, all three in standard support. Choose with `--version` |
| Add-ons | `coredns`, `kube-proxy` and `metrics-server` at the default version of EKS, `vpc-cni` at the newest |
| Control plane logs | All five types on |
| API endpoint | Public, open to `0.0.0.0/0`, no private access |
| Secrets | No KMS key of your own for envelope encryption |
| Browser IDE (`create vscode`) | Newest Amazon Linux 2023 image at creation, IMDSv2 required, encrypted volume |

The last two rows of the cluster are what a scanner such as AWS Security Hub reports for a default cluster.
Both are choices for a demo that is deleted the same day: the endpoint is reached from a laptop, and a KMS key
costs money and takes at least 7 days to delete. Amazon Inspector was not on in the Region, so there is no list
of findings by CVE.

## Cluster deletion validated on 2026-12-12

| Command | What was checked |
|---|---|
| `delete network-interface` | A detached interface was deleted. An interface attached to a node was refused with the id of the instance and stayed in use. An unknown id returned an error |
| `delete cluster` | With Karpenter installed and one of its nodes running, and with a detached interface in a private subnet tagged the way the VPC CNI tags its own: the command deleted that interface and said so, while the cluster stack was still being deleted. An interface with the tag of another cluster was left alone. The cluster stack finished two minutes later, and no stack, network interface, volume, instance, security group, IAM role, queue or VPC of the cluster was left. The control plane log group stayed and was deleted with `delete log-group` |

## Validated on 2026-12-12: EKS Auto Mode on Kubernetes 1.36

Two clusters in us-east-1, both created with `eksdemo create cluster <name> --auto-mode -v 1.36` (platform version
eks.19, `eksctl` 0.234.0, nodes on Bottlerocket). The steps are in [auto-mode.md](auto-mode.md).

| Demo | Version installed | What was checked |
|---|---|---|
| `create cluster --auto-mode` | Kubernetes 1.36 | Created in 14 and 16 minutes. No node group, the node pools `general-purpose` and `system`, the node class `default`, and `metrics-server` as the only EKS add-on. The IngressClass `alb` (controller `eks.amazonaws.com/alb`) and the default StorageClass `gp3` (provisioner `ebs.csi.eks.amazonaws.com`) were there right after the command returned |
| Install guard on Auto Mode | n/a | `install karpenter`, `install aws-lb-controller` and `install storage ebs-csi` each stopped with the message that names Auto Mode and what to use instead. No IAM role and no Helm release was created. `install metrics-server` stopped with the EKS add-on message |
| Auto Mode compute, with `example-inflate --replicas 5` | n/a | Auto Mode added a `c6a.2xlarge` to the `general-purpose` pool and the 5 pods were ready about half a minute after the install. After the uninstall the node was gone in 82 seconds |
| Auto Mode load balancer, with `example-game-2048 --public` | NGINX stable | An internet-facing Network Load Balancer was created with no AWS Load Balancer Controller in the cluster, the game answered 200 through it, and the uninstall deleted it. Run on both clusters |
| Auto Mode Ingress with the class `alb` | NGINX stable | An Ingress applied by hand in front of the game, with the scheme and target type annotations that the ingress flags write: an internet-facing Application Load Balancer was created, the game answered 200, and deleting the Ingress deleted it. Without TLS |
| Auto Mode storage on the StorageClass `gp3` | n/a | A 1 GiB claim without a class was bound, the pod wrote a file to it, the EBS volume was `gp3` and encrypted, and deleting the namespace deleted the volume |
| A NodePool of the user (Graviton on Spot) | n/a | A pod that selects the pool made Auto Mode launch a `c7g.large` Spot instance with the labels of the pool. Deleting the pool removed the node |
| In-place Pod resize | Kubernetes 1.36 | `kubectl patch --subresource resize` took the CPU request of a running `example-inflate` pod from 1 to 250m. Same UID and restart count 0 before and after, and the Deployment template still asked for 1 |
| `install autoscaling rightsizing --target-namespace inflate` | API `eks.amazonaws.com/v1beta1` (preview) | The policy was Ready and selected 1 workload, and a `ResourceOptimization` object appeared for the Deployment. Patched to `Apply`, the object followed. `uninstall` removed the policy and the object |
| Nitro Sandbox, with `example-game-2048 --runtime-class isolated-sandbox` | NGINX stable | Installed next to the same game without the flag, both behind a Network Load Balancer and both answering 200. Auto Mode added a `c8a.large` for the sandboxed pod. Inside it the machine is `c8a.enclave` with 1 CPU and 144 MB, inside the other one it is the node, `c6a.large` with 2 CPUs |
| `delete cluster` on Auto Mode | n/a | First cluster: returned in 48 seconds, the cluster stack was gone 4 minutes later, and no stack, instance, volume, network interface, load balancer, target group, security group, VPC or IAM role was left. Second cluster, deleted with the game and its load balancer still there: the command waited for the control plane, deleted the log group and returned in 173 seconds. The log group was still absent 3 minutes later and nothing else was left |

Two things this run did not show (the `--ingress-host` path on Auto Mode was run later the same day, see below):

- A recommendation of resource optimization and the resize it causes: it needs about 12 hours of usage history.
  A third cluster was left running for it, see the next table.
- `delete cluster` on a cluster with node groups and Karpenter after the change of the cleanup to the context of
  the cluster. That change is covered by unit tests and by the reproduction in issue 37.

Found by this run: deleting the log group of the control plane as soon as `eksctl` returns does not hold, because
EKS creates it again while the control plane is being deleted. The first cluster showed it, the second one
confirmed the fix.

## Validated on 2026-12-12: the recommendation of resource optimization, after 12 hours

A third EKS Auto Mode cluster (us-east-1, Kubernetes 1.36) ran six `example-inflate` Pods, each asking for 1 CPU,
with the policy of `install autoscaling rightsizing --target-namespace inflate` in `Recommend` mode for 12 hours.

| Demo | Version installed | What was checked |
|---|---|---|
| Recommendation of `autoscaling rightsizing` | API `eks.amazonaws.com/v1beta1` (preview) | 12 hours and 2 minutes after the policy was created, the `ResourceOptimization` object of the Deployment had a recommendation: CPU request 500m, memory request 20Mi. It said that the memory part is a recommendation only, because the container declares no memory request |
| The policy switched to `Apply` | same | 39 seconds later the six Pods had a CPU request of 500m. Same UID and restart count 0 for the six, before and after |
| The nodes follow | n/a | Within 8 minutes Auto Mode replaced the `c6a.2xlarge` of the Pods by a `c6a.xlarge`, and the Pods moved to it |
| `delete cluster` | n/a | Returned in 125 seconds and no load balancer, log group or VPC of the cluster was left |

## Validated on 2026-12-12: Rancher, Nitro Sandboxes and the MCP server on Kubernetes 1.36

One EKS Auto Mode cluster in us-east-1, created with `eksdemo create cluster <name> --auto-mode -v 1.36`. The
steps are in [install-rancher.md](install-rancher.md), [nitro-sandbox.md](nitro-sandbox.md) and [mcp.md](mcp.md).

| Demo | Version installed | What was checked |
|---|---|---|
| `install rancher -P ...` | Rancher v2.16.0, chart 2.16.0 | With `ingress nginx` and `cert-manager` installed first. The host name of the Ingress was the DNS name of the load balancer of the ingress controller. `/ping` answered 200 after 52 and 91 seconds in two runs, the dashboard page answered, the certificate carried that DNS name, the login with the bootstrap password returned 201 and a wrong password 401, the cluster `local` was `active` with the provider `eks`, and Rancher listed 3 of 3 nodes. With a Service that has no load balancer the install stopped before Helm, with the command to run |
| `uninstall rancher` | Rancher v2.16.0 | Three runs: Rancher was removed (no pod, the address answered 404) and the command ended with the error of the chart, `job rancher-post-delete failed`, after about 70 seconds. It left 16 namespaces, 97 custom resource definitions and the releases `fleet-crd` and `rancher-turtles`, and printed how to remove them. `helm uninstall` of a Rancher installed with `helm install` did the same. The cleanup job that Rancher publishes (v1.1.1) then removed every definition and release in a little over 7 minutes, left two namespaces, and did not touch cert-manager or the ingress controller |
| `install example-nitro-sandbox` | Amazon Linux 2023 image | Three pods with the same command. `regular` printed the node (`c6a.large`, 2 CPUs, kernel up for 215 s). `sandboxed` and `sandboxed-no-network` printed `c8a.enclave`, 1 CPU, 144 MiB, a kernel up for 12 s and virtual disks. `sandboxed-no-network` had only the loopback address and no route, and could not resolve a name, while `sandboxed` reached a website. With `--cpu 2 --memory 1Gi` the sandbox had 2 CPUs and 1149 MiB |
| `install agent-sandbox` | v1.0.14 | The controller rolled out. `example-nitro-sandbox --warm-pool 5` had 5 sandboxes ready within seconds. Three claims were each Ready 1.4 seconds after the `apply` returned, code ran in a claimed sandbox, the sandbox had no network, and it was gone 4 seconds after its claim was deleted. Without the controller, the example stopped with the command to run. `uninstall` of the example with a claim still there left only the sandbox of that claim, which went away with the claim. `uninstall` of `agent-sandbox` removed the controller and its 4 custom resource definitions |
| Blueprints of `aws-samples/sample-eks-nitro-sandbox`, as they are | commit of 2026-12-12 | "hello sandbox": the regular pod reported `c6a.large`, the sandboxed ones `c8a.enclave`, and a second sandboxed pod on the same node was Ready in 6 seconds. "warm pool" with agent-sandbox v1.0.10: pool of 5 ready in 9 seconds, three claims Ready in 1.3 seconds each |
| `eksdemo mcp` | Go SDK 1.9.1, protocol 2026-07-28 | The live test started the binary the way an agent does: 6 tools without `--allow-changes`, the catalog of 84 applications, `get cluster` as JSON, `plan_install` with the dry run, and a plan with the dry run turned off refused. With `--allow-changes`: `example-inflate` installed through a job, the same install again reported as failed with the message of Helm, and uninstalled. Kiro CLI, connected to the read-only server, listed applications, read the cluster, planned an install and reported that no install tool exists. `create_cluster` created a second Auto Mode cluster as a job (16 minutes 53 seconds, 52 status calls), `get` then showed it ACTIVE, and `delete_cluster` deleted it as a job in 2 minutes 18 seconds, with nothing left |
| `delete cluster` | n/a | With the ingress controller and its load balancer still there: the command returned in 144 seconds, with the wait for the control plane and the deletion of the log group, and the cluster stack was gone 251 seconds after it started. No stack, instance, volume, load balancer, target group, network interface, security group, VPC, IAM role or log group was left |

What this run did not show:

- Rancher on a cluster with node groups, or with another ingress controller.
- Rancher in a browser: the checks went through its API and the status of its pages.
- The confidential mode of the sandboxes, and Pod Identity or a volume inside a sandbox.
- The MCP server from Claude Code or Cursor.

## Validated on 2026-12-12: applications on a host name, with a public hosted zone

On an EKS Auto Mode cluster (us-east-1, Kubernetes 1.36), with a public hosted zone of the account. Every record
and the certificate were removed afterwards, and the list of records of the zone was the same as before.

| Demo | Version installed | What was checked |
|---|---|---|
| `create acm-certificate "*.<name>"` | n/a | The certificate was requested, validated through the hosted zone and issued in under a minute |
| `install external-dns` | chart 1.24.0, v0.24.0 | Created the records of the two applications below. With the provider setting in the form the chart asks for now, the install printed no deprecation warning, and a record for a third host name was created |
| `install example-game-2048 -I <host>` | NGINX stable | On Auto Mode, with no AWS Load Balancer Controller: an internet-facing Application Load Balancer with the certificate on its HTTPS listener. The game answered 200 over HTTPS with the certificate checked by the client, and HTTP answered 301 to HTTPS |
| `install rancher --hostname <host>` | Rancher v2.16.0 | The Ingress had the host name, `/ping` answered 200 on it, the certificate carried it, the login returned 201 and a wrong password 401, and the cluster `local` was `active`. The first login attempt, made the moment `/ping` answered, got no response |

## Validated on 2026-12-12: real applications (store, .NET) on Kubernetes 1.35 and 1.36

Two clusters. One in us-east-2 with managed node groups on Kubernetes 1.35: two `t3.large` on Amazon Linux 2023,
one `m7g.large` (Graviton), one `m5.large` on Windows Server 2025 and one on Windows Server 2022. One in
us-east-1 on EKS Auto Mode with Kubernetes 1.36. The steps are in [example-apps.md](example-apps.md).

| Demo | Version installed | What was checked |
|---|---|---|
| `install example-retail-store` | Retail Store Sample App 1.6.3 | The 10 Pods were ready 63 seconds after the install on the node groups and 185 seconds after it on Auto Mode. The Service was a ClusterIP. Through `kubectl port-forward`, a script picked a product, added it to the cart and went through shipping, delivery and payment: the last page had "Order placed" and an order number. Run on both clusters |
| `install example-retail-store` on Graviton | 1.6.3 | With the x86 Linux nodes cordoned, 10 of 10 Pods ran on the `m7g.large` and an order was placed |
| `install example-retail-store --nlb` | 1.6.3 | Auto Mode: a Network Load Balancer with nothing installed for it, the store answered through it 273 seconds after the install and an order was placed through it. Node groups, with `install aws-lb-controller` first: 323 seconds, 20 of 20 requests answered with the Windows nodes in the cluster, and an order was placed |
| `install example-retail-store --public` | 1.6.3 | Node groups, no AWS Load Balancer Controller: a Classic Load Balancer, the store answered through it 159 seconds after the install. With the two Windows nodes registered in it, 8 of 20 requests timed out and the order failed. With the Windows nodes labeled out of the load balancer, 20 of 20 answered and an order was placed (issue 39) |
| `install example-retail-store -I <host>` | 1.6.3 | Auto Mode, with a certificate of ACM and ExternalDNS: an order was placed through `https://`, and no page had a link to plain http |
| `install example-dotnet` | .NET 10.0.12 (`aspnetapp-10.0`) | Ready in 6 to 11 seconds on the node groups and about 20 on Auto Mode. The page answered 200 and `/Environment` showed `Alpine Linux v3.24`, user `app` and `memoryLimit` 268435456, the 256Mi limit of the Pod. Without `--arch` the Pod went to a Graviton node on both clusters and showed `Arm64` |
| `install example-dotnet --arch amd64` and `--arch arm64` | .NET 10.0.12 | `X64` on a `t3.large` and `Arm64` on the `m7g.large`. On Auto Mode `--arch arm64` stayed `Pending` until a NodePool that allows `arm64` was created, and was ready 161 seconds after that |
| `install example-dotnet --os windows` | .NET 10.0.12 | On the Windows Server 2022 node: ready in 47 seconds, `/Environment` showed `Microsoft Windows 10.0.20348` |
| `install example-dotnet --os windows --windows-version 2025` | .NET 11.0.1 (`aspnetapp-11.0`) | On the Windows Server 2025 node: ready in 40 seconds, `/Environment` showed `Microsoft Windows 10.0.26100` |
| `install example-dotnet --nlb` and `-I <host>` | .NET 10.0.12 | The page answered 200 through a Network Load Balancer on both clusters, and through `https://` on Auto Mode, where http was redirected to https |
| `install example-nopcommerce` | nopCommerce 5.00.2, PostgreSQL 17 | The Deployment was ready, which means the store was installed, 110 seconds after the install the first time and 52 to 69 seconds after it with the images already on the node. Through `kubectl port-forward` on port 8080: the home page had the sample products, its 10 images carried the address of the visitor and loaded, the administrator logged in and the dashboard opened. The Pod was deleted, and the new one had the store installed again in 52 to 95 seconds, with the same checks. Run on both clusters |
| `install example-nopcommerce --nlb` | 5.00.2 | Node groups, visited only through the Network Load Balancer: the store answered through it 162 seconds after the install, the home page and the administrator login worked. 9 of the 10 images carried the address of the load balancer and 1 its public IP address, and the two banners kept `localhost:8080` (see the tutorial). An earlier build was also run behind a Network Load Balancer on Auto Mode |
| `install example-nopcommerce -I <host>` | 5.00.2 | Auto Mode, with a certificate of ACM and ExternalDNS: the home page and the administrator login worked through `https://`. The images and the two banners carried the host name with `http://`, and the load balancer redirected them to https (301) |
| Uninstall of the three | n/a | After every uninstall the namespace had no workload, Service, ConfigMap, Secret or Ingress left, and the load balancer was gone. The hosted zone used for `-I` had the same records before and after |

Found by this run and fixed before the first release of these commands:

- `example-dotnet` refused its own default: `--arch` had a list of choices and an empty default.
- On the cluster with Windows nodes, 5 of the 10 Pods of the store were scheduled on the Windows node and never
  started. Every Pod of the three applications now selects Linux nodes.
- `example-nopcommerce` was reported ready while the installation form was still being processed. Ready now
  means that the store is installed and has restarted.
- The store of nopCommerce came up with its images and logo link on `http://localhost/`, because the readiness
  probe and the installer were its first visitors and nopCommerce keeps the host name of the first visitor in a
  cache. Nothing in the Pod opens a page of the store now, and the installation carries the host name that the
  visitor will use.
- With `-I`, the installation form of nopCommerce was refused three times before it worked. `curl` did not send
  the cookie of the form when the request carried the host name of the Ingress, so the cookie is passed by
  hand. Sending the form as https (`X-Forwarded-Proto`) made nopCommerce refuse it, and with its proxy setting
  turned on the store never answered through the load balancer, so the store is installed as an http store and
  the load balancer redirects to https.

Found by this run and not fixed: on a cluster with Windows nodes, Linux Pods without a node selector land on
them (it happened to the Pod of `install aws-lb-controller`), and the Classic Load Balancer of `--public` loses
the requests that go through them. Both are in [issue 39](https://github.com/brunokktro/eksdemo/issues/39), with
a proposal.

One thing about the tests themselves: `kubectl port-forward` to a Pod on a node that joined seconds before fails
with a TLS error until the kubelet has its serving certificate. The first checks of the .NET sample
failed for that reason and passed on a second try.

## Found and fixed by the run of 2026-12-10

Running the recipes found defects that reading the code did not:

* **`example-game-2048` could not start.** Its image is no longer published. Fixed by serving the open source
  game with the official NGINX image.
* **`install karpenter` failed on 1.33 and later.** The default node class was Amazon Linux 2, which has no EKS
  optimized AMI for those versions. Fixed with an Amazon Linux 2023 default and Karpenter 1.15.4.
* **`delete cluster` left Karpenter nodes running.** Its cleanup looked for the Karpenter resources as `v1beta1`,
  which Karpenter 1.1 and later do not serve, so it deleted nothing. The node kept the VPC, the cluster security
  group and the node IAM role from being deleted, and two stacks ended in `DELETE_FAILED`. Fixed: the cleanup uses
  `v1` and waits until Karpenter has terminated its nodes.
  Proven on a second cluster: with the workload still on a Karpenter node, `delete cluster` terminated the node
  and left no stack, IAM role or instance profile.
* **A binary built with a plain `go build` could not create IAM roles for service accounts or node groups.** The
  version was empty and it is used as a tag value. Fixed: such a build reports the version `dev`.
* **Two recipes in the README were wrong.** `kube-prometheus-stack` and `argo-cd` need the `-P` password flag,
  and `eks-node-viewer` is a separate tool, not an `eksdemo` application.

## Not validated

* **The rest of the catalog.** Only the applications above were run on 1.35. [`CATALOG-STATUS.md`](CATALOG-STATUS.md)
  lists every chart that is behind its upstream version.
* **The applications of the 2026-12-11 table doing their job.** Apart from the three rows with an extra check,
  that run proves that the new chart installs and its pods run, not that `cert-manager` issues a certificate or
  that `external-dns` writes a record.
* **Kubecost with an Ingress.** The three `kubecost-*` applications were run on 2026-12-16, with a
  `ClusterIP` Service or behind Ingress NGINX. `kubecost-eks` and `kubecost-vendor` with `-I` and an ALB were not.
* **Ingress with a hostname on a cluster with node groups.** `--ingress-host` with the AWS Load Balancer
  Controller was not run: that controller was validated with an NLB. On EKS Auto Mode the path was run, see the
  table of 2026-12-12 above.
* **Private cluster endpoints with the IDE.** The IDE was only tested against a public endpoint.
* **Regions other than us-east-1, and Kubernetes versions other than 1.35.**

## How to run it again

1. `eksdemo create cluster demo`
2. Run the commands of the table in [Demo recipes](../README.md#demo-recipes) and check each result as described above.
3. `python3 scripts/check-images.py`, `python3 scripts/check-chart-pins.py` and `python3 scripts/check-links.py`
4. `eksdemo delete cluster demo`, then confirm that no CloudFormation stack with the cluster name is left.

Update the date, the versions and the results in this file after each run.
