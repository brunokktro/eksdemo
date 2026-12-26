# Two operators for labs: a troubleshooting challenge and a workspace that expires

An example of what an operator is for, built with the [Operator SDK](https://sdk.operatorframework.io/) in Go.
One manager, two kinds:

| Kind | What you write | What the operator does |
|---|---|---|
| `ChallengeScenario` | The steps of a troubleshooting lab, each with a fault and the task to give the player | Starts a small web application, breaks it the way the step says, watches until it works again, marks the step `Solved` and releases the next one |
| `EphemeralWorkspace` | How long a place to work should exist: a TTL, and optionally the end of the working day | Creates a namespace and, when asked for, a quota with default requests, a PostgreSQL and an Ingress. Deletes the namespace when the time is over |

The tutorial, with what was measured on a real cluster, is in [docs/operators.md](../../docs/operators.md).

## Run it

To see them work with no build, `eksdemo install example-operators -c <cluster>` runs the manager in the cluster
from the image that a workflow of this repository builds from this directory,
`ghcr.io/brunokktro/eksdemo-labs-operator`, and creates one object of each kind. Its tag is the content of
[`VERSION`](VERSION): change that file with the code. After a change of `api/` or of `config/`, run
`make eksdemo-manifest`, which writes the manifest that `eksdemo` applies. A test of `eksdemo` fails when it is
behind.

To read the code and change it, run it from the source. You need Go 1.24, `kubectl` and a cluster in the current
context. From this directory:

```
make install     # the two CRDs
make run         # the manager, on your computer, against the cluster. Ctrl+C stops it
```

In another terminal:

```
kubectl create namespace labs
kubectl -n labs apply -f config/samples/labs_v1alpha1_challengescenario.yaml
kubectl -n labs get scenario -w
kubectl apply -f config/samples/labs_v1alpha1_ephemeralworkspace.yaml
kubectl get workspace
```

`make uninstall` deletes the CRDs, and with them every object of the two kinds and what they own.

## Run the manager in the cluster

With an image in a registry that the nodes can pull from:

```
make docker-build docker-push IMG=<registry>/labs-operator:<tag>
make deploy IMG=<registry>/labs-operator:<tag>
make undeploy
```

`make deploy` creates the namespace `labs-operator-system` with the Deployment of the manager, its service
account and its roles. The image is built for `linux/amd64`. For Graviton nodes add `PLATFORM=linux/arm64`.

On a network that cannot reach `proxy.golang.org`, Go gets the modules from their repositories:

```
GOPROXY=direct make run
make docker-build IMG=<image> BUILD_ARGS="--build-arg GOPROXY=direct"
```

## Where things are

| Path | What it is |
|---|---|
| `api/v1alpha1/*_types.go` | The two kinds as Go types. The `+kubebuilder` comments are the validation, the defaults and the columns of `kubectl get` |
| `internal/controller/*_controller.go` | The reconcile loop of each kind, and the permissions it needs as `+kubebuilder:rbac` comments |
| `internal/controller/*_test.go` | The tests. They use a fake client: no cluster |
| `config/crd/bases` | The CRDs, written by `make generate` from the types |
| `config/rbac/role.yaml` | The ClusterRole of the manager, written by `make generate` from the comments |
| `config/samples` | One object of each kind |
| `cmd/main.go` | The manager that runs the two controllers |

After a change of a type or of a comment, `make generate` writes the CRDs, the role and the DeepCopy methods
again. `make test` runs the tests.

## Three things the cluster taught this code

The tests passed before the first run on a cluster, and the first run found three defects. Each one has a test
now, and is a reason why an operator is tested on a cluster with real controllers around it:

1. **A status write can be refused.** The manager reads from a cache, and a status that it has just written can
   be a moment old in it. The operator injected a fault and the write that said so was refused as a conflict:
   the application was broken, the status said that no step was active, and the scenario waited for ever. Now
   the scenario is read from the API server, a refused write is tried again, and a fault that is already in the
   cluster is recognized instead of injected again.
2. **A quota refuses a Pod that does not say what it asks for.** The PostgreSQL of a workspace with a quota on
   CPU and memory got no Pod. Now the database states its requests and limits, and the namespace gets a
   LimitRange so that the Pods of whoever uses the workspace get them too.
3. **A short name can belong to somebody else.** `kubectl get challenge` went to cert-manager, which has a kind
   with that name, on a cluster that had both. The short names are `scenario` and `workspace`.
