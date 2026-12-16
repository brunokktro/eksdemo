# Catalog status

Generated 2026-12-16 by `python3 scripts/check-chart-pins.py --json`. Regenerate it before every release of the fork.

- **65** chart pins in `pkg/application`
- **10** of the 50 resolvable pins are behind upstream
- **40** are at the upstream version: `argo/cd`, `argo/rollouts`, `argo/workflows`, `autoscaling/cluster_autoscaler`, `aws_fluent_bit`, `certmanager`, `cilium`, `consul`, `container_insights/adot_collector`, `crossplane/core`, `csi/secretsstore`, `example/podinfo`, `externaldns`, `falco`, `falco`, `flux/flux_controllers`, `flux/flux_sync`, `harbor`, `headlamp`, `ingress/contour`, `ingress/emissary`, `ingress/nginx`, `istio/istio_base`, `istio/istiod`, `k8sgpt`, `kube_state_metrics`, `kubecost/kubecost_vendor`, `linkerd/controlplane`, `linkerd/crds`, `metrics_server`, `policy/kyverno`, `policy/opa_gatekeeper`, `prometheus_node_exporter`, `rancher`, `spark`, `storage/ebs_csi`, `storage/efs_csi`, `storage/fsx_lustre_csi`, `storage/openebs`, `vault`
- **15** use OCI registries (Karpenter, kro, ACK controllers) and are not checked by the script; verify them with `helm show chart oci://...`

A chart behind upstream is not necessarily broken. [`VALIDATED-DEMOS.md`](VALIDATED-DEMOS.md) lists the applications that
were run on a Kubernetes 1.35 cluster and the chart version each one was run with.

A chart bump is never only a version change: `values` keys move between majors. Bump one app at a time, install it on a scratch cluster, and keep `Latest` (the app version) in sync with the chart.

| App | Chart | Pinned | Upstream | Jump |
|---|---|---|---|---|
| `csi/secretsstore/provideraws` | secrets-store-csi-driver-provider-aws | 3.2.0 | 4.0.0 | major |
| `keycloak_amg` | keycloak | 9.6.8 | 25.2.0 | major |
| `adot` | opentelemetry-operator | 0.122.1 | 0.131.0 | minor |
| `aws/lbc` | aws-load-balancer-controller | 3.7.1 | 3.8.0 | minor |
| `kube_prometheus/kube_prometheus_stack` | kube-prometheus-stack | 96.2.1 | 96.3.0 | minor |
| `kube_prometheus/kube_prometheus_stack_amp` | kube-prometheus-stack | 96.2.1 | 96.3.0 | minor |
| `autoscaling/keda` | keda | 2.21.1 | 2.21.2 | patch |
| `autoscaling/vpa` | vpa | 5.2.1 | 5.2.2 | patch |
| `goldilocks` | goldilocks | 11.3.2 | 11.3.3 | patch |
| `velero` | velero | 12.2.5 | 12.2.6 | patch |
