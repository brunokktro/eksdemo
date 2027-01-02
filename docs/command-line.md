# The command line: the cluster of a command, colors, and what a command waits for

Three things that every command has. The outputs on this page are from runs on 2027-01-02 in us-east-2, with
two clusters in the Region: `blue`, with a managed node group, and `green`, with EKS Auto Mode.

## The cluster of a command

A command that works on a cluster takes its name with `-c`. Without it, `eksdemo` chooses the cluster, and says
which one, on the standard error:

1. The Region has one cluster: that one.
2. It has more than one, and the command is a `delete` or an `uninstall`: no cluster is chosen. The command
   stops and lists the clusters. Nothing is ever removed from a cluster that was not named.
3. It has more than one: the cluster of the current context of the kubeconfig, as `kubectl` and Helm do, when
   it is one of them.

```
» eksdemo get node
Using cluster "blue", the current context of the kubeconfig (us-east-2 has 2 clusters)
+------------+-----------------------+---------------------+-----------+------------+-----------+
|    Age     |         Name          |     Instance Id     |   Type    |    Zone    | Nodegroup |
+------------+-----------------------+---------------------+-----------+------------+-----------+
| 24 minutes | i-02002412f27bccc3e.* | i-02002412f27bccc3e | m5.xlarge | us-east-2c | main      |
| 24 minutes | i-04d6ad67e6a5f873a.* | i-04d6ad67e6a5f873a | m5.xlarge | us-east-2a | main      |
| 24 minutes | i-0bec4776df14cd108.* | i-0bec4776df14cd108 | m5.xlarge | us-east-2b | main      |
+------------+-----------------------+---------------------+-----------+------------+-----------+
* Names end with "us-east-2.compute.internal"
```

The line is on the standard error, so what a command prints for another program is as it is with `-c`:
`eksdemo get node -o json` without `-c` gave the same nodes as with it.

`eksdemo use-context <cluster>` changes the current context, and with it the cluster of the commands that follow.
With a context that is of neither cluster, and with a removal, the command stops:

```
» eksdemo get node
Error: 2 clusters in us-east-2 (blue, green), and the current context of the kubeconfig is none of them: say which one with -c <cluster>, or choose one with: eksdemo use-context <cluster>

» eksdemo uninstall example-game-2048
Error: 2 clusters in us-east-2 (blue, green): say which one with -c <cluster>. Without -c, a delete or an uninstall goes ahead only when the Region has one cluster

» eksdemo get node --region us-west-1
Error: no cluster in us-west-1 to use without -c. Create one with: eksdemo create cluster <name>. For a cluster of another Region: --region <region>
```

As with `-c`, the cluster has to be in the kubeconfig: `eksdemo use-cluster <cluster>` adds it.

Two things stay as they were. A command whose `-c` was already optional does not choose a cluster: `eksdemo get
subnet` lists the subnets of the Region, and `eksdemo get subnet -c blue` the ones of the cluster. And a cluster
that is being created or deleted is still a cluster of the Region: while it is there, the Region has more than
one.

## Colors in a dry run

`--dry-run` prints what a command would create: the configuration for `eksctl`, the CloudFormation template,
the values of the chart, the manifests. On a terminal the YAML has colors: the keys, the numbers and the
booleans, and the comments.

![The dry run of cert-manager on a terminal: the keys of the YAML in cyan, true in yellow, the line of three dashes dimmed, and the table of the chart with no color](images/eksdemo-dry-run-colors.png)

Only on a terminal. In a pipe or a file the output has no color code, so `eksdemo ... --dry-run > cluster.yaml`
and `... | kubectl apply -f -` get the text as before: the text of five dry runs on a terminal, with the codes
taken out, was the text of the same dry runs in a pipe. To have no color on a terminal either:

| | |
|---|---|
| `--no-color` | for one command |
| `NO_COLOR=1` | for every command, as [no-color.org](https://no-color.org) has it |
| `TERM=dumb` | a terminal that has no colors |

The colors carry no meaning of their own. A key is still the word before the colon and a comment still starts
with `#`, so the output reads the same for someone who does not tell the colors apart.

## An install right after an uninstall

`eksdemo uninstall` returns when the objects of the application are asked to be deleted. An Ingress or a
Service with a load balancer stays a little longer, until the load balancer is gone, and so does a namespace
that has one.

An install in those seconds used to go wrong with no error. Helm found the Ingress of the uninstall, with the
name and the labels of the release, took it for its own and reported the install as complete. Then the Ingress
finished going, and the application was there with no Ingress. It was seen in a run: an uninstall of the game
and, 40 seconds later, an install of it with another flag.

An install now waits for what an uninstall is still deleting:

```
» eksdemo uninstall example-game-2048 -c blue
» eksdemo install example-game-2048 -c blue -I game.example.com --internal
Waiting for what an uninstall is still deleting (Ingress ingress-2048)...done
Helm installing...
```

In the run the install took 27 seconds with the wait, and its Ingress was there after it. The wait gives up
after five minutes, with the object that is still going and the command that shows what holds it.

## The /28 blocks of a subnet

With [prefix delegation](https://docs.aws.amazon.com/eks/latest/userguide/cni-increase-ip-addresses.html), the
Amazon VPC CNI gives a node its Pod addresses in blocks of 16, a `/28` at a time. A block has to be free from
end to end. A subnet whose addresses were given out one by one can have thousands of free addresses and no
free block, and then a node gets no more addresses: the error is `InsufficientCidrBlocks`.

`eksdemo get subnet --show-prefix-count` counts the blocks of each subnet: the ones with no address in use, and
the ones that network interfaces have as prefixes.

```
» eksdemo get subnet -c blue --show-prefix-count
+--------------------------+------------+------------------+------+----------+--------------+-----------+
|            Id            |    Zone    |    IPv4 CIDR     | Free | Free /28 | Assigned /28 | IPv6 CIDR |
+--------------------------+------------+------------------+------+----------+--------------+-----------+
| subnet-0aca2a73e8e616b3d | us-east-2b | 192.168.32.0/19  | 8187 |      510 |            0 | -         |
| subnet-08463bf48a43ae907 | us-east-2c | 192.168.64.0/19  | 8187 |      510 |            0 | -         |
| subnet-09d92e7b917254f0d | us-east-2b | 192.168.128.0/19 | 8153 |      506 |            2 | -         |
| subnet-0551c105d6f616922 | us-east-2a | 192.168.96.0/19  | 8154 |      507 |            2 | -         |
| subnet-0f4413911dfc3ba15 | us-east-2c | 192.168.160.0/19 | 8153 |      506 |            2 | -         |
| subnet-0c3e2fd458240c08a | us-east-2a | 192.168.0.0/19   | 8187 |      510 |            0 | -         |
+--------------------------+------------+------------------+------+----------+--------------+-----------+
```

The cluster of the run was created with `--prefix-assignment`, and the six prefixes of the table are the six
that Amazon EC2 lists on the network interfaces of the VPC, subnet by subnet. A `/19` has 512 blocks. Two always have an
address that AWS keeps, the first four addresses and the last one of the subnet, so an empty one has 510.

The count was checked against what Amazon EC2 does, on a `/26` made for the test, which has four blocks:

| The subnet | Free addresses | Free /28 | What EC2 answered to a request for a prefix |
|---|---|---|---|
| Empty | 59 | 2 | |
| One address in each of the two free blocks | 57 | 0 | `InsufficientCidrBlocks`, to `AssignPrivateIpAddresses` with a prefix, which is the call of the VPC CNI. `There aren't sufficient free Ipv4 addresses or prefixes`, to a new network interface with a prefix |
| One of the two addresses released | 58 | 1 | The prefix `192.168.192.32/28`, the block that was free |
| With that prefix assigned | 41 | 0, and 1 assigned | Refused again |

57 free addresses and no room for a prefix is the case the count is for.

`-o json` and `-o yaml` have the two numbers next to each subnet, as `FreePrefixes` and `AssignedPrefixes`.
Without the flag the output is as before. Subnet CIDR reservations are not read: a block that is reserved and
has no address in use is counted as free.
