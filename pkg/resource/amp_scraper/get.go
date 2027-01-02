package amp_scraper

import (
	"io"
	"os"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/amp/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/hako/durafmt"
)

type Getter struct {
	ampClient *aws.AMPClient
}

func NewGetter(ampClient *aws.AMPClient) *Getter {
	return &Getter{ampClient}
}

func (g *Getter) Init() {
	if g.ampClient == nil {
		g.ampClient = aws.NewAMPClient()
	}
}

// Get lists the scrapers of the cluster of the command.
func (g *Getter) Get(_ string, output printer.Output, options resource.Options) error {
	scrapers, err := g.ScrapersOfCluster(awssdk.ToString(options.Common().Cluster.Arn))
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, &Printer{scrapers})
}

// ScrapersOfCluster returns the scrapers whose source is the cluster, whoever created them, but for the ones
// that are already being deleted.
func (g *Getter) ScrapersOfCluster(clusterARN string) ([]types.ScraperSummary, error) {
	all, err := g.ampClient.ListScrapers()
	if err != nil {
		return nil, err
	}

	return ofCluster(all, clusterARN), nil
}

func ofCluster(all []types.ScraperSummary, clusterARN string) []types.ScraperSummary {
	out := []types.ScraperSummary{}
	for _, scraper := range all {
		if sourceCluster(scraper) == clusterARN && scraper.Status != nil && scraper.Status.StatusCode != types.ScraperStatusCodeDeleting {
			out = append(out, scraper)
		}
	}
	return out
}

func sourceCluster(scraper types.ScraperSummary) string {
	if source, ok := scraper.Source.(*types.SourceMemberEksConfiguration); ok {
		return awssdk.ToString(source.Value.ClusterArn)
	}
	return ""
}

func destinationWorkspace(scraper types.ScraperSummary) string {
	if destination, ok := scraper.Destination.(*types.DestinationMemberAmpConfiguration); ok {
		arn := awssdk.ToString(destination.Value.WorkspaceArn)
		return arn[strings.LastIndex(arn, "/")+1:]
	}
	return ""
}

type Printer struct {
	scrapers []types.ScraperSummary
}

func (p *Printer) PrintTable(writer io.Writer) error {
	table := printer.NewTablePrinter()
	table.SetHeader([]string{"Age", "Status", "Id", "Alias", "Workspace"})

	for _, scraper := range p.scrapers {
		age := durafmt.ParseShort(time.Since(awssdk.ToTime(scraper.CreatedAt)))
		status := ""
		if scraper.Status != nil {
			status = string(scraper.Status.StatusCode)
		}
		table.AppendRow([]string{
			age.String(),
			status,
			awssdk.ToString(scraper.ScraperId),
			awssdk.ToString(scraper.Alias),
			destinationWorkspace(scraper),
		})
	}
	table.Print(writer)

	return nil
}

func (p *Printer) PrintJSON(writer io.Writer) error {
	return printer.EncodeJSON(writer, p.scrapers)
}

func (p *Printer) PrintYAML(writer io.Writer) error {
	return printer.EncodeYAML(writer, p.scrapers)
}
