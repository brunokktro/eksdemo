package adot

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type AdotOperatorOptions struct {
	application.ApplicationOptions
	CollectorServiceAccount string
}

func newOptions() (options *AdotOperatorOptions, flags cmd.Flags) {
	options = &AdotOperatorOptions{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.122.1",
				Latest:        "0.158.0",
				PreviousChart: "0.63.2",
				Previous:      "0.102.0",
			},
			Namespace:      "adot-system",
			ServiceAccount: "adot-operator",
		},
		CollectorServiceAccount: "adot-collector",
	}

	return
}
