package demo

import (
	"strings"
	"testing"
)

func TestTheRulesOfASampleStep(t *testing.T) {
	base := Demo{ID: "cost", Name: "Cost", Category: "Observability", Shows: "what a namespace costs", Cluster: AnyCluster}
	reads := &Ready{After: "two minutes after the commands", Needs: "It prices what runs in the cluster"}

	cases := []struct {
		name  string
		steps []Step
		ready *Ready
		want  string // "" when the demo is valid
	}{
		{"a sample of a demo that says what it reads", []Step{{Install: "opencost"}, {Install: "store", Sample: true}}, reads, ""},
		{"a sample that is also optional", []Step{{Install: "store", Sample: true, Optional: true}}, reads, "it is not optional"},
		{"a sample that is not an install", []Step{{Run: []string{"create", "nodegroup"}, Sample: true}}, reads, "a sample is an install step"},
		{"a sample with no ready note", []Step{{Install: "store", Sample: true}}, nil, "ready.needs"},
		{"a sample with a ready note that has no needs", []Step{{Install: "store", Sample: true}}, &Ready{After: "a minute"}, "ready.needs"},
	}
	for _, c := range cases {
		d := base
		d.Steps, d.Ready = c.steps, c.ready
		err := d.validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", c.name, err, c.want)
		}
	}
}

func TestTheDemosThatReadTheClusterBringASample(t *testing.T) {
	demos, err := All()
	if err != nil {
		t.Fatal(err)
	}

	// These show what runs in the cluster: on one with nothing but its system namespaces they show nothing.
	for _, id := range []string{"prometheus-grafana", "opencost", "kubecost"} {
		d, ok := Find(demos, id)
		if !ok {
			t.Fatalf("no demo %q", id)
		}
		var samples int
		for _, s := range d.Steps {
			if s.Sample {
				samples++
			}
		}
		if samples != 1 {
			t.Errorf("%s: %d sample steps, want 1", id, samples)
		}
	}
}
