package install

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/adot"
	"github.com/brunokktro/eksdemo/pkg/application/agent_sandbox"
	"github.com/brunokktro/eksdemo/pkg/application/argo/cd"
	"github.com/brunokktro/eksdemo/pkg/application/autoscaling/cluster_autoscaler"
	awslbc "github.com/brunokktro/eksdemo/pkg/application/aws/lbc"
	"github.com/brunokktro/eksdemo/pkg/application/aws_fluent_bit"
	"github.com/brunokktro/eksdemo/pkg/application/certmanager"
	"github.com/brunokktro/eksdemo/pkg/application/certmanager/privateca"
	"github.com/brunokktro/eksdemo/pkg/application/chaos_mesh"
	"github.com/brunokktro/eksdemo/pkg/application/cilium"
	"github.com/brunokktro/eksdemo/pkg/application/cloud_map_mcs"
	"github.com/brunokktro/eksdemo/pkg/application/consul"
	"github.com/brunokktro/eksdemo/pkg/application/externaldns"
	"github.com/brunokktro/eksdemo/pkg/application/falco"
	"github.com/brunokktro/eksdemo/pkg/application/gitea"
	"github.com/brunokktro/eksdemo/pkg/application/goldilocks"
	"github.com/brunokktro/eksdemo/pkg/application/harbor"
	"github.com/brunokktro/eksdemo/pkg/application/headlamp"
	"github.com/brunokktro/eksdemo/pkg/application/k8sgpt"
	"github.com/brunokktro/eksdemo/pkg/application/kagent"
	"github.com/brunokktro/eksdemo/pkg/application/kargo"
	"github.com/brunokktro/eksdemo/pkg/application/karpenter"
	"github.com/brunokktro/eksdemo/pkg/application/keycloak_amg"
	"github.com/brunokktro/eksdemo/pkg/application/knative"
	"github.com/brunokktro/eksdemo/pkg/application/kro"
	"github.com/brunokktro/eksdemo/pkg/application/kube_state_metrics"
	"github.com/brunokktro/eksdemo/pkg/application/kubeflow/trainer"
	"github.com/brunokktro/eksdemo/pkg/application/kubescape"
	"github.com/brunokktro/eksdemo/pkg/application/kubevirt"
	"github.com/brunokktro/eksdemo/pkg/application/longhorn"
	"github.com/brunokktro/eksdemo/pkg/application/metrics_server"
	"github.com/brunokktro/eksdemo/pkg/application/opencost"
	"github.com/brunokktro/eksdemo/pkg/application/prometheus_node_exporter"
	"github.com/brunokktro/eksdemo/pkg/application/rancher"
	sparkoperator "github.com/brunokktro/eksdemo/pkg/application/spark"
	"github.com/brunokktro/eksdemo/pkg/application/storage/ebs_csi"
	"github.com/brunokktro/eksdemo/pkg/application/vault"
	"github.com/brunokktro/eksdemo/pkg/application/velero"
	"github.com/brunokktro/eksdemo/pkg/application/vpclattice"
	"github.com/spf13/cobra"
)

func NewInstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "install",
		Short:   "Install application and any required dependencies",
		Aliases: []string{"inst"},
	}

	// Don't show flag errors for install without a subcommand
	cmd.DisableFlagParsing = true

	cmd.AddCommand(NewInstallAckCmd())
	cmd.AddCommand(NewInstallAliasCmds(ackControllers, "ack-")...)
	cmd.AddCommand(adot.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallArgoCmd())
	cmd.AddCommand(NewInstallAliasCmds(argoApps, "argo-")...)
	cmd.AddCommand(NewInstallAutoscalingCmd())
	cmd.AddCommand(NewInstallAliasCmds(autoscalingApps, "autoscaling-")...)
	cmd.AddCommand(NewInstallAliasCmds(autoscalingApps, "as-")...)
	cmd.AddCommand(aws_fluent_bit.NewApp().NewInstallCmd())
	cmd.AddCommand(awslbc.NewApp().NewInstallCmd())
	cmd.AddCommand(certmanager.NewApp().NewInstallCmd())
	cmd.AddCommand(cilium.NewApp().NewInstallCmd())
	cmd.AddCommand(cloud_map_mcs.NewApp().NewInstallCmd())
	cmd.AddCommand(consul.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallContainerInsightsCmd())
	cmd.AddCommand(NewInstallAliasCmds(containerInsightsApps, "container-insights-")...)
	cmd.AddCommand(NewInstallAliasCmds(containerInsightsApps, "ci-")...)
	cmd.AddCommand(NewInstallCrossplaneCmd())
	cmd.AddCommand(NewInstallAliasCmds(crossplane, "crossplane-")...)
	cmd.AddCommand(NewInstallAliasCmds(crossplane, "cp-")...)
	cmd.AddCommand(NewInstallExampleCmd())
	cmd.AddCommand(NewInstallAliasCmds(exampleApps, "example-")...)
	cmd.AddCommand(NewInstallAliasCmds(exampleApps, "ex-")...)
	cmd.AddCommand(externaldns.New().NewInstallCmd())
	cmd.AddCommand(chaos_mesh.NewApp().NewInstallCmd())
	cmd.AddCommand(falco.NewApp().NewInstallCmd())
	cmd.AddCommand(privateca.NewApp().NewInstallCmd())
	cmd.AddCommand(gitea.NewApp().NewInstallCmd())
	cmd.AddCommand(kargo.NewApp().NewInstallCmd())
	cmd.AddCommand(knative.NewApp().NewInstallCmd())
	cmd.AddCommand(trainer.NewApp().NewInstallCmd())
	cmd.AddCommand(kubescape.NewApp().NewInstallCmd())
	cmd.AddCommand(kubevirt.NewApp().NewInstallCmd())
	cmd.AddCommand(kubevirt.NewCDIApp().NewInstallCmd())
	cmd.AddCommand(longhorn.NewApp().NewInstallCmd())
	cmd.AddCommand(falco.NewEventGeneratorApp().NewInstallCmd())
	cmd.AddCommand(NewInstallFluxCmd())
	cmd.AddCommand(NewInstallAliasCmds(fluxApps, "flux-")...)
	cmd.AddCommand(goldilocks.NewApp().NewInstallCmd())
	cmd.AddCommand(harbor.NewApp().NewInstallCmd())
	cmd.AddCommand(agent_sandbox.NewApp().NewInstallCmd())
	cmd.AddCommand(headlamp.NewApp().NewInstallCmd())
	cmd.AddCommand(rancher.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallIngressCmd())
	cmd.AddCommand(NewInstallAliasCmds(ingressControllers, "ingress-")...)
	cmd.AddCommand(NewInstallIstioCmd())
	cmd.AddCommand(NewInstallAliasCmds(istioApps, "istio-")...)
	cmd.AddCommand(k8sgpt.NewApp().NewInstallCmd())
	cmd.AddCommand(kagent.NewApp().NewInstallCmd())
	cmd.AddCommand(karpenter.NewApp().NewInstallCmd())
	cmd.AddCommand(keycloak_amg.NewApp().NewInstallCmd())
	cmd.AddCommand(kro.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallKubePrometheusCmd())
	cmd.AddCommand(NewInstallAliasCmds(kubePrometheusApps, "kube-prometheus-")...)
	cmd.AddCommand(NewInstallAliasCmds(kubePrometheusApps, "kprom-")...)
	cmd.AddCommand(kube_state_metrics.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallKubecostCmd())
	cmd.AddCommand(NewInstallAliasCmds(kubecostApps, "kubecost-")...)
	cmd.AddCommand(NewInstallLinkerdCmd())
	cmd.AddCommand(NewInstallAliasCmds(linkerdApps, "linkerd-")...)
	cmd.AddCommand(metrics_server.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallNeuronCmd())
	cmd.AddCommand(NewInstallAliasCmds(neuron, "neuron-")...)
	cmd.AddCommand(opencost.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallPolicyCmd())
	cmd.AddCommand(NewInstallAliasCmds(policyApps, "policy-")...)
	cmd.AddCommand(prometheus_node_exporter.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallSecretsCmd())
	cmd.AddCommand(NewInstallAliasCmds(secrets, "secret-")...)
	cmd.AddCommand(NewInstallAliasCmds(secrets, "secrets-")...)
	cmd.AddCommand(sparkoperator.NewApp().NewInstallCmd())
	cmd.AddCommand(NewInstallStorageCmd())
	cmd.AddCommand(NewInstallAliasCmds(storageApps, "storage-")...)
	cmd.AddCommand(vault.NewApp().NewInstallCmd())
	cmd.AddCommand(velero.NewApp().NewInstallCmd())
	cmd.AddCommand(vpclattice.NewApp().NewInstallCmd())

	// Hidden commands for popular apps without using the group
	cmd.AddCommand(NewInstallAliasCmds([]func() *application.Application{cd.NewApp}, "argo")...)
	cmd.AddCommand(NewInstallAliasCmds([]func() *application.Application{cluster_autoscaler.NewApp}, "")...)
	cmd.AddCommand(NewInstallAliasCmds([]func() *application.Application{ebs_csi.NewApp}, "")...)

	return cmd
}

// This creates alias commands for subcommands under INSTALL
func NewInstallAliasCmds(appList []func() *application.Application, prefix string) []*cobra.Command {
	cmds := make([]*cobra.Command, 0, len(appList))

	for _, app := range appList {
		a := app()
		a.Command.Name = prefix + a.Command.Name
		a.Command.Hidden = true
		for i, alias := range a.Command.Aliases {
			a.Command.Aliases[i] = prefix + alias
		}
		cmds = append(cmds, a.NewInstallCmd())
	}

	return cmds
}
