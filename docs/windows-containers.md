# Windows containers on Amazon EKS

Run a Windows workload next to Linux workloads on the same cluster: a Linux node group for the system
components, a Windows node group, and an IIS sample app that only schedules on Windows nodes.

## What you need to know first

* A cluster always needs Linux nodes. CoreDNS and the other system pods do not run on Windows, so
  `eksdemo create cluster` refuses a Windows `--os` and tells you to add the Windows nodes afterwards.
* `eksctl` enables Windows IP address management on the VPC CNI when the first Windows node group is created.
  There is nothing to install.
* The container image must match the Windows Server version of the node. `example-windows-iis` selects nodes by
  OS and Windows build and uses the matching image tag.
* Windows node groups need an x86_64 instance type. Graviton instance types are rejected.

## Steps

1. Create the cluster with its default Linux node group.

```
eksdemo create cluster windows-demo
```

2. Add a Windows node group. Use `--dry-run` first to see the generated `eksctl` config.

```
eksdemo create nodegroup windows -c windows-demo --os WindowsServer2022FullContainer -i m5.large --nodes 1
```

Supported values for `--os`: `WindowsServer2022FullContainer`, `WindowsServer2022CoreContainer`,
`WindowsServer2025FullContainer`, `WindowsServer2025CoreContainer`.

3. Check that the Windows node joined.

```
kubectl get nodes -L kubernetes.io/os,node.kubernetes.io/windows-build
```

4. Install the IIS sample. For Windows Server 2025 nodes add `--windows-version 2025`.

```
eksdemo install example-windows-iis -c windows-demo
```

The first pod start takes several minutes, because the Windows Server Core image is several gigabytes.

5. Open the site without exposing it to the internet.

```
kubectl -n windows-iis port-forward svc/windows-iis 8080:80
```

Browse to `http://localhost:8080` to see the IIS welcome page. To expose it through an Application Load Balancer
instead, install the AWS Load Balancer Controller and pass `--ingress-host`, as in the
[Game 2048 tutorial](install-game-2048.md).

## Clean up

```
eksdemo uninstall example-windows-iis -c windows-demo
eksdemo delete cluster windows-demo
```

## References

* [Deploy Windows nodes on EKS clusters](https://docs.aws.amazon.com/eks/latest/userguide/windows-support.html)
* [eksctl: Windows worker nodes](https://docs.aws.amazon.com/eks/latest/eksctl/windows-worker-nodes.html)
