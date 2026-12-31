package fis_experiment

import (
	"fmt"
	"sort"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/fis/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

// fisClient is what the manager and the getter need of AWS Fault Injection Service.
type fisClient interface {
	ListExperimentTemplates() ([]types.ExperimentTemplateSummary, error)
	ListExperiments() ([]types.ExperimentSummary, error)
	GetExperiment(id string) (*types.Experiment, error)
	StartExperiment(templateID string, tags map[string]string) (*types.Experiment, error)
	StopExperiment(id string) (*types.Experiment, error)
}

type Manager struct {
	resource.DryRun
	resource.UpdateNotSupported
	client fisClient
}

func (m *Manager) Init() {
	if m.client == nil {
		m.client = aws.NewFISClient()
	}
}

// Create starts an experiment from the template with this name that was created for the cluster.
func (m *Manager) Create(options resource.Options) error {
	cluster, name := options.Common().ClusterName, options.Common().Name

	template, err := findTemplate(m.client, cluster, name)
	if err != nil {
		return err
	}
	id := awssdk.ToString(template.Id)

	if m.DryRun.DryRun {
		fmt.Printf("\nAWS Fault Injection Service Dry Run:\n")
		fmt.Printf("Would start an experiment from the template %s: %s\n", id, awssdk.ToString(template.Description))

		return nil
	}

	// One at a time on a cluster. A second fault on top of the first gives numbers that say nothing about either,
	// and an experiment that takes a zone off the network twice restores it when the first one ends.
	running, err := runningExperiments(m.client, cluster)
	if err != nil {
		return err
	}
	if len(running) > 0 {
		return fmt.Errorf("the experiment %s is %s on cluster %q. Wait for it to end, or stop it with: "+
			"eksdemo delete fis-experiment %s -c %s", awssdk.ToString(running[0].Id), running[0].State.Status,
			cluster, awssdk.ToString(running[0].Id), cluster)
	}

	experiment, err := m.client.StartExperiment(id, map[string]string{
		"Name":        "eksdemo-" + cluster + "-" + name,
		ClusterTag:    cluster,
		ExperimentTag: name,
	})
	if err != nil {
		return fmt.Errorf("failed to start the experiment from the template %s: %w", id, err)
	}

	fmt.Printf("Started the experiment %s: %s\n", awssdk.ToString(experiment.Id), awssdk.ToString(template.Description))
	fmt.Printf("See its state with: eksdemo get fis-experiment -c %s\n", cluster)
	fmt.Printf("It ends by itself. To end it before that: eksdemo delete fis-experiment %s -c %s\n",
		awssdk.ToString(experiment.Id), cluster)

	return nil
}

// Delete stops an experiment of the cluster that is running.
func (m *Manager) Delete(options resource.Options) error {
	cluster, id := options.Common().ClusterName, options.Common().Name

	experiment, err := m.client.GetExperiment(id)
	if err != nil {
		return fmt.Errorf("failed to get the experiment %q: %w", id, err)
	}
	// An id is all that a stop needs, so the cluster is checked here: a typo must not stop the experiment of
	// another cluster, or one that somebody else started in the account.
	if experiment.Tags[ClusterTag] != cluster {
		return fmt.Errorf("the experiment %s is not one of cluster %q. See the ones that are with: "+
			"eksdemo get fis-experiment -c %s", id, cluster, cluster)
	}
	if ended(experiment.State) {
		fmt.Printf("The experiment %s has ended: %s\n", id, experiment.State.Status)

		return nil
	}

	if _, err := m.client.StopExperiment(id); err != nil {
		return fmt.Errorf("failed to stop the experiment %s: %w", id, err)
	}
	fmt.Printf("Stopping the experiment %s. What an action changed for a time, such as the network of a zone, is put back now\n", id)

	return nil
}

// findTemplate returns the template with this name that was created for the cluster. With none, the error says
// which names the cluster has, or that it has none and what creates them.
func findTemplate(client fisClient, cluster, name string) (types.ExperimentTemplateSummary, error) {
	templates, err := client.ListExperimentTemplates()
	if err != nil {
		return types.ExperimentTemplateSummary{}, fmt.Errorf("failed to list the experiment templates: %w", err)
	}

	var names []string
	for _, t := range templates {
		if t.Tags[ClusterTag] != cluster {
			continue
		}
		if t.Tags[ExperimentTag] == name {
			return t, nil
		}
		names = append(names, t.Tags[ExperimentTag])
	}
	sort.Strings(names)

	if len(names) == 0 {
		return types.ExperimentTemplateSummary{}, fmt.Errorf("cluster %q has no experiment to start. An application "+
			"creates them, for example: eksdemo install example-zone-outage -c %s", cluster, cluster)
	}

	return types.ExperimentTemplateSummary{}, fmt.Errorf("cluster %q has no experiment named %q. It has: %s",
		cluster, name, strings.Join(names, ", "))
}

// runningExperiments returns the experiments of the cluster that have not ended.
func runningExperiments(client fisClient, cluster string) ([]types.ExperimentSummary, error) {
	experiments, err := client.ListExperiments()
	if err != nil {
		return nil, fmt.Errorf("failed to list the experiments: %w", err)
	}

	var running []types.ExperimentSummary
	for _, e := range experiments {
		if e.Tags[ClusterTag] == cluster && !ended(e.State) {
			running = append(running, e)
		}
	}

	return running, nil
}

// ended reports whether an experiment is over: it completed, it was stopped, or it failed.
func ended(state *types.ExperimentState) bool {
	if state == nil {
		return false
	}
	switch state.Status {
	case types.ExperimentStatusCompleted, types.ExperimentStatusStopped, types.ExperimentStatusFailed,
		types.ExperimentStatusCancelled:
		return true
	}

	return false
}

// StopRunning stops the experiments of the cluster that have not ended, and waits until they have. An
// application calls it before it deletes the role of its experiments: AWS Fault Injection Service undoes what
// an action did with that role, at the end of the experiment.
func StopRunning(cluster string, timeout time.Duration) error {
	return stopRunning(aws.NewFISClient(), cluster, timeout, 5*time.Second, time.Sleep)
}

func stopRunning(client fisClient, cluster string, timeout, every time.Duration, sleep func(time.Duration)) error {
	running, err := runningExperiments(client, cluster)
	if err != nil {
		return err
	}

	for _, e := range running {
		id := awssdk.ToString(e.Id)
		fmt.Printf("Stopping the experiment %s (%s) of cluster %q\n", id, e.Tags[ExperimentTag], cluster)

		if _, err := client.StopExperiment(id); err != nil {
			return fmt.Errorf("failed to stop the experiment %s: %w", id, err)
		}
	}

	for waited := time.Duration(0); len(running) > 0; waited += every {
		if waited >= timeout {
			return fmt.Errorf("the experiment %s of cluster %q has not ended %s after it was stopped. See its state with: "+
				"eksdemo get fis-experiment -c %s", awssdk.ToString(running[0].Id), cluster, timeout, cluster)
		}
		sleep(every)

		if running, err = runningExperiments(client, cluster); err != nil {
			return err
		}
	}

	return nil
}
