package contour

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type ContourOptions struct {
	application.ApplicationOptions

	Replicas int
}

func newOptions() (options *ContourOptions, flags cmd.Flags) {
	options = &ContourOptions{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.10.0",
				Latest:        "v1.34.0",
				PreviousChart: "0.9.0",
				Previous:      "v1.33.8",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "projectcontour",
		},
		Replicas: 1,
	}

	flags = cmd.Flags{
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "number of replicas for the deployment",
			},
			Option: &options.Replicas,
		},
	}
	return
}
