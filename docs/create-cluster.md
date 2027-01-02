# Create an Amazon EKS Cluster with Bottlerocket Nodes

`eksdemo` can manage applications in any EKS cluster and the cluster doesn’t have to be created by `eksdemo`. You can use `eksctl` to create the cluster and then manage application using `eksdemo`. However, there are a number of benefits to using `eksdemo` to create your cluster:
* Cluster logging is enabled by default
* OIDC is enabled by default so IAM Roles for Service Accounts (IRSA) works out of the box
* The Managed Node Group ASG max is set to 10 so Cluster Autoscaler can work out of the box
* Private networking for nodes is set by default
* VPC CNI is configured as a Managed Add-on and configured with IRSA, with network policy enabled
* t3.large instances used by default instead of m5.large for cost savings, but can be easily changed with the `--instance` flag or the shorthand `-i`
* To create a Fargate profile that selects workloads in the “fargate” namespace, use the `--fargate` boolean flag
* Choose a supported EKS version with the `--version` flag or the shorthand `-v` like `-v 1.36`. The default is 1.37
* Nodes run Amazon Linux 2023 by default. Using a different OS like Bottlerocket or Ubuntu is as easy as `--os bottlerocket` or `--os ubuntu2404`
* To use IPv6 networking, set the `--ipv6` boolean flag
* For a VPC where no zone is the way out of the others, set the `--regional-nat` boolean flag: see [A regional NAT gateway](#a-regional-nat-gateway)
* If you need to further customize the config, add the `--dry-run` flag and it will output the eksctl YAML config file and you can copy/paste it into a file, make your edits and run `eksctl create cluster -f cluster.yaml`

The outputs on this page are from a run on 2026-12-16 in us-east-2, with `eksdemo` 0.23.0.

In this section we will walk through the process of creating an Amazon EKS cluster using `eksdemo` that highlights some of the benefits from the list above. First, review the usage and options of the **`eksdemo create cluster`** command using the help flag `--help` or the shorthand `-h`.

```
» eksdemo create cluster -h
Create EKS Cluster

Usage:
  eksdemo create cluster NAME [flags]

Aliases:
  cluster, clusters

Flags:
      --addons strings                   list of addons to use. examples: metrics-server,eks-pod-identity-agent,aws-ebs-csi-driver
      --auto-mode                        create an EKS Auto Mode cluster: no node group, AWS runs compute, load balancing and block storage
      --capacity-reservation-id string   capacity reservation ID for ODCR or ML Capacity Blocks
      --disable-network-policy           don't enable network policy for Amazon VPC CNI
      --dry-run                          don't create, just print out all creation steps
      --enable-efa                       Enable Elastic Fabric Adapter
      --encrypt-secrets string           alias of KMS key to encrypt secrets
      --fargate                          create a Fargate profile
  -h, --help                             help for cluster
  -H, --hostname-type string             type of hostname to use for EC2 instances (default "resource-name")
      --hybrid-gateway string            transit gateway (tgw-...) or virtual private gateway (vgw-...) to attach to the VPC for EKS Hybrid Nodes
      --hybrid-node-cidrs strings        on-premises node CIDRs; enables EKS Hybrid Nodes (remoteNetworkConfig)
      --hybrid-pod-cidrs strings         on-premises pod CIDRs for EKS Hybrid Nodes (requires --hybrid-node-cidrs)
  -i, --instance string                  instance type (default "t3.large")
      --ipv6                             use IPv6 networking
      --kubeconfig string                path to write kubeconfig (default "/Users/jsmith/.kube/config")
      --max int                          max nodes (default 10)
      --min int                          min nodes
      --nested-virtualization            nodes that can run virtual machines, as KubeVirt needs (use an instance type as c8i.xlarge)
      --no-roles                         don't create IAM roles
      --no-taints                        don't taint nodes with GPUs, Neuron cores or Windows
  -N, --nodes int                        desired number of nodes (default 2)
      --os string                        Operating System (default "AmazonLinux2023")
      --prefix-assignment                configure VPC CNI for prefix assignment
      --private                          private cluster (includes ECR, S3, and other VPC endpoints)
      --public-access-cidrs strings      CIDRs allowed to reach the public API endpoint, for example your own address with /32 (default is open to the internet). Also turns on private access for the nodes
      --regional-nat                     one regional NAT gateway for the VPC and no zonal one: no zone is the way out of the others (billed for each zone it is active in)
      --timeout duration                 maximum waiting time for any long-running operation
  -v, --version string                   Kubernetes version (default "1.37")
      --volume-iops int                  IOPS for io1/io2 volumes
      --volume-size int                  volume size in GiB (default 80)
      --volume-type string               volume type (one of gp2/gp3/io1/io2/sc1/st1 etc) (default "gp3")
      --vpc-cidr string                  CIDR to use for EKS Cluster VPC (default "192.168.0.0/16")
      --zones strings                    list of AZs to use. ie. us-east-1a,us-east-1b,us-east-1c

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
  ```

In this example, we would like the following customizations:
* Name our cluster “blue”
* Use Bottlerocket nodes instead of Amazon Linux 2023
* Use `t3.xlarge` instances instead t3.large
* Create a Managed Node Group with 3 nodes instances instead of 2

The command for this is **`eksdemo create cluster blue --os bottlerocket -i t3.xlarge -N 3`**

Before you run the command, let’s dive a bit deeper and understand exactly how `eksdemo` will use and configure `eksctl` to create the cluster. We can do that with the `--dry-run` flag.

```
» eksdemo create cluster blue --os bottlerocket -i t3.xlarge -N 3 --dry-run

Eksctl Resource Manager Dry Run:
eksctl create cluster -f -
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  region: us-east-2
  version: "1.37"
  tags:
    eksdemo.io/version: 0.23.0

addons:
- name: vpc-cni
  version: latest
  configurationValues: |-
    enableNetworkPolicy: "true"
    env:
      ENABLE_PREFIX_DELEGATION: "false"

cloudWatch:
  clusterLogging:
    enableTypes: ["*"]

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
      
  - metadata:
      name: ebs-csi-controller-sa
      namespace: kube-system
    roleName: eksdemo.us-east-2.blue.kube-system.ebs-csi-controller-sa
    roleOnly: true
    attachPolicyARNs:
    - arn:aws:iam::aws:policy/service-role/AmazonEBSCSIDriverPolicy
  - metadata:
      name: external-dns
      namespace: external-dns
    roleName: eksdemo.us-east-2.blue.external-dns.external-dns
    roleOnly: true
    attachPolicy:
      Version: '2012-10-17'
      Statement:
      - Effect: Allow
        Action:
        - route53:ChangeResourceRecordSets
        Resource:
        - arn:aws:route53:::hostedzone/*
      - Effect: Allow
        Action:
        - route53:ListHostedZones
        - route53:ListResourceRecordSets
        - route53:ListTagsForResource
        Resource:
        - "*"
      
  - metadata:
      name: karpenter
      namespace: karpenter
    roleName: eksdemo.us-east-2.blue.karpenter.karpenter
    roleOnly: true
    attachPolicy:
      <snip>
      

vpc:
  cidr: 192.168.0.0/16
  hostnameType: resource-name
managedNodeGroups:
- name: main
  amiFamily: Bottlerocket
  desiredCapacity: 3
  iam:
    attachPolicyARNs:
    - arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy
    - arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly
    - arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore
  instanceType: t3.xlarge
  minSize: 0
  maxSize: 10
  volumeSize: 80
  volumeType: gp3
  volumeEncrypted: true
  privateNetworking: true
  spot: false
```

You’ll notice that `eksdemo` automatically creates the IAM Roles used for IRSA for the most commonly deployed applications: AWS Load Balancer Controller, EBS CSI Driver, ExternalDNS and Karpenter. This speeds up installation of the applications later as you don’t have to wait for CloudFormation to create the IAM Roles. To opt out, you can use the `--no-roles` flag.

After reviewing the output above, go ahead and create your cluster.

```
» eksdemo create cluster blue --os bottlerocket -i t3.xlarge -N 3
2026-12-16 09:09:19 [ℹ]  eksctl version 0.234.0-dev+b2b0d187d.2026-12-10T00:15:47Z
2026-12-16 09:09:19 [ℹ]  using region us-east-2
2026-12-16 09:09:20 [ℹ]  setting availability zones to [us-east-2b us-east-2c us-east-2a]
2026-12-16 09:09:20 [ℹ]  subnets for us-east-2b - public:192.168.0.0/19 private:192.168.96.0/19
2026-12-16 09:09:20 [ℹ]  subnets for us-east-2c - public:192.168.32.0/19 private:192.168.128.0/19
2026-12-16 09:09:20 [ℹ]  subnets for us-east-2a - public:192.168.64.0/19 private:192.168.160.0/19
2026-12-16 09:09:20 [ℹ]  nodegroup "main" will use "" [Bottlerocket/1.37]
2026-12-16 09:09:20 [!]  Auto Mode will be enabled by default in an upcoming release of eksctl. This means managed node groups and managed networking add-ons will no longer be created by default. To maintain current behavior, explicitly set 'autoModeConfig.enabled: false' in your cluster configuration. Learn more: https://eksctl.io/usage/auto-mode/
2026-12-16 09:09:20 [ℹ]  using Kubernetes version 1.37
2026-12-16 09:09:20 [ℹ]  creating EKS cluster "blue" in "us-east-2" region with managed nodes
2026-12-16 09:09:20 [ℹ]  1 nodegroup (main) was included (based on the include/exclude rules)
2026-12-16 09:09:20 [ℹ]  will create a CloudFormation stack for cluster itself and 1 managed nodegroup stack(s)
<snip>
2026-12-16 09:25:13 [ℹ]  waiting for the control plane to become ready
2026-12-16 09:25:14 [✔]  saved kubeconfig as "/Users/jsmith/.kube/config"
2026-12-16 09:25:14 [ℹ]  no tasks
2026-12-16 09:25:14 [✔]  all EKS cluster resources for "blue" have been created
2026-12-16 09:25:14 [✔]  created 1 managed nodegroup(s) in cluster "blue"
2026-12-16 09:25:15 [ℹ]  creating addon: metrics-server
2026-12-16 09:25:15 [ℹ]  successfully created addon: metrics-server
2026-12-16 09:25:16 [✖]  getting kubectl version: error running `kubectl version`: exit status 1
2026-12-16 09:25:16 [ℹ]  cluster should be functional despite missing (or misconfigured) client binaries
2026-12-16 09:25:16 [✔]  EKS cluster "blue" in "us-east-2" region is ready
```

At the end `eksctl` checks the `kubectl` of your machine. In this run that check failed, which is what the two lines about client binaries say. The cluster was ready all the same, as the last line says, and `kubectl get nodes` worked right after.

To view the status and info about your cluster you can run the **`eksdemo get cluster`** command. It lists every cluster of the Region: `eksdemo-c` is another cluster of the account of this run.

```
» eksdemo get cluster
+------------+--------+-----------+---------+----------+----------+
|    Age     | Status |  Cluster  | Version | Platform | Endpoint |
+------------+--------+-----------+---------+----------+----------+
| 15 minutes | ACTIVE | *blue     |    1.37 | eks.9    | Public   |
| 14 minutes | ACTIVE | eksdemo-c |    1.37 | eks.9    | Public   |
+------------+--------+-----------+---------+----------+----------+
* Indicates current context in local kubeconfig
```

To view detail on the node group, use the **`eksdemo get nodegroup`** command. For this get command and many others, there is a required `--cluster <cluster-name>` flag.

```
» eksdemo get nodegroup --cluster blue
+-----------+--------+------+-------+-----+-----+-----------------+-----------+-------------+
|    Age    | Status | Name | Nodes | Min | Max |     Version     |   Type    | Instance(s) |
+-----------+--------+------+-------+-----+-----+-----------------+-----------+-------------+
| 2 minutes | ACTIVE | main |     3 |   0 |  10 | 1.71.0-3041e2d2 | ON_DEMAND | t3.xlarge   |
+-----------+--------+------+-------+-----+-----+-----------------+-----------+-------------+
```

To view detail on the nodes, use the **`eksdemo get node`** command. Here we’ll use the `-c` flag which is the shorthand version of the `--cluster` flag.

```
» eksdemo get node -c blue
+----------+-----------------------+---------------------+-----------+------------+-----------+
|   Age    |         Name          |     Instance Id     |   Type    |    Zone    | Nodegroup |
+----------+-----------------------+---------------------+-----------+------------+-----------+
| 1 minute | i-00ec4b1dae4d3d648.* | i-00ec4b1dae4d3d648 | t3.xlarge | us-east-2a | main      |
| 1 minute | i-01048393994a08dc3.* | i-01048393994a08dc3 | t3.xlarge | us-east-2b | main      |
| 1 minute | i-0bdab0ddf090ff393.* | i-0bdab0ddf090ff393 | t3.xlarge | us-east-2c | main      |
+----------+-----------------------+---------------------+-----------+------------+-----------+
* Names end with "us-east-2.compute.internal"
```

Congratulations, your EKS cluster with 3 Bottlerocket `t3.xlarge` nodes is now ready!  In the future if you want to see more detail from a get command you can use `-o yaml` or `-o json` and you will see the raw AWS API response in full. For example, you can try running **`eksdemo get cluster blue -o yaml`**. You can also run **`eksdemo get`** to see all the options available.

## A regional NAT gateway

By default the VPC of the cluster has one NAT gateway, in one zone, as `eksctl` makes it. It is the cheapest
way out to the internet, and the nodes of every zone depend on that one zone. With `--regional-nat` the VPC has
one [regional NAT gateway](https://docs.aws.amazon.com/vpc/latest/userguide/nat-gateways-regional.html)
instead, with an address in each zone that uses it, and no zonal gateway at all.

```
eksdemo create cluster blue --regional-nat
```

`eksctl` has no regional mode (0.234.0 has `HighlyAvailable`, `Single` and `Disable`), so the create is three
steps, and `--dry-run` prints the three:

1. `eksctl` creates the VPC and the control plane with `vpc.nat.gateway: Disable` and no node group. A node
   cannot join from a private subnet that has no way out.
2. `eksdemo` creates the CloudFormation stack `eksdemo-<cluster>-regional-nat`: the gateway and the default
   route of each private route table.
3. `eksctl create nodegroup` creates the node group, from the same settings as without the flag. With
   `--auto-mode` there is no node group and no third step.

```
» eksdemo create cluster blue --regional-nat --dry-run
<snip>
vpc:
  cidr: 192.168.0.0/16
  hostnameType: resource-name
  # No NAT gateway from eksctl, which has no regional one. eksdemo creates it once the VPC exists, and the
  # node group after it.
  nat:
    gateway: Disable

Regional NAT Gateway Dry Run:
Stack name "eksdemo-blue-regional-nat", created once eksctl has created the VPC. Template:
AWSTemplateFormatVersion: "2010-09-09"
Description: "eksdemo: the regional NAT gateway of cluster blue, and the default route of its private subnets"
Resources:
  NatGateway:
    Type: AWS::EC2::NatGateway
    Properties:
      VpcId: <the VPC of the cluster>
      AvailabilityMode: regional
      ConnectivityType: public
      <snip>
  Route0:
    Type: AWS::EC2::Route
    Properties:
      RouteTableId: <the route table of each private subnet>
      DestinationCidrBlock: 0.0.0.0/0
      NatGatewayId: !Ref NatGateway
<snip>

Eksctl Resource Manager Dry Run, after the regional NAT gateway:
eksctl create nodegroup -f -
<snip>
```

Two runs on 2027-01-02 in us-east-2, with three zones:

| | Node group of 3 nodes, with `--fargate` | `--auto-mode` |
|---|---|---|
| The whole create | 1245 seconds | 931 seconds |
| The stack of the gateway | 124 seconds | 109 seconds |
| NAT gateways of the VPC | 1 regional, 0 zonal | 1 regional, 0 zonal |
| Private route tables with the default route to it | 3 of 3 | 3 of 3 |
| Nodes | 3 `Ready`, one in each zone | created by Auto Mode as Pods asked |

In both, a Pod in each zone reached the internet, and so did a Pod on Fargate. The add-ons and the Fargate
profile are created in the first step, before there is a node or a way out, and that did no harm: their Pods
waited for the nodes.

```
» eksdemo get nat-gateway -c blue
+-----------+-----------+-----------------------+-----------------------+
|    Age    |   State   |          Id           |         Name          |
+-----------+-----------+-----------------------+-----------------------+
| 5 minutes | available | nat-0123456789abcdef0 | eksdemo-blue-regional |
+-----------+-----------+-----------------------+-----------------------+
```

Good to know:

* **A zone gets its address after the gateway is available.** Five minutes after it was created, the gateway
  of the node group cluster had an address in two of the three zones, and the Pod of the third zone went out
  through the address of another one. When it was read again, sixteen minutes after it was created, the third
  zone had its own. The page above says a new zone can take up to 60 minutes.
* **It is billed for each zone it is active in**, at the hourly price of a NAT gateway, so three zones are
  three times the one gateway of the default. See [Amazon VPC pricing](https://aws.amazon.com/vpc/pricing/).
  That is why it is a flag and not the default.
* **The addresses are managed by the service.** The gateway allocates and releases them, and no Elastic IP
  address of `eksctl` exists in the VPC.
* **`--private` and `--ipv6` are refused with it.** A private cluster has no NAT gateway, and the flag was
  never run with IPv6.
* **`eksdemo delete cluster` deletes it.** The stack is deleted first, and the command waits until it is gone
  before `eksctl` deletes the VPC. In the two runs `eksctl` started 79 and 80 seconds after the command, and nothing of
  the cluster was left. The nodes of a node group have no way out while `eksctl` deletes them, and that delete
  took about three minutes more than on a cluster with the default gateway, in one run. `eksctl delete cluster` knows nothing of that stack, so delete a cluster
  created with the flag with `eksdemo`.
* To see what the flag is for, take a zone down: [the same outage with a regional NAT gateway](zone-outage.md#the-same-outage-with-a-regional-nat-gateway).
