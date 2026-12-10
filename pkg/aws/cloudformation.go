package aws

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
)

type CloudformationClient struct {
	*cloudformation.Client
}

func NewCloudformationClient() *CloudformationClient {
	return &CloudformationClient{cloudformation.NewFromConfig(GetConfig())}
}

func (c *CloudformationClient) CreateStack(stackName, templateBody string, params map[string]string, caps []types.Capability) error {
	return c.CreateStackWithTimeout(stackName, templateBody, params, caps, 5*time.Minute)
}

// CreateStackWithTimeout creates a stack and waits up to timeout for it to complete.
// Use it for stacks that wait for a resource signal, which take longer than the default.
func (c *CloudformationClient) CreateStackWithTimeout(stackName, templateBody string, params map[string]string, caps []types.Capability, timeout time.Duration) error {
	_, err := c.Client.CreateStack(context.Background(), &cloudformation.CreateStackInput{
		Capabilities: caps,
		Parameters:   toCloudformationParameters(params),
		StackName:    aws.String(stackName),
		TemplateBody: aws.String(templateBody),
	})
	if err != nil {
		return err
	}

	waiter := cloudformation.NewStackCreateCompleteWaiter(c.Client, func(o *cloudformation.StackCreateCompleteWaiterOptions) {
		o.APIOptions = append(o.APIOptions, WaiterLogger{}.AddLogger)
		o.MinDelay = 2 * time.Second
		o.MaxDelay = 5 * time.Second
	})

	return waiter.Wait(context.Background(),
		&cloudformation.DescribeStacksInput{StackName: aws.String(stackName)},
		timeout,
	)
}

// DescribeStackEvents returns the events of a stack, newest first.
func (c *CloudformationClient) DescribeStackEvents(stackName string) ([]types.StackEvent, error) {
	events := []types.StackEvent{}
	pageNum := 0

	paginator := cloudformation.NewDescribeStackEventsPaginator(c.Client, &cloudformation.DescribeStackEventsInput{
		StackName: aws.String(stackName),
	})

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		events = append(events, out.StackEvents...)
		pageNum++
	}

	return events, nil
}

func (c *CloudformationClient) DeleteStack(stackName string) error {
	_, err := c.Client.DeleteStack(context.Background(), &cloudformation.DeleteStackInput{
		StackName: aws.String(stackName),
	})

	return err
}

func (c *CloudformationClient) DescribeStacks(stackName string) ([]types.Stack, error) {
	stacks := []types.Stack{}
	pageNum := 0

	input := cloudformation.DescribeStacksInput{}
	if stackName != "" {
		input.StackName = aws.String(stackName)
	}

	paginator := cloudformation.NewDescribeStacksPaginator(c.Client, &input)

	for paginator.HasMorePages() && pageNum < maxPages {
		out, err := paginator.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		stacks = append(stacks, out.Stacks...)
		pageNum++
	}

	return stacks, nil
}

func toCloudformationParameters(tags map[string]string) (params []types.Parameter) {
	for k, v := range tags {
		params = append(params, types.Parameter{
			ParameterKey:   aws.String(k),
			ParameterValue: aws.String(v),
		})
	}
	return
}
