# Metrics with no agent in the cluster: the managed collector of Amazon Managed Service for Prometheus

Show the metrics of a cluster in a Prometheus workspace with nothing installed in the cluster: no Prometheus,
no agent, no Pod. An
[AWS managed collector](https://docs.aws.amazon.com/prometheus/latest/userguide/AMP-collector-how-to.html)
(a scraper) runs in the AWS side, reaches the cluster through network interfaces in its subnets, and writes to
a workspace of Amazon Managed Service for Prometheus.

`eksdemo create amp-scraper -c <cluster>` does what the console does in several screens:

* Turns on the private endpoint of the API server, with `--enable-private-endpoint`, when the cluster has only
  the public one. The collector reaches the API server from inside the VPC. The public endpoint stays as it is.
* Creates a workspace with the alias `eksdemo-<cluster>`, or uses the one that has it (`--workspace` names
  another).
* Creates the collector in the private subnets of the cluster, with the scrape configuration that AWS offers
  for EKS, or yours with `--scrape-config <file>`. EKS gives the collector an access entry in the cluster.

Everything below was run on 2027-01-02 on a cluster with EKS Auto Mode (us-east-2, Kubernetes 1.37). The
results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Create it

```
eksdemo create amp-scraper -c demo --enable-private-endpoint
```

```
Turning on the private endpoint of the API server of cluster "demo" (about 10 min)...done
Creating the AMP workspace with alias "eksdemo-demo"...done
Creating the collector of cluster "demo", with the default scrape configuration (can take 20+ min)...done
Collector "s-6cfdd900-d268-4a74-ac45-8a7263445f06" is active. Its metrics are in the workspace "ws-cd25eb7f-7934-4c1f-99c1-da036a6fdd7d" (alias "eksdemo-demo"):
https://aps-workspaces.us-east-2.amazonaws.com/workspaces/ws-cd25eb7f-7934-4c1f-99c1-da036a6fdd7d/
```

In the run the command took 923 seconds, the change of the endpoint included, and `kubectl` kept working from
outside the VPC. Without the flag, on a cluster with the public endpoint only, the command stops before it
creates anything and names the flag. `--dry-run` prints the three API calls. In a second run, on a cluster
whose private endpoint was already on, no flag was needed and the collector was active about 10 minutes after
the command.

```
» eksdemo get amp-scraper -c demo
+------------+--------+----------------------------------------+--------------+-----------------------------------------+
|    Age     | Status |                   Id                   |    Alias     |                Workspace                |
+------------+--------+----------------------------------------+--------------+-----------------------------------------+
| 10 minutes | ACTIVE | s-6cfdd900-d268-4a74-ac45-8a7263445f06 | eksdemo-demo | ws-cd25eb7f-7934-4c1f-99c1-da036a6fdd7d |
+------------+--------+----------------------------------------+--------------+-----------------------------------------+
```

## What to point out during the demo

* **Nothing runs in the cluster.** `kubectl get pods -A` has no Pod of Prometheus or of a collector. What the
  cluster has is an access entry for the role of the collector: `aws eks list-access-entries --cluster-name demo`.
* **The metrics are in the workspace.** In the run, a few minutes after the collector was active, `count(up)`
  was 15 targets in 6 jobs (cAdvisor, etcd and the controller manager among them), `apiserver_request_total`
  had 617 series, and a namespace with a sample application had 151 series of its containers.
* **A dashboard reads the same workspace.** Amazon Managed Grafana, or a Grafana in the cluster, with the
  workspace as a Prometheus data source.

A query needs a signed request, for example with [awscurl](https://github.com/okigan/awscurl):

```
awscurl --service aps --region us-east-2 \
  "https://aps-workspaces.us-east-2.amazonaws.com/workspaces/<workspace id>/api/v1/query?query=count(up)"
```

## Clean up

```
eksdemo delete amp-scraper -c demo --delete-workspace
```

Without `--delete-workspace` the workspace stays, with its metrics. In the run the delete took 595 seconds,
nearly all of it the collector, and no collector, workspace or network interface of the collector was left.

`eksdemo delete cluster` deletes the collectors of the cluster first, and waits for them: their network
interfaces are in the subnets of the VPC, which would not be deleted with them there. The workspace stays.

## Good to know

* A cluster has one collector here: a second `create amp-scraper` is refused and names the one that exists.
* The private endpoint stays on after the collector is deleted. Turn it off with
  `aws eks update-cluster-config --name demo --resources-vpc-config endpointPrivateAccess=false`.
* The default configuration reads the control plane and the nodes. In the run the metrics that the sample
  application itself exposes (`http_requests_total`) were not in the workspace: scrape your applications with
  a configuration of your own, given with `--scrape-config`.
* A collector is billed for the samples it collects, and the workspace for what it ingests and keeps:
  see the [pricing](https://aws.amazon.com/prometheus/pricing/).
* Not run: `--scrape-config` with a file, a cluster with a managed node group, and a cluster in private subnets
  of another VPC.
* [Prometheus and Grafana with the Kube Prometheus Stack](install-kube-prometheus.md) is the other way:
  Prometheus in the cluster, which can also write to a workspace.
