// Package amp_scraper is the managed collector of Amazon Managed Service for Prometheus: a scraper that AWS
// runs, outside the cluster, and that pulls the metrics of the cluster into a workspace. Nothing is installed
// in the cluster, which is why it is called agentless.
package amp_scraper

import (
	"fmt"
	"os"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/spf13/cobra"
)

// Docs: https://docs.aws.amazon.com/prometheus/latest/userguide/AMP-collector-how-to.html
//       https://docs.aws.amazon.com/prometheus/latest/APIReference/API_CreateScraper.html

// ClusterTag is the tag of a scraper that this resource created: the cluster it scrapes.
const ClusterTag = "eksdemo.io/cluster"

type Options struct {
	resource.CommonOptions

	// Workspace is the alias of the workspace that the metrics go to. Created when no workspace has it.
	Workspace string
	// EnablePrivateEndpoint turns on the private endpoint of the API server when the cluster has only the
	// public one: the scraper reaches the cluster from inside the VPC.
	EnablePrivateEndpoint bool
	// ScrapeConfigFile is a file with a Prometheus scrape configuration, in the place of the default one.
	ScrapeConfigFile string
	// DeleteWorkspace deletes the workspace with the scraper.
	DeleteWorkspace bool

	scrapeConfig []byte
}

// ScraperAlias is the alias of the scraper of a cluster: one for each cluster.
func ScraperAlias(cluster string) string {
	return "eksdemo-" + cluster
}

// WorkspaceAlias is the alias of the workspace: the one that was asked for, or one named after the cluster.
func (o *Options) WorkspaceAlias() string {
	if o.Workspace != "" {
		return o.Workspace
	}
	return "eksdemo-" + o.ClusterName
}

func NewResource() *resource.Resource {
	options := &Options{}

	workspace := func(action string) *cmd.StringFlag {
		return &cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "workspace",
				Description: fmt.Sprintf("alias of the workspace %s (default eksdemo-<cluster>)", action),
				Shorthand:   "w",
			},
			Option: &options.Workspace,
		}
	}

	return &resource.Resource{
		Command: cmd.Command{
			Name:        "amp-scraper",
			Description: "Amazon Managed Prometheus collector (scraper) of a cluster: metrics with no agent in the cluster",
			Aliases:     []string{"amp-scrapers", "amp-collector", "scraper", "scrapers"},
		},

		CreateFlags: cmd.Flags{
			workspace("that the metrics go to, created if there is none with it"),
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "enable-private-endpoint",
					Description: "turn on the private endpoint of the API server, which the collector needs, when the " +
						"cluster has only the public one (about 10 minutes; the public one stays)",
				},
				Option: &options.EnablePrivateEndpoint,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "scrape-config",
					Description: "file with a Prometheus scrape configuration (default is the one AWS offers for EKS)",
					Validate: func(_ *cobra.Command, _ []string) error {
						if options.ScrapeConfigFile == "" {
							return nil
						}
						data, err := os.ReadFile(options.ScrapeConfigFile)
						if err != nil {
							return fmt.Errorf("reading the scrape configuration failed: %w", err)
						}
						if !strings.Contains(string(data), "scrape_configs") {
							return fmt.Errorf("%s has no scrape_configs, so it is not a Prometheus scrape configuration", options.ScrapeConfigFile)
						}
						options.scrapeConfig = data
						return nil
					},
				},
				Option: &options.ScrapeConfigFile,
			},
		},

		DeleteFlags: cmd.Flags{
			workspace("to delete with --delete-workspace"),
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "delete-workspace",
					Description: "delete the workspace too, with the metrics it has",
				},
				Option: &options.DeleteWorkspace,
			},
		},

		Getter: &Getter{},

		Manager: &Manager{},

		Options: options,
	}
}
