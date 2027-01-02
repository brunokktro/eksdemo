# A Git server in the cluster with Gitea

Show GitOps with no account on a Git host: the repository lives in the cluster, and Argo CD deploys from it.
[Gitea](https://about.gitea.com/) is a Git server with a web UI and an API, in one Pod.

`eksdemo install gitea` installs the chart of Gitea with what a demo needs and nothing else:

* One Pod. The data is in SQLite on a volume of 10 GiB, with no PostgreSQL and no Valkey next to it, which the
  chart installs by default.
* An administrator, whose password you choose with `-P`.
* A Service of type ClusterIP. `--public`, `--internal` and `-I <host>` expose it, as for the other applications.

Everything below was run on 2027-01-02 on a cluster with EKS Auto Mode (us-east-2, Kubernetes 1.37), with the
chart 12.7.0 and Gitea 1.27.0. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Install

```
eksdemo install gitea -c demo -P '<a password of 8 characters or more>'
```

In the run the install took 39 seconds. The name of the administrator is `gitea_admin`: Gitea keeps `admin` for
itself, and `--admin-user` changes it. A password shorter than 8 characters is refused before anything is
installed, as Gitea would refuse it later, in a Pod that does not start.

```
» kubectl -n gitea get pods,pvc
NAME                         READY   STATUS
pod/gitea-65b4895b95-w5tlz   1/1     Running

NAME                                         STATUS
persistentvolumeclaim/gitea-shared-storage   Bound
```

Open the UI:

```
kubectl -n gitea port-forward service/gitea-http 3000
open http://localhost:3000
```

## A repository, and Argo CD on it

Inside the cluster, Gitea is `http://gitea-http.gitea.svc.cluster.local:3000`. Create a repository with the
API, from any Pod that has `curl` and `git`:

```
curl -u gitea_admin:<password> -H 'Content-Type: application/json' \
  -d '{"name":"demo","auto_init":true,"default_branch":"main"}' \
  http://gitea-http.gitea.svc.cluster.local:3000/api/v1/user/repos

git clone http://gitea_admin:<password>@gitea-http.gitea.svc.cluster.local:3000/gitea_admin/demo.git
cd demo && mkdir k8s
# write a manifest to k8s/, then:
git add . && git commit -m "a ConfigMap" && git push origin main
```

The clone URL that the UI shows is that same address, since the install sets it as the address of the server.
Then install Argo CD and point an Application at the repository:

```
eksdemo install argo cd -c demo
```

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: from-gitea
  namespace: argocd
spec:
  project: default
  source:
    repoURL: http://gitea-http.gitea.svc.cluster.local:3000/gitea_admin/demo.git
    targetRevision: main
    path: k8s
  destination:
    server: https://kubernetes.default.svc
    namespace: gitops-demo
  syncPolicy:
    automated: {prune: true}
    syncOptions: [CreateNamespace=true]
```

In the run the ConfigMap of the repository was in the cluster 13 seconds after the Application, which read
`Synced Healthy`. A second push changed the ConfigMap after a refresh of the Application.

## What to point out during the demo

* **Nothing leaves the cluster.** No token of a Git host, no webhook from the internet. The repository above is
  public inside the cluster, so Argo CD reads it with no credentials. For a private one, give Argo CD the user
  and the password of Gitea.
* **One Pod is the whole server.** Web UI, API, Git over HTTP and the database.
* **The password is checked.** A request with a wrong password got a 401.

## Clean up

```
eksdemo uninstall argo cd -c demo
eksdemo uninstall gitea -c demo
```

The uninstall deletes the volume claim too, and with it the repositories. In the run nothing was left in the
namespace.

## Good to know

* This is a server for a demo. One Pod with SQLite is not how Gitea runs for a team: see the
  [chart](https://gitea.com/gitea/helm-gitea) for PostgreSQL and more than one replica.
* Gitea notes at the install that sessions are kept in memory. They are lost when the Pod restarts, and you log
  in again.
* `--public`, `--internal` and `-I` expose the web UI and Git over HTTP. Git over SSH is not changed by them.
* On a cluster with a managed node group, install the EBS CSI driver first (`eksdemo install storage ebs-csi`),
  for the volume. The demo was brought up and down there through the [MCP server](mcp.md): the driver, Gitea and
  Argo CD in 250 seconds, 8 Pods ready, and nothing left after it. The repository and the Application above
  were run on EKS Auto Mode.
* Not run: `-I <host>` with an Ingress.
