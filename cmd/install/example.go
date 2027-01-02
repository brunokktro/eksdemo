package install

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/example/ambient"
	"github.com/brunokktro/eksdemo/pkg/application/example/argo_events"
	"github.com/brunokktro/eksdemo/pkg/application/example/ascp"
	"github.com/brunokktro/eksdemo/pkg/application/example/chaos"
	example_cilium "github.com/brunokktro/eksdemo/pkg/application/example/cilium"
	"github.com/brunokktro/eksdemo/pkg/application/example/crossplane_webapp"
	"github.com/brunokktro/eksdemo/pkg/application/example/dotnet"
	"github.com/brunokktro/eksdemo/pkg/application/example/eks_workshop"
	"github.com/brunokktro/eksdemo/pkg/application/example/game_2048"
	"github.com/brunokktro/eksdemo/pkg/application/example/ghost"
	"github.com/brunokktro/eksdemo/pkg/application/example/inflate"
	example_kargo "github.com/brunokktro/eksdemo/pkg/application/example/kargo"
	"github.com/brunokktro/eksdemo/pkg/application/example/keda_sqs"
	example_knative "github.com/brunokktro/eksdemo/pkg/application/example/knative"
	"github.com/brunokktro/eksdemo/pkg/application/example/kro_event_queue"
	"github.com/brunokktro/eksdemo/pkg/application/example/kro_webapp"
	"github.com/brunokktro/eksdemo/pkg/application/example/kube_ops_view"
	example_kubevirt "github.com/brunokktro/eksdemo/pkg/application/example/kubevirt"
	"github.com/brunokktro/eksdemo/pkg/application/example/kubevirt_windows"
	"github.com/brunokktro/eksdemo/pkg/application/example/llm"
	example_longhorn "github.com/brunokktro/eksdemo/pkg/application/example/longhorn"
	"github.com/brunokktro/eksdemo/pkg/application/example/multi_cluster_service"
	"github.com/brunokktro/eksdemo/pkg/application/example/nitro_sandbox"
	"github.com/brunokktro/eksdemo/pkg/application/example/nopcommerce"
	"github.com/brunokktro/eksdemo/pkg/application/example/opentofu"
	"github.com/brunokktro/eksdemo/pkg/application/example/operators"
	"github.com/brunokktro/eksdemo/pkg/application/example/otel"
	"github.com/brunokktro/eksdemo/pkg/application/example/pod_identity"
	"github.com/brunokktro/eksdemo/pkg/application/example/podinfo"
	"github.com/brunokktro/eksdemo/pkg/application/example/retail_store"
	"github.com/brunokktro/eksdemo/pkg/application/example/rollout"
	"github.com/brunokktro/eksdemo/pkg/application/example/sparkpi"
	"github.com/brunokktro/eksdemo/pkg/application/example/trainjob"
	"github.com/brunokktro/eksdemo/pkg/application/example/windows_iis"
	"github.com/brunokktro/eksdemo/pkg/application/example/wordpress"
	"github.com/brunokktro/eksdemo/pkg/application/example/zone_outage"
	"github.com/spf13/cobra"
)

var exampleApps []func() *application.Application

func NewInstallExampleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "example",
		Short:   "Example Applications",
		Aliases: []string{"ex"},
	}

	// Don't show flag errors for `install example` without a subcommand
	cmd.DisableFlagParsing = true

	for _, a := range exampleApps {
		cmd.AddCommand(a().NewInstallCmd())
	}

	return cmd
}

func NewUninstallExampleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "example",
		Short:   "Example Applications",
		Aliases: []string{"ex"},
	}

	// Don't show flag errors for `uninstall example` without a subcommand
	cmd.DisableFlagParsing = true

	for _, a := range exampleApps {
		cmd.AddCommand(a().NewUninstallCmd())
	}

	return cmd
}

func init() {
	exampleApps = []func() *application.Application{
		ambient.NewApp,
		chaos.NewApp,
		argo_events.NewApp,
		example_kargo.NewApp,
		kro_event_queue.NewApp,
		example_knative.NewApp,
		example_kubevirt.NewApp,
		example_cilium.NewApp,
		kubevirt_windows.NewApp,
		operators.NewApp,
		trainjob.NewApp,
		example_longhorn.NewApp,
		ascp.NewApp,
		crossplane_webapp.NewApp,
		dotnet.NewApp,
		eks_workshop.NewApp,
		game_2048.NewApp,
		ghost.New,
		inflate.NewApp,
		llm.NewApp,
		multi_cluster_service.NewApp,
		nitro_sandbox.NewApp,
		nopcommerce.NewApp,
		opentofu.NewApp,
		otel.NewApp,
		keda_sqs.NewApp,
		kro_webapp.NewApp,
		kube_ops_view.NewApp,
		pod_identity.NewApp,
		podinfo.NewApp,
		retail_store.NewApp,
		rollout.NewApp,
		sparkpi.NewApp,
		windows_iis.NewApp,
		wordpress.NewApp,
		zone_outage.NewApp,
	}
}
