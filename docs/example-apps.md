# Real applications for a demo: an online store and .NET

The 2048 game shows that a cluster works. To talk with an application team, something that looks like their
workload works better: several services, databases, a storefront, a .NET application. Three examples do that,
each with one command:

| Command | What you get | Pods | Ready in |
|---|---|---|---|
| `eksdemo install example-retail-store` | The [Retail Store Sample App](https://github.com/aws-containers/retail-store-sample-app): a storefront, 5 services in Java, Go and Node.js, and their databases | 10 | 1 to 3 minutes |
| `eksdemo install example-dotnet` | The [ASP.NET Core sample](https://github.com/dotnet/dotnet-docker/tree/main/samples) of Microsoft, the same application on Linux x86, Graviton and Windows nodes | 1 | 10 to 30 seconds on Linux, under a minute on Windows |
| `eksdemo install example-nopcommerce` | [nopCommerce](https://www.nopcommerce.com/), a complete store in .NET with a PostgreSQL database, installed with sample products | 1, with 3 containers | 2 minutes |

The three commands are in `eksdemo` since v0.22.0.

Every command and output below comes from a run on 2026-12-12 on two clusters: one with managed node groups on
Kubernetes 1.35 (x86, Graviton and Windows Server nodes) and one on EKS Auto Mode with Kubernetes 1.36. The
results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [How the three are reached](#how-the-three-are-reached)
2. [Retail Store Sample App](#retail-store-sample-app)
3. [ASP.NET Core on Linux, Graviton and Windows](#aspnet-core-on-linux-graviton-and-windows)
4. [nopCommerce](#nopcommerce)
5. [Clean up](#clean-up)
6. [Applications that were evaluated and left out](#applications-that-were-evaluated-and-left-out)

## How the three are reached

The three commands have the same flags to choose who can open the application:

| Flag | Result |
|---|---|
| none | A Service of type ClusterIP. Nothing is exposed, you open it with `kubectl port-forward` |
| `--public` | An internet-facing load balancer in front of the Service |
| `--nlb` | An internet-facing Network Load Balancer. On a cluster with node groups it needs `eksdemo install aws-lb-controller` first |
| `--internal` | With `--nlb` or `-I`, the load balancer is internal: it has private addresses only, and is reached from the VPC and the networks connected to it. Alone, a Service of type LoadBalancer with an internal load balancer. See [an internal load balancer](install-game-2048.md#an-internal-load-balancer) |
| `-I <host name>` | An Ingress with TLS on that host name. See [Game 2048 with TLS](install-game-2048.md) for the certificate and the DNS record, the steps are the same |

On EKS Auto Mode `--public` and `--nlb` create the same Network Load Balancer and nothing has to be installed
first.

> **Open to the internet:** with `--public`, `--nlb` or `-I` anyone who has the address can open the store. These
> are demo applications with sample passwords inside the cluster. Uninstall them when the demo ends.

> **Clusters with Windows nodes:** use `--nlb` there, not `--public`. Without the AWS Load Balancer Controller,
> `--public` creates a Classic Load Balancer that also sends requests through the Windows nodes, and those
> requests time out: in the run, 8 of 20 requests to the store were lost that way, and none with `--nlb`. See
> [issue 39](https://github.com/brunokktro/eksdemo/issues/39).

## Retail Store Sample App

```bash
eksdemo install example-retail-store -c demo
kubectl -n retail-store get pods
```

```
NAME                              READY   STATUS    RESTARTS   AGE
carts-d69cc96d8-blfhl             1/1     Running   0          63s
carts-dynamodb-569649679d-876z6   1/1     Running   0          63s
catalog-86b7dc8f84-qbwzb          1/1     Running   1          63s
catalog-mysql-0                   1/1     Running   0          63s
checkout-794548fbb9-hvbvb         1/1     Running   0          63s
checkout-redis-775878bbfb-h5l9x   1/1     Running   0          63s
orders-6d944b4c97-4lq94           1/1     Running   0          63s
orders-postgresql-0               1/1     Running   0          63s
orders-rabbitmq-0                 1/1     Running   0          63s
ui-d8d9cd7f4-6mqk9                1/1     Running   0          63s
```

The 10 Pods were ready 63 seconds after the install on the cluster with node groups, and 185 seconds after it
on Auto Mode, which had to add a node first. A service that starts before its database restarts once or twice,
as `catalog` did above. That is how the application is published and it settles by itself.

| Pod | What it is | Its data |
|---|---|---|
| `ui` | The storefront, in Java | none |
| `catalog` | Product catalog API, in Go | `catalog-mysql` (MySQL) |
| `carts` | Shopping cart API, in Java | `carts-dynamodb` (DynamoDB Local) |
| `checkout` | Checkout API, in Node.js | `checkout-redis` (Redis) |
| `orders` | Orders API, in Java | `orders-postgresql` (PostgreSQL) and `orders-rabbitmq` (RabbitMQ) |

Open the store:

```bash
kubectl -n retail-store port-forward service/ui 8080:80
```

Then browse to `http://localhost:8080`. Pick a product, add it to the cart and go through the checkout: the
form comes filled with a sample address and a sample card, and the last page shows the number of the order.
An order placed that way went through the five services in the run. The page `http://localhost:8080/topology`
shows each service, whether it is healthy and which database it uses, which is a good picture to explain the
application.

With a load balancer instead:

```bash
eksdemo install example-retail-store -c demo --public
kubectl -n retail-store get service ui
```

The store answered through the load balancer 159 seconds after the install on the cluster with node groups and
273 seconds after it on Auto Mode. Most of that time is the load balancer being created and its name reaching
DNS.

What `eksdemo` installs is the `kubernetes.yaml` of release 1.6.3 of the application, with four changes: the
`ui` Service is private unless you ask for a load balancer (upstream always creates one), an Ingress is added
with `-I`, Redis comes from Amazon ECR Public like the other images, and every Pod selects Linux nodes. The
last one was found in this run: on the cluster with a Windows node group, 5 of the 10 Pods were scheduled on
the Windows node and never started.

> **The data does not survive:** the databases run in Pods without volumes. Orders and carts are lost when
> those Pods are replaced. It is a demo store, not a place to keep data.

## ASP.NET Core on Linux, Graviton and Windows

One small application, published by Microsoft for every platform that EKS has. Its page shows where it runs,
and `/Environment` returns the same as JSON:

```bash
eksdemo install example-dotnet -c demo
kubectl -n dotnet port-forward service/dotnet 8080:80
curl -s localhost:8080/Environment
```

```json
{"runtimeVersion":".NET 10.0.12","osVersion":"Alpine Linux v3.24","osArchitecture":"X64","user":"app","processorCount":2,"totalAvailableMemoryBytes":201326592,"memoryLimit":268435456,"memoryUsage":39882752,"hostName":"dotnet-8cd6ff959-44v5n"}
```

Two things to point at. `user` is `app`: the image does not run as root. And `memoryLimit` is 268435456
bytes, the 256Mi limit of the Pod: .NET reads the limit of the container and sizes its memory from it
(`totalAvailableMemoryBytes` is 75% of the limit), with no setting in the application.

The flags choose the nodes:

| Command | Nodes | What `/Environment` showed |
|---|---|---|
| `eksdemo install example-dotnet -c demo` | Any Linux node | `Alpine Linux v3.24`, `X64` or `Arm64` depending on the node |
| `... --arch amd64` | Linux x86 | `Alpine Linux v3.24`, `X64` |
| `... --arch arm64` | Linux on Graviton | `Alpine Linux v3.24`, `Arm64` |
| `... --os windows` | Windows Server 2022 | `.NET 10.0.12`, `Microsoft Windows 10.0.20348`, `X64` |
| `... --os windows --windows-version 2025` | Windows Server 2025 | `.NET 11.0.1`, `Microsoft Windows 10.0.26100`, `X64` |

It is the same image tag for Linux x86, Graviton and Windows Server 2022, `aspnetapp-10.0`: the registry gives
each node the build for its platform. Windows Server 2025 uses `aspnetapp-11.0`, because .NET 11 is the first
version that Microsoft publishes for it. That is why there is no version flag.

For the Windows nodes, see [Windows containers](windows-containers.md). In the run the Pod was ready 6 to 11
seconds after the install on the Linux nodes of the cluster with node groups, and 40 to 47 seconds after it on
the Windows nodes, image pull included. On Windows, `/Environment` shows `user` as `ContainerUser` and
`memoryLimit` as 0: the limit of the Pod is applied, but .NET does not report it there.

> **Graviton on Auto Mode:** the built-in node pool `general-purpose` only launches x86 nodes, so with
> `--arch arm64` the Pod stays `Pending` until the cluster has a node pool that allows `arm64`. In the run, the
> Pod started 161 seconds after a pool like the one in
> [Your own NodePool](auto-mode.md#your-own-nodepool-graviton-on-spot) was created, without the taint.

## nopCommerce

A store that an application team recognizes: catalog, cart, checkout, customers and an administration
area, written in .NET 10, on Linux. The password of the administrator is the only thing to choose:

```bash
eksdemo install example-nopcommerce -c demo -P <admin-password>
kubectl -n nopcommerce rollout status deployment/nopcommerce
kubectl -n nopcommerce port-forward service/nopcommerce 8080:80
```

The store is at `http://localhost:8080`, with sample products. The administration area is at
`http://localhost:8080/admin`: log in with `admin@example.com` (or the address given with `--admin-email`) and
the password of the install.

**It installs itself.** nopCommerce has no unattended installation: the first visit shows a form that asks
for the database and the administrator, and the store only exists after someone sends it. The Pod has a
container named `install` that sends that form with the same fields a person would fill, and then asks for the
restart that the form ends with. The Deployment is ready only after that, so `rollout status` returning means
that the store can be opened:

```
$ kubectl -n nopcommerce logs deployment/nopcommerce -c install
Sending the installation form of nopCommerce...
nopCommerce is installed. Waiting for the store to restart...
The store is ready.

$ kubectl -n nopcommerce get pods
NAME                           READY   STATUS    RESTARTS   AGE
nopcommerce-594fdb56cf-tpgsx   3/3     Running   1          110s
```

The restart in that output is the one that ends the installation. In the run the store was ready 110 seconds
after the install command the first time, and 69 seconds after it when the node already had the images. While
it starts, the store used about 1 vCPU, and then 410 to 460 MiB of memory.

**One Pod, on purpose.** The store, its PostgreSQL database and the installer are three containers of the same
Pod. nopCommerce keeps the answers of the form in a file next to the application. With the database in another
Pod, a new store Pod would show the form again in front of a database that is already filled, and the store
would stay broken. In one Pod they start and end together: in the run, the Pod was deleted and 72 seconds
later the store answered again (52 seconds in a second run), installed, with the sample products and without
the orders and customers of before. The Pod asks Karpenter and Auto Mode not to replace it while they consolidate nodes
(`karpenter.sh/do-not-disrupt`), so that it does not happen in the middle of a demo.

**The address of the store.** nopCommerce writes its links and the addresses of its images with the host name
of the visitor, and keeps them in a cache. Two things follow:

- Open the store one way at a time: the port-forward above, or the load balancer, or the host name of `-I`. A
  second way gets pages with the addresses of the first one while they are in the cache.
- The two banners of the home page are sample content written at the installation, with the address of the
  store at that moment: `http://localhost:8080`, the port-forward above, or the host name of `-I`. Behind
  `--public` or `--nlb` those two banners still link to `localhost:8080`. The products, the menus and the
  administration area follow the visitor.
- Behind a public load balancer, the first visitor may not be you. In the run, 1 of the 10 images of the home
  page carried the public IP address of the load balancer instead of its name, which is how a scanner of the
  internet had asked for it seconds after it was created. The image still loaded.
- With `-I`, TLS ends at the load balancer and the store sees plain http. It writes its links and image
  addresses with `http://` and the load balancer redirects each one to https (301). In the run, the pages,
  the images and the administrator login worked that way.

For the same reason nothing in the Pod opens a page of the store before you do: the installer and the readiness
probe only check that the form is gone and that the port answers. An earlier version of this example checked
the home page, and the store came up with its images pointing to `localhost`.

> **Sample passwords and Docker Hub:** the database only listens inside the Pod, with a sample password. The
> image of nopCommerce comes from Docker Hub, the only one of the three examples that does, and Docker Hub
> limits pulls without a login.

## Clean up

```bash
eksdemo uninstall example-retail-store -c demo
eksdemo uninstall example-dotnet -c demo
eksdemo uninstall example-nopcommerce -c demo
```

Each uninstall removed everything the install created, including the load balancer when there was one. The
empty namespaces stay, like with the other applications of the catalog.

## Applications that were evaluated and left out

| Application | Why not |
|---|---|
| [eShopOnContainers](https://github.com/dotnet-architecture/eShopOnContainers) | Archived by Microsoft. Its last release is from February 2023 |
| [eShop](https://github.com/dotnet/eShop) | The replacement of eShopOnContainers, built on .NET Aspire. It publishes no container images and no Kubernetes manifests, so there is nothing to install without building it first |
