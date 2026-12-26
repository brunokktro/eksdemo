package mcpserver

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brunokktro/eksdemo/pkg/demo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

// stepRunner ends each background command at once, with the outcome that the test gave for its application.
type stepRunner struct {
	mu      sync.Mutex
	ran     [][]string
	outcome map[string]string // a word of the command -> what it prints before it fails
}

func (r *stepRunner) Run(_ context.Context, args []string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ran = append(r.ran, args)

	return "plan of " + strings.Join(args, " ") + "\n", nil
}

func (r *stepRunner) Start(args []string, log io.Writer) (func() error, error) {
	r.mu.Lock()
	r.ran = append(r.ran, args)
	r.mu.Unlock()

	for word, text := range r.outcome {
		for _, a := range args {
			if a == word {
				io.WriteString(log, text+"\n")
				return func() error { return errors.New("exit status 1") }, nil
			}
		}
	}
	io.WriteString(log, "done "+strings.Join(args, " ")+"\n")

	return func() error { return nil }, nil
}

func (r *stepRunner) commands() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, args := range r.ran {
		out = append(out, strings.Join(args, " "))
	}

	return out
}

// demoTree is the tree of the other tests plus what the demos below use: an application with a required flag,
// an uninstall command, and a command that is not an install.
func demoTree() *cobra.Command {
	run := func(*cobra.Command, []string) {}
	root := tree()
	install := findCommand(root, "install")

	grafana := &cobra.Command{Use: "grafana", Short: "Dashboards", Run: run}
	grafana.Flags().StringP("admin-pass", "P", "", "admin password")
	grafana.MarkFlagRequired("admin-pass")
	grafana.Flags().StringP("cluster", "c", "", "cluster")
	grafana.MarkFlagRequired("cluster")
	grafana.Flags().Bool("dry-run", false, "print the steps")
	sample := &cobra.Command{Use: "sample", Short: "A sample", Run: run}
	sample.Flags().Int("replicas", 1, "number of Pods")
	sample.Flags().Bool("dry-run", false, "print the steps")
	install.AddCommand(grafana, sample)

	uninstall := &cobra.Command{Use: "uninstall"}
	withDeps := &cobra.Command{Use: "karpenter", Run: run}
	withDeps.Flags().BoolP("delete-dependencies", "D", false, "delete application dependencies")
	uninstall.AddCommand(withDeps, &cobra.Command{Use: "grafana", Run: run}, &cobra.Command{Use: "sample", Run: run})

	create := &cobra.Command{Use: "create"}
	create.AddCommand(&cobra.Command{Use: "nodegroup", Run: run})
	root.AddCommand(uninstall, create)

	return root
}

var testDemos = []demo.Demo{
	{ID: "scaling", Name: "Scaling", Category: "Compute", Shows: "nodes come and go", Cluster: demo.NodeGroups,
		Steps: []demo.Step{{Install: "karpenter"}, {Install: "sample", Args: []string{"--replicas", "12"}}},
		Then:  []string{"kubectl get nodes -w"}, Tutorial: "scaling/", SameAs: []string{"small"}},
	{ID: "small", Name: "Small", Category: "Compute", Shows: "one Pod", Cluster: demo.AnyCluster,
		Steps: []demo.Step{{Install: "sample"}}},
	{ID: "dashboards", Name: "Dashboards", Category: "Observability", Shows: "graphs", Cluster: demo.AnyCluster,
		Steps: []demo.Step{{Install: "karpenter"}, {Install: "grafana"}, {Install: "autoscaling keda", Optional: true}},
		Then:  []string{"kubectl port-forward service/grafana 3000:80"},
		Ready: &demo.Ready{After: "a minute after the commands", Needs: "Something to graph: include autoscaling keda"}},
	{ID: "arm", Name: "Arm nodes", Category: "Compute", Shows: "arm64 nodes", Cluster: demo.NodeGroups,
		Steps: []demo.Step{{Run: []string{"create", "nodegroup", "arm", "--cluster", demo.Cluster},
			Undo: []string{"delete", "nodegroup", "arm", "--cluster", demo.Cluster}}}},
	{ID: "words", Name: "Only words", Category: "Start", Shows: "nothing to run", Cluster: demo.AnyCluster},
}

func connectDemos(t *testing.T, allowChanges bool, runner Runner) *mcp.ClientSession {
	t.Helper()
	srv, err := New(Options{Version: "test", AllowChanges: allowChanges, Root: demoTree(), Runner: runner, JobDir: t.TempDir(), Demos: testDemos})
	if err != nil {
		t.Fatal(err)
	}

	serverSide, clientSide := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	return session
}

func waitFor(t *testing.T, session *mcp.ClientSession, id string) Job {
	t.Helper()
	var status Job
	deadline := time.Now().Add(5 * time.Second)
	for {
		if errText := call(t, session, "job_status", map[string]any{"id": id}, &status); errText != "" {
			t.Fatal(errText)
		}
		if status.State != StateRunning || time.Now().After(deadline) {
			return status
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestListAndDescribeDemos(t *testing.T) {
	session := connectDemos(t, false, &stepRunner{})

	var list listDemosOut
	if errText := call(t, session, "list_demos", nil, &list); errText != "" {
		t.Fatal(errText)
	}
	if len(list.Demos) != len(testDemos) || !reflect.DeepEqual(list.Categories, []string{"Compute", "Observability", "Compute", "Start"}) {
		t.Errorf("list: %d demos, categories %v", len(list.Demos), list.Categories)
	}
	if got := list.Demos[2].Applications; !reflect.DeepEqual(got, []string{"karpenter", "grafana"}) {
		t.Errorf("applications of a demo leave the optional step out: %v", got)
	}

	call(t, session, "list_demos", map[string]any{"category": "observability"}, &list)
	if len(list.Demos) != 1 || list.Demos[0].ID != "dashboards" {
		t.Errorf("by category: %+v", list.Demos)
	}
	call(t, session, "list_demos", map[string]any{"search": "ARM64"}, &list)
	if len(list.Demos) != 1 || list.Demos[0].ID != "arm" {
		t.Errorf("by text: %+v", list.Demos)
	}

	var d describeDemoOut
	if errText := call(t, session, "describe_demo", map[string]any{"demo": "dashboards"}, &d); errText != "" {
		t.Fatal(errText)
	}
	if len(d.Steps) != 3 || d.Steps[1].Command != "eksdemo install grafana --cluster <cluster>" {
		t.Fatalf("steps: %+v", d.Steps)
	}
	if len(d.Steps[1].Required) != 1 || d.Steps[1].Required[0].Name != "admin-pass" {
		t.Errorf("the required flag of grafana: %+v", d.Steps[1].Required)
	}
	for _, f := range d.Steps[1].Required {
		if f.Name == "cluster" {
			t.Error("the cluster is set by the tool and is not asked from the caller")
		}
	}
	if !d.Steps[2].Optional {
		t.Error("the third step is optional")
	}
	if want := []string{"eksdemo uninstall autoscaling keda --cluster <cluster>", "eksdemo uninstall grafana --cluster <cluster>", "eksdemo uninstall karpenter --cluster <cluster>"}; !reflect.DeepEqual(d.Cleanup, want) {
		t.Errorf("cleanup: %v", d.Cleanup)
	}

	call(t, session, "describe_demo", map[string]any{"demo": "Scaling"}, &d)
	if d.Demo.ID != "scaling" || d.Tutorial != Site+"scaling/" || !reflect.DeepEqual(d.SameAs, []string{"small"}) {
		t.Errorf("by name: %+v", d)
	}
	if d.Steps[1].Command != "eksdemo install sample --cluster <cluster> --replicas 12" {
		t.Errorf("the flags of the demo are in the command: %q", d.Steps[1].Command)
	}

	if errText := call(t, session, "describe_demo", map[string]any{"demo": "nope"}, nil); !strings.Contains(errText, "list_demos") {
		t.Errorf("unknown demo: %q", errText)
	}
}

func TestPlanDemoChangesNothing(t *testing.T) {
	runner := &stepRunner{}
	session := connectDemos(t, false, runner)

	var plan planDemosOut
	args := map[string]any{"demos": []string{"scaling", "arm"}, "cluster": "demo", "region": "us-east-2",
		"options": map[string]any{"sample": []string{"--replicas", "3"}}}
	if errText := call(t, session, "plan_demo", args, &plan); errText != "" {
		t.Fatal(errText)
	}

	want := []string{
		"eksdemo install karpenter --cluster demo --region us-east-2",
		"eksdemo install sample --cluster demo --region us-east-2 --replicas 12 --replicas 3",
		"eksdemo create nodegroup arm --cluster demo --region us-east-2",
	}
	if !reflect.DeepEqual(plan.Commands, want) {
		t.Errorf("commands:\n got %v\nwant %v", plan.Commands, want)
	}
	for _, c := range runner.commands() {
		if !strings.HasSuffix(c, "--dry-run") {
			t.Errorf("the plan ran a command with no dry run: %q", c)
		}
	}
	if len(runner.commands()) != 2 || !strings.Contains(plan.Plans[2].Output, "no dry run") {
		t.Errorf("a command with no --dry-run flag is not run by the plan: ran %v, third plan %q", runner.commands(), plan.Plans[2].Output)
	}

	// The read-only server does not have the tools that run a demo, and refuses a call to them.
	names := toolNames(t, session)
	for _, tool := range []string{"run_demo", "cleanup_demo"} {
		if names[tool] {
			t.Errorf("read-only server offers %s", tool)
		}
		if errText := call(t, session, tool, map[string]any{"demos": []string{"small"}, "cluster": "demo"}, nil); errText == "" {
			t.Errorf("read-only server ran %s", tool)
		}
	}
}

func TestRunSeveralDemosAsOneJob(t *testing.T) {
	runner := &stepRunner{}
	session := connectDemos(t, true, runner)

	var out runDemosOut
	args := map[string]any{"demos": []string{"scaling", "dashboards"}, "cluster": "demo",
		"options": map[string]any{"grafana": []string{"-P", "secret"}}, "include": []string{"autoscaling keda"}}
	if errText := call(t, session, "run_demo", args, &out); errText != "" {
		t.Fatal(errText)
	}
	if len(out.Job.Steps) != 4 || len(out.Then) != 2 {
		t.Fatalf("job: %+v then: %v", out.Job, out.Then)
	}
	// Only the demo that is not ready when its Pods are says when it is, and what it needs.
	wantReady := []string{"dashboards: has something to show a minute after the commands. Something to graph: include autoscaling keda"}
	if !reflect.DeepEqual(out.Ready, wantReady) {
		t.Errorf("ready:\n got %v\nwant %v", out.Ready, wantReady)
	}
	var listed listDemosOut
	if errText := call(t, session, "list_demos", map[string]any{}, &listed); errText != "" {
		t.Fatal(errText)
	}
	for _, d := range listed.Demos {
		if (d.Ready != nil) != (d.ID == "dashboards") {
			t.Errorf("list_demos: ready of %s is %v", d.ID, d.Ready)
		}
	}

	status := waitFor(t, session, out.Job.ID)
	if status.State != StateSucceeded {
		t.Fatalf("job: %+v", status)
	}
	// karpenter is in both demos and is installed once. The optional step runs because it was asked for.
	want := []string{
		"install karpenter --cluster demo",
		"install sample --cluster demo --replicas 12",
		"install grafana --cluster demo -P secret",
		"install autoscaling keda --cluster demo",
	}
	if !reflect.DeepEqual(runner.commands(), want) {
		t.Errorf("ran:\n got %v\nwant %v", runner.commands(), want)
	}
	if !strings.Contains(status.Output, "=== command 4 of 4") {
		t.Errorf("the log names each command: %q", status.Output)
	}
}

func TestRunDemoSkipsWhatIsThereAndStopsAtAFailure(t *testing.T) {
	runner := &stepRunner{outcome: map[string]string{
		"karpenter": `Error: cluster "demo" runs EKS Auto Mode, which already does the job of this application, nothing to install.`,
	}}
	session := connectDemos(t, true, runner)

	var out runDemosOut
	if errText := call(t, session, "run_demo", map[string]any{"demos": []string{"scaling"}, "cluster": "demo"}, &out); errText != "" {
		t.Fatal(errText)
	}
	status := waitFor(t, session, out.Job.ID)
	if status.State != StateSucceeded || len(status.Skipped) != 1 || !strings.Contains(status.Skipped[0], "karpenter") {
		t.Fatalf("an application that Auto Mode does the job of is skipped, and the sample is installed: %+v", status)
	}
	if len(runner.commands()) != 2 {
		t.Errorf("ran %v", runner.commands())
	}

	runner = &stepRunner{outcome: map[string]string{"karpenter": "Error: access denied"}}
	session = connectDemos(t, true, runner)
	call(t, session, "run_demo", map[string]any{"demos": []string{"scaling"}, "cluster": "demo"}, &out)
	status = waitFor(t, session, out.Job.ID)
	if status.State != StateFailed || !strings.Contains(status.Error, "command 1 of 2 failed") || status.Step != 1 {
		t.Fatalf("a real failure stops the job and names the command: %+v", status)
	}
	if len(runner.commands()) != 1 {
		t.Errorf("the command after the failure ran: %v", runner.commands())
	}
}

func TestRunDemoCallsThatMustBeRefused(t *testing.T) {
	runner := &stepRunner{}
	session := connectDemos(t, true, runner)

	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"a required flag is missing", map[string]any{"demos": []string{"dashboards"}, "cluster": "demo"}, "--admin-pass"},
		{"two versions of the same sample", map[string]any{"demos": []string{"scaling", "small"}, "cluster": "demo"}, "different flags"},
		{"an option for an application the demo does not have", map[string]any{"demos": []string{"small"}, "cluster": "demo",
			"options": map[string]any{"grafana": []string{"-P", "x"}}}, "do not install"},
		{"the cluster in options", map[string]any{"demos": []string{"small"}, "cluster": "demo",
			"options": map[string]any{"sample": []string{"--cluster", "prod"}}}, "set by the tool"},
		{"the dry run in options", map[string]any{"demos": []string{"small"}, "cluster": "demo",
			"options": map[string]any{"sample": []string{"--dry-run"}}}, "set by the tool"},
		// The two below are refused by the schema of the tool, before its code runs.
		{"no cluster", map[string]any{"demos": []string{"small"}}, `missing properties: ["cluster"]`},
		{"an empty cluster", map[string]any{"demos": []string{"small"}, "cluster": ""}, "cluster is required"},
		{"an empty list of demos", map[string]any{"demos": []string{}, "cluster": "demo"}, "demos is required"},
		{"a cluster that is a flag", map[string]any{"demos": []string{"small"}, "cluster": "--all"}, "cannot start with a dash"},
		{"no demo", map[string]any{"cluster": "demo"}, `missing properties: ["demos"]`},
		{"an unknown demo", map[string]any{"demos": []string{"nope"}, "cluster": "demo"}, "list_demos"},
		{"a demo with nothing to run", map[string]any{"demos": []string{"words"}, "cluster": "demo"}, "no command to run"},
	}
	for _, c := range cases {
		if errText := call(t, session, "run_demo", c.args, nil); !strings.Contains(errText, c.want) {
			t.Errorf("%s: got %q, want an error with %q", c.name, errText, c.want)
		}
	}
	if len(runner.commands()) != 0 {
		t.Errorf("a refused call ran something: %v", runner.commands())
	}
}

func TestCleanupDemo(t *testing.T) {
	runner := &stepRunner{outcome: map[string]string{"grafana": "Error: release: not found"}}
	session := connectDemos(t, true, runner)

	var job Job
	args := map[string]any{"demos": []string{"dashboards", "arm"}, "cluster": "demo", "delete_dependencies": true}
	if errText := call(t, session, "cleanup_demo", args, &job); errText != "" {
		t.Fatal(errText)
	}
	status := waitFor(t, session, job.ID)
	if status.State != StateSucceeded || len(status.Skipped) != 1 {
		t.Fatalf("an application that is not installed does not fail the cleanup: %+v", status)
	}

	// The last demo first, and in each demo the last step first. Only karpenter has dependencies to delete.
	want := []string{
		"delete nodegroup arm --cluster demo",
		"uninstall autoscaling keda --cluster demo",
		"uninstall grafana --cluster demo",
		"uninstall karpenter --cluster demo --delete-dependencies",
	}
	if !reflect.DeepEqual(runner.commands(), want) {
		t.Errorf("ran:\n got %v\nwant %v", runner.commands(), want)
	}

	if errText := call(t, session, "cleanup_demo", map[string]any{"demos": []string{"words"}, "cluster": "demo"}, nil); !strings.Contains(errText, "nothing to uninstall") {
		t.Errorf("a demo with no step: %q", errText)
	}
}

func TestPresentDemoPrompt(t *testing.T) {
	session := connectDemos(t, false, &stepRunner{})

	res, err := session.GetPrompt(context.Background(), &mcp.GetPromptParams{
		Name: "present_demo", Arguments: map[string]string{"demo": "Scaling", "cluster": "demo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Messages[0].Content.(*mcp.TextContent).Text
	for _, want := range []string{`"scaling"`, `"demo"`, "nodes come and go", "describe_demo", "plan_demo", "run_demo", "cleanup_demo", "Do not invent a value",
		// A demo that reads the cluster: the agent offers the application for it to read, and says how long it
		// takes to have something to show.
		"'ready' note", "marked 'sample'", "'exclude' of plan_demo and run_demo", "(the 'include')", "does not open an empty page",
		"Name in 'keep'"} {
		if !strings.Contains(text, want) {
			t.Errorf("the prompt does not have %s", want)
		}
	}

	for _, args := range []map[string]string{{"demo": "scaling"}, {"cluster": "demo"}, {"demo": "nope", "cluster": "demo"}} {
		if _, err := session.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: "present_demo", Arguments: args}); err == nil {
			t.Errorf("a prompt with %v was accepted", args)
		}
	}
}
