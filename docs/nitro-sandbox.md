# Nitro Sandboxes: a Pod in a small virtual machine of its own

A [Nitro Sandbox](https://docs.aws.amazon.com/eks/latest/userguide/sandboxing.html) is a small virtual machine
for one Pod, on the node. On Auto Mode it takes one line in the Pod: `runtimeClassName: isolated-sandbox`.
The demos below follow the blueprints of
[aws-samples/sample-eks-nitro-sandbox](https://aws-samples.github.io/sample-eks-nitro-sandbox/), which has many
more: coding agents, CI runners, confidential Pods, storage and network policy. The "hello sandbox" and "warm
pool" blueprints were run as they are on the cluster of this tutorial first, and then again with the commands
below.

Every command and output below comes from a run on 2026-12-12 in `us-east-1`, on an EKS Auto Mode cluster with
Kubernetes 1.36. The demos were run again on 2026-12-23 in `us-east-2`, on Kubernetes 1.37 with agent-sandbox
v1.0.15, with the same results. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Prerequisites](#prerequisites)
2. [Three Pods, one difference](#three-pods-one-difference)
3. [Size the sandbox](#size-the-sandbox)
4. [A warm pool: a sandbox in about a second](#a-warm-pool-a-sandbox-in-about-a-second)
5. [Any application in a sandbox](#any-application-in-a-sandbox)
6. [Volumes, IAM roles and confidential mode](#volumes-iam-roles-and-confidential-mode)
7. [A confidential sandbox](#a-confidential-sandbox)
8. [Clean up](#clean-up)

## Prerequisites

An EKS Auto Mode cluster on Kubernetes 1.36 or later. Auto Mode has the two runtime classes of the sandboxes
and adds a node that can host them when a Pod asks for one:

```bash
eksdemo create cluster demo --auto-mode -v 1.36
kubectl get runtimeclass
```

```
NAME                   HANDLER                AGE
confidential-sandbox   confidential-sandbox   6m51s
isolated-sandbox       isolated-sandbox       6m51s
```

The other steps of an Auto Mode cluster are in [EKS Auto Mode](auto-mode.md). On a cluster with node groups the
nodes need an image built for sandboxes, which `eksdemo` does not build.

## Three Pods, one difference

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

## Size the sandbox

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

## A warm pool: a sandbox in about a second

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

## Any application in a sandbox

The 2048 game has the same switch. Install it twice, without and with the sandbox, each behind a load balancer:

```bash
eksdemo install example-game-2048 -c demo -n game-plain --public
eksdemo install example-game-2048 -c demo -n game-sandbox --public --runtime-class isolated-sandbox
```

Both games answer in the browser. Inside, `cat /sys/class/dmi/id/product_name` prints the node for the first one
and `c8a.enclave` for the second one.

## Volumes, IAM roles and confidential mode

Three things a real workload asks for, tried on 2026-12-23 with a Pod that has `runtimeClassName` set:

| What | Result |
|---|---|
| A volume claim on the default StorageClass | Works. The Pod wrote a file to the volume, which is a disk of the sandbox (`/dev/vdd`) |
| An IAM role through EKS Pod Identity | Works. `eksdemo install example-pod-identity`, with the runtime class added to its Deployment: the Pod in the sandbox got the role of the association |
| `runtimeClassName: confidential-sandbox` | A Pod with only that line does not start. The node answers "confidential-sandbox requires the sandbox.amazonaws.com/policy annotation; a policy is required in confidential mode (default-deny is enforced)". With its policy it starts: see [a confidential sandbox](#a-confidential-sandbox) |

## A confidential sandbox

The third runtime class, `confidential-sandbox`, is for a workload that the operator of the cluster should not
be able to look into. The sandbox starts only what a policy lets in, and the policy travels with the Pod, in
the annotation `sandbox.amazonaws.com/policy`. It names the image by its digest, the command, the arguments
and what is mounted, and it denies `exec` and `stdin`.

```bash
eksdemo install example-nitro-sandbox -c demo --confidential
```

adds a fourth Pod, `confidential`, with its policy. The run of 2027-01-02 (us-east-2, Kubernetes 1.37):

| Check | Result |
|---|---|
| The four Pods | Ready 51 and 88 seconds after the install, in two runs. `confidential` printed `c8a.enclave`, as the other sandboxed Pods do, with a kernel that had started 6 seconds before |
| `kubectl exec sandboxed -- id` | `uid=0(root)`: an isolated sandbox takes a command |
| `kubectl exec confidential -- id` | Refused by the sandbox: `policy denied Agent::Action::"Exec" on container "main"` |
| `kubectl logs confidential` | Works. The policy lets the logs out |
| The same Pod with one word of its command changed, and the same policy | The container never started: `PERMISSION_DENIED ... policy denied Agent::Action::"CreateContainer"`. The phase of the Pod still read `Running`, so look at the state of the container, not at the phase |
| The same Pod, unchanged, in another namespace | Started. This policy does not name the namespace |

The policy of the demo was made with `eks-nitro-sandbox-genpolicy`, the tool that AWS publishes in the runtime
package of the sandboxes (version 0.1.4682.0 here; the confidential blueprint of
[aws-samples/sample-eks-nitro-sandbox](https://aws-samples.github.io/sample-eks-nitro-sandbox/) shows where to
get it), from the manifest of the Pod:

```bash
./eks-nitro-sandbox-genpolicy --profile confidential pod.yaml
```

It prints the value of the annotation and the measurement that an attestation of the sandbox reports for it.
The tool is a Linux binary: the policy of the demo was generated in a Pod of the cluster. A test of `eksdemo`
ties the policy to the Pod: when the image, the command or the text that the Pod prints changes, the test
fails until the policy is generated again.

Two things the Pod needs, which the policy cannot name: `enableServiceLinks: false`, so that Kubernetes adds no
variable for each Service of the namespace, and `automountServiceAccountToken: false`.

Not run: an attestation of the sandbox against the measurement, and a confidential Pod with a volume or an
IAM role.

## Clean up

```bash
kubectl -n nitro-sandbox delete sandboxclaim --all
eksdemo uninstall example-nitro-sandbox -c demo
eksdemo uninstall agent-sandbox -c demo
eksdemo delete cluster demo
```
