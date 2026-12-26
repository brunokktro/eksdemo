package demo

import (
	"strings"
	"testing"
)

func TestTheRulesOfChecked(t *testing.T) {
	base := Demo{ID: "vm", Name: "A VM", Category: "Compute", Shows: "a virtual machine"}

	cases := []struct {
		name    string
		cluster string
		note    string
		checked []string
		want    string // "" when the demo is valid
	}{
		{"any cluster, run on both", AnyCluster, "", []string{NodeGroups, AutoMode}, ""},
		{"any cluster, run on none yet", AnyCluster, "", nil, ""},
		{"node groups only, with the reason", NodeGroups, "Its agent does not start on the nodes of Auto Mode", []string{NodeGroups}, ""},
		{"node groups only, with no reason", NodeGroups, "", []string{NodeGroups}, "cluster_note says why"},
		{"checked on a kind it is not for", NodeGroups, "Its agent does not start there", []string{AutoMode}, "the demo is for node-groups clusters"},
		{"a kind that does not exist", AnyCluster, "", []string{"fargate"}, `not "fargate"`},
		{"the same kind twice", AnyCluster, "", []string{AutoMode, AutoMode}, "twice"},
		// "any" is not a kind of cluster that something was run on.
		{"any as a kind", AnyCluster, "", []string{AnyCluster}, `not "any"`},
	}
	for _, c := range cases {
		d := base
		d.Cluster, d.ClusterNote, d.Checked = c.cluster, c.note, c.checked
		err := d.validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", c.name, err, c.want)
		}
	}
}

func TestCompatibilityTable(t *testing.T) {
	demos := []Demo{
		{Name: "Cost", Category: "Observability", Cluster: AnyCluster, Checked: []string{NodeGroups, AutoMode}, Tutorial: "opencost/"},
		{Name: "A VM", Category: "Compute", Cluster: NodeGroups, Checked: []string{NodeGroups}, ClusterNote: "Its agent does not start on Auto Mode"},
		{Name: "Sandbox", Category: "Security", Cluster: AutoMode, ClusterNote: "A feature of the nodes of Auto Mode"},
		{Name: "New", Category: "Compute", Cluster: AnyCluster, Checked: []string{AutoMode}, Tutorial: "argo-rollouts/#let-the-metric-decide"},
	}

	want := `| Demo | Category | EKS with node groups | EKS Auto Mode | Note |
|---|---|---|---|---|
| [Cost](opencost.md) | Observability | Yes, run | Yes, run |  |
| A VM | Compute | Yes, run | No | Its agent does not start on Auto Mode |
| Sandbox | Security | No | Yes, not run yet | A feature of the nodes of Auto Mode |
| [New](argo-rollouts.md#let-the-metric-decide) | Compute | Yes, not run yet | Yes, run |  |
`
	if got := Compatibility(demos, ""); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// On the website the link is the directory of the page.
	if got := Compatibility(demos[:1], "https://example.org/eksdemo/"); !strings.Contains(got, "[Cost](https://example.org/eksdemo/opencost/)") {
		t.Errorf("the link with a site: %s", got)
	}
}

// Every cell of the table of the real demos is a statement about a run on a real cluster. A demo that is meant for
// a kind of cluster and has no run on it shows as "not run yet", and this test says which ones, so that the list
// only grows on purpose.
func TestEveryDemoWasRunWhereItIsMeantToRun(t *testing.T) {
	demos, err := All()
	if err != nil {
		t.Fatal(err)
	}

	var notRun []string
	for _, d := range demos {
		for _, kind := range kinds {
			if d.RunsOn(kind) && !d.CheckedOn(kind) {
				notRun = append(notRun, d.ID+" on "+kind)
			}
		}
	}
	if len(notRun) > 0 {
		t.Errorf("%d cells of the compatibility table have no run: %s. Run the demo there and add the kind to "+
			"its `checked`, or set its `cluster` and say why in `cluster_note`", len(notRun), strings.Join(notRun, ", "))
	}
}
