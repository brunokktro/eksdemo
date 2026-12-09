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

5. Install a CNI for the hybrid nodes. The Amazon VPC CNI does not run on them; Cilium and Calico are supported.
   See [Configure a CNI for hybrid nodes](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-cni.html).

6. Check the nodes.

```
kubectl get nodes -L eks.amazonaws.com/compute-type
```

Hybrid nodes report the compute type `hybrid`.

## Clean up

Remove the machines from the cluster first, then:

```
eksdemo delete cluster hybrid-demo
```

## References

* [Amazon EKS Hybrid Nodes overview](https://docs.aws.amazon.com/eks/latest/userguide/hybrid-nodes-overview.html)
* [eksctl: EKS Hybrid Nodes](https://docs.aws.amazon.com/eks/latest/eksctl/hybrid-nodes.html)
