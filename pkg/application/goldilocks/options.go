package goldilocks

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type Options struct {
	application.ApplicationOptions
	NoVPA bool
}

func newOptions() (options *Options, flags cmd.Flags) {
	options = &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "11.3.3",
				Latest:        "v4.16.3",
				PreviousChart: "11.3.2",
				Previous:      "v4.16.3",
			},
			DisableServiceAccountFlag:    true,
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "goldilocks",
		},
	}

	flags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "no-vpa",
				Description: "don't install the VPA sub-chart",
			},
			Option: &options.NoVPA,
		},
	}

	return
}
