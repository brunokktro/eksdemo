# Break it on purpose: chaos engineering with Chaos Mesh

Show what the users see when a Pod dies, with one replica and then with three: the same fault, every 30 seconds,
and a count of the requests that were not answered.

[Chaos Mesh](https://chaos-mesh.org/) makes a fault an object of the cluster: which Pods, what happens to them,
for how long and how often. It is applied, reviewed and deleted like any other manifest.

* `eksdemo install chaos-mesh` installs the controller, the agent of each node and the dashboard.
* `eksdemo install example-chaos` creates, in the namespace `chaos`, a web application with one Pod, a `probe`
  that calls it five times a second and writes how many calls were answered and how many were not, and a
  `Schedule` that kills one Pod of the web application every 30 seconds.

Everything below was run on 2026-12-24 on real clusters (us-east-2, Kubernetes 1.37, Chaos Mesh 2.8.10), one with
managed node groups and one with EKS Auto Mode. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install chaos-mesh -c demo
eksdemo install example-chaos -c demo
kubectl -n chaos get schedule,pods
```

In the run the controller and the dashboard of Chaos Mesh were ready 35 seconds after the command. Watch the Pod
of the web application being replaced, and read the probe:

```
kubectl -n chaos get pods -l app=web -w
kubectl -n chaos logs deploy/probe --tail=1
```

```
answered=845 failed=5
```

After 150 seconds with one Pod, 5 requests had no answer: each kill is a moment with nobody to answer, until the
new Pod is ready. Now give the application three Pods, start the count again and wait the same time:

```
kubectl -n chaos scale deploy/web --replicas 3
kubectl -n chaos delete pod -l app=probe
kubectl -n chaos logs deploy/probe --tail=1
```

```
answered=900 failed=0
```

The same fault, at the same pace, and no request failed.

The dashboard shows the schedule and each kill it made:

```
kubectl -n chaos-mesh port-forward service/chaos-dashboard 2333:2333
```

and <http://localhost:2333>.

## What to point out during the demo

* **A fault is a manifest.** `kubectl -n chaos get schedule kill-a-pod -o yaml` shows it: the action, the
  selector, the schedule. It goes through review and into Git like the application does.
* **Measure from the side of the user.** The probe does not know about Pods. It counts answers, which is what
  an availability target is about.
* **Resilience is a number you can test.** "We run three replicas" is a belief until a Pod is killed while
  requests flow. Here it is tested every 30 seconds.
* **It is more than killing Pods.** The same project injects network delay and loss, CPU and memory stress,
  disk faults and clock skew, through the agent of each node.

## Clean up

```
eksdemo uninstall example-chaos -c demo
eksdemo uninstall chaos-mesh -c demo
```

In the run the uninstall of the example removed the schedule and the faults it had created, and 56 seconds later
nothing was left in the two namespaces.

## Good to know

* The dashboard has no login in this demo and is a `ClusterIP` Service reached with `kubectl port-forward`, so
  who can open it is who can use the Kubernetes API of the cluster. The chart makes it a `NodePort` Service with
  a login by token. To expose it, set `--set dashboard.securityMode=true`.
* The uninstall leaves the 23 custom resource definitions of Chaos Mesh, as Helm does with the definitions of
  any chart. To remove them: `kubectl get crd -o name | grep chaos-mesh.org | xargs kubectl delete`.
* `--replicas` and `--interval` change the example, for instance `--interval 10s` for a faster demo.
* Run faults on a cluster made for it. The selector of the example only matches the Pods of its own namespace.
* For faults on AWS resources, such as an Availability Zone with no power or an instance that stops, with stop
  conditions and a report, see
  [AWS Fault Injection Service](https://docs.aws.amazon.com/fis/latest/userguide/what-is.html), which also
  has actions for Amazon EKS.
