package cilium

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type CiliumOptions struct {
	application.ApplicationOptions

	Hubble    bool
	Overlay   bool
	Wireguard bool
}

func newOptions() (options *CiliumOptions, flags cmd.Flags) {
	options = &CiliumOptions{
		ApplicationOptions: application.ApplicationOptions{
			Namespace: "kube-system",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.20.6",
				Latest:        "v1.20.6",
				PreviousChart: "1.20.5",
				Previous:      "v1.20.5",
			},
			// Cilium has many ServiceAccounts: cilium, etcd, operator, preflight, relay, ui
			DisableServiceAccountFlag: true,
		},
		Wireguard: false,
	}

	flags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "hubble",
				Description: "also run Hubble Relay and the Hubble UI, to see the flows of the whole cluster",
			},
			Option: &options.Hubble,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "overlay",
				Description: "run in overlay mode (remove VPC CNI first)",
			},
			Option: &options.Overlay,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "wireguard",
				Description: "enable wireguard transparent encryption",
			},
			Option: &options.Wireguard,
		},
	}

	return
}
