package lbc

import (
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/spf13/cobra"
)

type Options struct {
	application.ApplicationOptions

	DefaultIngressClass bool
	DefaultTargetType   string
	DisableWebhook      bool
	Replicas            int
}

func newOptions() (options *Options, flags cmd.Flags) {
	options = &Options{
		ApplicationOptions: application.ApplicationOptions{
			Namespace:      "awslb",
			ServiceAccount: "aws-load-balancer-controller",
			BuiltIntoAutoMode: "Auto Mode creates the load balancers itself. Use an IngressClass with controller " +
				"\"eks.amazonaws.com/alb\", or a Service with loadBalancerClass \"eks.amazonaws.com/nlb\"",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "3.7.1",
				Latest:        "v3.7.1",
				PreviousChart: "1.9.0",
				Previous:      "v2.9.0",
			},
		},
		DefaultTargetType: "ip",
		Replicas:          1,
	}

	flags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "default-ingress-class",
				Description: "set the alb IngressClass as the default for the cluster",
			},
			Option: &options.DefaultIngressClass,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "default-target-type",
				Description: "set the default target type for target groups",
				Validate: func(cmd *cobra.Command, args []string) error {
					options.DefaultTargetType = strings.ToLower(options.DefaultTargetType)
					return nil
				},
			},
			Option:  &options.DefaultTargetType,
			Choices: []string{"instance", "ip"},
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "disable-webhook",
				Description: "disable the webhook so the in-tree controller can provision CLBs",
			},
			Option: &options.DisableWebhook,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "number of replicas for the controller deployment",
			},
			Option: &options.Replicas,
		},
	}

	return
}
