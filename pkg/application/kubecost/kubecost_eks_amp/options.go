package kubecost_eks_amp

import (
	"fmt"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/amp_workspace"
)

const AmpAliasSuffix = "kubecost"

type KubecostEksAmpOptions struct {
	application.ApplicationOptions
	*amp_workspace.AmpWorkspaceOptions

	AmpEndpoint        string
	AmpId              string
	DisablePrometheus  bool
	EnableNodeExporter bool
	NetworkCosts       bool
}

func newOptions() (options *KubecostEksAmpOptions, flags cmd.Flags) {
	options = &KubecostEksAmpOptions{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "kubecost",
			ServiceAccount:               "kubecost-cost-analyzer",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.8.4",
				Latest:        "2.8.4",
				PreviousChart: "1.103.3",
				Previous:      "1.103.3",
			},
		},
		AmpWorkspaceOptions: &amp_workspace.AmpWorkspaceOptions{
			CommonOptions: resource.CommonOptions{
				Name: "kubecost-amazon-managed-prometheus",
			},
		},
	}

	flags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "no-prometheus",
				Description: "don't install prometheus",
			},
			Option: &options.DisablePrometheus,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "node-exporter",
				Description: "install prometheus node exporter (not installed by default)",
			},
			Option: &options.EnableNodeExporter,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "network-costs",
				Description: "price the network traffic of each workload: a privileged Pod on every node reads its connections",
			},
			Option: &options.NetworkCosts,
		},
	}
	return
}

func (o *KubecostEksAmpOptions) PreDependencies(action application.Action) error {
	o.AmpWorkspaceOptions.Alias = fmt.Sprintf("%s-%s", o.ClusterName, AmpAliasSuffix)

	if action == application.Install {
		return networkCostsNeedPrometheus(o.NetworkCosts, o.DisablePrometheus)
	}

	return nil
}

// networkCostsNeedPrometheus refuses the two flags together. The agent of the network costs only counts bytes:
// it is the Prometheus of the chart that reads the counters and sends them on, and with no Prometheus the agent
// would run on every node, privileged, for numbers that nobody reads.
func networkCostsNeedPrometheus(networkCosts, noPrometheus bool) error {
	if networkCosts && noPrometheus {
		return fmt.Errorf("--network-costs needs the Prometheus of the chart to read what its agent counts: " +
			"leave out --no-prometheus, or --network-costs")
	}

	return nil
}

func (o *KubecostEksAmpOptions) PreInstall() error {
	o.AmpEndpoint = "<-amp_endpoint_url_will_go_here->"
	o.AmpId = "<-amp_id_will_go_here->"

	workspace, err := amp_workspace.NewGetter(aws.NewAMPClient()).GetAmpByAlias(fmt.Sprintf("%s-%s", o.ClusterName, AmpAliasSuffix))
	if err != nil {
		if o.DryRun {
			return nil
		}
		return fmt.Errorf("failed to lookup AMP to use in Helm chart values file: %w", err)
	}

	o.AmpEndpoint = awssdk.ToString(workspace.Workspace.PrometheusEndpoint)
	o.AmpId = awssdk.ToString(workspace.Workspace.WorkspaceId)

	return nil
}
