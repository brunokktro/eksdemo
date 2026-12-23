# Windows containers on Amazon EKS

Run a Windows workload next to Linux workloads on the same cluster: a Linux node group for the system
components, a Windows node group, and an IIS sample app that only schedules on Windows nodes.

## What you need to know first

* A cluster always needs Linux nodes. CoreDNS and the other system pods do not run on Windows, so
  `eksdemo create cluster` refuses a Windows `--os` and tells you to add the Windows nodes afterwards.
* Windows pods get their IP address from the VPC CNI, which needs Windows IP address management turned on.
  `eksdemo create nodegroup` sets `enableWindowsIpam` in the `vpc-cni` add-on configuration before it creates a
  Windows node group. Without it, Windows pods stay in `ContainerCreating` with `FailedCreatePodSandBox`.
* The container image must match the Windows Server version of the node. `example-windows-iis` selects nodes by
  OS and Windows build and uses the matching image tag.
* Windows node groups need an x86_64 instance type. Graviton instance types are rejected.
* A Windows node group gets the taint `os=windows:NoSchedule`, so that a Linux Pod that does not select Linux
  nodes is not scheduled there, where it would stay in `ContainerCreating`. `example-windows-iis` and
  `example-dotnet --os windows` tolerate the taint. A Windows application of your own needs the same toleration:

```
tolerations:
- key: os
  value: windows
  effect: NoSchedule
```

  `--no-taints` creates the node group without it.

* The Windows nodes also get the label `node.kubernetes.io/exclude-from-external-load-balancers=true`, so that a
  load balancer does not send requests through them: those requests time out. Use `--nlb` with the AWS Load
  Balancer Controller to expose an application on a cluster with Windows nodes.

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

Browse to `http://localhost:8080` to see the IIS welcome page. The Service is `ClusterIP`, so nothing is exposed
outside the cluster.

## Clean up

```
eksdemo uninstall example-windows-iis -c windows-demo
eksdemo delete cluster windows-demo
```

## References

* [Deploy Windows nodes on EKS clusters](https://docs.aws.amazon.com/eks/latest/userguide/windows-support.html)
* [eksctl: Windows worker nodes](https://docs.aws.amazon.com/eks/latest/eksctl/windows-worker-nodes.html)
