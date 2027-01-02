# A zone goes down: AWS Fault Injection Service and Chaos Mesh

Show what the users of two applications see when an Availability Zone of the cluster goes off the network, or
when half of its nodes are terminated at the same moment. One application is spread over the zones. The other
has every Pod in the zone that goes down.

[AWS Fault Injection Service](https://docs.aws.amazon.com/fis/latest/userguide/what-is.html) (FIS) runs a fault
on the AWS resources themselves: the subnets, the instances. Nothing is installed in the cluster for it.
[Chaos Mesh](https://chaos-mesh.org/) runs a fault on the Pods, from inside the cluster. The demo has both, on
the same applications and with the same count of what the users see, so the difference between them shows.

`eksdemo install example-zone-outage` creates:

* in the namespace `zone-outage`:
    * `web-spread`, six Pods with a rule that spreads them over the zones;
    * `web-onezone`, three Pods with a preference for the zone that goes down, so all of them are there;
    * a probe in each zone, `probe-<zone>`. It calls both applications once a second and writes, every ten
      seconds, how many calls were answered and how many were not;
* a CloudFormation stack with two experiment templates of FIS and the IAM role that FIS acts with:
    * `zone-outage` takes the subnets of one zone off the network, for ten minutes;
    * `half-the-nodes` terminates half of the EC2 instances that are nodes of the cluster.

`eksdemo create fis-experiment <name>` starts one of them, `eksdemo get fis-experiment` shows its state and
`eksdemo delete fis-experiment <id>` stops it.

Everything below was run on 2026-12-31 on real clusters (us-east-2, Kubernetes 1.37), one with managed node
groups and one with EKS Auto Mode. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install example-zone-outage -c demo
kubectl -n zone-outage get pods -o wide
```

```
Zone that goes down: us-east-2b (subnets: 2, nodes: 1)
Not us-east-2a: it has the NAT gateway that the other zones go out through, and with it down every node of the cluster loses the internet. To see that case, install with --zone us-east-2a
Creating CloudFormation stack "eksdemo-demo-zone-outage-experiments" (can take 1+ min)...........done
```

In the run the command took 42 seconds on the node group cluster and 74 on EKS Auto Mode, which had no node in
two of its zones and got one for each probe. Every Pod was ready 51 and 93 seconds after the command. Read the
probes, one line for each zone:

```
kubectl -n zone-outage logs -l app=probe --tail=1
```

```
06:08:46 probe in us-east-2a: web-spread answered=10 failed=0 | web-onezone answered=10 failed=0
06:08:47 probe in us-east-2b: web-spread answered=10 failed=0 | web-onezone answered=10 failed=0
06:08:45 probe in us-east-2c: web-spread answered=10 failed=0 | web-onezone answered=10 failed=0
```

## Take the zone down

```
eksdemo create fis-experiment zone-outage -c demo
eksdemo get fis-experiment -c demo
```

```
Started the experiment EXPMjp5gPwHcEXusPY: Zone us-east-2b of cluster demo is off the network: nothing goes into its subnets or out of them
See its state with: eksdemo get fis-experiment -c demo
It ends by itself. To end it before that: eksdemo delete fis-experiment EXPMjp5gPwHcEXusPY -c demo
+-----------+------------+--------------------+-------------+
|    Age    |   State    |         Id         | Experiment  |
+-----------+------------+--------------------+-------------+
| 4 seconds | initiating | EXPMjp5gPwHcEXusPY | zone-outage |
+-----------+------------+--------------------+-------------+
```

Watch the nodes and the two applications while the probes count:

```
kubectl get nodes -L topology.kubernetes.io/zone
kubectl -n zone-outage get deploy,pods -o wide
kubectl -n zone-outage logs -l app=probe --tail=1
```

What happened in the two runs, in seconds after the command, on the node group cluster and on EKS Auto Mode:

| Node groups | Auto Mode | What |
|---|---|---|
| 28 s | 21 s | The zone is off the network. The first calls fail |
| 57 s | 58 s | Kubernetes marks the node of the zone `NotReady` and takes its Pods out of the two Services. `web-spread` has 4 of 6 Pods and answers every call from here on. `web-onezone` has none |
| 363 s | 364 s | Kubernetes gives up on the Pods of the node, five minutes after it went `NotReady`, and starts three new ones for `web-onezone` in the other zones. It answers again a few seconds later |
| 633 s | 638 s | The experiment has ended, 613 seconds after FIS started it. The network of the zone is back, every node is `Ready` and `web-spread` has its 6 Pods |

On EKS Auto Mode there is one more thing to see: when the Pods are given up, Auto Mode asks for a new node in
the same zone, which cannot join until the zone is back.

And what the users saw, counted by the probes of the two zones that stayed up, over the ten minutes of the
outage and the three after it:

| Application | Node groups | Auto Mode | When |
|---|---|---|---|
| `web-spread` | 4 of 1330 calls failed, 0.3% | 10 of 1324, 0.8% | All of them in the first 67 seconds, until the Pods of the zone left the Service |
| `web-onezone` | 293 of 1330, 22.0% | 314 of 1324, 23.7% | Every call from the start of the outage to 365 and 368 seconds: about six minutes with no answer |

The same fault, at the same moment, on the same cluster. What made the difference is five lines of the
Deployment, `topologySpreadConstraints`.

## Stop it before the end

An experiment ends by itself. To end it before that:

```
eksdemo delete fis-experiment EXPMjp5gPwHcEXusPY -c demo
```

In the run the experiment was stopped 166 seconds in. FIS had the network of the zone back 19 seconds later,
and at that moment every node was `Ready` and both applications had all their Pods.

## Terminate half of the nodes

```
eksdemo create fis-experiment half-the-nodes -c demo
kubectl get nodes -w
```

FIS terminates the instances at the same moment and the experiment is over in seconds. What comes after is the
cluster putting itself back together.

In the run the node group cluster had three nodes, and half of three is one for FIS, which rounds down. The
instance was gone and the experiment was `completed` 24 seconds after the command. The node group had a new
node in the cluster 73 seconds after it, and all three were `Ready` at 89 seconds. The probes counted 1 call
of 823 that failed for `web-spread`, and none for `web-onezone`, whose node was not the one that went. With
more nodes, or a larger `--percent`, more of them go.

This experiment is for clusters with node groups. On EKS Auto Mode the install does not create it, and says so.
The instances of Auto Mode are managed by EKS, and Amazon EC2 lets nobody else terminate them. Three runs showed
it. The experiment as it is, which finds the nodes by their tag, ended in 22 seconds with `Target resolution
returned empty set` and no node touched: the instances carry the tag and are hidden from a search. The same
experiment with the ARN of an instance as its target failed with `Not enough privileges to perform the required
action`. And `aws ec2 terminate-instances` with the administrator role of the account was refused `with an
explicit deny in a resource-based policy`.

### Half of the nodes on EKS Auto Mode

What an account can do on Auto Mode is delete the NodeClaim of a node, which is how Auto Mode itself takes a
node away. To lose half of the nodes of the `general-purpose` pool at the same moment:

```
kubectl get nodeclaims -l karpenter.sh/nodepool=general-purpose
kubectl delete nodeclaim <name> <name> --wait=false
kubectl get nodes,nodeclaims -w
```

In the run the pool had three nodes, one in each zone, and two NodeClaims were deleted together. Two seconds
later `web-spread` had 2 of its 6 Pods ready. Auto Mode asked for new nodes at once: 24 seconds after the delete
there were six nodes, three new ones next to the three of before, and `web-spread` had 6 of 6 ready again. At 58
seconds the two nodes that were deleted were gone and the cluster had four: the three of the `general-purpose`
pool and one that Auto Mode added to its `system` pool. The probes counted 2 calls of 865 that failed, for each
of the two applications, both between second 36 and second 37.

It is not the same fault as the experiment. A terminated instance is gone without a word. A NodeClaim that is
deleted has its node cordoned and drained first, so its Pods get their termination signal. What the two have in
common is what the demo is about: the application loses most of its Pods at once and has to be served by the
ones that are left.

## The same zone, with Chaos Mesh

Chaos Mesh has no hold on the subnets. It can cut the Pods of a zone from everything else, which is the same
fault as seen by one application. Install it and add `--chaos-mesh` to the example:

```
eksdemo install chaos-mesh -c demo
eksdemo uninstall example-zone-outage -c demo
eksdemo install example-zone-outage -c demo --chaos-mesh
kubectl -n zone-outage get networkchaos
```

An application is installed once, so the example goes and comes back with the flag. The uninstall keeps the
experiments, and with them the zone. The install creates the fault paused. It starts when the pause is taken
away, and ends when it is put back:

```
kubectl -n zone-outage annotate networkchaos zone-partition experiment.chaos-mesh.org/pause-
kubectl -n zone-outage logs -l app=probe --tail=1
kubectl -n zone-outage annotate networkchaos zone-partition experiment.chaos-mesh.org/pause=true
```

In the run on the node group cluster the fault was held for 180 seconds. Eleven seconds after the pause was
taken away, `web-spread` had 4 of its 6 Pods ready and `web-onezone` none. No node went `NotReady`, and no Pod
was moved. Eleven seconds after the pause was put back, every Pod was ready again.

| Application | Calls that failed, probes of the zones that stayed up | When |
|---|---|---|
| `web-spread` | 2 of 413, 0.5% | Both 9 seconds in |
| `web-onezone` | 179 of 413, 43.3% | Every call from 7 to 196 seconds: for as long as the fault lasted |

On EKS Auto Mode it was the same run: 2 of 405 calls failed for `web-spread` and 174 of 405 for `web-onezone`,
from 9 to 186 seconds, and every Pod was ready 7 seconds after the pause was put back.

This is the difference between the two tools. With FIS the node of the zone is gone for Kubernetes, which
moves its Pods after five minutes. With Chaos Mesh the node is fine and the Pods are running, only not ready,
so Kubernetes has nothing to move, and `web-onezone` is down for as long as the fault lasts.

## The same outage with a regional NAT gateway

A [regional NAT gateway](https://repost.aws/articles/ARTxK2GTAdQZm5zpghxfwE9A/aws-regional-vs-zonal-nat-gateways-when-to-use-each)
is one gateway for the VPC, with an address in every zone that uses it. No zone is the one that the others go out
through. A cluster is created with it by one flag, and has no zonal gateway at all: see
[A regional NAT gateway](create-cluster.md#a-regional-nat-gateway).

```
eksdemo create cluster demo --regional-nat
eksdemo install example-zone-outage -c demo --duration 4m
eksdemo create fis-experiment zone-outage -c demo
```

The install reads the routes, so on this cluster it has no note about a zone that the others go out through,
and any zone can be the one that goes down. Four minutes of one zone, with each gateway:

| | One NAT gateway, in the zone that goes down | Regional NAT gateway, routes changed by hand | Cluster created with `--regional-nat` |
|---|---|---|---|
| The run | 2027-01-01, EKS Auto Mode | 2027-01-01, the same cluster | 2027-01-02, node group of 3 nodes |
| Nodes `NotReady` a minute in | 3 of 3 | 1 of 3, the one of the zone | 1 of 3, the one of the zone |
| Pods of `web-spread` ready a minute in | 0 of 6 | 4 of 6 | 4 of 6 |
| Calls to `web-spread` that failed, from the two zones that stayed up, in each of the four minutes | 10 of 68, 13 of 30, 8 of 33, 12 of 31 | 6 of 62, 1 of 52, 0 of 60, 0 of 55 | 8 of 70, 1 of 54, 0 of 55, 0 of 60 |
| The last call that failed | 262 seconds in, when the zone was back | 63 seconds in | 65 seconds in |

With one gateway the nodes of every zone lost their way to the API server, and the two zones that were up kept
losing calls for as long as the third was down. With the regional gateway the outage was of one zone, which is
what the applications are built for: `web-spread` lost 7 of 622 calls in the first run and 9 of 636 in the
second, all in the first 65 seconds.

One case was not run. Until a zone has its own address in the gateway it goes out through the address of
another zone, which can last up to 60 minutes after the first node of that zone. An outage of the zone that
lends the address, in that window, was not measured: in the run of 2027-01-02 the two zones that stayed up had
their own.

### On a cluster that exists

`eksctl`, which creates the VPC of the cluster, has no option for a regional gateway (0.234.0 has
`HighlyAvailable`, `Single` and `Disable`). On a cluster created without the flag it is four commands of the
AWS CLI. The run used AWS CLI 2.36.11.

```
VPC=$(aws eks describe-cluster --name demo --query cluster.resourcesVpcConfig.vpcId --output text)
ZONAL=$(aws ec2 describe-nat-gateways --filter Name=vpc-id,Values=$VPC Name=state,Values=available \
  --query "NatGateways[0].NatGatewayId" --output text)
REGIONAL=$(aws ec2 create-nat-gateway --vpc-id $VPC --availability-mode regional \
  --query NatGateway.NatGatewayId --output text)
aws ec2 describe-nat-gateways --nat-gateway-ids $REGIONAL \
  --query "NatGateways[0].[State,NatGatewayAddresses[].[AvailabilityZone,PublicIp,Status]]"
```

Repeat the last command until the state is `available`, then point the private route tables at it:

```
for table in $(aws ec2 describe-route-tables --filters Name=vpc-id,Values=$VPC \
    Name=route.nat-gateway-id,Values=$ZONAL --query "RouteTables[].RouteTableId" --output text); do
  aws ec2 replace-route --route-table-id $table --destination-cidr-block 0.0.0.0/0 --nat-gateway-id $REGIONAL
done
```

In the run, on the EKS Auto Mode cluster with a node in each of three zones, the gateway was `available` 137
seconds after the command, with an address in two of the zones. The third zone went out through the address of
another zone until it had its own, 969 seconds after the command: the article above says a new zone can take
up to an hour.
One request from that third zone failed 20 seconds after the routes changed, and none after that. The three
addresses are managed by the service and did not count for the quota of Elastic IP addresses: the Region had
six with a quota of five.

Install the example with the zone of the old gateway, so that the two outages are the same one. It is the
first two columns of the table above:

```
eksdemo install example-zone-outage -c demo --zone <zone of the zonal gateway> --duration 4m
eksdemo create fis-experiment zone-outage -c demo
```

To go back, before the cluster is deleted: a gateway created this way is not of a stack that `eksdemo delete
cluster` knows, and a VPC with a gateway in it cannot be deleted.

```
for table in $(aws ec2 describe-route-tables --filters Name=vpc-id,Values=$VPC \
    Name=route.nat-gateway-id,Values=$REGIONAL --query "RouteTables[].RouteTableId" --output text); do
  aws ec2 replace-route --route-table-id $table --destination-cidr-block 0.0.0.0/0 --nat-gateway-id $ZONAL
done
aws ec2 delete-nat-gateway --nat-gateway-id $REGIONAL
```

In the run the gateway was deleted 59 seconds after the command, its three addresses went with it, and every
zone went out through the address of the first gateway again.

A regional gateway is billed for each zone it is active in, at the hourly price of a NAT gateway, as the same
article has it, so three zones are three times the one gateway of the demo cluster. While both exist the zonal
one is billed too, which a cluster created with `--regional-nat` never has. See [Amazon VPC pricing](https://aws.amazon.com/vpc/pricing/).

## What to point out during the demo

* **Measure from the side of the user.** The probes do not know about zones or nodes. They count answers,
  which is what an availability target is about.
* **A rule about zones is the whole difference.** Both applications have more than one Pod. Only one of them
  says where the Pods go.
* **Five minutes is a default.** Kubernetes waits 300 seconds before it moves the Pods of a node it cannot
  reach, the `tolerationSeconds` that every Pod gets. That wait is most of the six minutes of `web-onezone`.
* **The cluster did not know what was coming.** The fault is on the subnets, outside Kubernetes. Nothing in the
  cluster was told, as in a real outage.
* **A fault has an end and a stop.** The experiment undoes itself after its time, and one command undoes it
  before that.

## Clean up

```
eksdemo uninstall example-zone-outage -c demo --delete-dependencies
```

`--delete-dependencies` deletes the stack with the experiment templates and the role. An experiment that is
running is stopped first, and the uninstall waits until FIS has put the network back.

In the run the uninstall was started 75 seconds into a zone outage. It stopped the experiment, the network
ACLs were as before when it returned, 12 seconds later, and the stack was gone 27 seconds after the command.
Nothing was left: no Pod, no stack, no experiment template, no role.

## What it costs

FIS is billed by the minute that an action runs: 0.10 USD per action-minute in us-east-2 on 2026-12-31. The
zone outage is one action for ten minutes, 1 USD for a run to the end. `half-the-nodes` is one action for less
than a minute. The templates and the role cost nothing while no experiment runs. See
[AWS FIS pricing](https://aws.amazon.com/fis/pricing/).

## Good to know

* **The zone of the NAT gateway.** `eksdemo create cluster` makes a VPC with one NAT gateway, as `eksctl` does,
  and the nodes of every zone go out to the internet through it. The install leaves that zone out and says so.
  With `--zone` set to it, the outage is of another kind. In a run of four minutes on the node group cluster,
  whose API server has a public endpoint only, all three nodes were `NotReady` 132 seconds in, and `web-spread`
  kept losing calls until the zone was back: 49 of 641, 7.6%. A VPC made for more than a demo has a NAT gateway
  in each zone, or a regional one, which `eksdemo create cluster --regional-nat` makes: see
  [the same outage with a regional NAT gateway](#the-same-outage-with-a-regional-nat-gateway).
* The install is two steps. The probes come first, each one tied to its zone, and the install waits until
  they run. On EKS Auto Mode that is what brings a node to every zone. The two applications come after: the
  scheduler only spreads over the zones that have a node at that moment, so on a cluster with no node in the
  zone that goes down, none of their Pods would be there, and the outage would show nothing. That happened in
  the first run on EKS Auto Mode.
* The demo needs nodes in two zones or more: one that goes down, and one that stays up for the probes to call
  from.
* `--zone` picks the zone, `--duration` how long the outage lasts (whole minutes, `10m` by default) and
  `--percent` the share of the nodes that `half-the-nodes` terminates. They are fixed when the experiments are
  created: to change them, uninstall with `--delete-dependencies` and install again.
* One experiment at a time on a cluster. `eksdemo create fis-experiment` refuses a second one while the first
  runs, and says how to stop it.
* The role that FIS acts with can change network ACLs, through the managed policy
  `AWSFaultInjectionSimulatorNetworkAccess`, and can terminate EC2 instances that carry the tag
  `kubernetes.io/cluster/<cluster>`, and no other. Only FIS can take the role, for experiments of this
  account and Region.
* `zone-outage` works by swapping the network ACL of the subnets of the zone for one that denies everything,
  and swapping it back. After each run the network ACLs of the VPC were the same as before it.
* The experiments have no stop condition. For anything that is not a demo, give an experiment a CloudWatch
  alarm that stops it, see
  [stop conditions](https://docs.aws.amazon.com/fis/latest/userguide/stop-conditions.html).
* The probe prints the time of its Pod, which is UTC.
* For a fault on one Pod at a time, see [Chaos engineering with Chaos Mesh](chaos-mesh.md).
