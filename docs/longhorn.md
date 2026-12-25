# A volume that survives its node, with Longhorn

Show a Pod that loses its node and keeps its data: the instance is terminated, the Pod starts on another node, and
the file it was writing is there, with every line.

[Longhorn](https://longhorn.io/) is block storage that runs in the cluster. It keeps the data of a volume on the
disks of the nodes, with a copy on several of them, so a volume does not depend on one node or on one disk.

* `eksdemo install longhorn` installs Longhorn and, before it, the one thing it needs on the nodes: the iSCSI
  initiator, which Amazon Linux 2023 does not have. A DaemonSet installs and starts it on every node.
* `eksdemo install example-longhorn` creates, in the namespace `longhorn-demo`, a volume with three copies and a
  Pod, `writer`, that appends a line to a file on it every second, with the time and the node it runs on.

Everything below was run on 2026-12-24 on a real cluster (us-east-2, Kubernetes 1.37, three nodes of a managed
node group on Amazon Linux 2023, Longhorn 1.13.1). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

**This demo is for clusters with node groups.** On EKS Auto Mode the install stops and says why: the nodes of
Auto Mode take no packages, so the iSCSI initiator cannot be installed there.

## Run it

```
eksdemo create cluster demo
eksdemo install longhorn -c demo
eksdemo install example-longhorn -c demo
```

In the run the install returned in 42 seconds, and 50 seconds after the command the three nodes were ready for
volumes. The volume and its three copies, one on each node:

```
kubectl -n longhorn-system get volumes.longhorn.io,replicas.longhorn.io
kubectl -n longhorn-demo exec deploy/writer -- tail -3 /data/lines.txt
```

```
23:25:56 written on i-0736fdac01c108970.us-east-2.compute.internal
23:25:57 written on i-0736fdac01c108970.us-east-2.compute.internal
23:25:58 written on i-0736fdac01c108970.us-east-2.compute.internal
```

Now terminate the instance the Pod runs on:

```
NODE=$(kubectl -n longhorn-demo get pod -l app=writer -o jsonpath='{.items[0].spec.nodeName}')
aws ec2 terminate-instances --instance-ids $(kubectl get node $NODE -o jsonpath='{.spec.providerID}' | awk -F/ '{print $NF}')
kubectl -n longhorn-demo get pods -o wide -w
```

What the runs measured, counted from the termination:

| When | What |
|---|---|
| About 1 minute | A new Pod is on another node, in `ContainerCreating`: it waits for the volume |
| 6 minutes and 39 seconds | The Pod is running on the other node |
| 16 minutes and 51 seconds | The node group has replaced the node, Longhorn has made the third copy there, and the volume is `healthy` again |

Read the file from the new Pod:

```
kubectl -n longhorn-demo exec deploy/writer -- sh -c "awk '{print \$NF}' /data/lines.txt | uniq -c"
```

```
     43 i-0736fdac01c108970.us-east-2.compute.internal
     32 i-0a6464becdc849d61.us-east-2.compute.internal
```

The 43 lines written on the node that no longer exists are there, followed by the ones of the new node. The last
line of the first node is from 23:25:58 and the first of the second from 23:32:26: the application was away for
six and a half minutes, and it lost nothing it had written.

The UI of Longhorn shows the volume, its copies and the node that went away:

```
kubectl -n longhorn-system port-forward service/longhorn-frontend 8080:80
```

and <http://localhost:8080>.

## What to point out during the demo

* **The data is on more than one node.** `kubectl -n longhorn-system get replicas.longhorn.io` shows three copies
  on three nodes. Losing a node is losing one of them.
* **Nobody moved anything.** The Pod was recreated by its Deployment, and the volume was attached on the new node
  by Longhorn. No command was run between the termination and the file being read again.
* **Surviving is not the same as not noticing.** The data survived, and the application was away for more than six
  minutes. For an application that cannot be away, the answer is several replicas of the application, each with
  its own data, and not a faster volume.
* **The volume heals.** With two copies it is `degraded` and keeps working. When a node is there for the third
  copy, Longhorn makes it.

## Clean up

```
eksdemo uninstall example-longhorn -c demo
kubectl -n longhorn-demo delete pvc --all
eksdemo uninstall longhorn -c demo
```

In the run, done right after a node was terminated, the uninstall of Longhorn returned in 87 seconds, and 107
seconds after the first command the two namespaces had nothing left. No custom resource definition of Longhorn
stays.

## Good to know

* **The uninstall deletes every Longhorn volume.** Longhorn refuses to be uninstalled unless a setting allows it.
  `eksdemo` sets it at install time, because a demo cluster is made to be taken down. Do not copy that to a
  cluster with data you want.
* The StorageClass `longhorn` is not the default one of the cluster. A volume asks for it by name, as the example
  does with `storageClassName: longhorn`.
* `--replicas` sets the number of copies of each volume. With three, the cluster needs three nodes.
* The copies are on the root disk of the nodes, 80 GiB by default. `--volume-size` of `eksdemo create cluster`
  and of `eksdemo create nodegroup` sets its size.
* A terminated instance leaves its Longhorn node object behind, and Longhorn does not let it be deleted while it
  may still be given copies. The uninstall job of the chart waits on it for 15 minutes and fails. `eksdemo
  uninstall longhorn` removes those objects first. This was found by this demo: the first uninstall of the run
  failed after 916 seconds.
* For data that must outlive the cluster, use [Amazon EBS](https://docs.aws.amazon.com/eks/latest/userguide/ebs-csi.html)
  or [Amazon EFS](https://docs.aws.amazon.com/eks/latest/userguide/efs-csi.html) volumes, with backups in
  [AWS Backup](https://docs.aws.amazon.com/aws-backup/latest/devguide/whatisbackup.html). See also
  [Backup and restore](backup-restore.md).
