# Install Ingress NGINX

[ingress-nginx](https://github.com/kubernetes/ingress-nginx) is an [Ingress controller](https://kubernetes.io/docs/concepts/services-networking/ingress-controllers/) for Kubernetes using [NGINX](https://nginx.org/) as a reverse proxy and load balancer.

> **A retired project.** The Kubernetes project retired Ingress NGINX. Best-effort maintenance ended in March 2026, and there are no more releases, bug fixes or security updates ([announcement](https://kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/)). Installs that exist keep working and the chart is still available, so `eksdemo` still installs it for a demo. For anything that has to stay in production, use the AWS Load Balancer Controller with an ALB (see [Game 2048 with TLS](/docs/install-game-2048.md)), another Ingress controller from the [Kubernetes list](https://kubernetes.io/docs/concepts/services-networking/ingress-controllers/), or [Gateway API](https://gateway-api.sigs.k8s.io/).

1. [Prerequisites](#prerequisites)
2. [Install Ingress NGINX](#install-ingress-nginx-1)
3. [(Optional) Inspect Ingress NGINX Load Balancer](#inspect-ingress-nginx-load-balancer)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

This tutorial requires an EKS cluster with an [IAM OIDC provider configured](https://docs.aws.amazon.com/eks/latest/userguide/enable-iam-roles-for-service-accounts.html) to support IAM Roles for Service accounts (IRSA).

You can use any `eksctl` created cluster or create your cluster with `eksdemo`.

```
» eksdemo create cluster blue
```

See the [Create Cluster documentation](/docs/create-cluster.md) for configuration options.

## Install Ingress NGINX

This section walks through the process of installing Ingress NGINX. The command for performing the installation is:
**`eksdemo install ingress-nginx -c <cluster-name>`**


Let's explore the dry run output with the `--dry-run` flag. The syntax for the command is: **`eksdemo install ingress-nginx -c <cluster-name> --dry-run`**. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install ingress-nginx -c <cluster-name> --dry-run

Helm Installer Dry Run:
+---------------------+--------------------------------------------+
| Application Version | v1.15.1                                    |
| Chart Version       | 4.15.1                                     |
| Chart Repository    | https://kubernetes.github.io/ingress-nginx |
| Chart Name          | ingress-nginx                              |
| Release Name        | ingress-nginx                              |
| Namespace           | ingress-nginx                              |
| Wait                | false                                      |
+---------------------+--------------------------------------------+
Set Values: []
Values File:
---
controller:
  image:
    tag: v1.15.1
  replicaCount: 1
  service:
    annotations:
      service.beta.kubernetes.io/aws-load-balancer-backend-protocol: tcp
      service.beta.kubernetes.io/aws-load-balancer-cross-zone-load-balancing-enabled: "true"
      service.beta.kubernetes.io/aws-load-balancer-scheme: internet-facing
      service.beta.kubernetes.io/aws-load-balancer-type: nlb
    externalTrafficPolicy: Local
serviceAccount:
  name: ingress-nginx
```

From the `--dry-run` output above, you can see four annotations on the service and the `externalTrafficPolicy` set to local. This follows the [AWS deployment instructions](https://kubernetes.github.io/ingress-nginx/deploy/#aws) in the Ingress NGINX install guide.

The `service.beta.kubernetes.io/aws-load-balancer-scheme: internet-facing` annotation is added to make sure the load balancer is Internet facing in case you are running the AWS Load Balancer Controller v2.5.0 with it's default webhook that would make the load balancer internal.

When you are ready to continue, proceed with installing Ingress NGINX. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install ingress-nginx -c <cluster-name>
Downloading Chart: https://github.com/kubernetes/ingress-nginx/releases/download/helm-chart-4.15.1/ingress-nginx-4.15.1.tgz
Helm installing...
2026/12/16 09:32:46 creating 1 resource(s)
2026/12/16 09:32:47 Starting delete for "ingress-nginx-admission" ServiceAccount
2026/12/16 09:32:47 Ignoring delete failure for "ingress-nginx-admission" /v1, Kind=ServiceAccount: serviceaccounts "ingress-nginx-admission" not found
2026/12/16 09:32:47 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:32:49 creating 1 resource(s)
2026/12/16 09:32:49 Starting delete for "ingress-nginx-admission" ClusterRole
2026/12/16 09:32:49 Ignoring delete failure for "ingress-nginx-admission" rbac.authorization.k8s.io/v1, Kind=ClusterRole: clusterroles.rbac.authorization.k8s.io "ingress-nginx-admission" not found
2026/12/16 09:32:49 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:32:50 creating 1 resource(s)
2026/12/16 09:32:50 Starting delete for "ingress-nginx-admission" ClusterRoleBinding
<snip>

  apiVersion: v1
  kind: Secret
  metadata:
    name: example-tls
    namespace: foo
  data:
    tls.crt: <base64 encoded cert>
    tls.key: <base64 encoded key>
  type: kubernetes.io/tls
```

## Inspect Ingress NGINX Load Balancer

The install of Ingress NGINX includes a Kubernetes Service of type `LoadBalancer` that is configured to deploy a NLB. To inspect the load balancer use the `eksdemo get load-balancer` command.

```
» eksdemo get load-balancer
+-----------+--------+----------------------------------+------+-------+-----+-----+
|    Age    | State  |               Name               | Type | Stack | AZs | SGs |
+-----------+--------+----------------------------------+------+-------+-----+-----+
| 2 minutes | active | k8s-ingressn-ingressn-adb2295945 | NLB  | ipv4  |   3 |   2 |
| 6 minutes | active | k8s-game2048-ingress2-dc2f335cd7 | ALB  | ipv4  |   3 |   2 |
+-----------+--------+----------------------------------+------+-------+-----+-----+
* Indicates internal load balancer
```

To view the listener configuration use the `eksdemo get listener -L <load-balancer-name>` command. Replace `<load-balancer-name>` with the name of your load balancer.

```
» eksdemo get listener -L <load-balancer-name>
+------------------+-----------+------------------------+----------------------------------+
|        Id        | Prot:Port | Default Certificate Id |          Default Action          |
+------------------+-----------+------------------------+----------------------------------+
| 66818ac60b4dbcef | TCP:80    | -                      | forward to                       |
|                  |           |                        | k8s-ingressn-ingressn-1e70c6707b |
+------------------+-----------+------------------------+----------------------------------+
| 8af66ce7669db0ef | TCP:443   | -                      | forward to                       |
|                  |           |                        | k8s-ingressn-ingressn-c5635298ed |
+------------------+-----------+------------------------+----------------------------------+
```

The load balancer is configured to listen on both port 80 and port 443. Each port forwards to a different target group. To see more details about the target groups, use the `eksdemo get target-group` command.

```
» eksdemo get target-group
+----------------------------------+------+------------+----------------------------------+
|               Name               | Type | Proto:Port |          Load Balancer           |
+----------------------------------+------+------------+----------------------------------+
| k8s-game2048-service2-6ea699c577 | ip   | HTTP1:80   | k8s-game2048-ingress2-dc2f335cd7 |
| k8s-ingressn-ingressn-1e70c6707b | ip   | TCP:1      | k8s-ingressn-ingressn-adb2295945 |
| k8s-ingressn-ingressn-c5635298ed | ip   | TCP:1      | k8s-ingressn-ingressn-adb2295945 |
+----------------------------------+------+------------+----------------------------------+
```

In the output above the NLB has two target groups of type `ip`, one for port 80 and one for port 443. The AWS Load Balancer Controller registers the IP addresses of the Pods of the controller in them. The first row of `eksdemo get target-group` and the Application Load Balancer in the list of load balancers belong to the Game 2048 of the previous tutorial.