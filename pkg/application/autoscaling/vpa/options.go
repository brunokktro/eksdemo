package vpa

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type VpaOptions struct {
	application.ApplicationOptions

	AdmissionControllerEnabled bool
}

func newOptions() (options *VpaOptions, flags cmd.Flags) {
	options = &VpaOptions{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "5.2.3",
				Latest:        "1.7.1",
				PreviousChart: "5.2.1",
				Previous:      "1.7.1",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "kube-system",
		},
		AdmissionControllerEnabled: false,
	}
	flags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "admission-controller",
				Description: "enable VPA Admission Controller",
			},
			Option: &options.AdmissionControllerEnabled,
		},
	}
	return
}
