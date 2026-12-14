package wordpress

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type WordpressOptions struct {
	application.ApplicationOptions

	CLIVersion        string
	MariaDBVersion    string
	StorageClass      string
	WordpressPassword string
}

// SiteURL is the address that WP-CLI writes at the install. WordPress then takes the address from each request,
// so it only matters for the first page.
func (o *WordpressOptions) SiteURL() string {
	if o.IngressHost != "" {
		return "https://" + o.IngressHost
	}
	return "http://localhost:8080"
}

func NewOptions() (options *WordpressOptions, flags cmd.Flags) {
	options = &WordpressOptions{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.2.0",
				Previous: "7.1.5",
			},
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "wordpress",
		},
		CLIVersion:     "3.0.1",
		MariaDBVersion: "11.8.10",
	}

	flags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "storage-class",
				Description: "StorageClass for WordPress and MariaDB Persistent Volumes",
			},
			Option: &options.StorageClass,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "wordpress-pass",
				Description: "WordPress admin password",
				Required:    true,
				Shorthand:   "P",
			},
			Option: &options.WordpressPassword,
		},
	}
	return
}
