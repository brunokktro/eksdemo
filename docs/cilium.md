# Network policy and flows with Cilium and Hubble

Show a network policy that says more than a Kubernetes NetworkPolicy can: who may call a service by its labels,
which HTTP requests the caller may make, and which DNS name on the internet a Pod may reach. Then show, flow by
flow, what was let through and what was dropped, and why.

[Cilium](https://cilium.io/) puts small programs in the Linux kernel of each node, with
[eBPF](https://ebpf.io/what-is-ebpf/), at the points where the packets of a Pod pass. They decide what a packet may
do from the identity of the Pod, which Cilium derives from its labels, so a rule does not name an address.
[Hubble](https://docs.cilium.io/en/stable/observability/hubble/) is the part of Cilium that records what those
programs saw.

* `eksdemo install cilium --hubble` installs Cilium next to the Amazon VPC CNI, in the mode that Cilium calls
  [chaining](https://docs.cilium.io/en/stable/installation/cni-chaining-aws-cni/). The VPC CNI goes on giving each
  Pod an address of the VPC, and Cilium attaches its programs to the network device of the Pod. Nothing that
  already runs in the cluster changes. `--hubble` adds Hubble Relay, which answers for the whole cluster, and the
  Hubble UI.
* `eksdemo install example-cilium` creates three small services in the namespace `cilium-demo`, a `client`, a
  `frontend` and a `backend` that the frontend calls, and two policies.

Everything below was run on 2026-12-26 on a real cluster (us-east-2, Kubernetes 1.37, three `m5.xlarge` nodes in
a managed node group with Amazon Linux 2023 and the Amazon VPC CNI v1.23.4, Cilium 1.20.6). The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install cilium -c demo --hubble
kubectl -n kube-system get pods -l 'k8s-app in (cilium, hubble-relay, hubble-ui)'
```

In the runs the command returned after 17 and 18 seconds, and one agent on each of the three nodes, Hubble Relay
and the Hubble UI were ready a few seconds later. On a cluster that already runs something, the install ends with
a line like this one:

```
4 Pod(s) started before Cilium, so its policies do not apply to them and Hubble does not see them until they
restart: before (2), kube-system (2). Restart the ones you want under Cilium, for example with
`kubectl -n <namespace> rollout restart deployment`
```

Cilium is called when a Pod gets its network. A Pod that was already running keeps the network it has: it works,
and no policy of Cilium applies to it. In the run, the two Pods of a namespace that was there before the install
had no endpoint of Cilium, and the four Pods of the example, created after it, had one each. The install does not
restart the Pods of somebody else. It tells you which namespaces, and you choose.

Install the sample:

```
eksdemo install example-cilium -c demo
kubectl -n cilium-demo get pods,ciliumnetworkpolicies
```

The Pods were ready 12 and 14 seconds after the command. There are two policies:

| Policy | Applies to | What it says |
|---|---|---|
| `backend` | the Pods with the label `app=backend` | Only the Pods with `app=frontend` may call port 9898, and only with `POST /echo` and `GET /version` |
| `frontend` | the Pods with the label `app=frontend` | It may call the backend, ask the DNS server of the cluster, and reach `aws.amazon.com` on port 443. Nothing else leaves it |

The client has no policy. It is the one that tries what is not allowed.

## Who may call, by identity

The client calls the frontend, which calls the backend. Then the client tries the backend directly:

```
kubectl -n cilium-demo exec deploy/client -- curl -s -X POST -d hello http://frontend:9898/echo
kubectl -n cilium-demo exec deploy/client -- curl -s -m 5 http://backend:9898/version
```

The first one answered `200` through the two hops. The second one timed out: the packet was dropped at the node of
the backend, because the labels of the client are not the ones the policy names. No address is in the rule, so it
holds when the Pods are replaced and get new addresses.

## What may be asked, by HTTP request

The frontend is allowed to call the backend. Ask for something the policy does not list:

```
kubectl -n cilium-demo exec deploy/frontend -- curl -s -o /dev/null -w '%{http_code}\n' http://backend:9898/version
kubectl -n cilium-demo exec deploy/frontend -- curl -s -o /dev/null -w '%{http_code}\n' http://backend:9898/env
```

`200` for `/version`, and `403` for `/env`, which on this image prints the environment of the Pod. The connection
is the same in both. What differs is the request, which a proxy that Cilium runs on each node reads. A Kubernetes
NetworkPolicy stops at the port.

## Where a Pod may go, by DNS name

```
kubectl -n cilium-demo exec deploy/frontend -- curl -s -m 5 -o /dev/null -w '%{http_code}\n' https://aws.amazon.com
kubectl -n cilium-demo exec deploy/frontend -- curl -s -m 5 -o /dev/null -w '%{http_code}\n' https://example.com
kubectl -n cilium-demo exec deploy/client -- curl -s -m 5 -o /dev/null -w '%{http_code}\n' https://example.com
```

`200` for the name in the policy, `000` (a timeout) for the other name from the frontend, and `200` for that same
name from the client, which has no policy. The addresses behind a name on the internet change, so a rule about
addresses would be wrong tomorrow. Cilium reads the answers of the DNS server to learn the addresses of the name,
which is why the policy has a rule for the DNS server too.

Change the name with `eksdemo install example-cilium -c demo --allow-name <name>`.

## See it in Hubble

Every flow of the namespace that was dropped, from an agent of Cilium that asks Hubble Relay:

```
kubectl -n kube-system exec ds/cilium -c cilium-agent -- hubble observe \
  --server $(kubectl -n kube-system get service hubble-relay -o jsonpath='{.spec.clusterIP}'):80 \
  --namespace cilium-demo --verdict DROPPED --last 20
```

These three lines are of the run, one for each kind of rule:

```
cilium-demo/client-f7d76fc49-wwbws:47642 (ID:452) <> cilium-demo/backend-86cc4cddbd-vvvz9:9898 (ID:19454) Policy denied DROPPED (TCP Flags: SYN)
cilium-demo/frontend-6fd5cb6d59-mvzc5:48878 (ID:34902) -> cilium-demo/backend-86cc4cddbd-2t9cl:9898 (ID:19454) http-request DROPPED (HTTP/1.1 GET http://backend:9898/env)
cilium-demo/frontend-6fd5cb6d59-mvzc5:53350 (ID:34902) <> 104.20.23.154:443 (world) policy-verdict:none EGRESS DENIED (TCP Flags: SYN)
```

The `ID` is the identity of the Pod: the two backend Pods have the same one, because they have the same labels.
The command gives the address of the Service of Hubble Relay because the agent runs on the network of its node,
where the names of the cluster do not resolve.

The same flows as a map, in the Hubble UI:

```
kubectl -n kube-system port-forward service/hubble-ui 12000:80
```

Open `http://localhost:12000/?namespace=cilium-demo`. Nothing is exposed to the internet.

![The Hubble UI with the namespace cilium-demo: the client, the frontend and the backend, the two names on the internet, a red line to example.com and a dashed red line from the client to the backend, and below them the list of flows with the word dropped or forwarded on each.](images/eksdemo-hubble.png)

*The Hubble UI in the run. The red lines are the flows that a policy dropped: the client to the backend, and the
frontend to `example.com`. The list below says `dropped` or `forwarded` for each flow, in words.*

## What to point out during the demo

* The rule names labels, not addresses. Scale the backend and call it again: the new Pods are under the policy at
  once, with the same identity.
* The `403` comes from Cilium, not from the application. The application was never asked.
* A dropped flow has a reason next to it. "The connection times out" becomes "the policy denied it", with the two
  ends named.
* Start with no policy to show each one change the flows:
  `eksdemo install example-cilium -c demo --no-policy`. In the run, with no policy, the client reached the backend
  (`200`) and the frontend read `/env` (`200`).

## What this demo is not

This is Cilium for policy and for visibility, next to the VPC CNI. It is not Cilium as the network of the cluster,
and the difference was measured. With the kube-proxy replacement and the Gateway API of Cilium turned on in this
mode, a `Gateway` with an `HTTPRoute` was accepted and programmed, and then answered only when the backend was on
the node of the caller: 0 of 12 requests with the backend on another node, 2 and 3 of 12 with a backend on each of
the three nodes, while the same 12 requests straight to the Service all answered. So `eksdemo` does not turn them
on. The Gateway API of Cilium, its service mesh and Cluster Mesh need Cilium as the only CNI of the cluster, and
Cluster Mesh needs two clusters. For a service mesh on a cluster as it is, see
[Istio ambient mode](istio-ambient.md).

## Clean up

```
eksdemo uninstall example-cilium -c demo
eksdemo uninstall cilium -c demo
```

35 and 40 seconds for the two in the runs. The uninstall of Cilium does three things after the chart is gone:

1. It removes, from every node, the file that tells the container runtime to call Cilium. With that file left, new
   Pods stay in `ContainerCreating`.
2. It deletes the 13 CRDs of Cilium, which belong to no Helm release, and their objects. A `CiliumNetworkPolicy`
   that stays is accepted by the API server and enforced by nothing, so a namespace would look protected when it
   is not.
3. It waits until both are done, and says what is left if they are not.

After it, in the runs: no Pod, no CRD, no release, no ConfigMap, no Secret and no cluster role of Cilium or Hubble.
Three new Pods started and answered behind a Service, 12 of 12 requests, and reached the internet. The three Pods
that had started under Cilium were the same ones, with no restart, and answered the same way.

## Good to know

* This demo is for a cluster with node groups. Cilium does install on EKS Auto Mode, in the same mode: in the run
  its agents started on the three nodes, and the rules by identity and by HTTP request held (a timeout and a
  `403`, as above). The rule by DNS name did not. Auto Mode answers DNS from the node, with no `kube-dns` Pods or
  Service in the cluster for the policy of the frontend to name, and the frontend could resolve no name at all. So
  `example-cilium` stops on Auto Mode, unless you install it with `--no-policy` and write the policies for that
  cluster. See [which demo runs on which kind of cluster](compatibility.md).
* `--wireguard` encrypts the traffic between nodes. It turns the proxy of Cilium off, and with it the rules about
  HTTP requests and DNS names, so it is not for this example.
* The documentation of Cilium lists what is limited in chaining mode. The rules about HTTP requests are on that
  list, and they worked in every run here with Cilium 1.20.6. Check them again after an upgrade of Cilium or of
  the VPC CNI.
