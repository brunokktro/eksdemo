// Package demo is the list of the demos of the README as data: what each one shows, the eksdemo commands that
// bring it up, the commands to look at it, and how to remove it. The MCP server reads it, so that an agent can
// list the demos, run one or several, and change their options. The README stays the page for people, and a test
// keeps the two with the same demos.
package demo

import (
	_ "embed"
	"fmt"
	"strings"

	"sigs.k8s.io/yaml"
)

//go:embed demos.yaml
var source []byte

// Cluster is the placeholder of the cluster name in the words of a Run or Undo step.
const Cluster = "{cluster}"

// Kinds of cluster a demo runs on.
const (
	AnyCluster = "any"
	NodeGroups = "node-groups"
	AutoMode   = "auto-mode"
)

// Step is one eksdemo command of a demo. It is either the install of an application of the catalog, or another
// eksdemo command written word by word, such as the creation of a node group.
type Step struct {
	// Install is the name of an application, as `eksdemo install` takes it: "karpenter", "autoscaling keda".
	Install string `json:"install,omitempty"`
	// Args are the flags of the demo for that application. The caller can add its own after them.
	Args []string `json:"args,omitempty"`
	// Run is an eksdemo command that is not an install, one word per item, with {cluster} where the name goes.
	Run []string `json:"run,omitempty"`
	// Undo is the eksdemo command that removes what Run created.
	Undo []string `json:"undo,omitempty"`
	// Optional steps are not run unless the caller asks for them by name.
	Optional bool `json:"optional,omitempty"`
	// Sample is the application that gives the demo something to read, for a demo that shows what runs in the
	// cluster. It runs with the demo, since a demo of an empty cluster shows nothing, unless the caller leaves it
	// out because the cluster already has an application.
	Sample bool `json:"sample,omitempty"`
	// Note says what the step is for, when the name of the application does not.
	Note string `json:"note,omitempty"`
}

// Demo is one row of the demo tables of the README.
type Demo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Shows    string `json:"shows"`
	// Cluster is the kind of cluster the demo runs on: any, node-groups or auto-mode.
	Cluster string `json:"cluster"`
	// ClusterArgs are the flags `eksdemo create cluster` needs for this demo, when a plain cluster is not enough.
	ClusterArgs []string `json:"cluster_args,omitempty"`
	ClusterNote string   `json:"cluster_note,omitempty"`
	// Checked are the kinds of cluster, node-groups and auto-mode, where the demo was run on a real cluster and
	// passed. The compatibility table says "run" for those, and "not run yet" for a kind it is meant for and has
	// no run on.
	Checked []string `json:"checked,omitempty"`
	Steps   []Step   `json:"steps,omitempty"`
	// Then are the commands that show the demo once the steps are done: a port-forward, a kubectl apply, a curl.
	Then []string `json:"then,omitempty"`
	// Tutorial is the page of the website with the whole walk-through, relative to the site root.
	Tutorial string `json:"tutorial,omitempty"`
	// SameAs lists demos that install the same sample with other options, so they cannot be up at the same time.
	SameAs []string `json:"same_as,omitempty"`
	// Ready is set for a demo that has nothing to show the moment its Pods are ready.
	Ready *Ready `json:"ready,omitempty"`
}

// All returns the demos, in the order of the README.
// Ready is for the demos that have nothing to show the moment their Pods are ready: the ones that read what runs in
// the cluster, and the ones that need time. It lets a person, or an agent, start the demo ahead of the meeting and
// put something in the cluster for it to read.
type Ready struct {
	// After is how long after the commands the demo has something to show, as measured in the runs of the tutorial.
	After string `json:"after"`
	// Needs is what has to be in the cluster for the demo to be worth showing, and the optional step that brings it.
	Needs string `json:"needs,omitempty"`
}

func All() ([]Demo, error) {
	var demos []Demo
	if err := yaml.UnmarshalStrict(source, &demos); err != nil {
		return nil, fmt.Errorf("demos.yaml: %w", err)
	}

	seen := map[string]bool{}
	for _, d := range demos {
		if err := d.validate(); err != nil {
			return nil, fmt.Errorf("demos.yaml: demo %q: %w", d.ID, err)
		}
		if seen[d.ID] {
			return nil, fmt.Errorf("demos.yaml: the id %q is there twice", d.ID)
		}
		seen[d.ID] = true
	}
	for _, d := range demos {
		for _, other := range d.SameAs {
			if !seen[other] {
				return nil, fmt.Errorf("demos.yaml: demo %q: same_as names %q, which is not a demo", d.ID, other)
			}
		}
	}

	return demos, nil
}

func (d Demo) validate() error {
	switch {
	case d.ID == "" || strings.ContainsAny(d.ID, " _") || d.ID != strings.ToLower(d.ID):
		return fmt.Errorf("the id is lower case words joined by dashes")
	case d.Name == "" || d.Category == "" || d.Shows == "":
		return fmt.Errorf("name, category and shows are required")
	case d.Cluster != AnyCluster && d.Cluster != NodeGroups && d.Cluster != AutoMode:
		return fmt.Errorf("cluster is %s, %s or %s, not %q", AnyCluster, NodeGroups, AutoMode, d.Cluster)
	}

	// A demo that does not run on every kind of cluster says why: the note is what the table shows next to "No".
	if d.Cluster != AnyCluster && d.ClusterNote == "" {
		return fmt.Errorf("cluster is %s, so cluster_note says why the demo does not run on the other kind", d.Cluster)
	}
	seen := map[string]bool{}
	for _, kind := range d.Checked {
		switch {
		case kind != NodeGroups && kind != AutoMode:
			return fmt.Errorf("checked has %s or %s, not %q", NodeGroups, AutoMode, kind)
		case !d.RunsOn(kind):
			return fmt.Errorf("checked has %s, and the demo is for %s clusters", kind, d.Cluster)
		case seen[kind]:
			return fmt.Errorf("checked has %s twice", kind)
		}
		seen[kind] = true
	}

	if d.Ready != nil && d.Ready.After == "" {
		return fmt.Errorf("ready needs after: how long until the demo has something to show")
	}

	for n, s := range d.Steps {
		install, run := s.Install != "", len(s.Run) > 0
		switch {
		case install == run:
			return fmt.Errorf("step %d has either install or run", n+1)
		case install && len(s.Undo) > 0:
			return fmt.Errorf("step %d: undo is for a run step, an install is removed with uninstall", n+1)
		case run && len(s.Args) > 0:
			return fmt.Errorf("step %d: args are for an install step, a run step has its flags in run", n+1)
		case s.Sample && (run || s.Optional):
			return fmt.Errorf("step %d: a sample is an install step, and it is not optional: it runs unless left out", n+1)
		case s.Sample && (d.Ready == nil || d.Ready.Needs == ""):
			return fmt.Errorf("step %d: a demo with a sample says in ready.needs what it reads in the cluster", n+1)
		}
	}

	return nil
}

// Find returns the demo with that id, or with that name of the README.
func Find(demos []Demo, name string) (Demo, bool) {
	for _, d := range demos {
		if d.ID == name || strings.EqualFold(d.Name, name) {
			return d, true
		}
	}

	return Demo{}, false
}

// Words returns the words of a Run or Undo command with the name of the cluster in place.
func Words(words []string, cluster string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = strings.ReplaceAll(w, Cluster, cluster)
	}

	return out
}
