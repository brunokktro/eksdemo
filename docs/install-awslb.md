# Install AWS Load Balancer Controller

The AWS Load Balancer Controller manages Elastic Load Balancers for Kubernetes clusters. The controller provision a Network Load Balancer (NLB) when you create a Kubernetes service of type `LoadBalancer` and provisions an Application Load Balancer (ALB) when you create a Kubernetes `Ingress`. 

1. [Prerequisites](#prerequisites)
2. [Install the AWS Load Balancer Controller](#install-the-aws-load-balancer-controller)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

This tutorial requires an EKS cluster with an [IAM OIDC provider configured](https://docs.aws.amazon.com/eks/latest/userguide/enable-iam-roles-for-service-accounts.html) to support IAM Roles for Service accounts (IRSA).

You can use any `eksctl` created cluster or create your cluster with `eksdemo`.

```
» eksdemo create cluster blue
```

See the [Create Cluster documentation](/docs/create-cluster.md) for configuration options.

## Install the AWS Load Balancer Controller

In this section we walk through the process of installing the AWS Load Balancer Controller application. The command for performing the installation is: **`eksdemo install aws-lb-controller -c <cluster-name>`**

Let’s learn a bit more about the command and it’s options before we continue by using the `-h` help shorthand flag.

```
» eksdemo install aws-lb-controller -h
Install aws-lb-controller

Usage:
  eksdemo install aws-lb-controller [flags]

Aliases:
  aws-lb-controller, aws-lb, awslb

Flags:
      --chart-version string         chart version (default "3.8.0")
  -c, --cluster string               cluster to install application (default: the only cluster of the Region, or the one of the current kubeconfig context)
      --default-ingress-class        set the alb IngressClass as the default for the cluster
      --default-target-type string   set the default target type for target groups (default "ip")
      --disable-webhook              disable the webhook so the in-tree controller can provision CLBs
      --dry-run                      don't install, just print out all installation steps
  -h, --help                         help for aws-lb-controller
  -n, --namespace string             namespace to install (default "awslb")
      --pod-identity                 give the application its IAM role with EKS Pod Identity, in the place of an IAM role for service accounts (creates the eks-pod-identity-agent add-on if the cluster has none)
      --replicas int                 number of replicas for the controller deployment (default 1)
      --service-account string       service account name (default "aws-load-balancer-controller")
      --set strings                  set chart values (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --use-previous                 use previous working chart/app versions ("3.7.1"/"v3.7.1")
  -v, --version string               application version (default "v3.8.0")

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```

The help content provides a lot of valuable information at a glance. The default chart version, application version, namespace, and service account name are included along with optional flags to modify the defaults if desired.

The AWS Load Balancer Controller specific flags are:
* `--default-ingress-class` -- This flag sets the provided `alb` IngressClass as [default IngressClass](https://kubernetes.io/docs/concepts/services-networking/ingress/#default-ingress-class) in cluster.
* `-default-target-type` -- You can set the default target type for the load balancer target groups. Options include `instance` and `ip`.
* `--disable-webhook` -- With the v2.5.0 release, the AWS Load Balancer Controller added a mutating webhook to default a Service of type `LoadBalancer` to a Network Load Balancer (NLB) from a Classic Load Balancer (CLB). You can disable the webhook using this flag. You will no longer be able to provision a Classic Load Balancer (CLB) from your Kubernetes Service unless you use this flag.
* `--replicas` -- `eksdemo` defaults to only 1 replica for easier log viewing in a demo environment. You can use this flag to increase to the default AWS Load Balancer Controller Helm chart value of 2 replicas for high availability.

A very powerful optional flag is the `--dry-run` flag. This will print out details about any dependencies and exactly how the application install will take place so there is no mystery about the steps `eksdemo` is taking to install your application. Let’s use the the `--dry-run` flag to understand how the AWS Load Balancer Controller will be installed. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install aws-lb-controller -c <cluster-name> --dry-run
Creating 1 dependencies for aws-lb-controller
Creating dependency: aws-lb-controller-irsa

Eksctl Resource Manager Dry Run:
eksctl create iamserviceaccount -f - --approve
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  region: us-east-2
  tags:
    eksdemo.io/version: 0.24.0

iam:
  withOIDC: true
  serviceAccounts:
  - metadata:
      name: aws-load-balancer-controller
      namespace: awslb
    roleName: eksdemo.us-east-2.blue.awslb.aws-load-balancer-controller
    roleOnly: true
    attachPolicy:
      <snip>
      

Helm Installer Dry Run:
+---------------------+----------------------------------+
| Application Version | v3.7.1                           |
| Chart Version       | 3.7.1                            |
| Chart Repository    | https://aws.github.io/eks-charts |
| Chart Name          | aws-load-balancer-controller     |
| Release Name        | aws-lb-controller                |
| Namespace           | awslb                            |
| Wait                | false                            |
+---------------------+----------------------------------+
Set Values: []
Values File:
---
replicaCount: 1
image:
  tag: v3.7.1
fullnameOverride: aws-load-balancer-controller
clusterName: blue
serviceAccount:
  annotations:
    eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.awslb.aws-load-balancer-controller
  name: aws-load-balancer-controller
region: us-east-2
vpcId: vpc-0cf7e00d56394c57c
defaultTargetType: ip
enableServiceMutatorWebhook: true
```

From the `--dry-run` output above, you can see that there is one dependency — an IAM Role. This role is associated with the AWS Load Balancer Controller’s service account. This is security best practices feature for EKS called [IAM Roles for Service Accounts (IRSA)](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html). `eksdemo` uses `eksctl` to create the IAM Role and the dry run output includes the exact configuration that will be used.

Additionally, the output includes details on how the application will be installed. Most applications, including the AWS Load Balancer Controller, are installed using a Helm chart. The dry run information for Helm installs includes 3 sections:

1. A table with the Helm chart repository URL and name, the chart and application versions and the release name and namespace where the application will be installed.
2. Any `--set` flag variables to override the chart’s `values.yaml` defaults or the values file configuration in the next section. See the Helm documentation for more details on the [format and limitations of the --set flag](https://helm.sh/docs/intro/using_helm/#the-format-and-limitations-of---set).
3. The opinionated values file settings built into the `eksdemo` application catalog. Some of these settings can be change with optional flags. If a flag is not available for the value you wish to change, the `--set` flag can be used to override any value.

With this application and with many others, a number of values file settings are automatically populated. In the example above, the `region`, `vpcID` and AWS Account ID in the IRSA annotation are dynamically updated each time `eksdemo` runs.

With a thorough understanding of how the application install process works, let’s install the AWS Load Balancer controller. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install aws-lb-controller -c <cluster-name>
Creating 1 dependencies for aws-lb-controller
Creating dependency: aws-lb-controller-irsa
2026-12-16 09:26:24 [ℹ]  4 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa) will be excluded
2026-12-16 09:26:24 [ℹ]  1 iamserviceaccount (awslb/aws-load-balancer-controller) was excluded (based on the include/exclude rules)
2026-12-16 09:26:24 [!]  serviceaccounts that exist in Kubernetes will be excluded, use --override-existing-serviceaccounts to override
2026-12-16 09:26:24 [ℹ]  no tasks
Downloading Chart: https://aws.github.io/eks-charts/aws-load-balancer-controller-3.7.1.tgz
Helm installing...
2026/12/16 09:26:26 creating 4 resource(s)
2026/12/16 09:26:27 creating 3 resource(s)
2026/12/16 09:26:27 beginning wait for 7 resources with timeout of 1m0s
2026/12/16 09:26:28 wait for resources succeeded within 1s
2026/12/16 09:26:28 Clearing REST mapper cache
2026/12/16 09:26:35 creating 1 resource(s)
2026/12/16 09:26:35 creating 12 resource(s)
Using chart version "3.7.1", installed "aws-lb-controller" version "v3.7.1" in namespace "awslb"
NOTES:
AWS Load Balancer controller installed!
```