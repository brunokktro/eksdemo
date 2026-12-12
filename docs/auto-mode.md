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

> **What was run:** The Network Load Balancer path was run with `--public`. For the Application Load Balancer, an Ingress with the class `alb` and the annotations `alb.ingress.kubernetes.io/scheme: internet-facing` and `alb.ingress.kubernetes.io/target-type: ip` was applied by hand in front of the game, without TLS: Auto Mode created an internet-facing Application Load Balancer and the game answered through it. The full `--ingress-host` path with a certificate and a DNS name was not run on Auto Mode yet.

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

> **Plan this demo a day ahead:** Resource optimization needs about 12 hours of usage history before it writes the first recommendation. In the run of this tutorial the policy and the `ResourceOptimization` object were created and switched to `Apply`, and the object reported "no vertical recommendation exists yet". The recommendation itself and the resize it causes were not seen. To show them, create the cluster and the workload the day before.

`eksdemo uninstall autoscaling rightsizing -c demo` deletes the policy. The install stops with a message on a
cluster without Auto Mode or older than Kubernetes 1.36.

## A Pod in its own Nitro Sandbox

A [Nitro Sandbox](https://docs.aws.amazon.com/eks/latest/userguide/sandboxing.html) is a small virtual machine
for one Pod, on the node. On Auto Mode it takes one line in the Pod: `runtimeClassName: isolated-sandbox`.
The demos below follow the blueprints of
[aws-samples/sample-eks-nitro-sandbox](https://aws-samples.github.io/sample-eks-nitro-sandbox/), which has many
more: coding agents, CI runners, confidential Pods, storage and network policy. The "hello sandbox" and "warm
pool" blueprints were run as they are on the cluster of this tutorial first, and then again with the commands
below.

### Three Pods, one difference

```bash
eksdemo install example-nitro-sandbox -c demo
kubectl -n nitro-sandbox wait pod --all --for=condition=Ready --timeout=300s
```

The three Pods run the same image and the same command, which prints what the Pod can see of the machine it
runs on. `regular` is a normal Pod. `sandboxed` has the `runtimeClassName`. `sandboxed-no-network` also has the
annotation `sandbox.amazonaws.com/network-isolated: "true"`. Auto Mode adds a node that can host sandboxes.

```
$ kubectl -n nitro-sandbox logs regular
machine:  c6a.large
kernel:   6.18.65, up for 215s when this container started
cpus:     2
memory:   3791 MiB
disks:    dm-0 nvme0n1 nvme1n1 zram0
ipv4:     127.0.0.1 192.168.81.183
route:    default dev eth0

$ kubectl -n nitro-sandbox logs sandboxed
machine:  c8a.enclave
kernel:   6.18.65, up for 12s when this container started
cpus:     1
memory:   144 MiB
disks:    dm-0 loop0 loop1 loop2 loop3 loop4 loop5 loop6 loop7 vda vdb vdc
ipv4:     127.0.0.1 169.254.169.254 192.168.118.243
route:    default dev eth0

$ kubectl -n nitro-sandbox logs sandboxed-no-network
machine:  c8a.enclave
kernel:   6.18.65, up for 12s when this container started
cpus:     1
memory:   144 MiB
disks:    dm-0 loop0 loop1 loop2 loop3 loop4 loop5 loop6 loop7 vda vdb vdc
ipv4:     127.0.0.1
route:    none
```

What to point at:

* **Machine.** The regular Pod sees the node, a `c6a.large`. The sandboxed Pods see a machine of their own,
  `c8a.enclave`.
* **Kernel.** The kernel of a sandbox booted with the Pod, seconds before the container started. The regular Pod
  shares the kernel of the node, which was up for minutes. A break-out from a sandboxed container lands in the
  sandbox, not on the node.
* **Disks.** Virtual disks (`vda`) in the sandbox, the disks of the instance (`nvme`) in the regular Pod.
* **Network.** The third Pod has only the loopback address and no route. It cannot reach anything, and
  `kubectl exec` and `kubectl logs` still work:

```
$ kubectl -n nitro-sandbox exec sandboxed-no-network -- curl -sS -m 5 -o /dev/null https://aws.amazon.com
curl: (6) Could not resolve host: aws.amazon.com
```

> **Note:** right after Auto Mode adds a node, `kubectl logs` may fail with a TLS error for a few seconds.
> The node is still getting its certificate. Run the command again.

### Size the sandbox

A sandbox gets the CPU and memory of the Pod. Without requests it is small, as above. Give the Pods a size:

```bash
eksdemo install example-nitro-sandbox -c demo -n nitro-sandbox-big --cpu 2 --memory 1Gi
kubectl -n nitro-sandbox-big logs sandboxed
```

```
machine:  c6a.enclave
cpus:     2
memory:   1149 MiB
```

### A warm pool: a sandbox in about a second

A sandboxed Pod takes a few seconds to start, because its kernel boots first. For an AI agent that runs code
while a person waits, that is too slow. [agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox), a
Kubernetes SIG project, keeps a pool of sandboxes booted and hands one over when asked.

```bash
eksdemo install agent-sandbox -c demo
eksdemo uninstall example-nitro-sandbox -c demo
eksdemo install example-nitro-sandbox -c demo --warm-pool 5
kubectl -n nitro-sandbox get sandboxwarmpool
```

```
NAME                 READY   DESIRED   AGE
nitro-sandbox-pool   5       5         8s
```

The five sandboxes have no network. Claim one, the way an application does for each session or task:

```bash
kubectl -n nitro-sandbox apply -f - <<'CLAIM'
apiVersion: extensions.agents.x-k8s.io/v1beta1
kind: SandboxClaim
metadata:
  name: session-1
spec:
  warmPoolRef:
    name: nitro-sandbox-pool
CLAIM
kubectl -n nitro-sandbox wait sandboxclaim/session-1 --for=condition=Ready --timeout=60s
```

Three claims in a row were each ready 1.4 seconds after the `apply` returned, and the pool went back to five.
Run code in the claimed sandbox:

```bash
POD=$(kubectl -n nitro-sandbox get sandboxclaim session-1 -o jsonpath='{.status.sandbox.name}')
kubectl -n nitro-sandbox exec $POD -- python3 -c 'print(sum(range(10)))'
kubectl -n nitro-sandbox exec $POD -- python3 -c 'import socket; socket.create_connection(("1.1.1.1", 443), timeout=3)'
```

```
45
OSError: [Errno 101] Network is unreachable
```

The code ran and it could not reach the network. Delete the claim and its sandbox is gone, 4 seconds later in
the run of this tutorial. Nothing of one session is left for the next one:

```bash
kubectl -n nitro-sandbox delete sandboxclaim session-1
```

Delete your claims before `eksdemo uninstall example-nitro-sandbox`: a claim is yours, not part of the example,
and its sandbox stays until the claim is deleted.

### Any application in a sandbox

The 2048 game has the same switch. Install it twice, without and with the sandbox, each behind a load balancer:

```bash
eksdemo install example-game-2048 -c demo -n game-plain --public
eksdemo install example-game-2048 -c demo -n game-sandbox --public --runtime-class isolated-sandbox
```

Both games answer in the browser. Inside, `cat /sys/class/dmi/id/product_name` prints the node for the first one
and `c8a.enclave` for the second one.

## Clean up

```bash
eksdemo delete cluster demo
```

Auto Mode terminates its nodes with the cluster. `delete cluster` also deletes the CloudWatch log group of the
control plane, `/aws/eks/demo/cluster`. Use `--keep-logs` to keep it.
