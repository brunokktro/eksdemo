package game_2048

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type Game2048Options struct {
	application.ApplicationOptions

	Replicas     int
	RuntimeClass string
}

func newOptions() (options *Game2048Options, flags cmd.Flags) {
	options = &Game2048Options{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "game-2048",
			DefaultVersion: &application.LatestPrevious{
				Latest:   "stable",
				Previous: "stable",
			},
			DisableServiceAccountFlag: true,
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
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "runtime-class",
				Description: "RuntimeClass of the Pods, for example \"isolated-sandbox\" to run each Pod in its own " +
					"Nitro Sandbox on an EKS Auto Mode cluster",
			},
			Option: &options.RuntimeClass,
		},
	}
	return
}
