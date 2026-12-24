# A service mesh with no sidecar: Istio ambient mode

Show a namespace that joins a service mesh while its Pods keep running: no sidecar, no restart, and from that
moment the traffic between them is encrypted with mutual TLS and each workload has an identity that a policy
can name.

In [ambient mode](https://istio.io/latest/docs/ambient/overview/), Istio moves the proxy out of the Pod. One
`ztunnel` per node carries the traffic of the Pods on it through mTLS tunnels and enforces rules about who may
connect to whom. A proxy that understands HTTP, the waypoint, is added only for the workloads that need rules
about paths and methods.

* `eksdemo install istio ambient` installs the four charts of ambient mode in the order Istio documents: the
  definitions (`base`), the control plane with the ambient profile (`istiod`), the agent that redirects the
  traffic of a Pod on its node (`cni`), and `ztunnel`.
* `eksdemo install example-ambient` creates three small services in the namespace `ambient`, each with a service
  account of its own: a `client`, a `frontend` and a `backend` that the frontend calls. Nothing in it knows
  about a mesh.

Everything below was run on 2026-12-24 on a real cluster (us-east-2, Kubernetes 1.37, three `m5.xlarge` nodes in
a managed node group with Amazon Linux 2023 and the Amazon VPC CNI, Istio 1.32.2). The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

```
eksdemo create cluster demo
eksdemo install istio ambient -c demo
kubectl -n istio-system get pods
```

In two runs the command returned after 50 and 75 seconds with everything ready: `istiod`, and one
`istio-cni-node` and one `ztunnel` on each of the three nodes.

Install the sample and call it, still outside the mesh:

```
eksdemo install example-ambient -c demo
kubectl -n ambient get pods
kubectl -n ambient exec deploy/client -- curl -s -X POST -d hello http://frontend:9898/echo
```

Now add the namespace to the mesh, and look at the Pods again:

```
kubectl label namespace ambient istio.io/dataplane-mode=ambient
kubectl -n ambient get pods
```

```
NAME                        READY   STATUS    RESTARTS   AGE
backend-788965455d-rsw5k    1/1     Running   0          58s
client-8789bc849-9rrkr      1/1     Running   0          58s
frontend-6464cb4955-4cr5d   1/1     Running   0          58s
```

The same three Pods, one container each, zero restarts. Call the frontend again and read what `ztunnel` wrote:

```
kubectl -n ambient exec deploy/client -- curl -s -X POST -d hello http://frontend:9898/echo
kubectl -n istio-system logs daemonset/ztunnel --all-pods=true --since=1m | grep ns/ambient
```

```
info access connection complete src.workload="client-8789bc849-9rrkr"
  src.identity="spiffe://cluster.local/ns/ambient/sa/client" dst.addr=192.168.191.192:15008
  dst.service="frontend.ambient.svc.cluster.local" dst.identity="spiffe://cluster.local/ns/ambient/sa/frontend"
```

Both ends have an identity, taken from the service account of the Pod, and the connection went to port 15008,
the mTLS tunnel between the two `ztunnel`, in place of port 9898 in plain text.

Then use the identity. This policy lets only the frontend talk to the backend:

```
cat <<EOF | kubectl apply -f -
apiVersion: security.istio.io/v1
kind: AuthorizationPolicy
metadata:
  name: backend-only-from-frontend
  namespace: ambient
spec:
  selector:
    matchLabels:
      app: backend
  action: ALLOW
  rules:
  - from:
    - source:
        principals:
        - cluster.local/ns/ambient/sa/frontend
EOF
kubectl -n ambient exec deploy/client -- curl -s -m 5 http://backend:9898/
kubectl -n ambient exec deploy/client -- curl -s -X POST -d hello http://frontend:9898/echo
```

In the run the first call, from the client straight to the backend, got no answer: `curl` ended with its error
56, a connection that was reset, and `ztunnel` logged `connection closed due to policy rejection: allow
policies exist, but none allowed`. The second, through the frontend, answered with status 200.

## What to point out during the demo

* **Nothing was restarted.** With sidecars, joining the mesh is a rollout of every Deployment. Here it is a
  label on the namespace, and taking it off is the way back.
* **The cost is per node, not per Pod.** Three nodes, three `ztunnel`, whatever the number of Pods.
* **Identity, not addresses.** The policy names a service account. It holds when the Pods are replaced and
  their addresses change, which a rule about IP ranges does not.
* **Layer 7 only where it is needed.** Rules about paths, methods and headers, retries and traffic splitting
  need a waypoint proxy, added per namespace or per service. Most workloads only need what `ztunnel` gives.

## One step further: a rule about HTTP

A waypoint is declared with the Kubernetes Gateway API, whose definitions a new cluster does not have:

```
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.7.1/standard-install.yaml
istioctl waypoint apply -n ambient --enroll-namespace
```

From then on an `AuthorizationPolicy` or an `HTTPRoute` attached to the waypoint can refuse `DELETE`, or send
10% of the requests to a new version. This part needs `istioctl` and was not run for this page: the
[Istio guide](https://istio.io/latest/docs/ambient/getting-started/enforce-auth-policies/) has the steps.

## Clean up

```
kubectl -n ambient delete authorizationpolicy backend-only-from-frontend
eksdemo uninstall example-ambient -c demo
kubectl delete namespace ambient
eksdemo uninstall istio ambient -c demo
```

In the run the uninstall took 35 seconds and left nothing in the `istio-system` namespace: no DaemonSet, no
webhook configuration, no cluster role. `eksdemo` also deletes what `istiod` creates at run time and no chart
owns: its root certificate in every namespace, the key of its certificate authority and its leader elections.

## Good to know

* The four charts are one application because they have one version and only work together. Their release
  names are the ones of `eksdemo install istio base` and `eksdemo install istio istiod`, so a cluster that has
  the sidecar mode installed is upgraded in place.
* The uninstall keeps the 15 custom resource definitions of Istio, as the `base` chart asks Helm to, because
  deleting them deletes every Istio object of the cluster. To remove them:
  `kubectl get crd -o name | grep istio.io | xargs kubectl delete`.
* `ztunnel` writes a line when a connection ends. The frontend keeps its connection to the backend open, so
  that hop shows up in the log later than the one from the client.
* With security groups for Pods, the
  [platform notes of Istio for Amazon EKS](https://istio.io/latest/docs/ambient/install/platform-prerequisites/)
  ask for `POD_SECURITY_GROUP_ENFORCING_MODE=standard` in the Amazon VPC CNI, or the health probes of the Pods
  fail. The cluster of this page does not use security groups for Pods.
* For service-to-service connectivity and authorization as a managed service, with no proxy to operate, see
  [Amazon VPC Lattice](https://docs.aws.amazon.com/vpc-lattice/latest/ug/what-is-vpc-lattice.html), which
  `eksdemo install vpc-lattice-controller` sets up.
