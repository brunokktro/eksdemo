package workflows

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type Options struct {
	application.ApplicationOptions

	AuthMode string
}

func newOptions() (options *Options, flags cmd.Flags) {
	options = &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.0.21",
				Latest:        "v4.1.7",
				PreviousChart: "0.32.1",
				Previous:      "v3.4.9",
			},
			DisableServiceAccountFlag:    true,
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "argo",
		},
		AuthMode: "client",
	}

	flags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "auth-mode",
				Description: "Argo Server authentication mode",
			},
			Option:  &options.AuthMode,
			Choices: []string{"client", "server", "sso"},
		},
	}

	return
}
