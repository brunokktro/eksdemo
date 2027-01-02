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

## An application of the catalog with EKS Pod Identity

The applications of the catalog that call AWS get their IAM role through an IAM role for service accounts
(IRSA). Four of them take `--pod-identity`, which gives them the role through an EKS Pod Identity association:

```
eksdemo install aws-lb-controller -c demo --pod-identity
eksdemo install external-dns -c demo --pod-identity
eksdemo install storage ebs-csi -c demo --pod-identity
eksdemo install karpenter -c demo --pod-identity
```

With the flag, the install:

* Creates the EKS add-on `eks-pod-identity-agent`, when the cluster does not have it.
* Creates the role and the association with `eksctl create podidentityassociation`. The role trusts
  `pods.eks.amazonaws.com` and has the same permissions as without the flag. Its name ends in `.pod-id`, so it
  is not taken for the role of IRSA.
* Puts no `eks.amazonaws.com/role-arn` annotation on the service account. The AWS SDKs try that role first,
  so it must not be there. The service account gets a note, `eksdemo.io/pod-identity-role`, with the name of the
  role, for whoever reads it.

`--dry-run` prints the add-on, the association and the chart. `eksdemo uninstall <application>
--delete-dependencies` deletes the association and the role: the uninstall asks EKS whether the service account
has an association, and deletes that or the role of IRSA, whichever is there.

The run of 2027-01-02, on a cluster with a managed node group (us-east-2, Kubernetes 1.37). For each
application, a Pod with its service account and a Pod of the same namespace without it each asked AWS who it
is, and then the application did its job:

| Application | A Pod with its service account | A Pod of the namespace without it | At work |
|---|---|---|---|
| `aws-lb-controller` | The role of the association | The role of the node | It created the ALB of an Ingress |
| `external-dns` | The role of the association | The role of the node | It created the DNS record of that Ingress, and the game answered 200 over HTTPS on its name |
| `storage ebs-csi` | The role of the association | The role of the node | A volume was created for a claim and written to |
| `karpenter` | The role of the association | The role of the node | 24 Pods that did not fit: a NodeClaim was ready 46 seconds later, and the log of Karpenter had no denied call |

The install of the AWS Load Balancer Controller took 134 and 140 seconds in two runs, the second with the
add-on of the agent to create, and the one of Karpenter 193 and 207. The Pod of the controller had
`AWS_CONTAINER_CREDENTIALS_FULL_URI`, which is how the agent gives credentials, and no `AWS_ROLE_ARN`.
`uninstall --delete-dependencies` of each application deleted its association and its role: at the end the cluster had no association, and the account no role and no stack of them.

The flag is only on the applications that were run with it. The others keep IRSA, which every cluster that
`eksdemo` creates has the OIDC provider for.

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
