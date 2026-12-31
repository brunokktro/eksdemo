package fis_experiment

import (
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

// The tags that tie an experiment template, and the experiments started from it, to a cluster and to the name a
// person starts it by. An application that creates a template sets both.
const (
	ClusterTag    = "eksdemo.io/cluster"
	ExperimentTag = "eksdemo.io/experiment"
)

// NewResource is an experiment of AWS Fault Injection Service on a cluster.
//
// create starts one from a template that an application of the catalog created for the cluster, found by its
// name: `eksdemo create fis-experiment zone-outage -c demo`. get lists the experiments of the cluster with their
// state. delete stops one that is running, and FIS then puts back what an action changed for a time.
func NewResource() *resource.Resource {
	return &resource.Resource{
		Command: cmd.Command{
			Name:        "fis-experiment",
			Description: "AWS Fault Injection Service Experiment",
			Aliases:     []string{"fis-experiments", "fis", "experiment", "experiments"},
			CreateArgs:  []string{"NAME"},
			Args:        []string{"ID"},
		},

		Getter: &Getter{},

		Manager: &Manager{},

		Options: &resource.CommonOptions{},
	}
}
