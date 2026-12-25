# A virtual machine next to the Pods with KubeVirt

Show a virtual machine as an object of the cluster: created with `kubectl`, with an address of the Pod network,
behind a Service, called by a Pod, stopped and started.

[KubeVirt](https://kubevirt.io/) is for the workloads that cannot become containers yet: an appliance, an old
operating system, a kernel of its own. The machine runs inside a Pod, so the scheduler, the network, the Services
and the network policies of the cluster apply to it as they do to a container.

* `eksdemo create nodegroup <name> --nested-virtualization` adds nodes that can run virtual machines. An EC2
  instance is itself a virtual machine, and most instance types cannot run another one inside. The 7th and 8th
  generation Intel instances (C7i, M7i, R7i, C8i, M8i, R8i and a few others) can, when the option is turned on in
  the launch template. The command creates
  that launch template in a CloudFormation stack of its own and the managed node group that uses it.
* `eksdemo install kubevirt` installs the operator of KubeVirt and asks it for KubeVirt, and says how many nodes
  can run a virtual machine.
* `eksdemo install example-kubevirt` creates, in the namespace `vms`, the VirtualMachine `cirros` (a small Linux
  that answers HTTP on port 8080), the Service `vm-web` in front of it, and a Deployment `client` to call it.

Everything below was run on 2026-12-25 on a real cluster (us-east-2, Kubernetes 1.37, KubeVirt v1.10.0, Amazon
Linux 2023 nodes). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

KubeVirt needs a cluster with node groups. On EKS Auto Mode the install stops and says so: see
[What does not work](#what-does-not-work).

## Run it

```
eksdemo create cluster demo
eksdemo create nodegroup kvm -c demo -i c8i.xlarge --nested-virtualization
eksdemo install kubevirt -c demo
eksdemo install example-kubevirt -c demo
```

In the run the node group was ready in 153 seconds. Its node is a c8i.xlarge with nested virtualization
`enabled`, and it has the device that a hypervisor needs:

```
kubectl get nodes -L node.kubernetes.io/instance-type,eks.amazonaws.com/nodegroup
kubectl get nodes -o custom-columns='NODE:.metadata.name,KVM:.status.allocatable.devices\.kubevirt\.io/kvm'
```

The install of KubeVirt returned in 130 seconds, with this line at the end:

```
1 of 4 nodes can run virtual machines with hardware virtualization
```

The virtual machine was `Running` 16 seconds after the install of the example, on the c8i node, and answered 26
seconds after it:

```
kubectl -n vms get vm,vmi,pods -o wide
kubectl -n vms exec deploy/client -- wget -q -O- http://vm-web:8080
```

```
Hello from a virtual machine: Linux 5.3.0-26-generic on cirros, MemTotal: 231384 kB
```

That answer comes from another kernel. The node runs Linux 6.18 and the machine runs Linux 5.3, with the 256 MiB
of memory that the example gave it. The Pod `virt-launcher-cirros-...` is the machine: it asks the node for
`devices.kubevirt.io/kvm`, which is why the scheduler put it on the c8i node, and the address of the machine is
the address of that Pod, the one endpoint of the Service.

## Stop and start

A VirtualMachine is the definition, and a VirtualMachineInstance is the machine that runs. Stop it and start it by
changing the definition:

```
kubectl -n vms patch vm cirros --type merge -p '{"spec":{"runStrategy":"Halted"}}'
kubectl -n vms get vmi,pods
kubectl -n vms patch vm cirros --type merge -p '{"spec":{"runStrategy":"Always"}}'
kubectl -n vms exec deploy/client -- wget -q -O- http://vm-web:8080
```

In the run the instance and its Pod were gone 9 seconds after the first command, and the machine answered again
13 seconds after the second one. The Service did not change: it follows the new Pod.

## Without nodes that can run a hypervisor

`--emulation` makes KubeVirt run the machines with QEMU emulating the processor, which works on any node:

```
eksdemo install kubevirt -c demo --emulation
```

Run on a cluster with three m5.xlarge and no other node, the install returned in 195 seconds and said:

```
None of the 3 nodes offers hardware virtualization: virtual machines run by emulation, slowly
```

The same example answered 27 seconds after its install, and 25 seconds after a start that followed a stop, against
13 seconds with hardware virtualization. Every instruction of the machine is emulated, so the difference grows
with what the machine does: this one starts a small Linux and answers one line.

Without `--emulation` and without a node that can, KubeVirt installs and reports itself as available, and a
virtual machine stays `Pending`. The install says so and gives the command that adds the nodes.

## What does not work

**EKS Auto Mode.** Run on an Auto Mode cluster, with and without `--emulation`: the agent that KubeVirt runs on
every node did not start. It ended with `error relabeling file /dev/net/tun with label
system_u:object_r:container_file_t:s0. Reason: operation not supported`, and KubeVirt stayed in the phase
`Deploying`. Since then the install stops on an Auto Mode cluster before it creates anything.

**Instance types.** `--nested-virtualization` refuses an instance type that cannot do it, and says how to list
the ones that can:

```
aws ec2 describe-instance-types --filters Name=processor-info.supported-features,Values=nested-virtualization \
  --query 'InstanceTypes[].InstanceType' --output text
```

The flag is for Amazon Linux 2023 node groups. It refuses Spot, a capacity reservation and EFA.

**The manifest of KubeVirt as it comes.** Since v1.10.0 it asks for nodes with the role of control plane, for the
operator and for the components it installs. An EKS cluster has no such node, and the Pods stayed `Pending`.
`eksdemo` removes that requirement from the operator and places the components on any Linux node.

## What it leaves out

* No live migration and no persistent disk: the machine boots from a container disk and loses what it wrote when
  it stops.
* One small machine. A real workload needs CPU and memory set for it, and nodes sized for the machines.
* The cost of the nested node. A c8i.xlarge runs for as long as the node group exists.

## Clean up

In this order, the machine first:

```
eksdemo uninstall example-kubevirt -c demo
eksdemo uninstall kubevirt -c demo
eksdemo delete nodegroup kvm -c demo
```

The uninstall of KubeVirt follows the order its documentation gives: the KubeVirt object, then what the operator
leaves, then the operator. In the run it returned in 351 seconds, most of them waiting for the nodes, and left
nothing: no namespace `kubevirt`, no custom resource definition, webhook, API service or cluster role.

What it removes from the nodes, which nothing of KubeVirt does:

* **The labels.** KubeVirt writes one label for each CPU model and feature that a machine could ask for: 327 on
  each m5.xlarge and 626 on the c8i.xlarge of the run, 1,607 in all, and 2 annotations on each node. They stayed
  after the first uninstall of this demo.
* **The devices.** The kubelet keeps the devices of an agent that stopped (`devices.kubevirt.io/kvm` and four
  others) for 5 minutes, in case it comes back, then sets them to zero and leaves them in the capacity of the
  node. The uninstall waits for that and removes them. This wait is the time of the uninstall.

`delete nodegroup` deletes the node group and the stack with its launch template. In the run the node group, both
stacks and the launch template were gone 178 seconds after the command.
