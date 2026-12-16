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
				LatestChart:   "2.0.22",
				Latest:        "v4.1.7",
				PreviousChart: "2.0.21",
				Previous:      "v4.1.7",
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
