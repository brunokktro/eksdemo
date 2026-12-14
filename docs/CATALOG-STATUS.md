# Catalog status

Generated 2026-12-14 by `python3 scripts/check-chart-pins.py --json`. Regenerate it before every release of the fork.

- **64** chart pins in `pkg/application`
- **8** of the 49 resolvable pins are behind upstream
- **41** are at the upstream version: `argo/rollouts`, `autoscaling/cluster_autoscaler`, `autoscaling/keda`, `autoscaling/vpa`, `aws/lbc`, `aws_fluent_bit`, `certmanager`, `cilium`, `consul`, `container_insights/adot_collector`, `crossplane/core`, `csi/secretsstore`, `csi/secretsstore/provideraws`, `example/podinfo`, `externaldns`, `flux/flux_controllers`, `flux/flux_sync`, `goldilocks`, `headlamp`, `ingress/contour`, `ingress/emissary`, `ingress/nginx`, `istio/istio_base`, `istio/istiod`, `kube_prometheus/kube_prometheus_stack`, `kube_prometheus/kube_prometheus_stack_amp`, `kube_state_metrics`, `linkerd/controlplane`, `linkerd/crds`, `metrics_server`, `policy/kyverno`, `policy/opa_gatekeeper`, `prometheus_node_exporter`, `rancher`, `spark`, `storage/ebs_csi`, `storage/efs_csi`, `storage/fsx_lustre_csi`, `storage/openebs`, `vault`, `velero`
- **15** use OCI registries (Karpenter, kro, ACK controllers) and are not checked by the script; verify them with `helm show chart oci://...`

A chart behind upstream is not necessarily broken. [`VALIDATED-DEMOS.md`](VALIDATED-DEMOS.md) lists the applications that
were run on a Kubernetes 1.35 cluster and the chart version each one was run with.

A chart bump is never only a version change: `values` keys move between majors. Bump one app at a time, install it on a scratch cluster, and keep `Latest` (the app version) in sync with the chart.

| App | Chart | Pinned | Upstream | Jump |
|---|---|---|---|---|
| `falco` | falco | 1.19.4 | 9.2.2 | major |
| `keycloak_amg` | keycloak | 9.6.8 | 25.2.0 | major |
| `kubecost/kubecost_vendor` | cost-analyzer | 1.103.3 | 2.9.7 | major |
| `adot` | opentelemetry-operator | 0.63.2 | 0.131.0 | minor |
| `harbor` | harbor | 1.9.3 | 1.20.0 | minor |
| `k8sgpt` | k8sgpt-operator | 0.1.7 | 0.2.29 | minor |
| `argo/cd` | argo-cd | 10.20.9 | 10.20.12 | patch |
| `argo/workflows` | argo-workflows | 2.0.21 | 2.0.22 | patch |
