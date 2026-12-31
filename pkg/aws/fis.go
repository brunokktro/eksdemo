package aws

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/fis"
	"github.com/aws/aws-sdk-go-v2/service/fis/types"
)

// FISClient talks to AWS Fault Injection Service.
type FISClient struct {
	*fis.Client
}

func NewFISClient() *FISClient {
	return &FISClient{fis.NewFromConfig(GetConfig())}
}

// ListExperimentTemplates returns the experiment templates of the Region.
func (c *FISClient) ListExperimentTemplates() ([]types.ExperimentTemplateSummary, error) {
	templates := []types.ExperimentTemplateSummary{}
	pageNum := 0

	paginator := fis.NewListExperimentTemplatesPaginator(c.Client, &fis.ListExperimentTemplatesInput{})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		templates = append(templates, out.ExperimentTemplates...)
		pageNum++
	}

	return templates, nil
}

// ListExperiments returns the experiments of the Region, running and ended.
func (c *FISClient) ListExperiments() ([]types.ExperimentSummary, error) {
	experiments := []types.ExperimentSummary{}
	pageNum := 0

	paginator := fis.NewListExperimentsPaginator(c.Client, &fis.ListExperimentsInput{})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		experiments = append(experiments, out.Experiments...)
		pageNum++
	}

	return experiments, nil
}

// GetExperiment returns one experiment with its actions and its targets.
func (c *FISClient) GetExperiment(id string) (*types.Experiment, error) {
	out, err := c.Client.GetExperiment(context.Background(), &fis.GetExperimentInput{Id: aws.String(id)})
	if err != nil {
		return nil, err
	}

	return out.Experiment, nil
}

// StartExperiment starts an experiment from a template. The tags are the ones of the experiment, which does not
// take the tags of its template.
func (c *FISClient) StartExperiment(templateID string, tags map[string]string) (*types.Experiment, error) {
	out, err := c.Client.StartExperiment(context.Background(), &fis.StartExperimentInput{
		ExperimentTemplateId: aws.String(templateID),
		Tags:                 tags,
	})
	if err != nil {
		return nil, err
	}

	return out.Experiment, nil
}

// StopExperiment stops a running experiment. FIS then undoes what its actions did, as at the end of the experiment.
func (c *FISClient) StopExperiment(id string) (*types.Experiment, error) {
	out, err := c.Client.StopExperiment(context.Background(), &fis.StopExperimentInput{Id: aws.String(id)})
	if err != nil {
		return nil, err
	}

	return out.Experiment, nil
}
