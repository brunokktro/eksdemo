# Catalog status

Generated 2026-12-26 by `python3 scripts/check-chart-pins.py --json`. Regenerate it before every release of the fork.

- **73** chart pins in `pkg/application`
- **7** of the 55 resolvable pins are behind upstream
- **48** are at the upstream version: `argo/rollouts`, `argo/workflows`, `autoscaling/cluster_autoscaler`, `autoscaling/keda`, `autoscaling/vpa`, `aws/lbc`, `aws_fluent_bit`, `certmanager`, `chaos_mesh`, `cilium`, `consul`, `container_insights/adot_collector`, `crossplane/core`, `csi/secretsstore`, `csi/secretsstore/provideraws`, `example/podinfo`, `externaldns`, `falco`, `falco`, `flux/flux_controllers`, `flux/flux_sync`, `goldilocks`, `harbor`, `headlamp`, `ingress/contour`, `ingress/emissary`, `ingress/nginx`, `istio/istio_base`, `istio/istiod`, `k8sgpt`, `knative`, `kube_state_metrics`, `kubecost/kubecost_vendor`, `kubescape`, `longhorn`, `metrics_server`, `opencost`, `policy/kyverno`, `policy/opa_gatekeeper`, `prometheus_node_exporter`, `rancher`, `spark`, `storage/ebs_csi`, `storage/efs_csi`, `storage/fsx_lustre_csi`, `storage/openebs`, `vault`, `velero`
- **17** use OCI registries (Karpenter, kro, ACK controllers) and are not checked by the script; verify them with `helm show chart oci://...`
- **1** could not be resolved in this run: `istio/ambient`

A chart behind upstream is not necessarily broken. [`VALIDATED-DEMOS.md`](VALIDATED-DEMOS.md) lists the applications that
were run on a Kubernetes 1.35 cluster and the chart version each one was run with.

A chart bump is never only a version change: `values` keys move between majors. Bump one app at a time, install it on a scratch cluster, and keep `Latest` (the app version) in sync with the chart.

| App | Chart | Pinned | Upstream | Jump |
|---|---|---|---|---|
| `keycloak_amg` | keycloak | 9.6.8 | 25.2.0 | major |
| `adot` | opentelemetry-operator | 0.122.1 | 0.132.0 | minor |
| `kube_prometheus/kube_prometheus_stack` | kube-prometheus-stack | 96.9.4 | 96.10.0 | minor |
| `kube_prometheus/kube_prometheus_stack_amp` | kube-prometheus-stack | 96.9.4 | 96.10.0 | minor |
| `argo/cd` | argo-cd | 10.20.13 | 10.20.14 | patch |
| `linkerd/controlplane` | linkerd-control-plane | 2026.12.4 | 2026.12.5 | patch |
| `linkerd/crds` | linkerd-crds | 2026.12.4 | 2026.12.5 | patch |
