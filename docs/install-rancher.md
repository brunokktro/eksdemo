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
custom resource definitions and a dozen namespaces. The uninstall removes Rancher and prints what it leaves.

In the runs of this tutorial the command removed Rancher (no Rancher pod, and the address answered 404) after
about 70 seconds, and the job that the chart runs afterwards failed:

```
The release of Rancher is deleted. The job that its chart runs afterwards failed, which is known for this
version: failed uninstalling chart: uninstallation completed with 1 error(s): 1 error occurred:
	* job rancher-post-delete failed: BackoffLimitExceeded
```

Since v0.27.0 the command says so and ends without an error, because the release is gone: before, it ended with
that error, which stopped a script or an agent that was removing the ingress controller and cert-manager next.

The job of the chart that removes the other components fails on the Turtles one. Left in the cluster: 16
namespaces, 97 custom resource definitions and the Helm releases `fleet-crd` and `rancher-turtles`. The same
happened with `helm uninstall` on a Rancher installed with `helm install`, so it comes from the chart of
Rancher 2.16.0, not from `eksdemo`.

Do not install Rancher again over what is left. In the run of 2026-12-24 a second install on the same cluster
returned in 30 seconds and, 15 minutes later, still had `helm-operation` Pods in `Error` in the namespace
`cattle-system`. Run the cleanup job below first, or use a new cluster.

To remove everything, Rancher publishes a [cleanup job](https://github.com/rancher/rancher-cleanup). Read its
page first: it deletes everything Rancher manages in the cluster.

```bash
kubectl create -f https://raw.githubusercontent.com/rancher/rancher-cleanup/v1.1.1/deploy/rancher-cleanup.yaml
kubectl -n kube-system wait job/cleanup-job --for=condition=complete --timeout=20m
kubectl delete -f https://raw.githubusercontent.com/rancher/rancher-cleanup/v1.1.1/deploy/rancher-cleanup.yaml
```

In the run the job took a little over 7 minutes and removed every custom resource definition and Helm release
of Rancher. It left two namespaces, which the command below removes. cert-manager and the ingress
controller were not touched.

```bash
kubectl delete namespace cattle-local-user-passwords cattle-ui-plugin-system
```

For a demo, deleting the cluster is simpler: `eksdemo delete cluster demo`.
