# Install Game 2048 Example Application with TLS using an ACM Certificate

`eksdemo` makes it extremely easy to install applications from it’s extensive application catalog in your EKS clusters. In this section we will walk through the installation of the Game 2048 example application with TLS using an AWS Certificate Manager (ACM) certificate.

1. [Prerequisites](#prerequisites)
2. [Install Game 2048 Example Application](#install-game-2048-example-application) — Will use optional configuration flags to specify an Ingress with TLS
3. [(Optional) Game 2048 Installation Configurations](#Optional-game-2048-installation-configurations) — How to deploy without a Hosted Zone using CLB or NLB

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

Click on the name of the prerequisites in the list below for a link to detailed instructions.

* [ACM Certificate](/docs/create-acm-cert.md) — A publicly trusted certificate is required to access the Game 2048 example application securely over TLS easily with your web browser of choice. If you don’t have a Hosted Zone configured in Route 53, you can skip this section and deploy the application insecurely over HTTP.
* [AWS Load Balancer Controller](/docs/install-awslb.md) — The Game 2048 example application includes an `Ingress` resource that instructs the AWS Load Balancer Controller to provision an ALB that will enable access to the application over the Internet.
* [ExternalDNS](/docs/install-edns.md) — ExternalDNS will add a DNS record to your Route 53 Hosted Zone for the Game 2048 application. 

### Install Game 2048 Example Application

The [Game 2048](https://play2048.co/) example application is included as [part of the EKS documentation](https://docs.aws.amazon.com/eks/latest/userguide/alb-ingress.html#application-load-balancer-sample-application) to test and validate the successful deployment of the AWS Load Balancer Controller. The install of the Game 2048 example application includes an `Ingress` resources that instructs the AWS Load Balancer Controller to provision an ALB that will enable access to the application over the Internet.

In this section we will walk through the process of installing the Game 2048 example application. The command for performing the installation is **`eksdemo install example-game-2048 -c <cluster-name>`**

Let’s learn a bit more about the command and it’s options before we continue by using the `-h` help shorthand flag.

```
» eksdemo install example-game-2048 -h
Install example-game-2048

Usage:
  eksdemo install example-game-2048 [flags]

Aliases:
  example-game-2048, example-game2048, example-2048

Flags:
  -c, --cluster string         cluster to install application (default: the only cluster of the Region, or the one of the current kubeconfig context)
      --dry-run                don't install, just print out all installation steps
  -h, --help                   help for example-game-2048
      --ingress-class string   name of IngressClass (default "alb")
  -I, --ingress-host string    hostname for Ingress with TLS (default is Service of type ClusterIP)
      --internal               use an internal load balancer: reached from the VPC and the networks connected to it, not from the internet (alone, a Service of type LoadBalancer)
  -n, --namespace string       namespace to install (default "game-2048")
  -X, --nginx-pass string      basic auth password for admin user (only valid with --ingress-class=nginx)
      --nlb                    expose with an NLB (when not using Ingress): internet-facing, or an internal NLB with --internal
      --public                 expose with an internet-facing Service of type LoadBalancer (default is ClusterIP, reach it with kubectl port-forward)
      --replicas int           number of replicas for the deployment (default 1)
      --runtime-class string   RuntimeClass of the Pods, for example "isolated-sandbox" to run each Pod in its own Nitro Sandbox on an EKS Auto Mode cluster
      --target-type string     target type when deploying NLB or ALB Ingress (default "ip")
      --use-previous           use previous working chart/app versions (""/"stable")
  -v, --version string         application version (default "stable")

Global Flags:
      --no-color         don't color the YAML of --dry-run (colors are only used on a terminal; the NO_COLOR variable does the same)
      --profile string   use the specific profile from your credential file
      --region string    the region to use, overrides config/env settings
```

You’ll notice above there is an optional `--ingress-host` flag with a `-I` shorthand version of the flag. For this application and others that have external access, `eksdemo` defaults to a Service of type `ClusterIP`, which is not reachable from outside the cluster. If you have a Hosted Zone configured in Route 53, you will include the Ingress Host flag with the fully qualified domain name for the application, like `-I game2048.example.com`.

Since Game 2048 is included in the EKS documentation as a manifest file, let’s use the the `--dry-run` flag to understand how the application will be installed. **Replace `example.com` with your Hosted Zone.**

```
» eksdemo install example-game-2048 -c blue -I game2048.example.com --dry-run

Manifest Installer Dry Run:
---
apiVersion: apps/v1
kind: Deployment
metadata:
  namespace: game-2048
  name: deployment-2048
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: app-2048
  replicas: 1
  template:
    metadata:
      labels:
        app.kubernetes.io/name: app-2048
    spec:
      initContainers:
      - image: public.ecr.aws/nginx/nginx:stable
        name: fetch-game
        command:
        - sh
        - -c
        - curl -fsSL --retry 5 --retry-delay 3 https://codeload.github.com/gabrielecirulli/2048/tar.gz/478b6ec346e3787f589e4af751378d06ded4cbbc | tar -xz --strip-components=1 -C /game
        volumeMounts:
        - name: game
          mountPath: /game
      containers:
      - image: public.ecr.aws/nginx/nginx:stable
        name: app-2048
        ports:
        - containerPort: 80
        volumeMounts:
        - name: game
          mountPath: /usr/share/nginx/html
          readOnly: true
      volumes:
      - name: game
        emptyDir: {}
---
apiVersion: v1
kind: Service
metadata:
  namespace: game-2048
  name: service-2048
  annotations:
    {}
spec:
  ports:
    - port: 80
      targetPort: 80
      protocol: TCP
  type: ClusterIP
  selector:
    app.kubernetes.io/name: app-2048
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  namespace: game-2048
  name: ingress-2048
  annotations:
    alb.ingress.kubernetes.io/listen-ports: '[{"HTTP": 80}, {"HTTPS":443}]'
    alb.ingress.kubernetes.io/scheme: internet-facing
    alb.ingress.kubernetes.io/ssl-redirect: '443'
    alb.ingress.kubernetes.io/target-type: ip
spec:
  ingressClassName: alb
  rules:
    - host: game2048.example.com
      http:
        paths:
        - path: /
          pathType: Prefix
          backend:
            service:
              name: service-2048
              port:
                number: 80
  tls:
  - hosts:
    - game2048.example.com
```

The dry run output is different from the previous example and simply displays the manifest to be installed. When a Helm chart is not available for an application, the manifest is included in the EKS binary. The manifest is stored as a template and is rendered dynamically each time `eksdemo` is run and can change significantly depending on the flags used. You can run the command again without the `-I` flag to see how the Service object type is changed to `LoadBalancer` and the Ingress resource is removed.

One of the benefits of using a Helm chart is that applications can be easily managed and uninstalled. A powerful feature of `eksdemo` is that all applications are installed as Helm charts even if the application is only available as a manifest. Since `eksdemo` bundles Helm as a library, it dynamically generate a Helm chart in memory from the manifest files before deploying the application.

Now that you know how a manifest install works, let’s install the Game 2048 example application. **Replace `example.com` with your Hosted Zone.**

```
» eksdemo install example-game-2048 -c blue -I game2048.example.com
Helm installing...
2026/12/16 09:29:33 creating 1 resource(s)
2026/12/16 09:29:34 creating 3 resource(s)
Using chart version "n/a", installed "example-game-2048" version "stable" in namespace "game-2048"
```

Let’s check the status of all three of our installed applications, understanding that they are all installed as Helm charts.

```
» eksdemo get application -c blue
+-------------------+--------------+---------+----------+--------+
|       Name        |  Namespace   | Version |  Status  | Chart  |
+-------------------+--------------+---------+----------+--------+
| aws-lb-controller | awslb        | v3.7.1  | deployed | 3.7.1  |
| example-game-2048 | game-2048    | stable  | deployed | n/a    |
| external-dns      | external-dns | v0.24.0 | deployed | 1.24.0 |
+-------------------+--------------+---------+----------+--------+
```

The Ingress resource that is created as part the Game 2048 example application install will trigger the AWS Load Balancer Controller to create an ALB. This will take a few minutes to provision. You can check on the status of the ALB by using the **`eksdemo get load-balancer`** command. For this command, the `-c <cluster-name>` flag is optional, and if used it will filter the query to ELB’s in the same VPC as the `blue` EKS cluster.

```
» eksdemo get load-balancer -c blue
+----------+--------+----------------------------------+------+-------+-----+-----+
|   Age    | State  |               Name               | Type | Stack | AZs | SGs |
+----------+--------+----------------------------------+------+-------+-----+-----+
| 1 minute | active | k8s-game2048-ingress2-dc2f335cd7 | ALB  | ipv4  |   3 |   2 |
+----------+--------+----------------------------------+------+-------+-----+-----+
* Indicates internal load balancer
```

If the state shows as `provisioning`, wait a moment and run the command again.

Next let’s confirm that ExternalDNS has created a Route 53 resource record for our application. The command to query Route 53 records is **`eksdemo get dns-records --zone <zone-name>`.** `eksdemo` has a lot of shorthand aliases for commands and flags and you can discover these by using the `--help` flag on any command. For the `get dns-records` command we’ll use the command alias `dns` and for the `--zone` flag, we’ll use the shorthand `-z`.

**Replace `example.com` with your Hosted Zone.**

```
» eksdemo get dns -z example.com
+-----------------------------------------------+-------+----------------------+
|                     Name                      | Type  |        Value         |
+-----------------------------------------------+-------+----------------------+
| example.com                                   | NS    | ns-1605.awsdns-08... |
|                                               |       | ns-141.awsdns-17.... |
|                                               |       | ns-944.awsdns-54.... |
|                                               |       | ns-1075.awsdns-06... |
| example.com                                   | SOA   | ns-1605.awsdns-08... |
|                                               |       | awsdns-hostmaster... |
|                                               |       | 1 7200 900 120960... |
| _5bfd226fb6d6c96ac664c9bab3629ee5.example.com | CNAME | _845988a951df17bb... |
| a-game2048.example.com                        | TXT   | "heritage=externa... |
| aaaa-game2048.example.com                     | TXT   | "heritage=externa... |
| game2048.example.com                          | A     | k8s-game2048-ingr... |
| game2048.example.com                          | AAAA  | k8s-game2048-ingr... |
+-----------------------------------------------+-------+----------------------+
```

We can see that an `A` record has been created for `game2048.example.com` that points to the DNS name of the ALB. Next open your web browser and enter `https://game2048.example.com` (**replace `example.com` with your Hosted Zone**) to load your Game 2048 example application!

![Game 2048 Screenshot](/docs/images/game-2048-screenshot.jpg "Game 2048 Screenshot")

Congratulations! You’ve successfully deployed the Game 2048 example application over HTTPS with a publicly trusted certificate!

NOTE: It’s possible you may have to wait for DNS to propagate. The time depends on your local ISP and operating system. If you get a DNS resolution error, you can wait and try again later. Or if you’d like to troubleshoot a bit further, see [Checking DNS responses from Route 53](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/dns-test.html).

Tips:

* Wait a minute or two after the Route 53 A record is created before querying on your computer. I’ve found that if I perform a lookup too fast before DNS has propagated, the operating system can cache the response for some time.
* On my Mac I’ve found that `dig` will directly query the local name servers and will have the latest data and `nslookup` will use the host cache that can have stale data.
* If you believe your DNS cache is to blame, consider this article [How to Flush DNS Cache: Windows and Mac](https://constellix.com/news/how-to-flush-dns-cache-windows-mac).

## (Optional) Game 2048 Installation Configurations

If you don’t have a Hosted Zone or want to deploy the Game 2048 example application unencrypted over HTTP, you can run the command without the `--ingress-host` flag or `-I` shorthand flag: **`eksdemo install example-game-2048 -c blue`**

By default, the application is deployed with a Service of type `ClusterIP` and nothing is exposed to the internet. Reach it from your machine with **`kubectl -n game-2048 port-forward service/service-2048 8080:80`** and browse to `http://localhost:8080`. There are a number of flags that allow you to choose more options:

```
Flags:
      --ingress-class string   name of IngressClass (default "alb")
  -I, --ingress-host string    hostname for Ingress with TLS (default is Service of type ClusterIP)
  -X, --nginx-pass string      basic auth password for admin user (only valid with --ingress-class=nginx)
      --nlb                    expose with an internet-facing NLB (when not using Ingress)
      --public                 expose with an internet-facing Service of type LoadBalancer (default is ClusterIP, reach it with kubectl port-forward)
      --target-type string     target type when deploying NLB or ALB Ingress (default "ip")
```

To expose the application unencrypted to the internet with a Classic Load Balancer (CLB), add the `--public` flag: **`eksdemo install example-game-2048 -c blue --public`**

To expose the application unencrypted as a Service using an NLB in Instance mode, the command is:
**`eksdemo install example-game-2048 -c blue --nlb --target-type instance`**

To expose the application encrypted as an Ingress using Nginx Ingress, the command is:
**`eksdemo install example-game-2048 -c blue -I game2048.example.com --ingress-class nginx`**

If exposing using a Service and NLB, you will need to have AWS Load Balancer Controller installed. If exposing using an Ingress, you will need to have the Ingress Controller and ExternalDNS installed. Also, if using an IngressClass other than `alb`, you will need to have cert-manager installed.

## An internal load balancer

`--internal` gives the application an internal load balancer: it has private addresses only, and is reached
from the VPC and from the networks connected to it (a VPN, a peering, a transit gateway), not from the internet.
It is for a demo of something that should not be public, a registry or an admin page, on a cluster whose
audience is inside the network. Every application with `--ingress-host`, `--nlb` and `--public` has it.

| Command | Load balancer |
|---|---|
| `eksdemo install example-game-2048 -c blue -I game.example.com --internal` | An internal Application Load Balancer, with the certificate and the DNS record as before |
| `eksdemo install example-game-2048 -c blue --nlb --internal` | An internal Network Load Balancer |
| `eksdemo install example-game-2048 -c blue --internal` | A Service of type LoadBalancer with an internal load balancer |

The run of 2027-01-02, on a cluster with a managed node group and the AWS Load Balancer Controller (us-east-2,
Kubernetes 1.37), with the game, podinfo, kube-ops-view, Argo CD and Harbor:

| Check | Result |
|---|---|
| Control: the Ingress without the flag | `internet-facing`, and the game answered 200 from outside the VPC |
| The Ingress with `--internal` | An internal ALB. The name resolved to private addresses only. 200 from a Pod of the VPC, and no answer from outside |
| `--internal` alone | An internal Network Load Balancer, which the controller creates for the Service. 200 from a Pod of the VPC, and no answer from outside |
| `--internal --nlb` | An internal Network Load Balancer, 200 from a Pod of the VPC |
| Argo CD with `--internal` | An internal load balancer. Its Service had no annotation for the load balancer before this version |
| Harbor with `-I <host> --internal` | An internal Application Load Balancer. The API of Harbor answered 200 over HTTPS from a Pod of the VPC, with its certificate checked, and did not answer from outside |

The DNS record of an internal load balancer is still in the public hosted zone, when that is the zone
ExternalDNS writes to: the name is public, and it resolves to private addresses.

`--internal` is refused with `--public`, which asks for the opposite, and with an Ingress class other than
`alb`: with Ingress NGINX the load balancer is the one of the ingress controller, and its scheme is set where
that controller is installed.
