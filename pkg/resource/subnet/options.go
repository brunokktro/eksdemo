package subnet

import (
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Options struct {
	resource.CommonOptions

	// ShowPrefixCount adds the /28 blocks of each subnet to the output.
	ShowPrefixCount bool
}

func newOptions() (options *Options, getFlags cmd.Flags) {
	options = &Options{
		CommonOptions: resource.CommonOptions{
			ClusterFlagOptional: true,
		},
	}

	getFlags = cmd.Flags{
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "show-prefix-count",
				Description: "show the /28 blocks of each subnet: the ones with no address in use, which prefix " +
					"delegation can still get, and the ones assigned to network interfaces",
			},
			Option: &options.ShowPrefixCount,
		},
	}

	return
}
