package fis_experiment

import (
	"fmt"
	"os"
	"sort"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/fis/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Getter struct {
	client fisClient
}

func (g *Getter) Init() {
	if g.client == nil {
		g.client = aws.NewFISClient()
	}
}

// Get prints the experiments of the cluster, the newest first, or the one with this id.
func (g *Getter) Get(id string, output printer.Output, options resource.Options) error {
	experiments, err := g.experiments(options.Common().ClusterName, id)
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, NewPrinter(experiments))
}

func (g *Getter) experiments(cluster, id string) ([]types.ExperimentSummary, error) {
	all, err := g.client.ListExperiments()
	if err != nil {
		return nil, fmt.Errorf("failed to list the experiments: %w", err)
	}

	experiments := []types.ExperimentSummary{}
	for _, e := range all {
		if e.Tags[ClusterTag] == cluster && (id == "" || awssdk.ToString(e.Id) == id) {
			experiments = append(experiments, e)
		}
	}
	if id != "" && len(experiments) == 0 {
		return nil, resource.NotFoundError(fmt.Sprintf("experiment %q not found on cluster %q", id, cluster))
	}

	sort.Slice(experiments, func(i, j int) bool {
		return awssdk.ToTime(experiments[i].CreationTime).After(awssdk.ToTime(experiments[j].CreationTime))
	})

	return experiments, nil
}
