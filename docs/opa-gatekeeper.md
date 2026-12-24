# Policy guardrails with OPA Gatekeeper

Show the same guardrail as the [Kyverno demo](policy-guardrails.md), a Pod that asks for privileged mode is
refused, with the other engine customers ask about, and two things that are its own: a rule written once and
used many times with different parameters, and a report of what already runs on the cluster and breaks a rule
that is not enforced yet.

* [OPA Gatekeeper](https://open-policy-agent.github.io/gatekeeper/website/) is the admission controller of the
  Open Policy Agent project for Kubernetes.
* A `ConstraintTemplate` has the logic of a rule. A constraint is one use of it: where it applies, with which
  parameters, and whether it refuses, warns or only reports.
* The two templates of the demo come from the
  [Gatekeeper Library](https://github.com/open-policy-agent/gatekeeper-library), unchanged. The two constraints
  are in this repository:
  [`examples/gatekeeper/constraints.yaml`](https://github.com/brunokktro/eksdemo/blob/main/examples/gatekeeper/constraints.yaml).

Everything below was run on 2026-12-24 on a real cluster (us-east-2, Kubernetes 1.37, Gatekeeper chart 3.24.0,
v3.24.0). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Steps

1. Create a cluster, or reuse one, and install Gatekeeper. In the run it was ready 57 seconds later.

```
eksdemo create cluster demo
eksdemo install policy opa-gatekeeper -c demo
```

2. Apply the two templates. Each one creates a new kind in the cluster, which took 5 seconds, and then the
   constraints, which are objects of those kinds.

```
LIB=https://raw.githubusercontent.com/open-policy-agent/gatekeeper-library/ed70ef090927582c0814f568587f55d1ab2a1a53/library
kubectl apply -f $LIB/pod-security-policy/privileged-containers/template.yaml
kubectl apply -f $LIB/general/requiredlabels/template.yaml
kubectl get constrainttemplates
kubectl apply -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/gatekeeper/constraints.yaml
kubectl get constraints
```

```
NAME                                                                         ENFORCEMENT-ACTION
k8spspprivilegedcontainer.constraints.gatekeeper.sh/no-privileged-containers   deny
k8srequiredlabels.constraints.gatekeeper.sh/namespaces-must-have-an-owner      dryrun
```

3. Play the developer. Ask for a privileged Pod:

```
kubectl create namespace guardrail
kubectl run bad -n guardrail --image=public.ecr.aws/docker/library/busybox:stable --privileged --command -- sleep 3600
```

The request is refused, and the answer names the constraint:

```
Error from server (Forbidden): admission webhook "validation.gatekeeper.sh" denied the request:
[no-privileged-containers] Privileged container is not allowed: bad, securityContext.privileged: true
```

4. Ask for the same Pod without privileged mode. It runs.

```
kubectl run good -n guardrail --image=public.ecr.aws/docker/library/busybox:stable --command -- sleep 3600
kubectl get pods -n guardrail
```

5. Read the audit. The second constraint asks every namespace for a label `owner` and is a dry run: nothing is
   refused, and Gatekeeper lists what already exists and breaks it. In the run the list was there 3 seconds
   after the question, with the four namespaces of the cluster that had no owner.

```
kubectl get k8srequiredlabels namespaces-must-have-an-owner \
  -o jsonpath='{range .status.violations[*]}{.enforcementAction}{" "}{.kind}{"/"}{.name}{": "}{.message}{"\n"}{end}'
```

```
dryrun Namespace/default: missing required label, requires all of: owner
dryrun Namespace/guardrail: missing required label, requires all of: owner
...
```

6. When the list is dealt with, enforce the rule. A namespace with no owner is refused from then on, and one
   that has the label is created.

```
kubectl patch k8srequiredlabels namespaces-must-have-an-owner --type merge -p '{"spec":{"enforcementAction":"deny"}}'
kubectl create namespace no-owner
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: Namespace
metadata:
  name: with-owner
  labels:
    owner: team-payments
EOF
```

```
The namespaces "no-owner" is invalid: : ValidatingAdmissionPolicy 'gatekeeper-k8srequiredlabels' with binding
'gatekeeper-k8srequiredlabels-namespaces-must-have-an-owner' denied request: missing required label, requires
all of: owner
```

7. Clean up.

```
kubectl delete namespace guardrail with-owner
kubectl delete -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/gatekeeper/constraints.yaml
kubectl delete constrainttemplate k8spspprivilegedcontainer k8srequiredlabels
eksdemo uninstall policy opa-gatekeeper -c demo
```

In the run the namespace of Gatekeeper was empty 31 seconds later and no webhook configuration was left.

## What to point out during the demo

* **Write once, use many times.** The template is the work of whoever knows the policy language. A constraint is
  ten lines of YAML that a platform team writes: which kinds, which namespaces, which labels.
* **Start with a dry run.** `enforcementAction` is `dryrun`, `warn` or `deny`. The audit runs over what already
  exists, every 60 seconds with the chart as it is, so a rule enters a cluster with workloads as a list of what
  to fix, not as an outage.
* **Look at who refused.** In the run the Pod of step 3, asked for 15 seconds after the constraint was created,
  was refused by the webhook of Gatekeeper. The namespace of step 6, a minute later, was refused by a
  `ValidatingAdmissionPolicy` with `gatekeeper-` in its name: the library templates carry the rule twice, in
  Rego and in CEL, and Gatekeeper 3.24 gave the CEL one to the API server, which enforces it with no call to a
  webhook. `kubectl get validatingadmissionpolicy` shows them.
* **The library is the starting point.** It has the templates of the Pod Security Standards, among many others,
  maintained by the project.

## Three ways to the same guardrail

The rule "no privileged Pod" is in this repository three times, and each was run on the same cluster:

| | [Kyverno](policy-guardrails.md) | OPA Gatekeeper | [`ValidatingAdmissionPolicy`](https://github.com/brunokktro/eksdemo/blob/main/examples/admission-policy/disallow-privileged.yaml) |
|---|---|---|---|
| To install | one chart | one chart | nothing, it is part of Kubernetes |
| The rule is written in | YAML with CEL expressions | Rego or CEL, in a template | CEL |
| Reuse with parameters | a policy per case, or variables | template and constraints | policy, binding and a parameter object |
| What already runs | policy reports | audit, in the status of the constraint | no |
| Change or create objects | yes (mutate, generate, clean up) | mutate | no |
| A Deployment that would break a rule about Pods | refused when the Deployment is applied | accepted, and its Pods are refused | accepted, and its Pods are refused |
| If the engine is down | the webhook fails, open or closed as configured | the same | cannot happen, the API server runs it |

In the run, with Gatekeeper, the Deployment patched to ask for privileged mode stayed at its old Pod, and the
reason was an event of its new ReplicaSet (`kubectl -n guardrail get events --field-selector reason=FailedCreate`).
With Kyverno the patch itself was refused, which the developer sees at once.

How to choose: for a few fixed rules and nothing to operate, the built-in policy. For a team that wants policies
as plain YAML, and to change or create objects, Kyverno. For a team that already writes Rego for other systems,
or wants the library and the audit, Gatekeeper. They can run together: a built-in policy for the rules that must
hold even when an engine is down, and an engine for the rest.

To try the built-in one, with no engine installed:

```
kubectl apply -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/admission-policy/disallow-privileged.yaml
kubectl create namespace guardrail
kubectl run bad -n guardrail --image=public.ecr.aws/docker/library/busybox:stable --privileged --command -- sleep 3600
kubectl delete -f https://raw.githubusercontent.com/brunokktro/eksdemo/main/examples/admission-policy/disallow-privileged.yaml
```

```
The pods "bad" is invalid: : ValidatingAdmissionPolicy 'disallow-privileged-containers' with binding
'disallow-privileged-containers' denied request: Privileged mode is not allowed on this cluster. Remove
securityContext.privileged from the containers of the Pod.
```

## Good to know

* The uninstall leaves the 18 custom resource definitions of Gatekeeper, as Helm does with the definitions of
  any chart, and the namespace. To remove the definitions:
  `kubectl get crd -o name | grep gatekeeper.sh | xargs kubectl delete`.
* The audit lists each namespace twice in the status of the constraint, once for each check of the library
  template (the label is missing, and its value does not match a pattern). The count in `totalViolations` is
  therefore twice the number of namespaces.
* The templates are pinned to one commit of the library, so the demo does not change when the library does.
* Do not enforce the first constraint on a cluster where you still have to install something that needs
  privileged mode outside `kube-system`, like a runtime security agent. Add its namespace to
  `excludedNamespaces` first.
