# EKS Pod Identity: an IAM role for one Pod

Show that two Pods on the same node can have different AWS permissions. With
[EKS Pod Identity](https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html), an association in the
EKS API gives an IAM role to a service account. No annotation on the service account, no OIDC provider to set
up in IAM.

`eksdemo install example-pod-identity` creates:

* The EKS add-on `eks-pod-identity-agent`, when the cluster does not have it yet.
* An IAM role `eksdemo-<cluster>-pod-identity` that trusts `pods.eks.amazonaws.com` and may only call
  `ec2:DescribeAvailabilityZones`.
* The association of that role with the service account `with-identity` in the namespace `pod-identity`.
* Two Deployments with the same image, the AWS CLI. Every few seconds each one prints who it is in AWS and tries
  to list the Availability Zones. `with-identity` runs with the associated service account, `without-identity`
  with one that has no association.

Everything below was run on 2026-12-14 on a real cluster (us-east-2, Kubernetes 1.35). The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install example-pod-identity -c demo
```

In the run the install took 50 seconds, the add-on included. Then read what each Pod says:

```
$ kubectl -n pod-identity logs deploy/with-identity --tail=2
who am I:  arn:aws:sts::<account>:assumed-role/eksdemo-demo-pod-identity/eks-demo-with-ident-...
the zones: us-east-2a	us-east-2b	us-east-2c

$ kubectl -n pod-identity logs deploy/without-identity --tail=2
who am I:  arn:aws:sts::<account>:assumed-role/eksctl-demo-nodegroup-main-NodeInstanceRole-.../i-...
the zones: aws: [ERROR]: An error occurred (UnauthorizedOperation) when calling the DescribeAvailabilityZones operation: ...
```

## What to point out during the demo

* **Same image, same node, different rights.** Only the Pod of the associated service account gets the role.
  The other one falls back to the role of the node, which cannot list the zones.
* **Nothing on the service account.** It has no `eks.amazonaws.com/role-arn` annotation, as IRSA needs:

```
kubectl -n pod-identity get sa with-identity -o jsonpath='{.metadata.annotations}'
aws eks list-pod-identity-associations --cluster-name demo --namespace pod-identity
```

* **The trust policy names no cluster.** The role trusts the service `pods.eks.amazonaws.com`, so the same role
  can be associated in other clusters without editing it. IRSA needs the OIDC provider of each cluster in the
  trust policy.

## Clean up

```
eksdemo uninstall example-pod-identity -c demo --delete-dependencies
```

The association and the role are deleted. The add-on stays, because other applications of the cluster may use
it: remove it with `aws eks delete-addon --cluster-name demo --addon-name eks-pod-identity-agent`.

## Good to know

* The Pod gets the credentials from the agent on its node, through the AWS SDK. An SDK older than the support
  for Pod Identity falls back to the role of the node without an error, as `without-identity` does here.
* An association is read when the Pod starts. A Pod that was running before the association was created keeps
  the old credentials until it is restarted.
