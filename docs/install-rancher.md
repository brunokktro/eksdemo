# Install Rancher on Amazon EKS

[Rancher](https://www.rancher.com/) manages Kubernetes clusters from one web page. This tutorial installs it on
an EKS cluster for a demo, without a domain name of your own: Rancher answers on the DNS name of a load
balancer, with a certificate it issues itself.

It follows the Rancher guide
[Installing Rancher on Amazon EKS](https://ranchermanager.docs.rancher.com/getting-started/installation-and-upgrade/install-upgrade-on-a-kubernetes-cluster/rancher-on-amazon-eks).
Every command and output below comes from a run on 2026-12-12 in `us-east-1`, with Rancher 2.16.0 on Kubernetes
1.36. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Prerequisites](#prerequisites)
2. [Install the ingress controller and cert-manager](#install-the-ingress-controller-and-cert-manager)
3. [Install Rancher](#install-rancher)
4. [Log in](#log-in)
5. [A host name of your own](#a-host-name-of-your-own)
6. [Uninstall](#uninstall)

## Prerequisites

* An EKS cluster. The run used an EKS Auto Mode cluster: `eksdemo create cluster demo --auto-mode -v 1.36`.
  A cluster with node groups was not run.
* A Kubernetes version that the Rancher version supports. Rancher 2.16.0 supports up to 1.37 and
  `--use-previous` installs Rancher 2.15.3, which supports up to 1.36. Helm refuses a chart on a cluster that is
  too new for it, with a message that names both versions:
  `chart requires kubeVersion: < 1.36.0-0 which is incompatible with Kubernetes v1.36.5`.

## Install the ingress controller and cert-manager

Rancher needs an ingress controller in front of it and cert-manager to issue its certificate.

```bash
eksdemo install ingress nginx -c demo
eksdemo install cert-manager -c demo
kubectl -n ingress-nginx get service ingress-nginx-controller
```

Wait until the Service shows an `EXTERNAL-IP`. It is the DNS name of a Network Load Balancer, and it becomes
the address of Rancher:

```
NAME                       TYPE           EXTERNAL-IP
ingress-nginx-controller   LoadBalancer   k8s-ingressn-ingressn-e0d013244c-4cb46709c1bbe52d.elb.us-east-1.amazonaws.com
```

## Install Rancher

```bash
eksdemo install rancher -c demo -P <bootstrap-password>
```

```
Host name of Rancher: k8s-ingressn-ingressn-e0d013244c-4cb46709c1bbe52d.elb.us-east-1.amazonaws.com (the load balancer of Service "ingress-nginx/ingress-nginx-controller")
...
Rancher is starting at https://k8s-ingressn-ingressn-e0d013244c-4cb46709c1bbe52d.elb.us-east-1.amazonaws.com
```

The command reads the DNS name of the load balancer and gives it to Rancher as its host name. Add `--dry-run`
to see the chart values first. Without cert-manager, or without a load balancer on the ingress controller, the
command stops before it installs anything and says which command is missing.

Rancher answered 52 seconds after the install in one run and 91 seconds in another:

```bash
curl -sk -o /dev/null -w '%{http_code}\n' https://<host name>/ping
```

```
200
```

## Log in

Open the address in a browser. The browser warns about the certificate, because Rancher signed it with its own
certificate authority and no public authority knows it. Accept the warning: this is a demo.

Log in as `admin` with the bootstrap password. Rancher shows the cluster it runs on as `local`. In the run,
checked through the API of Rancher: the dashboard page answered, the login with the bootstrap password was
accepted and a wrong password was refused, the cluster `local` was `active` with the provider `eks` 77 seconds
after the install, and Rancher listed the 3 nodes of the cluster.

> **Note:** for anything beyond a demo, give Rancher a host name of your own with a certificate from a public
> authority, and more than one replica (`--replicas 3`).

## A host name of your own

`--hostname` sets the host name instead of the DNS name of the load balancer. With ExternalDNS installed, the
record that points the name at the load balancer of the ingress controller is created for you:

```bash
eksdemo install external-dns -c demo
eksdemo install rancher -c demo -P <bootstrap-password> --hostname rancher.example.com
```

In the run, with a name in a public hosted zone of the account, the record appeared, `/ping` answered 200 on that
name and the certificate carried it. The login worked a few minutes later: the first attempt, made the moment
`/ping` answered, got no response. The certificate is still the one Rancher issues itself, so the browser still
warns.

Another ingress controller works the same way. Name its IngressClass and the Service that owns its load
balancer: `--ingress-class traefik --load-balancer traefik/traefik`.

Another ingress controller was not run.

## Uninstall

```bash
eksdemo uninstall rancher -c demo
```

Rancher installs more than its own Helm release: other releases (Fleet, the webhook, Turtles), about a hundred
custom resource definitions and a dozen namespaces. The uninstall of its chart leaves most of that in the
cluster, so the command does three things, and says each one:

1. It uninstalls the release of Rancher. The job that the chart runs afterwards fails in Rancher 2.16.0
   (`job rancher-post-delete failed: BackoffLimitExceeded`). The command says so and goes on, because the release
   is gone.
2. It runs the [cleanup job](https://github.com/rancher/rancher-cleanup) that Rancher publishes, which deletes
   the namespaces, the custom resource definitions, the webhooks and the other Helm releases. This is most of the
   time of the uninstall, about 8 minutes.
3. It deletes what that job leaves: the namespaces whose name starts with `cattle-`, and the cluster roles and
   bindings of Rancher and of the Cluster API that Rancher installs.

cert-manager and the ingress controller are not touched.

**On a cluster that is not a demo:** the cleanup job deletes everything Rancher manages in the cluster. Read
[its page](https://github.com/rancher/rancher-cleanup) before you run the uninstall anywhere you want to keep
something of Rancher.

What was measured on 2026-12-25, on a new cluster each time (`us-east-2`, Kubernetes 1.37, EKS Auto Mode, Rancher
2.16.0), with the demo brought up and down through the [MCP server](mcp.md):

| | Left in the cluster after the uninstall |
|---|---|
| `eksdemo` v0.27.0, which uninstalled the chart only | 16 namespaces, 97 custom resource definitions, the Helm releases `fleet-crd` and `rancher-turtles`, 2 webhook configurations, 27 cluster roles |
| The cleanup job of Rancher, run by hand after that (457 seconds) | 2 namespaces, 5 cluster roles and 9 cluster role bindings |
| `eksdemo` v0.28.0 | Nothing: no namespace, custom resource definition, Helm release, webhook configuration, cluster role or binding of Rancher |

With v0.28.0 the three uninstalls of the demo (Rancher, cert-manager and the ingress controller) took 612 seconds.

A second install on the same cluster works after that. In the run, Rancher installed on the cluster that had been
cleaned had its Pods ready 376 seconds after the command, answered `ping`, accepted the login and showed the
cluster `local` as active. Before v0.28.0 a second install over what the chart left did not get ready: 15 minutes
later it still had `helm-operation` Pods in `Error`.

For a demo, deleting the cluster is simpler: `eksdemo delete cluster demo`.
