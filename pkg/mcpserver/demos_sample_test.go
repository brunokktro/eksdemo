package mcpserver

import (
	"reflect"
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/demo"
)

// withCostDemo adds a demo that reads what runs in the cluster: it has a sample step, the application it reads.
func withCostDemo(t *testing.T) {
	t.Helper()
	before := testDemos
	testDemos = append(append([]demo.Demo{}, before...), demo.Demo{
		ID: "cost", Name: "Cost", Category: "Observability", Shows: "what a namespace costs", Cluster: demo.AnyCluster,
		Steps: []demo.Step{{Install: "karpenter"}, {Install: "sample", Sample: true}},
		Ready: &demo.Ready{After: "two minutes after the commands", Needs: "It prices what runs in the cluster"},
	})
	t.Cleanup(func() { testDemos = before })
}

func TestASampleRunsWithTheDemoUnlessLeftOut(t *testing.T) {
	withCostDemo(t)
	runner := &stepRunner{}
	session := connectDemos(t, true, runner)

	var described describeDemoOut
	if errText := call(t, session, "describe_demo", map[string]any{"demo": "cost"}, &described); errText != "" {
		t.Fatal(errText)
	}
	if len(described.Steps) != 2 || described.Steps[0].Sample || !described.Steps[1].Sample || described.Steps[1].Optional {
		t.Errorf("describe_demo marks the sample step, and only it: %+v", described.Steps)
	}

	// With nothing said, the demo brings its sample: on an empty cluster it would have nothing to read.
	var out runDemosOut
	if errText := call(t, session, "run_demo", map[string]any{"demos": []string{"cost"}, "cluster": "demo"}, &out); errText != "" {
		t.Fatal(errText)
	}
	waitFor(t, session, out.Job.ID)
	want := []string{"install karpenter --cluster demo", "install sample --cluster demo"}
	if !reflect.DeepEqual(runner.commands(), want) {
		t.Errorf("ran:\n got %v\nwant %v", runner.commands(), want)
	}

	// On a cluster that has an application, the caller leaves the sample out.
	runner = &stepRunner{}
	session = connectDemos(t, true, runner)
	args := map[string]any{"demos": []string{"cost"}, "cluster": "demo", "exclude": []string{"sample"}}
	if errText := call(t, session, "run_demo", args, &out); errText != "" {
		t.Fatal(errText)
	}
	waitFor(t, session, out.Job.ID)
	if want := []string{"install karpenter --cluster demo"}; !reflect.DeepEqual(runner.commands(), want) {
		t.Errorf("with exclude, ran:\n got %v\nwant %v", runner.commands(), want)
	}
}

func TestOnlyASampleCanBeLeftOut(t *testing.T) {
	withCostDemo(t)
	runner := &stepRunner{}
	session := connectDemos(t, true, runner)

	cases := []struct {
		name string
		args map[string]any
	}{
		{"a step that is the demo", map[string]any{"demos": []string{"cost"}, "cluster": "demo", "exclude": []string{"karpenter"}}},
		{"an application the demo does not have", map[string]any{"demos": []string{"cost"}, "cluster": "demo", "exclude": []string{"grafana"}}},
		// In the demo "small" the application "sample" is the demo itself, not a sample of it.
		{"the same application where it is not a sample", map[string]any{"demos": []string{"small"}, "cluster": "demo", "exclude": []string{"sample"}}},
	}
	for _, c := range cases {
		for _, tool := range []string{"plan_demo", "run_demo"} {
			if errText := call(t, session, tool, c.args, nil); !strings.Contains(errText, "not a sample of these demos") {
				t.Errorf("%s, %s: got %q", c.name, tool, errText)
			}
		}
	}
	if len(runner.commands()) != 0 {
		t.Errorf("a refused call ran something: %v", runner.commands())
	}
}

func TestCleanupKeepsWhatItIsToldToKeep(t *testing.T) {
	withCostDemo(t)
	runner := &stepRunner{}
	session := connectDemos(t, true, runner)

	// The store was in the cluster before the demo: the cleanup of the demo leaves it.
	var job Job
	args := map[string]any{"demos": []string{"cost"}, "cluster": "demo", "keep": []string{"sample"}}
	if errText := call(t, session, "cleanup_demo", args, &job); errText != "" {
		t.Fatal(errText)
	}
	waitFor(t, session, job.ID)
	if want := []string{"uninstall karpenter --cluster demo"}; !reflect.DeepEqual(runner.commands(), want) {
		t.Errorf("ran:\n got %v\nwant %v", runner.commands(), want)
	}

	// With nothing to keep, the sample goes with the demo.
	runner = &stepRunner{}
	session = connectDemos(t, true, runner)
	if errText := call(t, session, "cleanup_demo", map[string]any{"demos": []string{"cost"}, "cluster": "demo"}, &job); errText != "" {
		t.Fatal(errText)
	}
	waitFor(t, session, job.ID)
	if want := []string{"uninstall sample --cluster demo", "uninstall karpenter --cluster demo"}; !reflect.DeepEqual(runner.commands(), want) {
		t.Errorf("ran:\n got %v\nwant %v", runner.commands(), want)
	}

	// A name that is not of these demos is a mistake, not something to ignore.
	args = map[string]any{"demos": []string{"cost"}, "cluster": "demo", "keep": []string{"grafana"}}
	if errText := call(t, session, "cleanup_demo", args, nil); !strings.Contains(errText, "do not install: grafana") {
		t.Errorf("keep with a name of another demo: %q", errText)
	}
	// Keeping everything leaves nothing to do, and the tool says so.
	args = map[string]any{"demos": []string{"cost"}, "cluster": "demo", "keep": []string{"sample", "karpenter"}}
	if errText := call(t, session, "cleanup_demo", args, nil); !strings.Contains(errText, "nothing to uninstall") {
		t.Errorf("keep of every application: %q", errText)
	}
}
