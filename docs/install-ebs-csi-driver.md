# Install EBS CSI Driver

The [Amazon Elastic Block Store (EBS) CSI Driver](https://github.com/kubernetes-sigs/aws-ebs-csi-driver) provides a CSI interface used by Container Orchestrators to manage the lifecycle of Amazon EBS volumes.

EKS versions 1.23 and higher enable the Kubernetes in-tree to container storage interface (CSI) volume migration feature. This means the EBS CSI Driver is required to dynamically provision EBS volumes in response to a `PersistentVolumeClaim`.

The `eksdemo` install of the EBS CSI Driver includes a gp3 `StorageClass` and will set it as the default.  List of Storage Classes created:
* `gp3` (default). Its volumes are encrypted with the AWS managed key of Amazon EBS
* `gp3-encrypted`, the same settings under the name that older manifests use

You can disable this with the `--no-storageclasses` flag.

1. [Prerequisites](#prerequisites)
2. [Install EBS CSI Driver](#install-ebs-csi-driver-1)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

This tutorial requires an EKS cluster with an [IAM OIDC provider configured](https://docs.aws.amazon.com/eks/latest/userguide/enable-iam-roles-for-service-accounts.html) to support IAM Roles for Service accounts (IRSA).

You can use any `eksctl` created cluster or create your cluster with `eksdemo`.

```
» eksdemo create cluster blue
```

See the [Create Cluster documentation](/docs/create-cluster.md) for configuration options.

## Install EBS CSI Driver

This section walks through the process of installing the EBS CSI Driver. The command for performing the installation is:
**`eksdemo install storage-ebs-csi -c <cluster-name>`**.

Let’s expore the command and it’s options by using the -h help shorthand flag.
```
» eksdemo install storage-ebs-csi -h
Install storage-ebs-csi

Usage:
  eksdemo install storage-ebs-csi [flags]

Aliases:
  storage-ebs-csi, storage-ebscsi, storage-ebs

Flags:
      --chart-version string     chart version (default "2.70.0")
  -c, --cluster string           cluster to install application (required)
      --dry-run                  don't install, just print out all installation steps
  -h, --help                     help for storage-ebs-csi
  -n, --namespace string         namespace to install (default "kube-system")
      --no-storageclasses        don't create the gp3 Storage Classes
      --replicas int             number of replicas for the controller deployment (default 1)
      --service-account string   service account name (default "ebs-csi-controller-sa")
      --set strings              set chart values (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --use-previous             use previous working chart/app versions ("2.69.0"/"v1.69.0")
  -v, --version string           application version (default "v1.70.0")

Global Flags:
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```

The EBS CSI Driver specific flags are:
* `--no-storageclasses` — This boolean flag disables the creation of the gp3 Storage Classes.
* `--replicas` — `eksdemo` defaults to only 1 replica for easier log viewing in a demo environment. You can use this flag to increase to the default EBS CSI Driver Helm chart value of 2 replicas for high availability.

Next, let's review the dry run output with the `--dry-run` flag. The syntax for the command is: **`eksdemo install storage-ebs-csi -c <cluster-name> --dry-run`**. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install storage-ebs-csi -c <cluster-name> --dry-run
Creating 1 dependencies for storage-ebs-csi
Creating dependency: ebs-csi-irsa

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
      name: ebs-csi-controller-sa
      namespace: kube-system
    roleName: eksdemo.us-east-2.blue.kube-system.ebs-csi-controller-sa
    roleOnly: true
    attachPolicyARNs:
    - arn:aws:iam::aws:policy/service-role/AmazonEBSCSIDriverPolicy

PreInstall Dry Run:
Mark the current default StorageClass as non-default

Helm Installer Dry Run:
+---------------------+------------------------------------------------------+
| Application Version | v1.70.0                                              |
| Chart Version       | 2.70.0                                               |
| Chart Repository    | https://kubernetes-sigs.github.io/aws-ebs-csi-driver |
| Chart Name          | aws-ebs-csi-driver                                   |
| Release Name        | storage-ebs-csi                                      |
| Namespace           | kube-system                                          |
| Wait                | false                                                |
+---------------------+------------------------------------------------------+
Set Values: []
Values File:
---
image:
  tag: v1.70.0
controller:
  region: us-east-2
  replicaCount: 1
  serviceAccount:
    name: ebs-csi-controller-sa
    annotations:
      eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.kube-system.ebs-csi-controller-sa
storageClasses:
- name: gp3
  allowVolumeExpansion: true
  annotations:
    storageclass.kubernetes.io/is-default-class: "true"
  parameters:
    csi.storage.k8s.io/fstype: ext4
    encrypted: "true"
    type: gp3
  volumeBindingMode: WaitForFirstConsumer
- name: gp3-encrypted
  allowVolumeExpansion: true
  parameters:
    csi.storage.k8s.io/fstype: ext4
    encrypted: "true"
    type: gp3
  volumeBindingMode: WaitForFirstConsumer
```

From the `--dry-run` output above, you can see there are two gp3 Storage Classes created using the Helm chart values under the `storageClasses` key.

Let's proceed with installing the EBS CSI Driver. If you don't want gp3 to be your default `StorageClass` add the `--no-storageclasses` flag to the command. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install storage-ebs-csi -c <cluster-name>
Creating 1 dependencies for storage-ebs-csi
Creating dependency: ebs-csi-irsa
2026-12-16 09:40:30 [ℹ]  5 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,cert-manager/cert-manager,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa) will be excluded
2026-12-16 09:40:30 [ℹ]  1 iamserviceaccount (kube-system/ebs-csi-controller-sa) was excluded (based on the include/exclude rules)
2026-12-16 09:40:30 [!]  serviceaccounts that exist in Kubernetes will be excluded, use --override-existing-serviceaccounts to override
2026-12-16 09:40:30 [ℹ]  no tasks
Checking for default StorageClass
Downloading Chart: https://github.com/kubernetes-sigs/aws-ebs-csi-driver/releases/download/helm-chart-aws-ebs-csi-driver-2.70.0/aws-ebs-csi-driver-2.70.0.tgz
Helm installing...
2026/12/16 09:40:41 creating 1 resource(s)
2026/12/16 09:40:42 creating 21 resource(s)
Using chart version "2.70.0", installed "storage-ebs-csi" version "v1.70.0" in namespace "kube-system"
NOTES:
To verify that aws-ebs-csi-driver has started, run:

    kubectl get pod -n kube-system -l "app.kubernetes.io/name=aws-ebs-csi-driver,app.kubernetes.io/instance=storage-ebs-csi"

The `volume-modifier-for-k8s` container is nearing end of life and will no longer be supported after January 31st, 2027: https://github.com/awslabs/volume-modifier-for-k8s/issues/46

The EBS CSI Driver Chart will fail to render if `controller.volumeModificationFeature.enabled` is `true`. To temporarily re-enable the feature, set Helm parameter `controller.volumeModificationFeature.acknowledgeDeprecation=true`. This feature will be removed entirely in releases after January 31st, 2027.
```
