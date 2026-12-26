# Linux and Windows virtual machines next to the Pods with KubeVirt

Show a virtual machine as an object of the cluster: created with `kubectl`, with an address of the Pod network,
behind a Service, called by a Pod, stopped and started. First a small Linux, in seconds. Then
[Windows Server](#a-windows-virtual-machine), from the image of Microsoft, with a disk that stays.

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

## A Windows virtual machine

The Linux machine above boots from a container image and keeps nothing. A Windows Server needs more of what a real
virtual machine needs: a disk that stays, an image of the vendor, a first boot that sets it up, and drivers.

* `eksdemo install kubevirt-cdi` installs the
  [Containerized Data Importer](https://kubevirt.io/user-guide/storage/containerized_data_importer/), the part of
  KubeVirt that fills a volume with a disk image from a URL.
* `eksdemo install example-kubevirt-windows` creates, in the namespace `vms`, the DataVolume `windows` that
  downloads the [evaluation image of Windows Server](https://www.microsoft.com/evalcenter/evaluate-windows-server-2025)
  from Microsoft into an EBS volume, the VirtualMachine `windows` that boots from it, a Secret with the answers to
  the questions of its first boot, and the Service `vm-windows` in front of it.

The image is the one Microsoft publishes for evaluation: Windows Server 2025 Datacenter, about 10 GB to download,
free for 180 days. `eksdemo` does not ship it or change it. For a machine that stays, bring your own image and
license with `--image-url`.

Everything below was run on 2026-12-26 on a real cluster (us-east-2, Kubernetes 1.37, KubeVirt v1.10.0, the
importer v1.67.0, a `c8i.2xlarge` node with nested virtualization, Amazon Linux 2023).

```
eksdemo create nodegroup kvm -c demo -i c8i.2xlarge --nested-virtualization
eksdemo install storage-ebs-csi -c demo
eksdemo install kubevirt -c demo
eksdemo install kubevirt-cdi -c demo
eksdemo install example-kubevirt -c demo
eksdemo install example-kubevirt-windows -c demo -P <password>
```

The node is larger than the one of the Linux machine: the Windows one asks for 4 GiB of memory and two cores. The
password is the one of the `Administrator`. Windows refuses a simple one, so the command asks for 8 characters of
three kinds before it creates anything. The install of the importer took 75 seconds, 24 of them for the importer
itself: it returns when KubeVirt has taken the importer into account, since KubeVirt restarts its API when the
importer comes or goes.

Watch the three stages:

```
kubectl -n vms get datavolume,vm,vmi
```

| Stage | What happens | In the runs |
|---|---|---|
| The download | The importer writes the image of Microsoft into a 75 GiB EBS volume, created in the zone of the node that will run the machine | 4 to 19 minutes for the same 11.7 GB: 252, 285, 287, 448, 504 and 1,117 seconds in six runs |
| The first boot | Windows sets itself up from the answer file: the language, the license, the password, a logon. No hand on the console | The machine was running 21 and 37 seconds after the download ended, in two runs |
| The first logon | Three commands: the driver of the network card, IIS with a page of its own, and Remote Desktop | The page answered 7 minutes and 44 seconds after the install command in the run with the 252 seconds of download, and within 12 minutes and 48 seconds in the run with the 504 |

Call it from a Pod, as any Service:

```
kubectl -n vms exec deploy/client -- wget -q -O- http://vm-windows
```

```
<h1>Hello from a Windows virtual machine on Amazon EKS</h1><p>Microsoft Windows Server 2025 Datacenter Evaluation, host VM-WINDOWS</p>
```

The page is written by the machine at its first logon, with the name of the Windows that answers. Open its
desktop with any Remote Desktop client, as `Administrator` with the password you chose:

```
kubectl -n vms port-forward service/vm-windows 3389:3389
```

and connect to `localhost`. Nothing is exposed to the internet. Without a client, the API of KubeVirt gives a
picture of the console, which is how this one was taken:

```
kubectl get --raw /apis/subresources.kubevirt.io/v1/namespaces/vms/virtualmachineinstances/windows/vnc/screenshot > windows.png
```

![The desktop of Windows Server 2025 in the virtual machine: Server Manager, with the role IIS next to File and Storage Services.](images/eksdemo-kubevirt-windows.png)

*The console of the machine in the run, a few minutes after its first boot. Server Manager lists IIS, which the
first logon installed.*

Stop it and start it, as the Linux one. The disk stays, so the second boot has nothing to set up:

```
kubectl -n vms patch vm windows --type merge -p '{"spec":{"runStrategy":"Halted"}}'
kubectl -n vms patch vm windows --type merge -p '{"spec":{"runStrategy":"Always"}}'
```

In the run the machine was gone 13 seconds after the first command, and the page answered again 23 seconds
after the second.

### Windows Server 2022

`--use-previous` installs Windows Server 2022. The two releases need different machines, which is why the example
knows them and takes no image by name:

| | Windows Server 2025 | Windows Server 2022 |
|---|---|---|
| The image of Microsoft | VHDX, a disk of 64 GiB | VHD, a disk of 40 GiB |
| Firmware of the machine | UEFI | BIOS |
| Network card | virtio, with its driver installed from a CD at the first logon | e1000e, which Windows has a driver for |
| The page answered | 464 seconds after the install | 413 seconds after the install |

Windows Server 2025 has no driver for the network card that KubeVirt emulates for Windows. In the first run the
machine reached its desktop with no network at all. So the machine of 2025 gets the paravirtual card, a CD with the
[virtio drivers](https://kubevirt.io/user-guide/user_workloads/windows_virtio_drivers/), and a first command that
installs the driver from it. The disk stays on SATA in both, which Windows boots from with no driver.

### What the cluster taught this example

1. The importer would pick a raw block volume for EBS, and it does not run as root: on the nodes of EKS it could
   not open the device (`blockdev: cannot open /dev/cdi-block-volume: Permission denied`) and restarted for ever.
   The example asks for a file on a file system.
2. The StorageClass of EKS creates a volume when a Pod asks for it, in the Availability Zone of the node of that
   Pod. A DataVolume alone, with no machine that names it, stayed in `PendingPopulation`. Asked for at once, the
   volume was created in any zone, and in one run that was not the zone of the only node that can run a machine:
   the machine stayed `ErrorUnschedulable` with its disk ready. In the example the machine names the DataVolume,
   so KubeVirt picks the node first and the volume is created in its zone.
3. KubeVirt restarts its API when the importer is installed. A machine created half a minute later was refused
   (`no endpoints available for service "virt-api"`), and the release was left half installed. The install of the
   importer and the two examples wait until KubeVirt accepts a machine.
4. An uninstall of the importer returned while its namespace was still going away, and an install right after it
   lost its operator with the old namespace. The uninstall waits for the namespace.

### Clean up the Windows machine

```
eksdemo uninstall example-kubevirt-windows -c demo
eksdemo uninstall kubevirt-cdi -c demo
```

The first one returns when the machine has stopped and its volume is gone: 13 seconds in the run. After the two, in the
runs, nothing was left in the namespace `vms`, no namespace, definition or cluster role of the importer, and the
EBS volume was not in the account. Then the three commands of [Clean up](#clean-up) below, and
`eksdemo uninstall storage-ebs-csi -c demo`.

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

* No live migration. The Linux machine has no persistent disk: it boots from a container disk and loses what it
  wrote when it stops. The Windows one keeps its disk on one EBS volume, in one Availability Zone.
* The Windows image is for evaluation, for 180 days, and its password is in a Secret of the cluster.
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
