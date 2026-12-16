package harbor

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type HarborOptions struct {
	application.ApplicationOptions

	AdminPassword string
}

func newOptions() (options *HarborOptions, flags cmd.Flags) {
	options = &HarborOptions{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.20.0",
				Latest:        "v2.16.0",
				PreviousChart: "1.9.3",
				Previous:      "v2.5.3",
			},
			DisableServiceAccountFlag: true,
			ExposeIngressOnly:         true,
			Namespace:                 "harbor",
		},
	}

	flags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "admin-pass",
				Description: "harbor admin password",
				Shorthand:   "P",
				Required:    true,
			},
			Option: &options.AdminPassword,
		},
	}
	return
}
