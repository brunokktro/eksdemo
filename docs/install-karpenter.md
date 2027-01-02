# Install and Test Karpenter Autoscaling

With `eksdemo`, it’s very easy to setup, install and test Karpenter autoscaling. Karpenter can be installed with a single command and will automate the following pre-install and post-install steps: 

1. Create the EC2 Spot Service Linked Role (if it doesn't already exist)
2. Create the Karpenter Controller IAM Role (IRSA)
3. Create the Karpenter Node IAM Role
4. Create an SQS Queue and EventBridge rules for native Spot Termination Handling
5. Create an EKS access entry for the Karpenter Node IAM Role, so that the nodes that Karpenter launches can join the cluster
6. Install the Karpenter Helm Chart
7. Create default Karpenter `NodePool` and `EC2NodeClass` Custom Resources

This tutorial walks through the installation of the Karpenter Autoscaler and the example Inflate application to trigger an autoscaling event. It also tests Node Consolidation.

1. [Prerequisites](#prerequisites)
2. [Install Karpenter Autoscaler](#install-karpenter-autoscaler)
3. [Test Automatic Node Provisioning](#test-automatic-node-provisioning)
4. [Test Node Consolidation](#test-node-consolidation)
5. [(Optional) Install Karpenter Dashboards](#optional-install-karpenter-dashboards)
6. [(Optional) Inspect Karpenter IAM Roles](#optional-inspect-karpenter-iam-roles)
7. [(Optional) Inspect Karpenter SQS Queue and EventBridge Rules](#optional-inspect-karpenter-sqs-queue-and-eventbridge-rules)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

This tutorial requires an EKS cluster with an [IAM OIDC provider configured](https://docs.aws.amazon.com/eks/latest/userguide/enable-iam-roles-for-service-accounts.html) to support IAM Roles for Service accounts (IRSA).

You can use any `eksctl` created cluster or create your cluster with `eksdemo`.
```
» eksdemo create cluster blue
```

See the [Create Cluster documentation](/docs/create-cluster.md) for configuration options.

## Install Karpenter Autoscaler

In this section we walk through the process of installing the Karpenter Autoscaler. The command for performing the installation is: `eksdemo install karpenter -c <cluster-name>`

Let’s explore the command and its options by using the -h help shorthand flag.

```
» eksdemo install karpenter -h
Install karpenter

Usage:
  eksdemo install karpenter [flags]

Flags:
  -a, --ami-family string          node class AMI family (default "AL2023")
      --chart-version string       chart version (default "1.15.4")
  -c, --cluster string             cluster to install application (default: the only cluster of the Region, or the one of the current kubeconfig context)
      --consolidate-after string   time after a pod is scheduled/removed before considering the node consolidatable (default "1m")
      --dry-run                    don't install, just print out all installation steps
      --enable-spottospot          enables the spot to spot consolidation feature
      --expire-after string        time a node can live on the cluster before being deleted (default "720h")
  -h, --help                       help for karpenter
  -n, --namespace string           namespace to install (default "karpenter")
      --pod-identity               give the application its IAM role with EKS Pod Identity, in the place of an IAM role for service accounts (creates the eks-pod-identity-agent add-on if the cluster has none)
      --replicas int               number of replicas for the controller deployment (default 1)
      --service-account string     service account name (default "karpenter")
      --set strings                set chart values (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --use-previous               use previous working chart/app versions ("1.0.5"/"1.0.5")
  -v, --version string             application version (default "1.15.4")

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```

The Karpenter specific flags are:
* `--ami-family` -- This sets the AMI family on the default `EC2NodeClass`. Options include AL2023, the default, and Bottlerocket.
* `--consolidate-after` -- This indicate how long Karpenter should wait after a pod schedules or is removed from the node before considering the node consolidatable.
* `--enable-spottospot` -- As of v0.34.x, [SpotToSpotConsolidation](https://karpenter.sh/docs/concepts/disruption/#spot-consolidation) is in ALPHA and disabled by default. This flag enables this feature.
* `--expire-after` -- Karpenter will mark nodes as expired and disrupt them after they have lived a set number of seconds. The default of 720 hours is 30 days.
* `--replicas` -- `eksdemo` defaults to only 1 replica for easier log viewing in a demo environment. You can use this flag to increase to the default Karpenter Helm chart value of 2 replicas for high availability.

The `eksdemo` install of Karpenter is identical to the [Getting Started with Karpenter](https://karpenter.sh/docs/getting-started/getting-started-with-karpenter/) instructions with the following small differences:
* The Karpenter instructions create a cluster with `karpenter.sh/discovery: <cluster-name>` tags. This is not required and any `eksctl` or `eksdemo` created EKS cluster will work.
* The IRSA role, Node IAM Role and SQS Queue with EventBridge rules are in separate CloudFormation stacks. The IRSA role is created using `eksctl`.
* The SQS Queue name is `karpenter-<cluster-name>` instead of `<cluster-name>`.
* The four EventBridge rule names follow the pattern `karpenter-<cluster-name>-<rule-name>` instead of the automated CloudFormation generated names.
* The Karpenter controller deployment defaults to 1 replica instead of 2.
* The access of the node role to the cluster is an EKS access entry, in the same CloudFormation stack as the role. It replaces the entry of the `aws-auth` ConfigMap, which EKS deprecated. A cluster that only reads that ConfigMap (authentication mode `CONFIG_MAP`) is refused before anything is created, with the command that changes the mode.
* There are a few changes to the  default Karpenter `NodePool` and `EC2NodeClass` Custom Resources:
    * Support for both `on-demand` and `spot` nodes is configured instead of only `spot`. It will still default to using Spot nodes but you can request `on-demand` using the `karpenter.sh/capacity-type` label selector.
    * The `subnetSelector` uses `eksctl` default tags to select only Private subnets.
    * The `securityGroupSelector` uses the `aws:eks:cluster-name: <cluster-name>` tag selector to use the EKS cluster security group.

Optionally, if you want to see details about all the prerequisite items that are created when you install Karpenter, you can run the Karpenter install command with the `--dry-run` flag to first inspect all the actions that will be performed. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install karpenter -c <cluster-name> --dry-run
Creating 4 dependencies for karpenter
Creating dependency: ec2-spot-service-linked-role
Service Linked Role "AWSServiceRoleForEC2Spot" already exists
Creating dependency: karpenter-irsa

Eksctl Resource Manager Dry Run:
eksctl create iamserviceaccount -f - --approve
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
<snip>
    - tags:
        Name: eksctl-blue-cluster/SubnetPrivate*
  securityGroupSelectorTerms:
    - tags:
        aws:eks:cluster-name: blue
  tags:
    eksdemo.io/version: 0.24.0
  amiSelectorTerms:
    - id: ami-0852e0271ec5adb8e
    - id: ami-0d9584205ea778f80
```

Now, install Karpenter.
```
» eksdemo install karpenter -c <cluster-name>
Creating 4 dependencies for karpenter
Creating dependency: ec2-spot-service-linked-role
Service Linked Role "AWSServiceRoleForEC2Spot" already exists
Creating dependency: karpenter-irsa
2026-12-16 09:54:53 [ℹ]  5 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,cert-manager/cert-manager,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa) will be excluded
2026-12-16 09:54:53 [ℹ]  1 iamserviceaccount (karpenter/karpenter) was excluded (based on the include/exclude rules)
2026-12-16 09:54:53 [!]  serviceaccounts that exist in Kubernetes will be excluded, use --override-existing-serviceaccounts to override
2026-12-16 09:54:53 [ℹ]  no tasks
Creating dependency: karpenter-node-role
Creating CloudFormation stack "eksdemo-blue-karpenter-node-role" (can take 1+ min)............done
Creating dependency: karpenter-sqs-queue
Creating CloudFormation stack "eksdemo-blue-karpenter-sqs-queue" (can take 1+ min).......................done
<snip>
2026/12/16 09:56:36 Clearing REST mapper cache
2026/12/16 09:56:39 creating 1 resource(s)
2026/12/16 09:56:39 creating 13 resource(s)
2026/12/16 09:56:41 beginning wait for 13 resources with timeout of 5m0s
2026/12/16 09:56:41 wait for resources succeeded within 1s
Using chart version "1.15.4", installed "karpenter" version "1.15.4" in namespace "karpenter"
Creating 1 post-install resources for karpenter
Creating post-install resource: karpenter-default-nodepool
Creating NodePool "default"
Creating EC2NodeClass "default"
```

## Test Automatic Node Provisioning

The test of automatic node provisioning is identical to the [6. Scale up deployment](https://karpenter.sh/docs/getting-started/getting-started-with-karpenter/#6-scale-up-deployment) Getting Started instructions. `eksdemo` uses the same Deployment manifest but uses Helm to install it so it can be managed and uninstalled. Additionally there are a few options. Let's review the help.

```
» eksdemo install example-inflate -h
Install example-inflate

Usage:
  eksdemo install example-inflate [flags]

Flags:
  -c, --cluster string     cluster to install application (default: the only cluster of the Region, or the one of the current kubeconfig context)
      --dry-run            don't install, just print out all installation steps
  -h, --help               help for example-inflate
  -n, --namespace string   namespace to install (default "inflate")
      --on-demand          request on-demand instances using karpenter node selector
      --replicas int       number of replicas for the deployment (default 0)
      --spread             use topology spread constraints to spread across zones

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```
The Inflate specific flags are:
* `--on-demand` -- Requests On-Demand nodes by adding a Node Selector for the `karpenter.sh/capacity-type: on-demand` label 
* `--replicas` -- Sets the number of replicas at install time instead of scaling after install
* `--spread` -- Spreads the replicas across availability zones using Topology Spread Constraint and `topologyKey: topology.kubernetes.io/zone`

Let's test autoscaling with 10 replicas and spread across AZs. We will first review the manifest with the `--dry-run` flag. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install example-inflate -c <cluster-name> --replicas 10 --spread --dry-run

Manifest Installer Dry Run:
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: inflate
  namespace: inflate
spec:
  replicas: 10
  selector:
    matchLabels:
      app: inflate
  template:
    metadata:
      labels:
        app: inflate
    spec:
      terminationGracePeriodSeconds: 0
      securityContext:
        runAsUser: 1000
        runAsGroup: 3000
        fsGroup: 2000
      containers:
      - name: inflate
        image: public.ecr.aws/eks-distro/kubernetes/pause:3.7
        resources:
          requests:
            cpu: 1
        securityContext:
          allowPrivilegeEscalation: false
      topologySpreadConstraints:
      - maxSkew: 1
        topologyKey: topology.kubernetes.io/zone
        whenUnsatisfiable: ScheduleAnyway
        labelSelector:
          matchLabels:
            app: inflate
```

Now, remove the `--dry-run` flag and install the Inflate app to trigger an autoscaling event.

```
» eksdemo install example-inflate -c <cluster-name> --replicas 10 --spread
Helm installing...
2026/12/16 09:57:09 creating 1 resource(s)
2026/12/16 09:57:10 creating 1 resource(s)
Using chart version "n/a", installed "example-inflate" version "n/a" in namespace "inflate"
```

[Optional] If you want an interactive way of watching the workload changes, install the EKS Node Viewer from here: https://github.com/awslabs/eks-node-viewer

After that it should show the output of eks-node-viewer like below:
![eks node viewer workload changes](/docs/images/eks_node_viewer1.png?raw=true "eks_node_viewer_workload_changes")

Wait a few moments and then list the EC2 instances in your EKS cluster's VPC using the `eksdemo get ec2-instance` command. The `-c` shorthand cluster flag is optional and filters the instance list to your EKS Cluster VPC.

```
» eksdemo get ec2-instance -c <cluster-name>
+------------+---------+---------------------+--------------------------------+-------------+------------+
|    Age     |  State  |         Id          |              Name              |    Type     |    Zone    |
+------------+---------+---------------------+--------------------------------+-------------+------------+
| 31 seconds | running | i-0c2cf930c296b5d3e | i-0c2cf930c296b5d3e.us-east... | *c8i.xlarge | us-east-2a |
| 34 minutes | running | i-00ec4b1dae4d3d648 | blue-main-Node                 | t3.xlarge   | us-east-2a |
| 34 minutes | running | i-0bdab0ddf090ff393 | blue-main-Node                 | t3.xlarge   | us-east-2c |
| 34 minutes | running | i-01048393994a08dc3 | blue-main-Node                 | t3.xlarge   | us-east-2b |
+------------+---------+---------------------+--------------------------------+-------------+------------+
* Indicates Spot Instance
```

In the example above, Karpenter created one Spot instance, a `c8i.xlarge` in `us-east-2a`, next to the three nodes of the managed node group. The 10 pods are spread across the three Availability Zones, 4 in `us-east-2a` and 3 in each of the others, because of the topology spread constraints.

## Test Node Consolidation

To test consolidation, let's reduce the number of replicas for the Inflate deployment from 10 to 5.

```
» kubectl -n inflate scale deploy/inflate --replicas 5
deployment.apps/inflate scaled
```

You may need to wait a few minutes for Karpenter's consolidation logic to make a decision to replace or terminate nodes. Again, use the `eksdemo get ec2-instance` command to view the EC2 instances. This time we will use the shorthand alias `ec2`.


If you have installed the eks-node-viewer, the output would be like below:
![eks_node_viewer_workload_changes](/docs/images/eks_node_viewer2.png?raw=true "eks_node_viewer_workload_changes")
```
» eksdemo get ec2 -c <cluster-name>
+------------+---------+---------------------+----------------+-----------+------------+
|    Age     |  State  |         Id          |      Name      |   Type    |    Zone    |
+------------+---------+---------------------+----------------+-----------+------------+
| 37 minutes | running | i-00ec4b1dae4d3d648 | blue-main-Node | t3.xlarge | us-east-2a |
| 37 minutes | running | i-0bdab0ddf090ff393 | blue-main-Node | t3.xlarge | us-east-2c |
| 37 minutes | running | i-01048393994a08dc3 | blue-main-Node | t3.xlarge | us-east-2b |
+------------+---------+---------------------+----------------+-----------+------------+
```

In the example above, Karpenter terminated its only node, the Spot instance of `us-east-2a`: the 5 pods that are left fit on the three managed nodes, so the deployment is still spread across the Availability Zones. The instance shows as `terminated` for a while before it leaves the list.

## (Optional) Install Karpenter Dashboards

The Karpenter team has created 2 Grafana dashboards that provide a variety of visualization examples of Karpenter metrics:
* Karpenter Capacity Dashboard
* Karpenter Performance Dashboard

If you already have Prometheus Operator installed, you can [Install the Karpenter Dashboards](/docs/install-kube-prometheus.md#optional-install-karpenter-dashboards). Otherwise you can use `eksdemo` to [Install the Kube Prometheus Stack](/docs/install-kube-prometheus.md) first, which includes Prometheus Operator.

![Karpenter Performance Dashboard](/docs/images/karpenter-perf-dashboard.png "Karpenter Performance Dashboard")

## (Optional) Inspect Karpenter IAM Roles 

The Karpenter install process creates 2 IAM Roles:
* Karpenter Controller IRSA (IAM Role for Service Accounts)
* Karpenter Node IAM Role

Use the `eksdemo get iam-role` command and the `--search` flag to find the roles.

```
» eksdemo get iam-role --search karpenter
+------------+-------------------------------------------------+
|    Age     |                      Role                       |
+------------+-------------------------------------------------+
| 40 minutes | eksdemo.us-east-2.blue.karpenter.karpenter      |
| 40 minutes | eksdemo.us-east-2.eksdemo-c.karpenter.karpenter |
| 6 minutes  | KarpenterNodeRole-blue                          |
+------------+-------------------------------------------------+
```

`eksdemo` uses a specific naming convention for IRSA roles: `eksdemo.<region>.<cluster-name>.<namespace>.<serviceaccount-name>`. Replace `<region>` with the Region of your cluster, for example `us-east-2`. To view the permissions assigned to the role, use the `eksdemo get iam-policy` command and the `--role` command which lists only the policies assigned to the role. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo get iam-policy --role eksdemo.<region>.<cluster-name>.karpenter.karpenter
+-----------------------------------------------------------------+--------+-------------+
|                              Name                               |  Type  | Description |
+-----------------------------------------------------------------+--------+-------------+
| eksctl-blue-addon-iamserviceaccount-karpenter-karpenter-Policy1 | Inline |             |
+-----------------------------------------------------------------+--------+-------------+
```

To view the details of the policy, including the policy document, you can use the `--output` flag or `-o` shorthand flag to output the raw AWS API responses in either JSON or YAML. In the example we'll use YAML.

```
» eksdemo get iam-policy --role eksdemo.<region>.<cluster-name>.karpenter.karpenter -o yaml
InlinePolicies:
- Name: eksctl-blue-addon-iamserviceaccount-karpenter-karpenter-Policy1
  PolicyDocument: |-
    {
        "Version": "2012-10-17",
        "Statement": [
            {
                "Action": [
                    "ec2:RunInstances",
                    "ec2:CreateFleet"
                ],
                "Resource": [
<snip>
            },
            {
                "Action": "eks:DescribeCluster",
                "Resource": "arn:aws:eks:us-east-2:123456789012:cluster/blue",
                "Effect": "Allow",
                "Sid": "AllowAPIServerEndpointDiscovery"
            }
        ]
    }
ManagedPolicies: []
```

Next, let's inspect the Karpenter Node IAM Role. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo get iam-policy --role KarpenterNodeRole-<cluster-name>
+------------------------------------+---------+-------------------------------------------+
|                Name                |  Type   |                Description                |
+------------------------------------+---------+-------------------------------------------+
| AmazonSSMManagedInstanceCore       | AWS Mgd | The policy for Amazon EC2 Role            |
|                                    |         | to enable AWS Systems Manager             |
|                                    |         | service core functionality.               |
+------------------------------------+---------+-------------------------------------------+
| AmazonEKS_CNI_Policy               | AWS Mgd | This policy provides the Amazon VPC       |
|                                    |         | CNI Plugin (amazon-vpc-cni-k8s) the       |
|                                    |         | permissions it requires to modify         |
|                                    |         | the IP address configuration on your      |
|                                    |         | EKS worker nodes. This permission set     |
|                                    |         | allows the CNI to list, describe, and     |
|                                    |         | modify Elastic Network Interfaces on      |
|                                    |         | your behalf. More information on the      |
|                                    |         | AWS VPC CNI Plugin is available here:     |
|                                    |         | https://github.com/aws/amazon-vpc-cni-k8s |
+------------------------------------+---------+-------------------------------------------+
| AmazonEC2ContainerRegistryReadOnly | AWS Mgd | Provides read-only access to              |
|                                    |         | Amazon EC2 Container Registry             |
|                                    |         | repositories.                             |
+------------------------------------+---------+-------------------------------------------+
| AmazonEKSWorkerNodePolicy          | AWS Mgd | This policy allows Amazon EKS             |
|                                    |         | worker nodes to connect to                |
|                                    |         | Amazon EKS Clusters.                      |
+------------------------------------+---------+-------------------------------------------+
```

If you want to view the policy document details you can run the above command again adding `-o yaml`.

```
» eksdemo get iam-policy --role KarpenterNodeRole-<cluster-name> -o yaml
InlinePolicies: []
ManagedPolicies:
- Policy:
    Arn: arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore
    AttachmentCount: 11
    CreateDate: "2019-03-15T17:22:12Z"
    DefaultVersionId: v2
    Description: The policy for Amazon EC2 Role to enable AWS Systems Manager service
      core functionality.
    IsAttachable: true
    Path: /
    PermissionsBoundaryUsageCount: 0
<snip>
                      "ec2:DescribeVpcs",
                      "eks:DescribeCluster",
                      "eks-auth:AssumeRoleForPodIdentity"
                  ],
                  "Resource": "*"
              }
          ]
      }
    IsDefaultVersion: true
    VersionId: v3
```

## (Optional) Inspect Karpenter SQS Queue and EventBridge Rules

The Karpenter install process creates an SQS queue with EventBridge rules to support Native Spot Termination Handling. Use the `eksdemo get sqs-queue` command to inspect the SQS queue that was created.

```
» eksdemo get sqs-queue
+-----------+----------------+----------+----------+-----------+
|    Age    |      Name      |   Type   | Messages | In Flight |
+-----------+----------------+----------+----------+-----------+
| 5 minutes | karpenter-blue | Standard |        0 |         0 |
+-----------+----------------+----------+----------+-----------+
```

To view all the attributes of the SQS queue use the `-o yaml` output option. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo get sqs-queue karpenter-<cluster-name> -o yaml
- Attributes:
    ApproximateNumberOfMessages: "0"
    ApproximateNumberOfMessagesDelayed: "0"
    ApproximateNumberOfMessagesNotVisible: "0"
    CreatedTimestamp: "1797425726"
    DelaySeconds: "0"
    LastModifiedTimestamp: "1797425727"
    MaximumMessageSize: "1048576"
    MessageRetentionPeriod: "300"
    Policy: '{"Version":"2008-10-17","Id":"EC2InterruptionPolicy","Statement":[{"Effect":"Allow","Principal":{"Service":["sqs.amazonaws.com","events.amazonaws.com"]},"Action":"sqs:SendMessage","Resource":"arn:aws:sqs:us-east-2:123456789012:karpenter-blue"},{"Sid":"DenyHTTP","Effect":"Deny","Principal":"*","Action":"sqs:*","Resource":"arn:aws:sqs:us-east-2:123456789012:karpenter-blue","Condition":{"Bool":{"aws:SecureTransport":"false"}}}]}'
    QueueArn: arn:aws:sqs:us-east-2:123456789012:karpenter-blue
    ReceiveMessageWaitTimeSeconds: "0"
    SqsManagedSseEnabled: "true"
    VisibilityTimeout: "30"
  Url: https://sqs.us-east-2.amazonaws.com/123456789012/karpenter-blue
```

To support Native Node Termination Handling, four EventBridge event patterns are routed the SQS queue. Use the `eksdemo get event-rule [NAME_PREFIX]` command to inspect the rules that were created.

```
» eksdemo get event-rule karpenter
+---------+------------------------------------+----------+
| Status  |                Name                |   Type   |
+---------+------------------------------------+----------+
| ENABLED | karpenter-blue-InstanceStateChange | Standard |
| ENABLED | karpenter-blue-Rebalance           | Standard |
| ENABLED | karpenter-blue-ScheduledChange     | Standard |
| ENABLED | karpenter-blue-SpotInterruption    | Standard |
+---------+------------------------------------+----------+
```

To see more details about the event pattern filter, use the `-o yaml` output option. Let's take a look at the InstanceStateChange rule. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo get event-rule karpenter-<cluster-name>-InstanceStateChange -o yaml
- Arn: arn:aws:events:us-east-2:123456789012:rule/karpenter-blue-InstanceStateChange
  Description: null
  EventBusName: default
  EventPattern: '{"detail-type":["EC2 Instance State-change Notification"],"source":["aws.ec2"]}'
  ManagedBy: null
  Name: karpenter-blue-InstanceStateChange
  RoleArn: null
  ScheduleExpression: null
  State: ENABLED
```
