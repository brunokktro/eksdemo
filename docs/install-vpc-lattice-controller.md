# Install Amazon VPC Lattice (Gateway API) Controller

The [Amazon VPC Lattice Controller](https://github.com/aws/aws-application-networking-k8s) is an implementation of the Kubernetes [Gateway API](https://gateway-api.sigs.k8s.io/) and orchestrates Amazon VPC Lattice resources using Kubernetes Custom Resources like `Gateway` and `HTTPRoute`.

`eksdemo` makes it easy to use VPC Lattice and a single command will automate the install steps for the VPC Lattice Controller: 
1. Create the VPC Lattice Controller IAM Role (IRSA)
2. Add a Security Group Rule to the EKS Cluster Security Group to allow inbound traffic from VPC Lattice
3. Install the VPC Lattice Controller Helm Chart
4. Create the VPC Lattice Controller `GatewayClass` Custom Resource

Note: The VPC Lattice Controller is also refered to as the AWS Gateway API Controller.

1. [Prerequisites](#prerequisites)
2. [Install VPC Lattice (Gateway API) Controller](#install-amazon-vpc-lattice-gateway-api-controller)
3. [Verify the Default VPC Lattice Service Network](#verify-the-default-vpc-lattice-service-network)
4. [Create a VPC Lattice Gateway](#create-a-vpc-lattice-gateway)
5. [Create a VPC Lattice Service](#create-a-vpc-lattice-service)
6. [Test the VPC Lattice Service](#test-the-vpc-lattice-service)
7. [Clean Up](#clean-up)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

This tutorial requires an EKS cluster with an [IAM OIDC provider configured](https://docs.aws.amazon.com/eks/latest/userguide/enable-iam-roles-for-service-accounts.html) to support IAM Roles for Service accounts (IRSA).

You can use any `eksctl` created cluster or create your cluster with `eksdemo`.

```
» eksdemo create cluster blue
```

See the [Create Cluster documentation](/docs/create-cluster.md) for configuration options.

## Install VPC Lattice (Gateway API) Controller

This section walks through the process of installing the VPC Lattice Controller. The command for performing the installation is:
**`eksdemo install vpc-lattice-controller -c <cluster-name>`**.

Let’s expore the command and it’s options by using the -h help shorthand flag.
```
» eksdemo install vpc-lattice-controller -h
Install vpc-lattice-controller

Usage:
  eksdemo install vpc-lattice-controller [flags]

Aliases:
  vpc-lattice-controller, gateway-api-controller, vpc-lattice, vpclattice, lattice

Flags:
      --chart-version string             chart version (default "v1.0.6")
  -c, --cluster string                   cluster to install application (default: the only cluster of the Region, or the one of the current kubeconfig context)
      --default-service-network string   name for service network to create and associate with the cluster VPC
      --dry-run                          don't install, just print out all installation steps
  -h, --help                             help for vpc-lattice-controller
  -n, --namespace string                 namespace to install (default "vpc-lattice")
      --private-vpc                      enables the controller to run in a private VPC
      --replicas int                     number of replicas for the controller deployment (default 1)
      --service-account string           service account name (default "gateway-api-controller")
      --set strings                      set chart values (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --use-previous                     use previous working chart/app versions ("v1.0.4"/"v1.0.4")
  -v, --version string                   application version (default "v1.0.6")

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```

The VPC Lattice Controller specific flags are:
* `--default-service-network` — this option instructs the VPC Lattice Controller to create a service network with the name provided. The newly created service network will also be associated with cluster VPC.
* `--private-vpc` — enables the controller to run in a Private VPC by not using the Resource Groups Tagging API that doesn't yet have support for PrivateLink. This requires a PrivateLink for the VPC Lattice API.
* `--replicas` — `eksdemo` defaults to only 1 replica for easier log viewing in a demo environment. You can use this flag to increase to the default VPC Lattice Controller Helm chart value of 2 replicas for high availability.

To make the setup easier, we will use the `--default-service-network` option to have the VPC Lattice Controller create a service network automatically.

Next, let's review the dry run output with the `--dry-run` flag. The syntax for the command is: **`eksdemo install vpc-lattice-controller -c <cluster-name> --dry-run`**. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install vpc-lattice-controller -c <cluster-name> --default-service-network my-hotel --dry-run
Creating 2 dependencies for vpc-lattice-controller
Creating dependency: vpc-lattice-controller-irsa

Eksctl Resource Manager Dry Run:
eksctl create iamserviceaccount -f - --approve
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  region: us-east-2
  tags:
    eksdemo.io/version: 0.24.0-dev9

iam:
  withOIDC: true
  serviceAccounts:
  - metadata:
      name: gateway-api-controller
      namespace: vpc-lattice
    roleName: eksdemo.us-east-2.blue.vpc-lattice.gateway-api-controller
    roleOnly: true
    attachPolicy:
      <snip>
      
Creating dependency: amazon-vpc-lattice-security-group-rule

CloudFormation Resource Manager Dry Run:
Stack name "eksdemo-blue-amazon-vpc-lattice-security-group-rule" template:

AWSTemplateFormatVersion: "2010-09-09"
Description: Allow traffic to Amazon EKS nodes from Amazon VPC Lattice
Resources:
  GatewayApiControllerVpcLatticeIngressRule:
    Type: AWS::EC2::SecurityGroupIngress
    Properties:
      Description: Allow traffic from Amazon VPC Lattice
      GroupId: sg-05f69e9c723d134d1
      IpProtocol: -1
      SourcePrefixListId: pl-0a29265a06ed0e2f4


Helm Installer Dry Run:
+---------------------+----------------------------------------------------------------------------------+
| Application Version | v1.0.6                                                                           |
| Chart Version       | v1.0.6                                                                           |
| Chart Repository    | oci://public.ecr.aws/aws-application-networking-k8s/aws-gateway-controller-chart |
| Chart Name          |                                                                                  |
| Release Name        | vpc-lattice-controller                                                           |
| Namespace           | vpc-lattice                                                                      |
| Wait                | false                                                                            |
+---------------------+----------------------------------------------------------------------------------+
Set Values: []
Values File:
---
fullnameOverride: gateway-api-controller
image:
  tag: v1.0.6
deployment:
  replicas: 1
serviceAccount:
  annotations:
    eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.vpc-lattice.gateway-api-controller
  name: gateway-api-controller
defaultServiceNetwork: my-hotel

Creating 1 post-install resources for vpc-lattice-controller
Creating post-install resource: amazon-vpc-lattice-gateway-class

Kubernetes Resource Manager Dry Run:
---
# Create a new Gateway Class for AWS VPC lattice provider
apiVersion: gateway.networking.k8s.io/v1beta1
kind: GatewayClass
metadata:
  name: amazon-vpc-lattice
spec:
  controllerName: application-networking.k8s.aws/gateway-api-controller
```

From the `--dry-run` output above, you can see there are four steps to the install:
1. Create the VPC Lattice Controller IAM Role (IRSA)
2. Add a Security Group Rule to the EKS Cluster Security Group to allow inbound traffic from VPC Lattice
3. Install the VPC Lattice (Gateway API) Controller Helm Chart
4. Create the VPC Lattice Controller `GatewayClass` Custom Resource

After the install is completed, the VPC Lattice Controller will be ready to create and manage VPC Lattice resources using `Gateway` and `HTTPRoute` Custom Resources. Let's proceed with installing the VPC Lattice Controller. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install vpc-lattice-controller -c <cluster-name> --default-service-network my-hotel
Creating 2 dependencies for vpc-lattice-controller
Creating dependency: vpc-lattice-controller-irsa
2026-12-16 10:43:07 [ℹ]  9 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,cert-manager/cert-manager,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa,kubecost/kubecost-cost-analyzer,kubecost/kubecost-prometheus-server,monitoring/prometheus-grafana,monitoring/prometheus-prometheus) will be excluded
2026-12-16 10:43:07 [ℹ]  1 iamserviceaccount (vpc-lattice/gateway-api-controller) was included (based on the include/exclude rules)
2026-12-16 10:43:07 [!]  serviceaccounts that exist in Kubernetes will be excluded, use --override-existing-serviceaccounts to override
2026-12-16 10:43:07 [ℹ]  1 task: { create IAM role for serviceaccount "vpc-lattice/gateway-api-controller" }
2026-12-16 10:43:07 [ℹ]  building iamserviceaccount stack "eksctl-blue-addon-iamserviceaccount-vpc-lattice-gateway-api-controller"
2026-12-16 10:43:07 [ℹ]  deploying stack "eksctl-blue-addon-iamserviceaccount-vpc-lattice-gateway-api-controller"
2026-12-16 10:43:08 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-vpc-lattice-gateway-api-controller"
2026-12-16 10:43:38 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-vpc-lattice-gateway-api-controller"
2026-12-16 10:44:11 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-vpc-lattice-gateway-api-controller"
Creating dependency: amazon-vpc-lattice-security-group-rule
Creating CloudFormation stack "eksdemo-blue-amazon-vpc-lattice-security-group-rule" (can take 1+ min)......done
Downloading Chart: oci://public.ecr.aws/aws-application-networking-k8s/aws-gateway-controller-chart:v1.0.6
Helm installing...
2026/12/16 10:44:21 creating 1 resource(s)
2026/12/16 10:44:21 CRD accesslogpolicies.application-networking.k8s.aws is already present. Skipping.
2026/12/16 10:44:21 creating 1 resource(s)
2026/12/16 10:44:22 CRD iamauthpolicies.application-networking.k8s.aws is already present. Skipping.
2026/12/16 10:44:22 creating 1 resource(s)
2026/12/16 10:44:22 CRD serviceexports.application-networking.k8s.aws is already present. Skipping.
2026/12/16 10:44:22 creating 1 resource(s)
2026/12/16 10:44:22 CRD serviceimports.application-networking.k8s.aws is already present. Skipping.
2026/12/16 10:44:22 creating 1 resource(s)
2026/12/16 10:44:22 CRD targetgrouppolicies.application-networking.k8s.aws is already present. Skipping.
2026/12/16 10:44:22 creating 1 resource(s)
2026/12/16 10:44:22 CRD vpcassociationpolicies.application-networking.k8s.aws is already present. Skipping.
2026/12/16 10:44:22 creating 1 resource(s)
2026/12/16 10:44:23 CRD dnsendpoints.externaldns.k8s.io is already present. Skipping.
2026/12/16 10:44:23 creating 1 resource(s)
2026/12/16 10:44:23 CRD tlsroutes.gateway.networking.k8s.io is already present. Skipping.
2026/12/16 10:44:23 creating 4 resource(s)
2026/12/16 10:44:24 CRD gatewayclasses.gateway.networking.k8s.io is already present. Skipping.
2026/12/16 10:44:26 creating 1 resource(s)
2026/12/16 10:44:27 creating 7 resource(s)
Using chart version "v1.0.6", installed "vpc-lattice-controller" version "v1.0.6" in namespace "vpc-lattice"
NOTES:
aws-gateway-controller-chart has been installed.
This chart deploys "public.ecr.aws/aws-application-networking-k8s/aws-gateway-controller:".

Check its status by running:
  kubectl --namespace vpc-lattice get pods -l "app.kubernetes.io/instance=vpc-lattice-controller"

The controller is running in "cluster" mode.
Creating 1 post-install resources for vpc-lattice-controller
Creating post-install resource: amazon-vpc-lattice-gateway-class
Creating GatewayClass "amazon-vpc-lattice"
Warning: failed to create resource: gatewayclasses.gateway.networking.k8s.io "amazon-vpc-lattice" already exists
```

## Verify the Default VPC Lattice Service Network

Using the `--default-service-network` flag enabled a feature in the VPC Lattice Controller to create and associate a VPC Lattice service network to the cluster VPC. If you choose not to use this flag, you will need to create and associate the service network yourself.

You can verify the Lattice Service Network with the `eksdemo get lattice-service-network` command:
```
» eksdemo get lattice-service-network
+------------+----------------------+----------+----------+------+-----------+
|    Age     |          Id          |   Name   | Services | VPCs | Auth Type |
+------------+----------------------+----------+----------+------+-----------+
| 18 minutes | sn-0ebcb78f8039c186f | my-hotel |        0 |    1 | NONE      |
+------------+----------------------+----------+----------+------+-----------+
```

In the VPCs column, the "1" indicates the service network is associated with a single VPC.

## Create a VPC Lattice Gateway

This step will follow the VPC Lattice [Getting Started](https://github.com/aws/aws-application-networking-k8s/blob/main/docs/guides/getstarted.md) documentation.

We'll start by creating a `Gateway` custom resource called `my-hotel` that matches the name of the VPC Lattice service network.

The example files below come from the `v1.0.6` tag of the controller, the version that `eksdemo` installs. The files on the `main` branch use `gateway.networking.k8s.io/v1`, which the Custom Resource Definitions of this version do not have, and `kubectl apply` fails with `no matches for kind "Gateway" in version "gateway.networking.k8s.io/v1"`.

```
kubectl apply -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/my-hotel-gateway.yaml
```

## Create a VPC Lattice Service

This step continues the VPC Lattice [Getting Started](https://github.com/aws/aws-application-networking-k8s/blob/main/docs/guides/getstarted.md) documentation.


Deploy the Kubernetes `Deployment` and `Service` for the example parking and review applications:
```
kubectl apply -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/parking.yaml
kubectl apply -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/review.yaml
```

You can confirm the example applications are running with `kubectl get all`.
```
» kubectl get all
NAME                          READY   STATUS    RESTARTS   AGE
pod/parking-895b56856-5cm5t   1/1     Running   0          7s
pod/parking-895b56856-pdhvf   1/1     Running   0          7s
pod/review-6c6945fd96-w6wsv   1/1     Running   0          5s
pod/review-6c6945fd96-wt2vb   1/1     Running   0          5s

NAME                 TYPE        CLUSTER-IP      EXTERNAL-IP   PORT(S)   AGE
service/kubernetes   ClusterIP   10.100.0.1      <none>        443/TCP   89m
service/parking      ClusterIP   10.100.40.201   <none>        80/TCP    7s
service/review       ClusterIP   10.100.93.172   <none>        80/TCP    4s

NAME                      READY   UP-TO-DATE   AVAILABLE   AGE
deployment.apps/parking   2/2     2            2           8s
deployment.apps/review    2/2     2            2           6s

NAME                                DESIRED   CURRENT   READY   AGE
replicaset.apps/parking-895b56856   2         2         2       8s
replicaset.apps/review-6c6945fd96   2         2         2       6s
```

Deploy the `HTTPRoute` custom resource named `rates` that will create a VPC Lattice Service to do path based routing as follows:
* /parking — will route traffic to the `parking` service
* /review — will route traffice to the `review` service

```
kubectl apply -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/rate-route-path.yaml
```

It will take 20-30 seconds for the VPC Lattice Service to be created. You can view the service with the `eksdemo get lattice-service` command:
```
» eksdemo get lattice-service
+------------+--------+-----------------------+---------------+
|    Age     | Status |          Id           |     Name      |
+------------+--------+-----------------------+---------------+
| 50 seconds | ACTIVE | svc-0c6f756611a8aec5a | rates-default |
+------------+--------+-----------------------+---------------+
```

## Test the VPC Lattice Service

In this section we will test VPC Lattice Service. First, let's identify the DNS name of the Lattice Service. The information is available in 2 places:
* The details of the VPC Lattice Service
* The annotations of the `HTTPRoute` custom resource

You can get the DNS name from the VPC Lattice Service by using the `eksdemo get lattice-service <service-id> -o yaml` command. Or you can use the following kubectl command retrieve the DNS name from `HTTPRoute` custom resource:

```
kubectl get httproute rates -o jsonpath='{.metadata.annotations.application-networking\.k8s\.aws/lattice-assigned-domain-name}{"\n"}'
```

The DNS name will look like: `rates-default-0c6f756611a8aec5a.7d67968.vpc-lattice-svcs.us-east-2.on.aws`. Then start a curl Pod in your EKS cluster to test the service connectivity.

```
kubectl run curl --rm -it --image=alpine/curl -- sh
```

The command above is an interactive session inside the curl Pod and you can test the connectivity by using the curl command to test each path. Some example output below:
```
» kubectl run curl --rm -it --image=alpine/curl -- sh
/ # curl rates-default-0c6f756611a8aec5a.7d67968.vpc-lattice-svcs.us-east-2.on.aws/parking
Requsting to Pod(parking-895b56856-5cm5t): parking handler pod
/ # curl rates-default-0c6f756611a8aec5a.7d67968.vpc-lattice-svcs.us-east-2.on.aws/review
Requsting to Pod(review-6c6945fd96-wt2vb): review handler pod
```

The example above makes a request to the `/parking` and `/review` paths and you can see from the output that VPC Lattice is performing path based routing and directing traffic to the correct Pods.

## Clean Up

Delete the example resources first, then the Gateway, then uninstall the controller:

```bash
kubectl delete -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/rate-route-path.yaml
kubectl delete -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/parking.yaml -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/review.yaml
kubectl delete -f https://raw.githubusercontent.com/aws/aws-application-networking-k8s/v1.0.6/files/examples/my-hotel-gateway.yaml
eksdemo uninstall vpc-lattice-controller -c <cluster-name> --delete-dependencies
```

The uninstall leaves two things behind, which you remove yourself. The first is the service network `my-hotel` that `--default-service-network` created, with its association to the VPC. The association has to finish deleting before the service network can go:

```bash
aws vpc-lattice list-service-networks
aws vpc-lattice list-service-network-vpc-associations --service-network-identifier <service-network-id>
aws vpc-lattice delete-service-network-vpc-association --service-network-vpc-association-identifier <association-id>
aws vpc-lattice delete-service-network --service-network-identifier <service-network-id>
```

The second is the Custom Resource Definitions of the Gateway API and of the controller. Helm does not delete CRDs. Remove them if nothing else in the cluster uses the Gateway API:

```bash
kubectl get crd -o name | grep -E 'gateway.networking.k8s.io|application-networking.k8s.aws' | xargs kubectl delete
```
