package velero

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/s3_bucket"
)

type VeleroOptions struct {
	application.ApplicationOptions

	PluginVersion string
	*s3_bucket.BucketOptions
}

func newOptions() (options *VeleroOptions, flags cmd.Flags) {
	options = &VeleroOptions{
		ApplicationOptions: application.ApplicationOptions{
			Namespace:      "velero",
			ServiceAccount: "velero-server",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "12.2.6",
				Latest:        "v1.18.2",
				PreviousChart: "12.2.5",
				Previous:      "v1.18.2",
			},
		},
		PluginVersion: "v1.14.5",
		BucketOptions: &s3_bucket.BucketOptions{
			CommonOptions: resource.CommonOptions{
				Name: "velero-s3-bucket",
			},
		},
	}
	flags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "plugin-version",
				Description: "aws plugin version",
			},
			Option: &options.PluginVersion,
		},
	}
	return
}

func (o *VeleroOptions) PreDependencies(application.Action) error {
	o.BucketOptions.BucketName = fmt.Sprintf("eksdemo-%s-velero", o.Account)
	return nil
}
