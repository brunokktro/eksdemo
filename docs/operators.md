# Write your own operator: a troubleshooting lab and a workspace that expires

Show what an operator is for with two small ones: a kind that breaks an application on purpose and knows when you
fixed it, and a kind that gives a team a namespace for a few hours and takes it back.

An operator is a program that watches objects of a kind you invented and keeps the cluster the way those objects
say. The two here are in [`examples/operators`](https://github.com/brunokktro/eksdemo/tree/main/examples/operators),
written in Go with the [Operator SDK](https://sdk.operatorframework.io/), a few hundred lines of controller each.

| Kind | What you write | What the operator does |
|---|---|---|
| `ChallengeScenario` | The steps of a troubleshooting lab: a fault, and the task to give the player | Starts a web application, injects the fault of the step, watches until the application works again, marks the step `Solved` and releases the next one |
| `EphemeralWorkspace` | A TTL, and optionally the end of the working day, a quota, a database, an Ingress | Creates the namespace with what was asked, and deletes it when the time is over |

There are two ways to run them. `eksdemo install example-operators` runs the manager in the cluster from a public
image, with one object of each kind, which is the way for a demo and for an agent. Or you run the manager from the
source on your computer, which is the way to read the code and change it. The point is the code either way.

Everything below was run on 2026-12-25 on a real cluster (us-east-2, Kubernetes 1.37, managed node groups), with
the manager on a laptop, twice, and with the manager in the cluster, under the service account and the roles of
the project. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

From the image, with one command:

```
eksdemo create cluster demo
eksdemo install example-operators -c demo
kubectl -n labs-operator-system get pods
kubectl -n labs get challengescenarios
kubectl get ephemeralworkspaces
```

It creates the two CRDs, the service account, the roles and the Deployment of the manager in the namespace
`labs-operator-system`, waits until the manager is available, and then creates the two samples of this page: the
scenario `web-is-down` in the namespace `labs` and the workspace `pr-123`. In the run of 2026-12-26 the command
returned after 28 seconds. The image is
[`ghcr.io/brunokktro/eksdemo-labs-operator`](https://github.com/brunokktro/eksdemo/pkgs/container/eksdemo-labs-operator),
built for x86_64 and Arm nodes by a workflow of this repository from `examples/operators`, with no credential
needed to pull it. `--ttl`, `--end-of-day` and `--time-zone` change the sample workspace. With this way, skip the
`kubectl apply` of the samples below: they are there.

From the source, with Go 1.24 and `kubectl`:

```
eksdemo create cluster demo
git clone https://github.com/brunokktro/eksdemo.git
cd eksdemo/examples/operators
make install
make run
```

`make install` creates the two CRDs, and `make run` starts the manager on your computer, with your kubeconfig.
Leave it running and open another terminal. To run the manager in the cluster instead, with an image of your own,
see the [README of the example](https://github.com/brunokktro/eksdemo/tree/main/examples/operators#run-the-manager-in-the-cluster).

## A troubleshooting lab

The sample scenario has three steps:

```
kubectl create namespace labs
kubectl -n labs apply -f config/samples/labs_v1alpha1_challengescenario.yaml
kubectl -n labs get scenario
```

```
NAME          PHASE     STEP          SOLVED   TOTAL   AGE
web-is-down   Running   nobody-home   0        3       6s
```

The operator created the Deployment and the Service `web-is-down-web`, waited until they worked, and then broke
them. In the runs the first step was released 5 to 18 seconds after the apply. Read what to fix:

```
kubectl -n labs get scenario web-is-down -o jsonpath='{.status.task}'
```

```
The Pods of web-is-down-web are running and ready, and a request to the Service web-is-down-web gets no answer.
Find out why and fix it.
```

That is all the player gets. Investigate as you would on a real cluster:

```
kubectl -n labs get pods -l app=web-is-down-web
kubectl -n labs get endpointslices -l kubernetes.io/service-name=web-is-down-web
kubectl -n labs get service web-is-down-web -o jsonpath='{.spec.selector}'
```

Two Pods ready and no endpoint: the Service selects a label that no Pod has. The fix, for the three steps:

| Step | What the operator broke | A fix | In the run |
|---|---|---|---|
| `nobody-home` | The selector of the Service points at a label that no Pod has | `kubectl -n labs patch service web-is-down-web -p '{"spec":{"selector":{"app":"web-is-down-web"}}}'` | Solved 4 to 9 seconds after the fix |
| `new-version` | The image tag of the Deployment does not exist, so the rollout never ends. The old Pods keep answering | `kubectl -n labs set image deploy/web-is-down-web web=public.ecr.aws/nginx/nginx:stable` | Solved 3 to 6 seconds after the fix |
| `never-ready` | The readiness probe asks a port where nothing listens, so the new Pods never get ready | `kubectl -n labs patch deploy web-is-down-web --type=json -p '[{"op":"replace","path":"/spec/template/spec/containers/0/readinessProbe/httpGet/port","value":80}]'` | Solved 8 to 21 seconds after the fix, the time of a rollout |

After each fix the operator marks the step solved, with the seconds it took, and injects the next fault:

```
kubectl -n labs get scenario web-is-down -o jsonpath='{range .status.steps[*]}{.name}={.state} in {.seconds}s{"\n"}{end}'
```

```
nobody-home=Solved in 53s
new-version=Solved in 53s
never-ready=Solved in 66s
```

```
NAME          PHASE    STEP   SOLVED   TOTAL   AGE
web-is-down   Solved          3        3       2m57s
```

What to point out:

* **The operator checks the result, not the command.** A step is solved when the fault is gone and the application
  works: every Pod of the current template ready, and the Service with a Pod behind it. Any fix that gets there
  counts.
* **It cannot be solved by waiting or by a restart.** In the runs a step left alone for 28 seconds stayed `Active`,
  and so did `never-ready` after `kubectl rollout restart`, which keeps the wrong probe.
* **The application belongs to the player.** The operator creates it once and writes to it again only to inject a
  fault. It never puts it back the way it was.

Delete the scenario and its application goes with it, because the scenario owns the Deployment and the Service:

```
kubectl -n labs delete scenario web-is-down
```

## A workspace that expires

```
kubectl apply -f config/samples/labs_v1alpha1_ephemeralworkspace.yaml
kubectl get workspace
```

The sample asks for two hours or the end of the working day in São Paulo, a quota and a database. In the run a
workspace with a TTL of four minutes looked like this:

```
NAME     PHASE    NAMESPACE   EXPIRES                WHY   OWNER
pr-123   Active   ws-pr-123   2026-12-25T14:10:39Z   TTL   team-checkout
```

The operator created the namespace `ws-pr-123` with a ResourceQuota, a LimitRange, and a PostgreSQL with its
Secret and its Service. The database was ready 10 to 15 seconds after the apply. Use it from a Pod, with the address in
the Secret:

```
kubectl -n ws-pr-123 get resourcequota,limitrange,secret,deploy,service
kubectl -n ws-pr-123 run psql --restart=Never --image=public.ecr.aws/docker/library/postgres:17-alpine --overrides='{"spec":{"containers":[{"name":"psql","image":"public.ecr.aws/docker/library/postgres:17-alpine","command":["sh","-c","psql \"$URL\" -Atc \"select current_user, current_database(), split_part(version(), chr(32), 2)\""],"env":[{"name":"URL","valueFrom":{"secretKeyRef":{"name":"database","key":"url"}}}]}]}}'
kubectl -n ws-pr-123 logs psql
```

```
workspace|workspace|17.12
```

That Pod says nothing about CPU or memory, and the quota of the workspace is on both. It was accepted because the
LimitRange gave it requests of 100m and 128Mi: without it, a quota on CPU or memory refuses every Pod that does
not state what it asks for.

When the time was over, the namespace was deleted with everything in it, 256 to 260 seconds after the apply:

```
NAME     PHASE     NAMESPACE   EXPIRES                WHY   OWNER
pr-123   Expired   ws-pr-123   2026-12-25T14:10:39Z   TTL   team-checkout
```

The rules, each one run:

| What was asked | What happened |
|---|---|
| `ttl: 2h` and `endOfDay` two minutes ahead, in `America/Sao_Paulo` | The end of the day won. `WHY` was `EndOfDay`, and the namespace was gone 68 to 126 seconds after the apply |
| The workspace deleted before its time | Its namespace was gone 9 to 12 seconds later: the workspace owns it |
| `ingress` with a class, a host and a Service | An Ingress `workspace` in the namespace, for that host and that Service on port 80 |
| `timeZone: Mars/Olympus` | No namespace. The status says `timeZone "Mars/Olympus" is not a time zone` |
| `endOfDay: "25:00"` | Refused by the API server, from the validation in the CRD, before the operator sees it |

The end is decided once, when the operator first sees the workspace. Changing the TTL afterwards does not move it:
a workspace that could be extended for ever would not be ephemeral.

## What it leaves out

* The database keeps its data on the disk of its Pod, which is right for a place that lasts hours and wrong for
  anything else.
* The Ingress is created as an object. It needs an ingress controller, such as
  [the AWS Load Balancer Controller](install-awslb.md), to become an address.
* No admission webhook, no metrics dashboard and no packaging for the Operator Lifecycle Manager.
* Three kinds of fault. A new one is a constant, a case in `inject` and a case in `broken`.

## What the cluster taught this code

The unit tests passed before the first run on a cluster, and that run found three defects. Each one has a test
now:

1. The operator injected a fault and the write of the status that said so was refused as a conflict, because the
   manager had read a status that was a moment old. The application was broken, the status said that no step was
   active, and the scenario waited for ever. The scenario is now read from the API server, a refused write is
   tried again, and a fault that is already in the cluster is recognized instead of injected again.
2. The PostgreSQL of a workspace with a quota on CPU and memory got no Pod: it did not say what it asked for.
3. `kubectl get challenge` went to cert-manager, which has a kind with that name. The short names are `scenario`
   and `workspace`.

## Clean up

With the image:

```
eksdemo uninstall example-operators -c demo
```

It deletes the samples first and the operator after them. In the run nothing was left 27 seconds later: no CRD, no
namespace of the operator or of a workspace, no cluster role, and nothing in the namespace `labs`.

From the source:

```
kubectl delete workspace --all
kubectl delete namespace labs
make uninstall
```

and Ctrl+C in the terminal of `make run`. In the runs nothing was left: no CRD, no namespace `labs` or `ws-*`, and,
after `make undeploy` of the run with the manager in the cluster, no namespace or cluster role of the operator.
