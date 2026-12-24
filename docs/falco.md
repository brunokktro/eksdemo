# Runtime security with Falco

Show what happens inside a container after it starts: somebody opens a shell in a Pod and reads a file of
passwords, and four seconds later there is an alert that says which Pod, which file and which process.

Admission policies decide what may be created. [Falco](https://falco.org/) watches what the workloads do once
they run: it reads the system calls of every container on the node, through eBPF, and compares them with rules.

* `eksdemo install falco --ui` installs Falco on every node, plus
  [Falcosidekick](https://github.com/falcosecurity/falcosidekick) and its web UI, where the alerts are listed and
  counted by rule, by priority and by Pod.
* `eksdemo install falco-event-generator` runs suspicious actions on purpose, in a loop, so that the UI has
  something to show before you type anything.

Everything below was run on 2026-12-24 on a real cluster (us-east-2, Kubernetes 1.37, three `m5.xlarge` nodes in
a managed node group, Falco chart 9.2.2, Falco 0.45.2, Falcosidekick 2.35.1 with UI 2.2.0). The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install falco -c demo --ui
kubectl -n falco get pods
```

In the run, Falco was ready on the three nodes, with Falcosidekick and the UI, 55 seconds after the command.
Open the UI in a second terminal and go to <http://localhost:2802>:

```
kubectl -n falco port-forward service/falco-falcosidekick-ui 2802:2802
```

Now play the intruder. Start any Pod, open a shell in it and read the file of password hashes:

```
kubectl create namespace shop
kubectl -n shop run web --image=public.ecr.aws/nginx/nginx:stable
kubectl -n shop exec web -- sh -c 'cat /etc/shadow > /dev/null'
```

The alert was in the log of Falco 4 seconds later, and in the UI as the rule `Read sensitive file untrusted`
with priority `Warning`:

```
kubectl -n falco logs daemonset/falco -c falco --all-pods=true --since=2m | grep k8s_pod_name=web
```

```
Warning Sensitive file opened for reading by non-trusted program | file=/etc/shadow gparent=containerd-shim
... process=cat command=cat /etc/shadow ... container_name=web k8s_pod_name=web k8s_ns_name=shop
```

To fill the dashboard, start the event generator and wait a minute:

```
eksdemo install falco-event-generator -c demo
```

In the run the UI had 84 alerts of 19 different rules after 60 seconds, among them `Drop and execute new binary
in container`, `Netcat Remote Code Execution in Container`, `Search Private Keys or Passwords` and `Clear Log
Activities`.

## What to point out during the demo

* **Nothing was installed in the Pod.** No sidecar, no agent in the image, no change to the workload: Falco is
  one Pod per node and sees every container on it.
* **The alert has the Kubernetes names.** Pod, namespace and container are in the alert, next to the process and
  the file, so the person on call knows where to look.
* **The rules are files.** The default rules are the ones the Falco project maintains. A rule of your own is a
  few lines of YAML with a condition over system calls.
* **Falcosidekick is the router.** The UI is one of its outputs. The same alert can go to Amazon SNS, Amazon
  SQS, AWS Lambda, Amazon CloudWatch Logs, Amazon Kinesis and Amazon Security Lake, among many other outputs,
  which is how an alert becomes a ticket or an automatic response.

## Clean up

```
kubectl delete namespace shop
eksdemo uninstall falco-event-generator -c demo
eksdemo uninstall falco -c demo
```

In the run nothing was left in the `falco` namespace 30 seconds later, and no custom resource definition.

## Good to know

* The UI has no login in this demo. It is a `ClusterIP` Service that you reach with `kubectl port-forward`, so
  who can open it is who can use the Kubernetes API of the cluster. The chart ships a login of `admin:admin`,
  which protects nothing. To expose the UI outside the cluster, set a login of your own with
  `--set falcosidekick.webui.user=<user>:<password>` and `--set falcosidekick.webui.disableauth=false`.
* The alerts of the UI are kept in memory, in a Redis with no volume. They are gone when its Pod restarts, which
  is what a demo wants, and the install works on a cluster with no default StorageClass.
* The event generator does things that a security team does not want on a cluster with real workloads. Use it
  on a demo cluster.
* For threat detection as a managed service, with no agent to operate, see
  [Amazon GuardDuty Runtime Monitoring](https://docs.aws.amazon.com/guardduty/latest/ug/runtime-monitoring.html)
  for Amazon EKS. Falco is the open source way, with rules you can read and change.
