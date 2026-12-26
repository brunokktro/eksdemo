# Cost by namespace with OpenCost

Show what each namespace of a cluster costs, a few minutes after the install, with nothing else installed.
[OpenCost](https://opencost.io/) is the CNCF project for the cost of Kubernetes: it reads what every container
asks for and uses, prices it with the public AWS price list, and adds it up by namespace, workload, label or node.

* `eksdemo install opencost` installs OpenCost with its own data source, the collector. There is no Prometheus,
  no volume and no IAM role.
* The Service is a `ClusterIP` with three ports: the UI on 9090, the API on 9003 and the
  [MCP server of OpenCost](https://opencost.io/docs/integrations/mcp/) on 8081.
* `--prometheus-url` makes OpenCost read a Prometheus that the cluster already has, and creates the
  `ServiceMonitor` that makes that Prometheus scrape OpenCost.

Everything below was run on 2026-12-23 on a real cluster (us-east-2, Kubernetes 1.37, OpenCost 1.122.0, chart
2.5.37). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

![OpenCost in its own namespace of the EKS cluster: you reach the UI and the API, and an AI agent reaches the MCP server, through kubectl port-forward. A Prometheus of the cluster is optional.](images/eksdemo-opencost.png)

*Drawn from what `describe_architecture` of the [MCP server](mcp.md#draw-the-architecture-of-an-application) returns for this application. Source: [`architecture/eksdemo-opencost.drawio`](architecture/eksdemo-opencost.drawio).*

1. [Install](#install)
2. [Read the cost](#read-the-cost)
3. [With a Prometheus you already have](#with-a-prometheus-you-already-have)
4. [Ask an AI agent](#ask-an-ai-agent)
5. [OpenCost or Kubecost](#opencost-or-kubecost)
6. [Clean up](#clean-up)
7. [Good to know](#good-to-know)

## Install

```
eksdemo create cluster demo
eksdemo install opencost -c demo
```

In the run the Deployment was ready 48 seconds after the command. It has two containers, `opencost` and
`opencost-ui`.

## Read the cost

```
kubectl -n opencost port-forward service/opencost 9090 9003
```

Open <http://localhost:9090>. The first numbers take a few minutes: the collector has to see the cluster for a
while before it has something to add up. In the run, three namespaces had a cost 455 seconds after the install.

OpenCost prices what runs in the cluster. On a cluster with nothing but its system namespaces there is little to
look at, so give it an application first, such as the Retail Store sample:

```
eksdemo install example-retail-store -c demo
```

In the runs of 2026-12-25 the namespace `retail-store` had a cost 47 to 82 seconds after the install of OpenCost
on a cluster with node groups, and 203 seconds after it on EKS Auto Mode, which adds nodes for the store first.
Through the [MCP server](mcp.md#demos-one-or-several-as-they-are-or-changed) the store comes with this demo, and
`exclude` leaves it out on a cluster that already has an application.

The same numbers come from the API, which is what a script or a dashboard would call:

```
curl -s 'http://localhost:9003/allocation?window=1d&aggregate=namespace&accumulate=true'
```

Change `aggregate` to `node`, `controller`, `pod` or `label:app` to cut the same cost another way.

## With a Prometheus you already have

The collector keeps its data in the memory of the Pod. For history that survives a restart, point OpenCost to a
Prometheus:

```
eksdemo install kube-prometheus-stack -c demo -P <grafana-password>
eksdemo install opencost -c demo --prometheus-url http://prometheus-prometheus.monitoring:9090
```

In the run, five namespaces had a cost on the first call to the API, because Prometheus already had the usage of
the last minutes. The install created the `ServiceMonitor` named `opencost`, so the cost metrics are also in
Prometheus and can go on a Grafana dashboard.

## Ask an AI agent

OpenCost 1.122 has an MCP server in the same Pod. With the port-forward below, an agent that speaks the Model
Context Protocol can ask for the cost of a namespace or of a workload:

```
kubectl -n opencost port-forward service/opencost 8081
```

Then add `http://localhost:8081` to the agent as a streamable HTTP MCP server. In the run, the server answered the
`initialize` request as `opencost-mcp-server 1.122.0`. It pairs well with the
[MCP server of eksdemo](mcp.md): one says what is installed, the other what it costs.

## OpenCost or Kubecost

Both are in the catalog. They answer the same first question, what each namespace costs, and differ in what
comes with them.

| | `opencost` | `kubecost-eks` |
|---|---|---|
| Who makes it | CNCF project, Apache 2.0 | IBM Kubecost, the bundle that is free on Amazon EKS |
| What the install creates | 1 Deployment | 8 workloads and 4 volumes, 32 GiB the largest |
| IAM role | none | none |
| First numbers in the run | about 8 minutes | about 19 minutes |
| Prices | public AWS price list | public AWS price list, and your own rates with a Cost and Usage Report |
| Savings recommendations, budgets, alerts | no | yes |
| API and MCP server | yes | API |

Which one to show is your call, and the one of the person in front of you. OpenCost has its first numbers sooner
because it does less: it prices what runs and keeps nothing. Kubecost takes longer because it builds and keeps
more: savings recommendations, budgets, alerts and your own rates. Both fit in one meeting when Kubecost is
started ahead of it. The Kubecost tutorial is [here](install-kubecost.md).

## Clean up

```
eksdemo uninstall opencost -c demo
```

In the run, nothing was left in the namespace and no ClusterRole or ClusterRoleBinding of OpenCost remained.

## Good to know

* The prices are the on-demand list prices. Savings Plans, Reserved Instances and Spot discounts are not in
  them, so the total is higher than the bill of an account that has discounts.
* `--nlb`, `--public` and `--ingress-host` expose the UI the way they do for the other applications of the
  catalog. OpenCost has no login, so keep it behind `kubectl port-forward` unless the load balancer is internal.
  In a run with `--ingress-host`, the AWS Load Balancer Controller, ExternalDNS and a certificate of
  `eksdemo create acm-certificate`, the page answered over HTTPS 132 seconds after the install, and port 80
  redirected to it. ExternalDNS of eksdemo never deletes a record: remove the ones of the Ingress with
  `eksdemo delete dns-record <name> -z <zone> -A`.
* The name of the cluster in the reports is the name of the EKS cluster.
