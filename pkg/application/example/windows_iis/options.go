package windows_iis

import (
	"github.com/awslabs/eksdemo/pkg/application"
	"github.com/awslabs/eksdemo/pkg/cmd"
)

type WindowsIISOptions struct {
	application.ApplicationOptions

	Replicas       int
	WindowsVersion string
}

func newOptions() (options *WindowsIISOptions, flags cmd.Flags) {
	options = &WindowsIISOptions{
		ApplicationOptions: application.ApplicationOptions{
			// ClusterIP by default: reach it with kubectl port-forward, or pass --ingress-host for an ALB.
			ExposeIngressOnly: true,
			Namespace:         "windows-iis",
			DefaultVersion: &application.LatestPrevious{
				Latest:   "latest",
				Previous: "latest",
			},
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
		},
		Replicas:       1,
		WindowsVersion: "2022",
	}

	flags = cmd.Flags{
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "number of replicas for the deployment",
			},
			Option: &options.Replicas,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "windows-version",
				Description: "Windows Server version of the nodes that will run the pods",
			},
			Choices: []string{"2022", "2025"},
			Option:  &options.WindowsVersion,
		},
	}
	return
}
