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
				LatestChart:   "5.2.1",
				Latest:        "1.7.1",
				PreviousChart: "1.7.2",
				Previous:      "0.13.0",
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
