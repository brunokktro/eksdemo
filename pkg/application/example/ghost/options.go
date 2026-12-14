package ghost

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/spf13/cobra"
)

type Options struct {
	application.ApplicationOptions

	AdminEmail    string
	GhostPassword string
	MySQLVersion  string
	StorageClass  string
}

func newOptions() (options *Options, flags cmd.Flags) {
	options = &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DefaultVersion: &application.LatestPrevious{
				Latest:   "6.83.0",
				Previous: "6.82.0",
			},
			ExposeIngressOnly: true,
			Namespace:         "ghost",
		},
		AdminEmail:   "admin@example.com",
		MySQLVersion: "8.4.13",
	}

	flags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "storage-class",
				Description: "StorageClass for Ghost and MySQL Persistent Volumes",
			},
			Option: &options.StorageClass,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "ghost-pass",
				Description: "Ghost admin password, at least 10 characters and not a common one: Ghost refuses those",
				Required:    true,
				Shorthand:   "P",
				Validate: func(_ *cobra.Command, _ []string) error {
					if len(options.GhostPassword) >= 10 {
						return nil
					}
					return fmt.Errorf("the admin password must be at least 10 characters long")
				},
			},
			Option: &options.GhostPassword,
		},
	}
	return
}
