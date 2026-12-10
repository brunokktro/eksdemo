# Catalog status

Generated 2026-12-10 by `python3 scripts/check-chart-pins.py --json`. Regenerate it before every release of the fork.

- **64** chart pins in `pkg/application`
- **45** of the 45 resolvable pins are behind upstream
- **15** use OCI registries (Karpenter, kro, ACK controllers) and are not checked by the script; verify them with `helm show chart oci://...`

A chart behind upstream is not necessarily broken. [`VALIDATED-DEMOS.md`](VALIDATED-DEMOS.md) lists the applications that
were run on a Kubernetes 1.35 cluster with the pinned versions, among them `aws/lbc` 1.9.0, `argo/cd` 7.5.2 and
`kube_prometheus/kube_prometheus_stack` 51.2.0. Karpenter is pinned to 1.15.4, the current version on 2026-12-10.

A chart bump is never only a version change: `values` keys move between majors. Bump one app at a time, install it on a scratch cluster, and keep `Latest` (the app version) in sync with the chart.

| App | Chart | Pinned | Upstream | Jump |
|---|---|---|---|---|
| `argo/cd` | argo-cd | 7.5.2 | 10.20.6 | major |
| `argo/workflows` | argo-workflows | 0.32.1 | 2.0.21 | major |
| `autoscaling/vpa` | vpa | 1.7.2 | 5.2.1 | major |
| `aws/lbc` | aws-load-balancer-controller | 1.9.0 | 3.7.1 | major |
| `consul` | consul | 1.4.1 | 2.1.1 | major |
| `crossplane/core` | crossplane | 1.16.0 | 2.5.0 | major |
| `csi/secretsstore/provideraws` | secrets-store-csi-driver-provider-aws | 0.3.9 | 3.2.0 | major |
| `example/podinfo` | podinfo | 6.2.0 | 7.0.0 | major |
| `example/wordpress` | wordpress | 15.0.13 | 34.2.16 | major |
| `falco` | falco | 1.19.4 | 9.2.2 | major |
| `flux/flux_controllers` | flux2 | 1.0.0 | 2.20.0 | major |
| `goldilocks` | goldilocks | 8.0.2 | 11.3.2 | major |
| `ingress/contour` | contour | 9.0.3 | 21.1.4 | major |
| `keycloak_amg` | keycloak | 9.6.8 | 25.2.0 | major |
| `kube_prometheus/kube_prometheus_stack` | kube-prometheus-stack | 51.2.0 | 94.6.0 | major |
| `kube_prometheus/kube_prometheus_stack_amp` | kube-prometheus-stack | 51.2.0 | 94.6.0 | major |
| `kube_state_metrics` | kube-state-metrics | 4.29.0 | 9.1.1 | major |
| `kubecost/kubecost_vendor` | cost-analyzer | 1.103.3 | 2.9.7 | major |
| `linkerd/controlplane` | linkerd-control-plane | 2024.7.3 | 2026.12.1 | major |
| `linkerd/crds` | linkerd-crds | 2024.7.3 | 2026.12.1 | major |
| `policy/kyverno` | kyverno | 2.5.2 | 3.10.0 | major |
| `prometheus_node_exporter` | prometheus-node-exporter | 4.13.0 | 6.0.0 | major |
| `storage/efs_csi` | aws-efs-csi-driver | 2.5.0 | 5.0.0 | major |
| `velero` | velero | 5.0.2 | 12.2.5 | major |
| `adot` | opentelemetry-operator | 0.63.2 | 0.131.0 | minor |
| `autoscaling/cluster_autoscaler` | cluster-autoscaler | 9.46.0 | 9.61.0 | minor |
| `autoscaling/keda` | keda | 2.7.2 | 2.21.1 | minor |
| `aws_fluent_bit` | fluent-bit | 0.24.0 | 0.59.0 | minor |
| `certmanager` | cert-manager | 1.15.3 | v1.21.3 | minor |
| `cilium` | cilium | 1.12.6 | 1.20.5 | minor |
| `container_insights/adot_collector` | adot-exporter-for-eks-on-ec2 | 0.6.0 | 0.22.0 | minor |
| `csi/secretsstore` | secrets-store-csi-driver | 1.4.4 | 1.6.2 | minor |
| `externaldns` | external-dns | 1.14.5 | 1.24.0 | minor |
| `flux/flux_sync` | flux2-sync | 1.0.0 | 1.16.0 | minor |
| `harbor` | harbor | 1.9.3 | 1.20.0 | minor |
| `ingress/nginx` | ingress-nginx | 4.7.0 | 4.15.1 | minor |
| `k8sgpt` | k8sgpt-operator | 0.1.7 | 0.2.29 | minor |
| `metrics_server` | metrics-server | 3.10.0 | 3.14.0 | minor |
| `policy/opa_gatekeeper` | gatekeeper | 3.9.0 | 3.24.0 | minor |
| `spark` | spark-operator | 2.0.0-rc.0 | 2.6.1 | minor |
| `storage/ebs_csi` | aws-ebs-csi-driver | 2.19.0 | 2.69.0 | minor |
| `storage/fsx_lustre_csi` | aws-fsx-csi-driver | 1.4.2 | 1.20.0 | minor |
| `storage/openebs` | openebs | 3.3.0 | 3.10.0 | minor |
| `vault` | vault | 0.28.0 | 0.35.0 | minor |
