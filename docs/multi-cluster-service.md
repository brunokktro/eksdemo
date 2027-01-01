# A Service across two clusters with AWS Cloud Map

Show a Service of one cluster that answers in another one. Two EKS clusters export the same Service, a client
in each asks one name, and the answers come from both clusters. When one cluster loses every Pod of the Service,
the clients keep being answered by the other one.

It is the [Multi-Cluster Services API](https://github.com/kubernetes/enhancements/tree/master/keps/sig-multicluster/1645-multi-cluster-services-api)
of Kubernetes, with the [AWS Cloud Map MCS Controller](https://github.com/aws/aws-cloud-map-mcs-controller-for-k8s)
as its implementation. A `ServiceExport` in a cluster says "this Service is for the whole cluster set". The
controller registers its endpoints in [AWS Cloud Map](https://docs.aws.amazon.com/cloud-map/latest/dg/what-is-cloud-map.html),
and the controller of every other cluster of the set creates a `ServiceImport` from what it finds there. The
Service then has one more name, `<service>.<namespace>.svc.clusterset.local`, that resolves in every cluster.

Three things are needed, and `eksdemo` has one command for each:

| Command | What it does |
|---|---|
| `eksdemo create vpc-peering <other cluster> -c <cluster>` | Peers the VPCs of two clusters, with a route in every route table of both and the security group rules that let the Pods of one reach the Pods of the other. The controller shares addresses of Pods, so the networks have to reach each other |
| `eksdemo install cloud-map-mcs-controller -c <cluster>` | The controller, with an IAM role for nine calls of AWS Cloud Map and no other, a CoreDNS that answers for `clusterset.local`, and one server block in the Corefile of the cluster that sends that zone to it |
| `eksdemo install example-multi-cluster-service -c <cluster>` | `hello`, a Service with two Pods that answer with the name of their cluster, its `ServiceExport`, and `client`, a Pod that calls `hello.mcs-demo.svc.clusterset.local` once a second and prints which cluster answered |

Everything below was run on 2027-01-01 on two real clusters with managed node groups (us-east-2, Kubernetes
1.37, controller v0.4.0). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Two clusters whose networks reach each other

The VPCs of two clusters that are peered cannot have the same address range, and `eksdemo create cluster` gives
every cluster the same one. So the second cluster gets another with `--vpc-cidr`:

```
eksdemo create cluster blue
eksdemo create cluster green --vpc-cidr 10.80.0.0/16
eksdemo create vpc-peering green -c blue
eksdemo get vpc-peering -c blue
```

```
+--------+-----------------------+---------+--------------------------------+--------------+--------------------------------+
| Status |          Id           | Cluster |              VPC               | Peer Cluster |            Peer VPC            |
+--------+-----------------------+---------+--------------------------------+--------------+--------------------------------+
| active | pcx-05b31e8c8b1907649 | blue    | vpc-0ef22e1a832a99a92          | green        | vpc-0c94912938ecff1ef          |
|        |                       |         | 192.168.0.0/16                 |              | 10.80.0.0/16                   |
+--------+-----------------------+---------+--------------------------------+--------------+--------------------------------+
```

The peering is one CloudFormation stack, created in 23 seconds in the run. The command refuses two clusters
with the same range, and says which flag gives the second one another.

## The first cluster

```
eksdemo install cloud-map-mcs-controller -c blue
eksdemo install example-multi-cluster-service -c blue
kubectl -n mcs-demo logs deploy/client --tail=5
```

```
Creating dependency: cloud-map-mcs-controller-irsa
Using chart version "n/a", installed "cloud-map-mcs-controller" version "n/a" in namespace "cloud-map-mcs-system"
Using chart version "n/a", installed "cloud-map-mcs-clusterset" version "n/a" in namespace "cloud-map-mcs-system"
Adding clusterset.local to the Corefile of the coredns add-on, forwarded to 172.20.210.32...
```

The install of the controller took from 110 to 131 seconds in three runs. The last line is the update of the
`coredns` add-on, which was active again 12 seconds after it.

With one cluster the demo already works, with one cluster answering. The first lines of the client are
`failed`, until the controller has imported the Service and the name resolves: in the run the first answer came
41 seconds after the client started.

```
13:52:17 failed
13:52:18 failed
13:52:19 blue
13:52:20 blue
```

What the export created is three objects in the cluster and one service in AWS Cloud Map:

```
kubectl -n mcs-demo get serviceexport,serviceimport,service
aws servicediscovery discover-instances --namespace-name mcs-demo --service-name hello \
  --query "Instances[].Attributes.[CLUSTER_ID,AWS_INSTANCE_IPV4]" --output text
```

The `ServiceImport` has an address for each cluster that exports the Service, and each address is a Service
that the controller keeps, `imported-<id>`, with the Pods of that cluster as its endpoints. In AWS Cloud Map
each Pod is an instance, with the name of its cluster and of its cluster set.

## The second cluster

```
eksdemo install cloud-map-mcs-controller -c green
eksdemo install example-multi-cluster-service -c green
kubectl -n mcs-demo logs deploy/client -f
```

Switch between the two clusters with `eksdemo use-context blue` and `eksdemo use-context green`. In both, the
client now prints both names:

```
13:53:39 green
13:53:40 green
13:53:41 green
13:53:42 blue
13:53:43 green
13:53:44 green
```

In the run the second cluster was in the answers of the first 19 seconds after the install of the example on
it. Over one minute, in four measurements, a client had from 19 to 26 answers of one cluster and from 34 to 41
of the other. The name has two addresses, one for each cluster, and the CoreDNS of the cluster set gives them in
another order at each answer. An answer is kept for ten seconds, so a client stays with one cluster for a few
calls in a row.

## One cluster loses the Service

```
kubectl -n mcs-demo scale deployment hello --replicas 0
```

Run it in one cluster and watch the client of both. In the run, 2 calls failed in each client in the first 11
seconds. By then AWS Cloud Map had only the endpoints of the other cluster, and from second 28 on every answer
was of the other cluster, in both clients.

Scale it back to 2 and the cluster answers again: its name was in the answers of the other cluster 11 seconds
later, and in the ones of its own client 27 seconds later.

## What to point out during the demo

* **The application did not change.** `hello` is a Deployment and a Service like any other. What makes it a
  Service of two clusters is one more object with no field to fill in, the `ServiceExport`.
* **The client asks one name.** It does not know how many clusters there are. Blue-green between clusters, a
  migration to a new cluster and a second cluster for availability are all that same name with other endpoints.
* **AWS Cloud Map is the registry, not the path.** A request goes from a Pod straight to a Pod of the other
  cluster, over the peering. That is why the networks have to reach each other, and why there is no load
  balancer in the demo.
* **It is a standard API.** `ServiceExport` and `ServiceImport` are of the Kubernetes project. The controller
  is one implementation, and the objects would be the same with another.

## Clean up

The order matters: the example first, then the controller.

```
eksdemo uninstall example-multi-cluster-service -c green
eksdemo uninstall cloud-map-mcs-controller -c green --delete-dependencies
eksdemo uninstall example-multi-cluster-service -c blue
eksdemo uninstall cloud-map-mcs-controller -c blue --delete-dependencies
eksdemo delete vpc-peering green -c blue
```

The controller is what takes the endpoints of a cluster out of AWS Cloud Map when the `ServiceExport` goes, so
the uninstall of the controller refuses while the cluster still exports a Service:

```
Error: the cluster still exports mcs-demo/hello. Delete the ServiceExport first, or uninstall the application that has it: the controller is what takes its endpoints out of AWS Cloud Map
```

The uninstall of the example waits until the endpoints of its cluster are out of AWS Cloud Map. The service
and the namespace there, which the controller creates and never deletes, go with the last cluster:

```
AWS Cloud Map keeps the service "hello" of the namespace "mcs-demo": it has the endpoints of cluster "blue"
```

```
Deleting the AWS Cloud Map service "hello" of the namespace "mcs-demo", which has no endpoint left
Deleting the AWS Cloud Map namespace "mcs-demo", which has no service left
```

The uninstall of the controller takes its block out of the Corefile, and the add-on has the configuration it
had before. In the run nothing was left in either cluster or in the account: no object, no definition of the
API, no role, no service and no namespace in AWS Cloud Map, and a Pod still resolved `kubernetes.default`.

`eksdemo delete cluster` of either cluster also deletes the peering. It does not touch AWS Cloud Map: uninstall
the example before a cluster is deleted, or the endpoints of that cluster stay registered.

## What it costs

AWS Cloud Map bills for each registered instance and for the calls that discover them. The demo has four
instances, and each controller asks every few seconds. See
[AWS Cloud Map pricing](https://aws.amazon.com/cloud-map/pricing/). A VPC peering has no hourly price, and the
traffic through it is billed as traffic between zones when it crosses one. The second cluster is what costs.

## Good to know

* **The controller is alpha.** Its project says so, and its release v0.4.0 of December 2026 came four years
  after the one before. It is here to show the Multi-Cluster Services API on EKS, which is what stays when the
  implementation changes.
* **Clusters with node groups.** On EKS Auto Mode CoreDNS is part of the nodes and has no Corefile to add a
  zone to, so the install stops there and says so.
* **amd64 nodes.** The image of the controller is built for amd64 only. The install gives it a node selector
  for that, so on a cluster with arm64 nodes only, its Pod stays `Pending`.
* **The CoreDNS of the cluster stays as EKS manages it.** The project of the controller replaces the CoreDNS of
  the cluster with a build that has the multicluster plugin, which on EKS is the Deployment of the `coredns`
  add-on. The install leaves it alone. A second CoreDNS, the build of the project, which is CoreDNS 1.8.6,
  runs in `cloud-map-mcs-system` and answers for `clusterset.local` and nothing else, and the add-on gets one
  server block, through its configuration values, that forwards that zone. An add-on that had a Corefile of its
  own keeps it, with the block in front, and gets it back to the byte on the uninstall.
* **One cluster set for the account and Region.** `--clusterset` names it, `eksdemo` by default. Clusters with
  the same name share what they export. A cluster set is not a boundary of permissions: every cluster of the
  account can read AWS Cloud Map.
* **The namespace is the key.** A Service is the same Service in two clusters when it has the same name in the
  same namespace. `-n` on the install of the example changes the namespace, in both clusters or in neither.
* **A cluster that joins shows in the other one.** When the second cluster exported the Service, its address
  was in the answers of the DNS a moment before its endpoints were: the client of the first cluster had 10
  calls that failed in the 20 seconds after it, and none after that.
* **One cluster at a time for a new namespace.** Two clusters that export a Service of a namespace that is new
  to AWS Cloud Map in the same seconds both try to create it there. In a run where the two installs were 20
  seconds apart, the controller of the second cluster got `DuplicateRequest` and registered its endpoints 2
  minutes and 13 seconds later, by itself. Until then that cluster was served by the other one.
* **The role of the controller.** It may list and create namespaces and services of AWS Cloud Map, register and
  deregister instances, and discover them: the nine calls that the controller makes. It may not delete a
  service or a namespace, which is why the uninstall of the example does that, with the credentials of the
  person who runs it.
* **More than two clusters.** Every pair whose Pods call each other needs a peering, or the clusters share a
  network some other way, such as a transit gateway. The controller and the example are the same.
