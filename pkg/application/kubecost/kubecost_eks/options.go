package kubecost_eks

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type KubecostEksOptions struct {
	application.ApplicationOptions
}

func newOptions() (options *KubecostEksOptions, flags cmd.Flags) {
	options = &KubecostEksOptions{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "kubecost",
			ServiceAccount:               "kubecost",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "3.3.2",
				Latest:        "3.3.2",
				PreviousChart: "3.3.1",
				Previous:      "3.3.1",
			},
		},
	}

	return
}
