# Amazon EKS Hybrid Nodes

Create a cluster that is ready to accept on-premises or edge machines as nodes. `eksdemo` builds the AWS side.
Joining a machine is done on that machine with `nodeadm`, and is outside what this tool automates.

## What the flags do

| Flag | Meaning |
|---|---|
| `--hybrid-node-cidrs` | CIDRs of the on-premises node network. Setting it turns Hybrid Nodes on |
| `--hybrid-pod-cidrs` | CIDRs of the on-premises pod network (optional) |
| `--hybrid-gateway` | Transit gateway (`tgw-...`) or virtual private gateway (`vgw-...`) that connects the VPC to the remote network |

The flags render the `remoteNetworkConfig` section of the `eksctl` config. With a gateway, `eksctl` creates the
security group rules, the routes in the private subnets and the gateway attachment inside the VPC. It also creates
the IAM role for the hybrid nodes (AWS Systems Manager is the default credential provider) and an access entry of
type `HYBRID_LINUX` for that role. Nothing outside the VPC is created: the VPN or Direct Connect between the
gateway and your network is yours to set up.

Rules that `eksdemo` checks before calling `eksctl`:

* Remote CIDRs must be IPv4 and must not overlap the VPC CIDR (`--vpc-cidr`, default `192.168.0.0/16`) or each other.
* Hybrid Nodes can only be configured when the cluster is created. An existing cluster cannot be converted.
* It cannot be combined with `--ipv6` or `--private`.

## Steps

1. Preview the cluster config.

```
eksdemo create cluster hybrid-demo \
  --hybrid-node-cidrs 10.80.0.0/16 --hybrid-pod-cidrs 10.85.0.0/16 \
  --hybrid-gateway tgw-0123456789abcdef0 --dry-run
```

2. Create the cluster by running the same command without `--dry-run`.

3. Get the IAM role that the hybrid nodes will assume.

```
aws cloudformation describe-stacks --stack-name eksctl-hybrid-demo-cluster \
  --query 'Stacks[].Outputs[?OutputKey==`RemoteNodesRoleARN`].[OutputValue]' --output text
```

4. On each machine, install `nodeadm`, create a Systems Manager hybrid activation for the role above and join the
   cluster. Follow [Connect hybrid nodes](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-join.html).

   `nodeadm init` checks that the role has an access entry on the cluster, and for that it lists the access
   entries. eksctl creates the role with `eks:DescribeCluster` only, so `eksdemo create cluster` adds the inline
   policy `eksdemo-list-access-entries` to it: `eks:ListAccessEntries`, on this cluster only. `eksdemo delete
   cluster` removes it before the role is deleted.

   A cluster created with eksdemo v0.25.1 or earlier has no such policy. There, `nodeadm init` stops at
   `cluster-access-validation` with `not authorized to perform: eks:ListAccessEntries`: join with
   `nodeadm init -c file://nodeConfig.yaml --skip cluster-access-validation`, the flag that the
   [user guide](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-creds.html) names for that case.

5. Install a CNI for the hybrid nodes. The Amazon VPC CNI does not run on them; Cilium and Calico are supported.
   See [Configure a CNI for hybrid nodes](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-cni.html).
   Until then the node is `NotReady`.

6. Check the nodes.

```
kubectl get nodes -L eks.amazonaws.com/compute-type
```

Hybrid nodes report the compute type `hybrid`.

In a run on Kubernetes 1.37, an Ubuntu 24.04 machine in a network of its own (10.80.0.0/16, reached from the VPC
of the cluster) joined with `nodeadm init` as is and registered as a node 102 seconds after it started. It was
`Ready` 50 seconds after Cilium 1.20.6 was installed for the nodes of compute type `hybrid`, with the Pod network
10.85.0.0/16. A Pod ran on it with an address of that network, and `kubectl logs` and `kubectl exec` worked.
`eksdemo get nodes` lists the node with the type `hybrid`.

**DNS from a Pod on a hybrid node.** CoreDNS runs on the nodes of the cluster in AWS, and the security group of
the cluster lets the remote networks reach port 443 only. In that run the Pod on the hybrid node resolved no
name, and did so right after port 53 (UDP and TCP) was opened to the node network:

```
aws ec2 authorize-security-group-ingress --group-id <cluster security group> --protocol udp --port 53 --cidr 10.80.0.0/16
aws ec2 authorize-security-group-ingress --group-id <cluster security group> --protocol tcp --port 53 --cidr 10.80.0.0/16
```

`aws eks describe-cluster --name hybrid-demo --query cluster.resourcesVpcConfig.clusterSecurityGroupId` gives the
group. The node network is enough when the CNI sends the traffic that leaves the node with the address of the
node, which is what Cilium does by default. With the Pod network routed to the VPC, open it to that network as
well. The [networking prerequisites](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-networking.html)
have the full list of ports.

## Clean up

Remove the machines from the cluster first, then:

```
eksdemo delete cluster hybrid-demo
```

## References

* [Amazon EKS Hybrid Nodes overview](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-overview.html)
* [eksctl: EKS Hybrid Nodes](https://docs.aws.amazon.com/eks/latest/eksctl/hybrid-nodes.html)
