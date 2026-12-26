# EKS Auto Mode: compute, load balancers, storage, Pod resize and Nitro Sandboxes

[EKS Auto Mode](https://docs.aws.amazon.com/eks/latest/userguide/automode.html) runs the nodes, the load balancers
and the block storage of a cluster for you. This tutorial creates an Auto Mode cluster with one command and walks
through seven short demos on it. Nothing is installed for compute, load balancing or storage: no Karpenter, no
AWS Load Balancer Controller, no EBS CSI driver.

Every command and output below comes from a run on 2026-12-12 in `us-east-1`, with Kubernetes 1.36 and
`eksctl` 0.234.0. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Create the cluster](#create-the-cluster)
2. [Compute: a node appears when Pods need it](#compute-a-node-appears-when-pods-need-it)
3. [Load balancers](#load-balancers)
4. [Storage](#storage)
5. [Your own NodePool: Graviton on Spot](#your-own-nodepool-graviton-on-spot)
6. [Resize a running Pod in place](#resize-a-running-pod-in-place)
7. [Rightsizing with resource optimization (preview)](#rightsizing-with-resource-optimization-preview)
8. [A Pod in its own Nitro Sandbox](#a-pod-in-its-own-nitro-sandbox)
9. [Clean up](#clean-up)

## Prerequisites

* `eksdemo` built from this repository at a version that has `create cluster --auto-mode`.
* `eksctl` 0.234.0 or later and `kubectl` 1.33 or later (for `kubectl patch --subresource resize`).
* Kubernetes 1.36 or later on the cluster for the last three demos. The first five also work on 1.35.

## Create the cluster

```bash
eksdemo create cluster demo --auto-mode -v 1.36
```

It took 16 minutes. Add `--dry-run` to see the `eksctl` configuration first: it has `autoModeConfig.enabled: true`
and no node group. The node group flags (`--instance`, `--nodes`, `--os` and the others) are refused together with
`--auto-mode`, because Auto Mode chooses the nodes.

After the cluster is up, `eksdemo` creates two objects that Auto Mode does not ship, with the same names the
applications of the catalog use on a cluster with node groups:

* the IngressClass `alb`, with controller `eks.amazonaws.com/alb`
* the default StorageClass `gp3`, with provisioner `ebs.csi.eks.amazonaws.com` and encryption on

What the cluster has:

```
$ kubectl get nodepools
NAME              NODECLASS   NODES   READY   AGE
general-purpose   default     0       True    6m43s
system            default     2       True    6m43s

$ kubectl get nodeclasses
NAME      ROLE                                              READY   AGE
default   eksctl-demo-cluster-AutoModeNodeRole-TktK8MicU9qB   True    6m44s

$ kubectl get runtimeclass
NAME                   HANDLER                AGE
confidential-sandbox   confidential-sandbox   6m51s
isolated-sandbox       isolated-sandbox       6m51s

$ aws eks list-nodegroups --cluster-name demo --query nodegroups
[]
```

The nodes run Bottlerocket in the private subnets. The only EKS add-on is `metrics-server`, which `eksctl` adds.

Three applications of the catalog do a job that Auto Mode already does. Their install stops before it creates
anything and says what to use instead:

```
$ eksdemo install karpenter -c demo
Error: cluster "demo" runs EKS Auto Mode, which already does the job of this application, nothing to install. Auto Mode adds and removes nodes with its own Karpenter. To choose instance types, create a NodePool that points to the NodeClass named "default"
```

The same happens for `aws-lb-controller` and `storage ebs-csi`.

## Compute: a node appears when Pods need it

```bash
eksdemo install example-inflate -c demo --replicas 5
kubectl get nodes -L karpenter.sh/nodepool,node.kubernetes.io/instance-type
```

Five Pods that ask for one CPU each do not fit on the two small system nodes. Auto Mode added a `c6a.2xlarge` to
the `general-purpose` pool and the five Pods were ready half a minute after the install:

```
NAME                  STATUS   NODEPOOL          INSTANCE-TYPE
i-0102f7928b19a7f28   Ready    general-purpose   c6a.2xlarge
i-0deb9ebb770db56dd   Ready    system            c6g.large
i-0e157efb9ddcfe17e   Ready    system            c6g.large
```

Remove the Pods and the node goes away. It took 82 seconds:

```bash
eksdemo uninstall example-inflate -c demo
```

## Load balancers

A Service of type `LoadBalancer` gets a Network Load Balancer from Auto Mode:

```bash
eksdemo install example-game-2048 -c demo --public
kubectl -n game-2048 get service service-2048
```

Open the hostname in a browser. An internet-facing Network Load Balancer was created and the game answered
through it. `eksdemo uninstall example-game-2048 -c demo` deletes the load balancer.

An Ingress with the class `alb` gets an Application Load Balancer. The ingress flags of the applications write
that class by default, so the commands of the [Game 2048 with TLS](install-game-2048.md) tutorial apply: skip its
`install aws-lb-controller` step and keep the certificate and `--ingress-host` steps.

> **What was run:** The Network Load Balancer path with `--public`, and the Application Load Balancer path with
> `--ingress-host`: `eksdemo create acm-certificate`, `eksdemo install external-dns` and
> `eksdemo install example-game-2048 -c demo -I game.<your zone>`. Auto Mode created an internet-facing
> Application Load Balancer with the certificate on its HTTPS listener, the game answered 200 over HTTPS with the
> certificate checked, and HTTP was redirected to HTTPS.

Auto Mode reads the settings of a load balancer from the Ingress annotations or from an `IngressClassParams`
object. It does not accept annotations on the IngressClass, and a few annotations of the AWS Load Balancer
Controller are not supported, for example `alb.ingress.kubernetes.io/group.name`. The list is in
[Create an IngressClass to configure an Application Load Balancer](https://docs.aws.amazon.com/eks/latest/userguide/auto-configure-alb.html).

## Storage

A volume claim without a class uses the default StorageClass `gp3`:

```bash
kubectl create namespace storage-demo
kubectl apply -n storage-demo -f - <<'EOF'
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: data
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: v1
kind: Pod
metadata:
  name: writer
spec:
  containers:
  - name: main
    image: public.ecr.aws/amazonlinux/amazonlinux:2023
    command: ["sh", "-c", "echo hello > /data/proof && sleep 3600"]
    volumeMounts:
    - name: data
      mountPath: /data
  volumes:
  - name: data
    persistentVolumeClaim:
      claimName: data
EOF
kubectl -n storage-demo get pvc data
kubectl -n storage-demo exec writer -- cat /data/proof
```

```
NAME   STATUS   VOLUME                                     CAPACITY   ACCESS MODES   STORAGECLASS
data   Bound    pvc-5df5498e-7ac6-4339-be7e-81d9009ce9c8   1Gi        RWO            gp3
hello
```

The volume is an encrypted `gp3` EBS volume. `kubectl delete namespace storage-demo` deletes it.

## Your own NodePool: Graviton on Spot

The built-in pools cannot be changed. For other instance choices, add a NodePool that points to the NodeClass
`default`. This one launches arm64 Spot instances and keeps other Pods away with a taint:

```bash
kubectl apply -f - <<'EOF'
apiVersion: karpenter.sh/v1
kind: NodePool
metadata:
  name: graviton-spot
spec:
  template:
    metadata:
      labels:
        demo: graviton-spot
    spec:
      nodeClassRef:
        group: eks.amazonaws.com
        kind: NodeClass
        name: default
      requirements:
      - key: karpenter.sh/capacity-type
        operator: In
        values: ["spot"]
      - key: kubernetes.io/arch
        operator: In
        values: ["arm64"]
      - key: eks.amazonaws.com/instance-category
        operator: In
        values: ["c", "m", "r"]
      taints:
      - key: demo
        value: graviton-spot
        effect: NoSchedule
  limits:
    cpu: "16"
EOF
```

A Pod with `nodeSelector: {demo: graviton-spot}` and a toleration for the taint made Auto Mode launch a
`c7g.large` Spot instance for it. Note the label keys: Auto Mode uses `eks.amazonaws.com/instance-category`,
where open source Karpenter uses `karpenter.k8s.aws/instance-category`.

`kubectl delete nodepool graviton-spot` removes the pool and its nodes.

## Resize a running Pod in place

Kubernetes can change the CPU and memory of a running Pod without creating a new one.

```bash
eksdemo install example-inflate -c demo --replicas 1
POD=$(kubectl -n inflate get pods -o jsonpath='{.items[0].metadata.name}')
SHOW='uid={.metadata.uid} restarts={.status.containerStatuses[0].restartCount} cpu={.status.containerStatuses[0].resources.requests.cpu}{"\n"}'

kubectl -n inflate get pod $POD -o jsonpath="$SHOW"
kubectl -n inflate patch pod $POD --subresource resize \
  --patch '{"spec":{"containers":[{"name":"inflate","resources":{"requests":{"cpu":"250m"}}}]}}'
kubectl -n inflate get pod $POD -o jsonpath="$SHOW"
```

```
uid=ad1d49c0-9fee-4ffe-9193-c3ca04cd68e2 restarts=0 cpu=1
pod/inflate-6f8f969479-24f6b patched
uid=ad1d49c0-9fee-4ffe-9193-c3ca04cd68e2 restarts=0 cpu=250m
```

Same Pod, same UID, no restart, a quarter of the CPU request. The Deployment still asks for one CPU, so a new
Pod of it starts at one CPU again.

## Rightsizing with resource optimization (preview)

[Resource optimization](https://docs.aws.amazon.com/eks/latest/userguide/auto-resource-optimization.html) is a
preview feature of Auto Mode that does the resize of the previous demo for you: it watches the usage of each
container, recommends CPU and memory requests, and in `Apply` mode resizes the running Pods in place.

```bash
eksdemo install autoscaling rightsizing -c demo --target-namespace inflate
kubectl get clusterresourceoptimizationpolicies
kubectl get resourceoptimizations -A
```

```
NAME      MODE        PROFILE    READY   SELECTED   AGE
eksdemo   Recommend   Balanced   True    1          2s

NAMESPACE   NAME             KIND         TARGET    POLICY    MODE        AGE
inflate     inflate-deploy   Deployment   inflate   eksdemo   Recommend   3s
```

The policy starts in `Recommend` mode, which changes nothing. Without `--target-namespace` it covers every
namespace except the system ones. To let it resize Pods:

```bash
kubectl patch clusterresourceoptimizationpolicy eksdemo --type merge -p '{"spec":{"mode":"Apply"}}'
```

> **Plan this demo a day ahead:** resource optimization needs about 12 hours of usage history before it writes the first recommendation. Create the cluster and install the workload and the policy the day before.

After 12 hours, the object has a recommendation. This tutorial was run on Kubernetes 1.36 and on 1.37, each time with six `example-inflate` Pods that asked for 1 CPU each and used almost none. Both runs got the same recommendation:

```
$ kubectl -n inflate get resourceoptimization inflate-deploy -o jsonpath='{.status.recommendations[*].verticalRecommendations[*].request}'
{"cpu":"500m","memory":"20Mi"}
```

The object keeps only its newest recommendation, with the time it was made in `createTime`, and makes a new one as the usage goes on: read 19 hours after the policy was created, on Kubernetes 1.37, it held one made an hour and 19 minutes before.

With the policy switched to `Apply`, the six Pods had the new request 39 seconds later on Kubernetes 1.36 and 51 seconds later on 1.37. They are the same Pods: same UID, no restart.

```
POD                        UID                                    CPU BEFORE   CPU AFTER   RESTARTS
inflate-6f8f969479-5kgrh   2e5a290e-cc74-402a-8011-1a92cb908065   1            500m        0
inflate-6f8f969479-9gr95   09f1d8e8-6f95-475b-9730-a8846410d3f2   1            500m        0
inflate-6f8f969479-lbt44   010f1c0e-546c-44f0-94e7-bbbc9aa9e593   1            500m        0
```

The memory part of the recommendation was not applied: the container declares no memory request, and the object says so ("this is a recommendation only"). Then Auto Mode followed the smaller Pods: within 8 minutes the `c6a.2xlarge` that hosted them was replaced by a `c6a.xlarge`, in both runs. That second step is the usual node consolidation: the Pods moved to the new node, as new Pods with the request of 500m.

`eksdemo uninstall autoscaling rightsizing -c demo` deletes the policy. The install stops with a message on a
cluster without Auto Mode or older than Kubernetes 1.36.

## A Pod in its own Nitro Sandbox

A [Nitro Sandbox](https://docs.aws.amazon.com/eks/latest/userguide/sandboxing.html) is a small virtual machine
for one Pod, on the node. On Auto Mode it takes one line in the Pod, and Auto Mode adds a node that can host it:

```bash
eksdemo install example-nitro-sandbox -c demo
kubectl -n nitro-sandbox logs sandboxed
```

The demos have a page of their own: [Nitro Sandboxes](nitro-sandbox.md). Three Pods that differ by one line,
the size of a sandbox, a pool of sandboxes for AI agents that hands one over in about a second, and any
application in a sandbox.

## Clean up

```bash
eksdemo delete cluster demo
```

Auto Mode terminates its nodes with the cluster. `delete cluster` also deletes the CloudWatch log group of the
control plane, `/aws/eks/demo/cluster`. Use `--keep-logs` to keep it.

It deletes the EBS volumes of the claims that were alive, too. Nothing deletes a claim when a cluster is deleted,
on Auto Mode or with node groups, so a volume would stay in the account as `available` and go on costing. In the
run of 2026-12-26 a Pod with a 2 GiB claim was left running, and the delete ended with
`Deleted EBS volume vol-... (2 GiB) of the claim keep-data/data`. A volume with the reclaim policy `Retain` stays,
and `--keep-volumes` keeps them all.
