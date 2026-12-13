package vault

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type AppOptions struct {
	application.ApplicationOptions
	Replicas int
}

func newOptions() (options *AppOptions, flags cmd.Flags) {
	options = &AppOptions{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.35.0",
				Latest:        "v2.2.2",
				PreviousChart: "0.28.0",
				Previous:      "v1.16.1",
			},
			Namespace: "vault",
		},
		Replicas: 1,
	}

	flags = cmd.Flags{
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "Number of replicas (3 recommended for High Availability)",
			},
			Option: &options.Replicas,
		},
	}

	return
}
