# Cost with Kubecost

> **Version note.** This tutorial installs `kubecost-eks-amp`: Kubecost 2.8.4, from the `cost-analyzer` chart, with Amazon Managed Prometheus. `kubecost-vendor` and `kubecost-eks` install Kubecost 3.3.2 from the `kubecost` chart. Kubecost 3 has no Prometheus and keeps its data in its own aggregator, so those two do not use Amazon Managed Prometheus. Chart 2.9 of `cost-analyzer` is not used, and that is on purpose: it is a migration release. Chart 2.9.6 stops with "Kubecost 2.9.x is only used for preparing agents to upgrade to 3.0" until it has a federated store in an object bucket, so it is a step on the way to Kubecost 3, not a version to run. For cost by namespace with nothing else installed, see also [OpenCost](opencost.md).

Kubecost helps customers monitor and manage Kubernetes spend. `eksdemo` supports 3 different install options for Kubecost:

1. `kubecost-vendor` — Vendor distribution of Kubecost
2. `kubecost-eks` — EKS optimized bundle of Kubecost
3. `kubecost-eks-amp` — EKS optimized Kubecost using Amazon Managed Prometheus

This tutorial walks through the 3rd option, the installation of the EKS optimized Kubecost using Amazon Managed Prometheus (AMP). `eksdemo` makes it very easy and with a single command will automate the following steps:
* Create an AMP workspace with alias `<cluster-name>-kubecost` if one doesn't already exist.
* Create the Kubecost Cost Analyzer IAM Role (IRSA)
* Create the Kubecost Prometheus Server IAM Role (IRSA)
* Install Kubecost configured to use the AMP workspace
* Secure the Kubecost dashboard behind a password (HTTP basic authentication)

1. [Kubecost in two commands](#kubecost-in-two-commands)
2. [Prerequisites](#prerequisites)
3. [Install EKS optimized Kubecost using Amazon Managed Prometheus](#install-eks-optimized-kubecost-using-amazon-managed-prometheus)
4. [(Optional) Inspect Kubecost IAM Roles](#optional-inspect-kubecost-iam-roles)
5. [(Optional) Inspect Kubecost Amazon Managed Prometheus Workspace](#optional-inspect-kubecost-amazon-managed-prometheus-workspace)
6. [Clean up](#clean-up)
7. [(Optional) Alternate Installation Options](#optional-alternate-installation-options)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Kubecost in two commands

The short way is `kubecost-eks`, Kubecost 3.3.2 with its own storage, with no domain and no Amazon Managed
Service for Prometheus. The cluster needs a default StorageClass: on node groups,
`eksdemo install storage-ebs-csi -c <cluster-name>` creates one. Without one the install stops and says so. Before
v0.28.0 it installed, and its four volumes stayed `Pending`.

```
eksdemo install kubecost-eks -c <cluster-name>
kubectl -n kubecost port-forward service/kubecost-eks-frontend 9090
```

Open `http://localhost:9090`. The cost by namespace takes a while to appear: in the run of 2026-12-16, 14
namespaces had a cost 17 minutes after the install. In the run of 2026-12-25, with the Retail Store sample in the
cluster, Kubecost completed its first pass over the data 17 minutes and 27 seconds after the install, and the
store had a cost from then on. On EKS Auto Mode it was 20 minutes and 5 seconds. Until then its API answered with no namespace at all. So install it, and an
application for it to price, before the meeting. It takes longer than [OpenCost](opencost.md) because it does more:
[what each one brings](opencost.md#opencost-or-kubecost) is in one table, for you to choose.

`eksdemo uninstall kubecost-eks -c <cluster-name>` removes it, with its volumes. The EBS CSI driver is what deletes
the EBS volumes, a few seconds later. If you uninstall the driver too, `eksdemo uninstall storage-ebs-csi` waits
for it to finish: before v0.28.0 a driver uninstalled right after Kubecost left two of the volumes in the account.

### What runs, and what each part shows

Kubecost 3.3.2 installs nine workloads, and `eksdemo install kubecost-eks` leaves all of them on. In the run of
2026-12-31, on a cluster with three nodes, all nine were running about three minutes after the install:

| Workload | What it is for | What the run saw |
|---|---|---|
| `kubecost-eks-frontend` | The UI, and one address for every API of the other parts | The APIs below, through it |
| `kubecost-eks-finopsagent` | Collects the usage of the cluster, every 60 seconds | Running |
| `kubecost-eks-local-store` | The storage between the agent and the aggregator, on a volume of 32 GiB | Running, volume bound |
| `kubecost-eks-aggregator` | Computes the costs and answers the queries, from a database on a volume of 32 GiB | `/model/allocation` by namespace: the retail store, `kube-system`, Kubecost itself and what is idle |
| `kubecost-eks-network-costs` | One Pod on every node, which counts the bytes that each Pod sends, and where to | 3 of 3 nodes. Each namespace has its bytes sent and received, and `kube-system` and `kubecost` a cost for traffic to the internet |
| `kubecost-eks-forecasting` | Forecasts of the spend, from what Kubecost has seen | Answered `healthy` |
| `kubecost-eks-cluster-controller` | The actions that change the cluster: automated right-sizing and turndown | Running |
| `kubecost-eks-cloud-cost` | Reads the bill of the cloud account, once it is given a Cost and Usage Report | Running, with no report: `/model/cloudCost/status` answered an empty list |
| `kubecost-eks-mcp` | An MCP server, for an AI agent to ask Kubecost | Started, behind `/mcp` of the frontend |

The network part is the one to open in a demo: `kubectl get --raw` on the allocation API shows it with no UI.

```
kubectl get --raw "/api/v1/namespaces/kubecost/services/kubecost-eks-frontend:9090/proxy/model/allocation?window=1d&aggregate=namespace&accumulate=true"
```

Each namespace has `networkTransferBytes` and `networkReceiveBytes`, and the fields `networkCost`,
`networkInternetCost`, `networkCrossZoneCost`, `networkCrossRegionCost` and the two of the NAT gateway. Ask with
`window=1d`: in the run, five minutes after the hour had turned, `window=1h` answered with no namespace while
`window=1d` had all of them.

The bill of the account, in the cloud cost part, is not configured by this install. It needs a Cost and Usage
Report that Amazon Athena can query, and a role that can read it.

The rest of this page is the longer way: `kubecost-eks-amp`, on a domain of yours, with the metrics in Amazon
Managed Service for Prometheus.

## Prerequisites

Click on the name of the prerequisites in the list below for a link to detailed instructions.

* [Amazon EKS Cluster with an IAM OIDC provider configured](/docs/create-cluster.md)
* [EBS CSI Driver](/docs/install-ebs-csi-driver.md) — The EBS CSI Friver is required if your cluster is running EKS versions 1.23 or higher to provision the EBS volume for Promtheus.
* [Route 53 Public Hosted Zone](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/CreatingHostedZone.html) — Kubecost will be available over the Internet using a fully qualified domain name (FQDN). This tutorial will use **`<example.com>`** and you will need to replace it with your hosted zone.
* [ExternalDNS](/docs/install-edns.md) — ExternalDNS will add a DNS record for Kubecost to your Route 53 Hosted Zone.
* [Ingress NGINX](/docs/install-ingress-nginx.md) — Ingress NGINX will serve as the Ingress controller for Kubecost.
* [cert-manager](/docs/install-cert-manager.md) — cert-manager will create a publicly trusted certificate for Ingress NGINX.

Ingress NGINX was choosen as the Ingress controller because it offers simple user/password authentication. This allows you to secure the Kubecost application behind a password.

If you don't want to use Ingress NGINX or want to deploy without a Route 53 Pulic Hosted Zone, see the [(Optional) Alternate Installation Options](#optional-alternate-installation-options)

## Install EKS optimized Kubecost using Amazon Managed Prometheus

In this section we walk through the process of installing the EKS optimized bundle of Kubecost using Amazon Managed Prometheus. The command for performing the installation is: `eksdemo install kubecost-eks-amp -c <cluster-name>`

Let’s expore the command and it’s options by using the `-h` help shorthand flag.

```
» eksdemo install kubecost-eks-amp -h
Install kubecost-eks-amp

Usage:
  eksdemo install kubecost-eks-amp [flags]

Flags:
      --chart-version string     chart version (default "2.8.4")
  -c, --cluster string           cluster to install application (required)
      --dry-run                  don't install, just print out all installation steps
  -h, --help                     help for kubecost-eks-amp
      --ingress-class string     name of IngressClass (default "alb")
  -I, --ingress-host string      hostname for Ingress with TLS (default is Service of type ClusterIP)
  -n, --namespace string         namespace to install (default "kubecost")
      --network-costs            price the network traffic of each workload: a privileged Pod on every node reads its connections
  -X, --nginx-pass string        basic auth password for admin user (only valid with --ingress-class=nginx)
      --nlb                      expose with an internet-facing NLB (when not using Ingress)
      --no-prometheus            don't install prometheus
      --node-exporter            install prometheus node exporter (not installed by default)
      --public                   expose with an internet-facing Service of type LoadBalancer (default is ClusterIP, reach it with kubectl port-forward)
      --service-account string   service account name (default "kubecost-cost-analyzer")
      --set strings              set chart values (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --target-type string       target type when deploying NLB or ALB Ingress (default "ip")
      --use-previous             use previous working chart/app versions ("1.103.3"/"1.103.3")
  -v, --version string           application version (default "2.8.4")

Global Flags:
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```

The Kubecost specific flags are:
* `--network-costs`: Kubecost 2.8 has the network cost agent off by default, and this flag turns it on: one privileged Pod on every node, on the network of the host, which counts the bytes that each Pod sends and where to. The Prometheus of the chart reads the counters, so the flag is refused together with `--no-prometheus`. The agent is told the address ranges of the AWS services, so that traffic to them is named. It does not run on AWS Fargate, where a DaemonSet has no node to run on. In the run of 2026-12-31 the agent was on every node of a cluster with node groups and of one with EKS Auto Mode, and the Prometheus of the chart had its counters two and a half minutes after the install. Eight minutes after it the allocation by namespace had a network cost, for traffic to the internet. The same install with no flag, read at the same age, had no agent, none of its counters, and the bytes of each namespace with no cost.
* `--no-prometheus` — This flag will configure Kubecost to install without the local Prometheus server. Kubecost is still configured to use Amazon Managed Prometheus. You will need your own local Prometheus or ADOT setup with the required scrape configs.
* `--node-exporter` — The EKS optmized bundle of Kubecost is configured with Prometheus Node Exporter disabled. This is to prevent a conflict if Node Exporter is already deployed in the cluster. Use this flag if Node Exporter is not installed in your cluster to include Prometheus Node Exporter as part of the Kubecost install.

There are three flags used for the install that aren't Kubecost specific:
* `--ingress-class` — `eksdemo` defaults to using the `alb` Ingress class which depends on the AWS Load Balancer Controller to deploy an Application Load Balancer (ALB). Since we are using Ingress Nginx, we will use this flag to specify the `nginx` Ingress class.
* `--ingress-host` — This flag is used to specify the fully qualified domain name for the application. It's used as the host component in the Ingress definition. This tutorial will use **`kubecost.<example.com>`**
* `--nginx-pass` — This flag configures HTTP basic authentication and used to specify the password for the `admin` user.

The `eksdemo` install of EKS optimized Kubecost using Amazon Managed Prometheus is based on the Amazon Managed Prometheus documentation section [Integrating with Amazon EKS cost monitoring](https://docs.aws.amazon.com/prometheus/latest/userguide/integrating-kubecost.html). The documentation uses two custom values files in the [Kubecost Helm Chart Repository](https://github.com/kubecost/kubecost/tree/v2.8.4/cost-analyzer):
* [values-eks-cost-monitoring.yaml](https://github.com/kubecost/kubecost/blob/v2.8.4/cost-analyzer/values-eks-cost-monitoring.yaml)
* [values-amp.yaml](https://github.com/kubecost/kubecost/blob/v2.8.4/cost-analyzer/values-amp.yaml)

Let's explore the dry run output with the `--dry-run` flag. The syntax for the command with all the options is: **`eksdemo install kubecost-eks-amp -c <cluster-name> --node-exporter --ingress-host kubecost.<example.com> --ingress-class=nginx --nginx-pass <your-password> --dry-run`**.

Please be sure to:
* Replace `<cluster-name>` with the name of your EKS cluster
* Replace `<example.com>` with your Route 53 hosted zone
* Replace `<your-password>` with a secure password

```
» eksdemo install kubecost-eks-amp -c <cluster-name> --node-exporter --ingress-host kubecost.<example.com> --ingress-class=nginx --nginx-pass <your-password> --dry-run
Creating 3 dependencies for kubecost-eks-amp
Creating dependency: kubecost-cost-analyzer-irsa

Eksctl Resource Manager Dry Run:
eksctl create iamserviceaccount -f - --approve
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  region: us-east-2
  tags:
    eksdemo.io/version: 0.24.0-dev13

iam:
  withOIDC: true
  serviceAccounts:
  - metadata:
      name: kubecost-cost-analyzer
      namespace: kubecost
    roleName: eksdemo.us-east-2.blue.kubecost.kubecost-cost-analyzer
    roleOnly: true
    attachPolicyARNs:
    - arn:aws:iam::aws:policy/AmazonPrometheusQueryAccess
    - arn:aws:iam::aws:policy/AmazonPrometheusRemoteWriteAccess
Creating dependency: kubecost-prometheus-server-irsa

Eksctl Resource Manager Dry Run:
eksctl create iamserviceaccount -f - --approve
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  region: us-east-2
  tags:
    eksdemo.io/version: 0.24.0-dev13

iam:
  withOIDC: true
  serviceAccounts:
  - metadata:
      name: kubecost-prometheus-server
      namespace: kubecost
    roleName: eksdemo.us-east-2.blue.kubecost.kubecost-prometheus-server
    roleOnly: true
    attachPolicyARNs:
    - arn:aws:iam::aws:policy/AmazonPrometheusQueryAccess
    - arn:aws:iam::aws:policy/AmazonPrometheusRemoteWriteAccess
Creating dependency: kubecost-amazon-managed-prometheus

AMP Resource Manager Dry Run:
Amazon Managed Service for Prometheus API Call "CreateWorkspace" with request parameters:
alias: "blue-kubecost"

Helm Installer Dry Run:
+---------------------+---------------------------------------------+
| Application Version | 2.8.4                                       |
| Chart Version       | 2.8.4                                       |
| Chart Repository    | oci://public.ecr.aws/kubecost/cost-analyzer |
| Chart Name          | cost-analyzer                               |
| Release Name        | kubecost-eks-amp                            |
| Namespace           | kubecost                                    |
| Wait                | false                                       |
+---------------------+---------------------------------------------+
Set Values: []
Values File:
---
fullnameOverride: kubecost-cost-analyzer
global:
  amp:
    enabled: true
    prometheusServerEndpoint: http://localhost:8005/workspaces/<-amp_id_will_go_here->
    remoteWriteService: <-amp_endpoint_url_will_go_here->api/v1/remote_write
    sigv4:
      region: us-east-2
  grafana:
    # If false, Grafana will not be installed
    enabled: false
    # If true, the kubecost frontend will route to your grafana through its service endpoint
    proxy: false
  prometheus:
    enabled: true
sigV4Proxy:
  region: us-east-2
  host: aps-workspaces.us-east-2.amazonaws.com
imageVersion: prod-2.8.4
kubecostFrontend:
  image: public.ecr.aws/kubecost/frontend
kubecostModel:
  image: public.ecr.aws/kubecost/cost-model
forecasting:
  image:
    repository: public.ecr.aws/kubecost/kubecost-modeling
networkCosts:
  enabled: false
  image:
    repository: public.ecr.aws/kubecost/kubecost-network-costs
  config:
    services:
      amazon-web-services: true
      google-cloud-services: false
      azure-cloud-services: false
clusterController:
  image:
    repository: public.ecr.aws/kubecost/cluster-controller
serviceAccount:
  name: kubecost-cost-analyzer
  annotations:
    eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.kubecost.kubecost-cost-analyzer
ingress:
  enabled: true
  className: nginx
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
    nginx.ingress.kubernetes.io/auth-type: basic
    nginx.ingress.kubernetes.io/auth-secret: basic-auth
    nginx.ingress.kubernetes.io/auth-realm: "Authentication Required"
  pathType: Prefix
  hosts:
    - kubecost.example.com
  tls:
  - hosts:
    - kubecost.example.com
    secretName: cost-analyzer-tls
service:
  type: ClusterIP
  annotations:
    {}
prometheus:
  serviceAccounts:
    server:
      annotations:
        eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.kubecost.kubecost-prometheus-server
  server:
    fullnameOverride: kubecost-prometheus-server
    image:
      repository: public.ecr.aws/kubecost/prometheus
    global:
      # overrides kubecost default of 60s, sets to prom default of 10s
      scrape_timeout: 10s
      external_labels:
        cluster_id: blue # Each cluster should have a unique ID
  configmapReload:
    prometheus:
      image:
        repository: public.ecr.aws/kubecost/prometheus-config-reloader
  nodeExporter:
    enabled: true
    fullnameOverride: kubecost-prometheus-node-exporter
reporting:
  productAnalytics: false
kubecostProductConfigs:
  clusterName: blue

Creating 1 post-install resources for kubecost-eks-amp
Creating post-install resource: kubecost-eks-amp-basic-auth-secret

Kubernetes Resource Manager Dry Run:
---
apiVersion: v1
kind: Secret
metadata:
  name: basic-auth
  namespace: kubecost
type: Opaque
data:
  auth: YWRtaW46JDJhJDEwJGk4RVp1enc5M3RwaTJhUUY3NDB5ZXVwR2hHcldUWVZEejJ6TWhKZmhjMXg2UjdidHZqTVNP
```

In the `--dry-run` output above, you will notice two placeholders:
* <-amp_id_will_go_here->
* <-amp_endpoint_url_will_go_here->
These will be replaced with the actual AMP Workspace Id and Endpoint URL after the Workspace is created.

There is also a Kubernetes Secret that is created post-install called `basic-auth` that configures the password for Ingress NGINX to setup HTTP Basic Authentication.

Let's proceed with installing Kubecost. Please be sure to:
* Replace `<cluster-name>` with the name of your EKS cluster
* Replace `<example.com>` with your Route 53 hosted zone
* Replace `<your-password>` with a secure password

```
» eksdemo install kubecost-eks-amp -c <cluster-name> --node-exporter --ingress-host kubecost.<example.com> --ingress-class=nginx --nginx-pass <your-password>
Creating 3 dependencies for kubecost-eks-amp
Creating dependency: kubecost-cost-analyzer-irsa
2026-12-16 11:10:43 [ℹ]  5 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,cert-manager/cert-manager,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa) will be excluded
2026-12-16 11:10:43 [ℹ]  1 iamserviceaccount (kubecost/kubecost-cost-analyzer) was included (based on the include/exclude rules)
2026-12-16 11:10:43 [!]  serviceaccounts that exist in Kubernetes will be excluded, use --override-existing-serviceaccounts to override
2026-12-16 11:10:43 [ℹ]  1 task: { create IAM role for serviceaccount "kubecost/kubecost-cost-analyzer" }
2026-12-16 11:10:43 [ℹ]  building iamserviceaccount stack "eksctl-blue-addon-iamserviceaccount-kubecost-kubecost-cost-analyzer"
2026-12-16 11:10:43 [ℹ]  deploying stack "eksctl-blue-addon-iamserviceaccount-kubecost-kubecost-cost-analyzer"
2026-12-16 11:10:43 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-kubecost-kubecost-cost-analyzer"
2026-12-16 11:11:14 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-kubecost-kubecost-cost-analyzer"
Creating dependency: kubecost-prometheus-server-irsa
2026-12-16 11:11:21 [ℹ]  6 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,cert-manager/cert-manager,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa,kubecost/kubecost-cost-analyzer) will be excluded
<snip>
    kubectl port-forward --namespace kubecost deployment/kubecost-cost-analyzer 9090

Then, navigate to http://localhost:9090 in a web browser.

Please allow 25 minutes for Kubecost to gather metrics. A progress indicator will appear at the top of the UI.

Having installation issues? View our Troubleshooting Guide at https://www.ibm.com/docs/en/kubecost/self-hosted/2.x?topic=troubleshoot-install
Creating 1 post-install resources for kubecost-eks-amp
Creating post-install resource: kubecost-eks-amp-basic-auth-secret
Creating Secret "basic-auth" in namespace "kubecost"
```

Open your web browser and enter `https://kubecost.<example.com>` (**replace `<example.com>` with your Hosted Zone**) to load the Kubecost dashboard. When asked to sign-in, enter `admin` for username and the password you used with the `--nginx-pass` flag for password. 

![Kubecost Screenshot](/docs/images/kubecost-screenshot.jpg "Kubecost Screenshot")

NOTE: It’s possible you may have to wait for DNS to propagate. The time depends on your local ISP and operating system. If you get a DNS resolution error, you can wait and try again later. Or if you’d like to troubleshoot a bit further, see [Checking DNS responses from Route 53](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/dns-test.html).

## (Optional) Inspect Kubecost IAM Roles 

The Kubecost install creates 2 IAM Roles:
* Kubecost Cost Analyzer IAM Role (IRSA)
* Kubecost Prometheus Server IAM Role (IRSA)

Use the `eksdemo get iam-role` command and the `--search` flag to find the roles.

```
» eksdemo get iam-role --search kubecost
+----------+------------------------------------------------------------+
|   Age    |                            Role                            |
+----------+------------------------------------------------------------+
| 1 minute | eksdemo.us-east-2.blue.kubecost.kubecost-cost-analyzer     |
| 1 minute | eksdemo.us-east-2.blue.kubecost.kubecost-prometheus-server |
+----------+------------------------------------------------------------+
```

`eksdemo` uses a specific naming convention for IRSA roles: `eksdemo.<region>.<cluster-name>.<namespace>.<serviceaccount-name>`. Replace `<region>` with the Region of your cluster, for example `us-east-2`. To view the permissions assigned to the role, use the `eksdemo get iam-policy` command and the `--role` command which lists only the policies assigned to the role. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo get iam-policy --role eksdemo.us-east-2.<cluster-name>.kubecost.kubecost-cost-analyzer
+-----------------------------------+---------+--------------------------------+
|               Name                |  Type   |          Description           |
+-----------------------------------+---------+--------------------------------+
| AmazonPrometheusRemoteWriteAccess | AWS Mgd | Grants write only access       |
|                                   |         | to AWS Managed Prometheus      |
|                                   |         | workspaces                     |
+-----------------------------------+---------+--------------------------------+
| AmazonPrometheusQueryAccess       | AWS Mgd | Grants access to run queries   |
|                                   |         | against AWS Managed Prometheus |
|                                   |         | resources                      |
+-----------------------------------+---------+--------------------------------+
```

To view the details of the policy, including the policy document, you can use the `--output` flag or `-o` shorthand flag to output the raw AWS API responses in either JSON or YAML. In the example we'll use YAML.

```
» eksdemo get iam-policy --role eksdemo.us-east-2.<cluster-name>.kubecost.kubecost-cost-analyzer -o yaml
InlinePolicies: []
ManagedPolicies:
- Policy:
    Arn: arn:aws:iam::aws:policy/AmazonPrometheusRemoteWriteAccess
    AttachmentCount: 2
    CreateDate: "2020-12-19T01:04:32Z"
    DefaultVersionId: v1
    Description: Grants write only access to AWS Managed Prometheus workspaces
    IsAttachable: true
    Path: /
    PermissionsBoundaryUsageCount: 0
    PolicyId: ABCDEFGHIJKLMNOPQ1234
    PolicyName: AmazonPrometheusRemoteWriteAccess
    Tags: []
    UpdateDate: "2020-12-19T01:04:32Z"
  PolicyVersion:
    CreateDate: "2020-12-19T01:04:32Z"
    Document: |-
      {
          "Version": "2012-10-17",
          "Statement": [
              {
                  "Action": [
                      "aps:RemoteWrite"
                  ],
                  "Effect": "Allow",
                  "Resource": "*"
              }
          ]
      }
    IsDefaultVersion: true
    VersionId: v1
- Policy:
    Arn: arn:aws:iam::aws:policy/AmazonPrometheusQueryAccess
    AttachmentCount: 2
    CreateDate: "2020-12-19T01:02:58Z"
    DefaultVersionId: v1
    Description: Grants access to run queries against AWS Managed Prometheus resources
    IsAttachable: true
    Path: /
    PermissionsBoundaryUsageCount: 0
    PolicyId: ABCDEFGHIJKLMNOPQ1234
    PolicyName: AmazonPrometheusQueryAccess
    Tags: []
    UpdateDate: "2020-12-19T01:02:58Z"
  PolicyVersion:
    CreateDate: "2020-12-19T01:02:58Z"
    Document: |-
      {
          "Version": "2012-10-17",
          "Statement": [
              {
                  "Action": [
                      "aps:GetLabels",
                      "aps:GetMetricMetadata",
                      "aps:GetSeries",
                      "aps:QueryMetrics"
                  ],
                  "Effect": "Allow",
                  "Resource": "*"
              }
          ]
      }
    IsDefaultVersion: true
    VersionId: v1
```

Feel free to run the same commands to view the kubecost-prometheus-server IAM role details.

## (Optional) Inspect Kubecost Amazon Managed Prometheus Workspace

The Kubecost install creates an Amazon Managed Prometheus (AMP) workspace to store the Prometheus metrics used to calculate the usage metrics and cost. Use the `eksdemo get amp-workspace` command to inspect the AMP workspace that was created.

```
» eksdemo get amp-workspace
+------------+--------+---------------+-----------------------------------------+
|    Age     | Status |     Alias     |              Workspace Id               |
+------------+--------+---------------+-----------------------------------------+
| 56 seconds | ACTIVE | blue-kubecost | ws-1ce6b1f6-f186-4957-85db-91715aa5541a |
+------------+--------+---------------+-----------------------------------------+
```

To view the raw output of the AWS API response use the `-o yaml` output option. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo get amp-workspace <cluster-name>-kubecost -o yaml
- Workspace:
    Alias: blue-kubecost
    Arn: arn:aws:aps:us-east-2:123456789012:workspace/ws-1ce6b1f6-f186-4957-85db-91715aa5541a
    CreatedAt: "2026-12-16T14:11:53.827Z"
    KmsKeyArn: null
    PrometheusEndpoint: https://aps-workspaces.us-east-2.amazonaws.com/workspaces/ws-1ce6b1f6-f186-4957-85db-91715aa5541a/
    Status:
      StatusCode: ACTIVE
    Tags: {}
    WorkspaceId: ws-1ce6b1f6-f186-4957-85db-91715aa5541a
  WorkspaceLogging: null
```

## Clean up

```
eksdemo uninstall kubecost-eks-amp -c <cluster-name> --delete-dependencies
```

`--delete-dependencies` also deletes the Amazon Managed Prometheus workspace and both IAM roles. When Kubecost was installed with an Ingress and a password, two Secrets stay in the namespace: `basic-auth`, which `eksdemo` creates after the install, and `cost-analyzer-tls`, because cert-manager keeps the Secret of a certificate. Delete them with:

```
kubectl -n kubecost delete secret basic-auth cost-analyzer-tls
```

## (Optional) Alternate Installation Options

`eksdemo` makes it easy to make changes to the Kubecost install with 3 different application installs and different command line flags. The following are just a few examples of different install options:

* Install EKS optimized Kubecost using Amazon Managed Prometheus without a domain. The Service is of type ClusterIP and you reach it with `kubectl port-forward`
    * `eksdemo install kubecost-eks-amp -c <cluster-name> --node-exporter`
* Install EKS optimized Kubecost using Amazon Managed Prometheus without a domain with a NLB
    * `eksdemo install kubecost-eks-amp -c <cluster-name> --node-exporter --nlb`
* Install EKS optimized Kubecost 3 with an ALB. It has no Prometheus and no Amazon Managed Prometheus
    * `eksdemo install kubecost-eks -c <cluster-name> -I kubecost.<example.com>`
* Install the vendor version of Kubecost 3 with an ALB
    * `eksdemo install kubecost-vendor -c <cluster-name> -I kubecost.<example.com>`

Just a few considations:
* If you are exposing Kubecost with an ALB, you will need:
    * [AWS Load Balancer Controller](/docs/install-awslb.md)
    * [ExternalDNS](/docs/install-edns.md)
    * [ACM Certificate](/docs/create-acm-cert.md)
* If you already have Prometheus Node Exporter installed in your cluster, for example from the [Kube Prometheus Stack](/docs/install-kube-prometheus.md), remove the `--node-exporter` flag. Both want port 9100 on the node, and the Node Exporter Pods of Kubecost stay `Pending`
