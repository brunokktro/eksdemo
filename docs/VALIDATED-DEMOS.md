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
