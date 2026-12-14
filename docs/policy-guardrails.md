# Policy guardrails with Kyverno

Show a rule of the platform that nobody can skip: a Pod that asks for privileged mode is refused at the door,
with a message that says what to change. The Pod next to it, which does not ask for it, runs.

* [Kyverno](https://kyverno.io/) checks every request to the Kubernetes API against policies.
* The policy of the demo is the baseline rule of the Kubernetes Pod Security Standards about privileged
  containers, in this repository:
  [`examples/kyverno/disallow-privileged.yaml`](https://github.com/brunokktro/eksdemo/blob/main/examples/kyverno/disallow-privileged.yaml).

Everything below was run on 2026-12-13 on a real cluster (us-east-2, Kubernetes 1.35, Kyverno v1.20.0). The
results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Steps

1. Create a cluster, or reuse one, and install Kyverno.

```
eksdemo create cluster demo
eksdemo install policy kyverno -c demo
```

2. Apply the policy and wait until Kyverno has configured its webhook.

```
kubectl apply -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/kyverno/disallow-privileged.yaml
kubectl get validatingpolicy disallow-privileged-containers
```

3. Play the developer. Ask for a privileged Pod:

```
kubectl create namespace guardrail
kubectl run bad -n guardrail --image=public.ecr.aws/docker/library/busybox:stable --privileged --command -- sleep 3600
```

The request is refused, and the answer says why:

```
Error from server: admission webhook "vpol.validate.kyverno.svc-fail" denied the request: Policy
disallow-privileged-containers failed: Privileged mode is not allowed on this cluster. Remove
securityContext.privileged from the containers of the Pod.
```

4. Ask for the same Pod without privileged mode. It runs.

```
kubectl run good -n guardrail --image=public.ecr.aws/docker/library/busybox:stable --command -- sleep 3600
kubectl get pods -n guardrail
```

5. Try to get around the rule with a Deployment. It is refused too: Kyverno applies a rule about Pods to the
   controllers that create Pods.

```
kubectl create deployment web -n guardrail --image=public.ecr.aws/docker/library/busybox:stable -- sleep 3600
kubectl -n guardrail patch deployment web --type json \
  -p '[{"op":"add","path":"/spec/template/spec/containers/0/securityContext","value":{"privileged":true}}]'
```

6. Clean up.

```
kubectl delete namespace guardrail
kubectl delete validatingpolicy disallow-privileged-containers
eksdemo uninstall policy kyverno -c demo
```

## What to point out during the demo

* **The rule is code.** It is one YAML file in Git, reviewed like any other change.
* **The message is for the developer.** It says what is wrong and what to remove.
* **It covers the controllers.** A Deployment that would create a privileged Pod is refused as well, and
  Kyverno does the same for the other kinds that create Pods.
* **It can start as a warning.** With `validationActions: [Audit]` in place of `Deny`, the same policy only
  reports, which is how a rule is introduced on a cluster that already has workloads.

## Good to know

* The policy is a `ValidatingPolicy`, written with CEL expressions. The older `ClusterPolicy` kind is deprecated
  in Kyverno 1.20, and its admission webhook refused the first version of this policy, written that way.
* The chart keeps Kyverno out of the `kube-system` namespace by default, where the node agents of EKS run
  privileged.
* Do not apply this policy on a cluster where you still have to install something that needs privileged mode in
  another namespace, like a CNI plugin or a runtime security agent. Remove the policy first.
* `eksdemo uninstall policy kyverno` also deletes two webhook configurations that the cleanup controller of
  Kyverno leaves behind.
