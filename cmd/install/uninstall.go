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

func NewUninstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "uninstall",
		Short:   "Uninstall application and delete dependencies",
		Aliases: []string{"uninst"},
	}

	// Don't show flag errors for uninstall without a subcommand
	cmd.DisableFlagParsing = true

	cmd.AddCommand(NewUninstallAckCmd())
	cmd.AddCommand(NewUninstallAliasCmds(ackControllers, "ack-")...)
	cmd.AddCommand(adot.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallArgoCmd())
	cmd.AddCommand(NewUninstallAliasCmds(argoApps, "argo-")...)
	cmd.AddCommand(NewUninstallAutoscalingCmd())
	cmd.AddCommand(NewUninstallAliasCmds(autoscalingApps, "autoscaling-")...)
	cmd.AddCommand(NewUninstallAliasCmds(autoscalingApps, "as-")...)
	cmd.AddCommand(aws_fluent_bit.NewApp().NewUninstallCmd())
	cmd.AddCommand(awslbc.NewApp().NewUninstallCmd())
	cmd.AddCommand(certmanager.NewApp().NewUninstallCmd())
	cmd.AddCommand(cilium.NewApp().NewUninstallCmd())
	cmd.AddCommand(cloud_map_mcs.NewApp().NewUninstallCmd())
	cmd.AddCommand(consul.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallContainerInsightsCmd())
	cmd.AddCommand(NewUninstallAliasCmds(containerInsightsApps, "container-insights-")...)
	cmd.AddCommand(NewUninstallAliasCmds(containerInsightsApps, "ci-")...)
	cmd.AddCommand(NewUninstallCrossplaneCmd())
	cmd.AddCommand(NewUninstallAliasCmds(crossplane, "crossplane-")...)
	cmd.AddCommand(NewUninstallAliasCmds(crossplane, "cp-")...)
	cmd.AddCommand(NewUninstallExampleCmd())
	cmd.AddCommand(NewUninstallAliasCmds(exampleApps, "example-")...)
	cmd.AddCommand(NewUninstallAliasCmds(exampleApps, "ex-")...)
	cmd.AddCommand(externaldns.New().NewUninstallCmd())
	cmd.AddCommand(chaos_mesh.NewApp().NewUninstallCmd())
	cmd.AddCommand(falco.NewApp().NewUninstallCmd())
	cmd.AddCommand(privateca.NewApp().NewUninstallCmd())
	cmd.AddCommand(gitea.NewApp().NewUninstallCmd())
	cmd.AddCommand(kargo.NewApp().NewUninstallCmd())
	cmd.AddCommand(knative.NewApp().NewUninstallCmd())
	cmd.AddCommand(trainer.NewApp().NewUninstallCmd())
	cmd.AddCommand(kubescape.NewApp().NewUninstallCmd())
	cmd.AddCommand(kubevirt.NewApp().NewUninstallCmd())
	cmd.AddCommand(kubevirt.NewCDIApp().NewUninstallCmd())
	cmd.AddCommand(longhorn.NewApp().NewUninstallCmd())
	cmd.AddCommand(falco.NewEventGeneratorApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallFluxCmd())
	cmd.AddCommand(NewUninstallAliasCmds(fluxApps, "flux-")...)
	cmd.AddCommand(goldilocks.NewApp().NewUninstallCmd())
	cmd.AddCommand(harbor.NewApp().NewUninstallCmd())
	cmd.AddCommand(agent_sandbox.NewApp().NewUninstallCmd())
	cmd.AddCommand(headlamp.NewApp().NewUninstallCmd())
	cmd.AddCommand(rancher.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallIngressCmd())
	cmd.AddCommand(NewUninstallAliasCmds(ingressControllers, "ingress-")...)
	cmd.AddCommand(NewUninstallIstioCmd())
	cmd.AddCommand(NewUninstallAliasCmds(istioApps, "istio-")...)
	cmd.AddCommand(k8sgpt.NewApp().NewUninstallCmd())
	cmd.AddCommand(kagent.NewApp().NewUninstallCmd())
	cmd.AddCommand(karpenter.NewApp().NewUninstallCmd())
	cmd.AddCommand(keycloak_amg.NewApp().NewUninstallCmd())
	cmd.AddCommand(kro.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallKubePrometheusCmd())
	cmd.AddCommand(NewUninstallAliasCmds(kubePrometheusApps, "kube-prometheus-")...)
	cmd.AddCommand(NewUninstallAliasCmds(kubePrometheusApps, "kprom-")...)
	cmd.AddCommand(kube_state_metrics.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallKubecostCmd())
	cmd.AddCommand(NewUninstallAliasCmds(kubecostApps, "kubecost-")...)
	cmd.AddCommand(NewUninstallLinkerdCmd())
	cmd.AddCommand(NewUninstallAliasCmds(linkerdApps, "linkerd-")...)
	cmd.AddCommand(metrics_server.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallNeuronCmd())
	cmd.AddCommand(NewUninstallAliasCmds(neuron, "neuron-")...)
	cmd.AddCommand(opencost.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallPolicyCmd())
	cmd.AddCommand(NewUninstallAliasCmds(policyApps, "policy-")...)
	cmd.AddCommand(prometheus_node_exporter.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallSecretsCmd())
	cmd.AddCommand(NewUninstallAliasCmds(secrets, "secret-")...)
	cmd.AddCommand(NewUninstallAliasCmds(secrets, "secrets-")...)
	cmd.AddCommand(sparkoperator.NewApp().NewUninstallCmd())
	cmd.AddCommand(NewUninstallStorageCmd())
	cmd.AddCommand(NewUninstallAliasCmds(storageApps, "storage-")...)
	cmd.AddCommand(vault.NewApp().NewUninstallCmd())
	cmd.AddCommand(velero.NewApp().NewUninstallCmd())
	cmd.AddCommand(vpclattice.NewApp().NewUninstallCmd())

	// Hidden commands for popular apps without using the group
	cmd.AddCommand(NewUninstallAliasCmds([]func() *application.Application{cd.NewApp}, "argo")...)
	cmd.AddCommand(NewUninstallAliasCmds([]func() *application.Application{cluster_autoscaler.NewApp}, "")...)
	cmd.AddCommand(NewUninstallAliasCmds([]func() *application.Application{ebs_csi.NewApp}, "")...)

	return cmd
}

// This creates alias commands for subcommands under INSTALL
func NewUninstallAliasCmds(appList []func() *application.Application, prefix string) []*cobra.Command {
	cmds := make([]*cobra.Command, 0, len(appList))

	for _, app := range appList {
		a := app()
		a.Command.Name = prefix + a.Command.Name
		a.Command.Hidden = true
		for i, alias := range a.Command.Aliases {
			a.Command.Aliases[i] = prefix + alias
		}
		cmds = append(cmds, a.NewUninstallCmd())
	}

	return cmds
}
