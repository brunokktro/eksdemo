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
      --addon                    install the EKS managed add-on "aws-ebs-csi-driver", in the place of the chart: EKS installs and patches it
      --addon-config string      configuration values of the add-on, as JSON or YAML (see eksdemo get addon-versions); only with --addon
      --chart-version string     chart version (default "2.70.0")
  -c, --cluster string           cluster to install application (default: the only cluster of the Region, or the one of the current kubeconfig context)
      --dry-run                  don't install, just print out all installation steps
  -h, --help                     help for storage-ebs-csi
  -n, --namespace string         namespace to install (default "kube-system")
      --no-storageclasses        don't create the gp3 Storage Classes
      --pod-identity             give the application its IAM role with EKS Pod Identity, in the place of an IAM role for service accounts (creates the eks-pod-identity-agent add-on if the cluster has none)
      --replicas int             number of replicas for the controller deployment (default 1)
      --service-account string   service account name (default "ebs-csi-controller-sa")
      --set strings              set chart values (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --use-previous             use previous working chart/app versions ("2.69.0"/"v1.69.0")
  -v, --version string           application version (default "v1.70.0")

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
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

## As an EKS add-on

Eight applications of the catalog also exist as
[EKS managed add-ons](https://docs.aws.amazon.com/eks/latest/userguide/eks-add-ons.html): `metrics-server`,
`kube-state-metrics`, `prometheus-node-exporter`, `cert-manager`, `external-dns` and the CSI drivers of EBS, EFS
and FSx for Lustre. With `--addon` the install creates the add-on in the place of the chart:

```
eksdemo install storage ebs-csi -c demo --addon
```

The IAM role is the one that the chart gets, created the same way, and given to the add-on. EKS installs the
add-on, patches it, and shows it in the console. The chart stays the default: it gives you every value of the
chart, and `--set`.

`--dry-run` prints the call, after the role:

```
EKS Add-on Installer Dry Run:
EKS API Call "CreateAddon" with request parameters:
clusterName: "demo"
addonName: "aws-ebs-csi-driver"
addonVersion: "v1.70.0-eksbuild.1"
serviceAccountRoleArn: "arn:aws:iam::123456789012:role/eksdemo.us-east-2.demo.kube-system.ebs-csi-controller-sa"
configurationValues: "{\"defaultStorageClass\":{\"enabled\":true}}"
```

An add-on takes configuration values, not chart values: JSON or YAML that follows the schema of the add-on
version. `--addon-config` gives yours, and `eksdemo get addon-versions` lists the versions. For the EBS CSI
driver the install asks the add-on for a default StorageClass, which the add-on names `ebs-csi-default-sc`. The
`gp3` classes of the chart path are not created.

`eksdemo uninstall storage ebs-csi -c demo` finds the add-on and deletes it, with what it created in the
cluster. An application is in the cluster one way or the other: the install of the chart stops when the cluster
has the add-on, and says to uninstall it first.

The run of 2027-01-02, on a cluster with a managed node group (us-east-2, Kubernetes 1.37). After each install
the add-on was `ACTIVE` and the cluster had no Helm release of the application, and after each uninstall the
add-on was gone:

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

With `--addon --pod-identity` the EBS CSI driver was created with no role of its own, a volume was created with
the role of the association, and `uninstall --delete-dependencies` deleted the add-on, the association and the
role in 70 seconds.

`--addon` goes with `--pod-identity` on the applications that have both, `external-dns` and `storage ebs-csi`:
the role then reaches the application through an
[association](pod-identity.md#an-application-of-the-catalog-with-eks-pod-identity). The two together were run
with the EBS CSI driver only.
