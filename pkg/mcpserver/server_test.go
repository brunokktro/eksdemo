package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

// fakeRunner records the commands instead of running eksdemo.
type fakeRunner struct {
	mu      sync.Mutex
	ran     [][]string
	output  string
	err     error
	release chan struct{} // a background job ends when this is closed
}

func (f *fakeRunner) Run(_ context.Context, args []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ran = append(f.ran, args)

	return f.output, f.err
}

func (f *fakeRunner) Start(args []string, log io.Writer) (func() error, error) {
	f.mu.Lock()
	f.ran = append(f.ran, args)
	f.mu.Unlock()
	io.WriteString(log, "line 1\nline 2\n")

	return func() error { <-f.release; return f.err }, nil
}

func (f *fakeRunner) last() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ran) == 0 {
		return nil
	}

	return f.ran[len(f.ran)-1]
}

// tree is a small copy of the shape of the eksdemo command tree.
func tree() *cobra.Command {
	run := func(*cobra.Command, []string) {}
	root := &cobra.Command{Use: "eksdemo"}
	root.PersistentFlags().String("region", "", "the region to use")

	install := &cobra.Command{Use: "install"}
	karpenter := &cobra.Command{Use: "karpenter", Short: "Karpenter Node Autoscaling", Run: run}
	karpenter.Flags().IntP("replicas", "r", 1, "number of replicas")
	karpenter.Flags().Bool("dry-run", false, "don't install, just print out all installation steps")
	autoscaling := &cobra.Command{Use: "autoscaling", Short: "Kubernetes Autoscaling Applications"}
	autoscaling.AddCommand(&cobra.Command{Use: "keda", Short: "Kubernetes-based Event Driven Autoscaling", Run: run})
	install.AddCommand(karpenter, autoscaling, &cobra.Command{Use: "secret", Hidden: true, Run: run})

	get := &cobra.Command{Use: "get"}
	get.AddCommand(&cobra.Command{Use: "cluster", Short: "EKS Cluster", Aliases: []string{"clusters"}, Run: run},
		&cobra.Command{Use: "node", Short: "Kubernetes Node", Run: run})

	root.AddCommand(install, get, &cobra.Command{Use: "delete", Run: run})

	return root
}

// connect starts a server with the fake runner and returns a client session connected to it.
func connect(t *testing.T, allowChanges bool) (*mcp.ClientSession, *fakeRunner) {
	t.Helper()
	runner := &fakeRunner{output: "ok\n", release: make(chan struct{})}

	srv, err := New(Options{Version: "test", AllowChanges: allowChanges, Root: tree(), Runner: runner, JobDir: t.TempDir()})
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

	return session, runner
}

// call runs a tool and decodes its structured result into out. It returns the error text of a failed call.
func call(t *testing.T, session *mcp.ClientSession, tool string, args map[string]any, out any) string {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if res.IsError {
		text := ""
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		if text == "" {
			text = "tool error"
		}

		return text
	}
	if out != nil {
		data, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: result does not decode: %v", tool, err)
		}
	}

	return ""
}

func toolNames(t *testing.T, session *mcp.ClientSession) map[string]bool {
	t.Helper()
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range res.Tools {
		names[tool.Name] = true
	}

	return names
}

func TestChangeToolsNeedTheFlag(t *testing.T) {
	changeTools := []string{"install_application", "uninstall_application", "create_cluster", "delete_cluster", "job_status", "list_jobs", "run_demo", "cleanup_demo"}

	readOnly, _ := connect(t, false)
	names := toolNames(t, readOnly)
	for _, want := range []string{"list_applications", "describe_application", "list_resources", "get", "plan_install", "plan_create_cluster", "describe_architecture", "list_demos", "describe_demo", "plan_demo"} {
		if !names[want] {
			t.Errorf("read-only server lacks %s: %v", want, names)
		}
	}
	if len(names) != 10 {
		t.Errorf("read-only server offers %d tools, want 10: %v", len(names), names)
	}
	for _, tool := range changeTools {
		if names[tool] {
			t.Errorf("read-only server offers %s", tool)
		}
		// A client that calls the tool anyway must be refused, not only kept from seeing it.
		if errText := call(t, readOnly, tool, map[string]any{"name": "demo", "application": "karpenter", "cluster": "demo", "id": "x"}, nil); errText == "" {
			t.Errorf("read-only server ran %s", tool)
		}
	}

	withChanges, _ := connect(t, true)
	names = toolNames(t, withChanges)
	for _, tool := range changeTools {
		if !names[tool] {
			t.Errorf("server with changes allowed lacks %s", tool)
		}
	}
}

func TestCatalog(t *testing.T) {
	session, runner := connect(t, false)

	var apps listApplicationsOut
	if errText := call(t, session, "list_applications", nil, &apps); errText != "" {
		t.Fatal(errText)
	}
	got := []string{}
	for _, a := range apps.Applications {
		got = append(got, a.Name)
	}
	// Grouped applications are listed with both words, hidden commands are not listed.
	if want := []string{"autoscaling keda", "karpenter"}; !reflect.DeepEqual(got, want) {
		t.Errorf("applications = %v, want %v", got, want)
	}

	call(t, session, "list_applications", map[string]any{"search": "EVENT"}, &apps)
	if len(apps.Applications) != 1 || apps.Applications[0].Name != "autoscaling keda" || apps.Applications[0].Group != "autoscaling" {
		t.Errorf("search: %+v", apps.Applications)
	}

	var described describeApplicationOut
	if errText := call(t, session, "describe_application", map[string]any{"application": "karpenter"}, &described); errText != "" {
		t.Fatal(errText)
	}
	flags := map[string]Flag{}
	for _, f := range described.Flags {
		flags[f.Name] = f
	}
	if f := flags["replicas"]; f.Shorthand != "r" || f.Type != "int" || f.Default != "1" {
		t.Errorf("replicas flag: %+v", f)
	}
	if _, ok := flags["region"]; !ok {
		t.Error("the inherited region flag is missing")
	}

	if runner.last() != nil {
		t.Errorf("the catalog tools ran eksdemo: %v", runner.last())
	}
}

func TestGet(t *testing.T) {
	session, runner := connect(t, false)

	var out CommandOut
	if errText := call(t, session, "get", map[string]any{"resource": "node", "cluster": "demo", "region": "us-east-1"}, &out); errText != "" {
		t.Fatal(errText)
	}
	if want := []string{"get", "node", "--cluster", "demo", "--output", "json", "--region", "us-east-1"}; !reflect.DeepEqual(runner.last(), want) {
		t.Errorf("ran %v, want %v", runner.last(), want)
	}
	if out.Output != "ok\n" || out.Command != "eksdemo get node --cluster demo --output json --region us-east-1" {
		t.Errorf("result: %+v", out)
	}

	// An alias of a resource is accepted.
	if errText := call(t, session, "get", map[string]any{"resource": "clusters"}, nil); errText != "" {
		t.Errorf("alias: %s", errText)
	}
}

func TestPlanAlwaysDryRuns(t *testing.T) {
	session, runner := connect(t, false)

	if errText := call(t, session, "plan_install", map[string]any{"application": "autoscaling keda", "cluster": "demo", "args": []string{"--replicas", "2"}}, nil); errText != "" {
		t.Fatal(errText)
	}
	if want := []string{"install", "autoscaling", "keda", "--cluster", "demo", "--replicas", "2", "--dry-run"}; !reflect.DeepEqual(runner.last(), want) {
		t.Errorf("ran %v, want %v", runner.last(), want)
	}

	if errText := call(t, session, "plan_create_cluster", map[string]any{"name": "demo", "args": []string{"--auto-mode"}}, nil); errText != "" {
		t.Fatal(errText)
	}
	if want := []string{"create", "cluster", "demo", "--auto-mode", "--dry-run"}; !reflect.DeepEqual(runner.last(), want) {
		t.Errorf("ran %v, want %v", runner.last(), want)
	}
}

// The defect: the documentation writes grouped applications with a dash ("eksdemo install autoscaling-keda"), and
// an agent that copied that name was told "unknown application".
func TestDashFormOfAGroupedApplication(t *testing.T) {
	session, runner := connect(t, false)

	if errText := call(t, session, "plan_install", map[string]any{"application": "autoscaling-keda", "cluster": "demo"}, nil); errText != "" {
		t.Fatal(errText)
	}
	if want := []string{"install", "autoscaling", "keda", "--cluster", "demo", "--dry-run"}; !reflect.DeepEqual(runner.last(), want) {
		t.Errorf("ran %v, want %v", runner.last(), want)
	}

	var described describeApplicationOut
	if errText := call(t, session, "describe_application", map[string]any{"application": "autoscaling-keda"}, &described); errText != "" {
		t.Errorf("describe_application: %s", errText)
	}

	// A dash form that matches no listed application is still unknown.
	if errText := call(t, session, "plan_install", map[string]any{"application": "autoscaling-nope", "cluster": "demo"}, nil); errText == "" {
		t.Errorf("autoscaling-nope was accepted and ran %v", runner.last())
	}
}

// A plan must stay a plan, and a tool must stay inside its command, whatever the caller sends.
func TestCallsThatMustBeRefused(t *testing.T) {
	session, runner := connect(t, true)
	before := len(runner.ran)

	refused := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"dry run turned off in a plan", "plan_install", map[string]any{"application": "karpenter", "cluster": "demo", "args": []string{"--dry-run=false"}}},
		{"dry run turned off in a cluster plan", "plan_create_cluster", map[string]any{"name": "demo", "args": []string{"--dry-run=false"}}},
		{"dry run passed to an install", "install_application", map[string]any{"application": "karpenter", "cluster": "demo", "args": []string{"--dry-run"}}},
		{"second cluster flag", "plan_install", map[string]any{"application": "karpenter", "cluster": "demo", "args": []string{"-c", "other"}}},
		{"second cluster flag, glued", "plan_install", map[string]any{"application": "karpenter", "cluster": "demo", "args": []string{"-cother"}}},
		{"flag in the application name", "plan_install", map[string]any{"application": "karpenter --dry-run=false", "cluster": "demo"}},
		{"unknown application", "plan_install", map[string]any{"application": "nope", "cluster": "demo"}},
		{"hidden application", "plan_install", map[string]any{"application": "secret", "cluster": "demo"}},
		{"group without an application", "plan_install", map[string]any{"application": "autoscaling", "cluster": "demo"}},
		{"no cluster", "plan_install", map[string]any{"application": "karpenter"}},
		{"another command as a resource", "get", map[string]any{"resource": "../delete"}},
		{"output format in get", "get", map[string]any{"resource": "cluster", "args": []string{"-o", "yaml"}}},
		{"cluster name that is a flag", "delete_cluster", map[string]any{"name": "--all"}},
		{"no cluster name", "create_cluster", map[string]any{"name": ""}},
	}

	for _, tt := range refused {
		if errText := call(t, session, tt.tool, tt.args, nil); errText == "" {
			t.Errorf("%s: the call was accepted and ran %v", tt.name, runner.last())
		}
	}
	if len(runner.ran) != before {
		t.Errorf("refused calls ran eksdemo %d times: %v", len(runner.ran)-before, runner.ran[before:])
	}
}

func TestCommandFailure(t *testing.T) {
	session, runner := connect(t, false)
	runner.err, runner.output = errors.New("exit status 1"), "Error: cluster \"demo\" not found\n"

	errText := call(t, session, "plan_install", map[string]any{"application": "karpenter", "cluster": "demo"}, nil)
	for _, want := range []string{"eksdemo install karpenter --cluster demo --dry-run failed", "exit status 1", `cluster "demo" not found`} {
		if !strings.Contains(errText, want) {
			t.Errorf("the error lacks %q: %s", want, errText)
		}
	}
}

func TestJob(t *testing.T) {
	session, runner := connect(t, true)

	var job Job
	if errText := call(t, session, "create_cluster", map[string]any{"name": "demo", "region": "us-east-1", "args": []string{"--auto-mode"}}, &job); errText != "" {
		t.Fatal(errText)
	}
	if want := []string{"create", "cluster", "demo", "--region", "us-east-1", "--auto-mode"}; !reflect.DeepEqual(runner.last(), want) {
		t.Errorf("ran %v, want %v", runner.last(), want)
	}
	if job.ID == "" || job.State != StateRunning {
		t.Fatalf("job: %+v", job)
	}

	var status Job
	if errText := call(t, session, "job_status", map[string]any{"id": job.ID}, &status); errText != "" {
		t.Fatal(errText)
	}
	if status.State != StateRunning || !strings.Contains(status.Output, "line 2") {
		t.Errorf("running job: %+v", status)
	}

	runner.mu.Lock()
	runner.err = errors.New("exit status 1")
	runner.mu.Unlock()
	close(runner.release)

	deadline := time.Now().Add(5 * time.Second)
	for status.State == StateRunning && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		call(t, session, "job_status", map[string]any{"id": job.ID}, &status)
	}
	if status.State != StateFailed || status.Error != "exit status 1" {
		t.Errorf("finished job: %+v", status)
	}

	var all listJobsOut
	call(t, session, "list_jobs", nil, &all)
	if len(all.Jobs) != 1 || all.Jobs[0].ID != job.ID {
		t.Errorf("jobs: %+v", all.Jobs)
	}

	if errText := call(t, session, "job_status", map[string]any{"id": "nope"}, nil); !strings.Contains(errText, "no job") {
		t.Errorf("unknown job: %q", errText)
	}
}

func TestPruneLogs(t *testing.T) {
	dir := t.TempDir()
	old, recent, other := filepath.Join(dir, "old.log"), filepath.Join(dir, "recent.log"), filepath.Join(dir, "notes.txt")
	for _, f := range []string{old, recent, other} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-30 * 24 * time.Hour)
	os.Chtimes(old, long, long)
	os.Chtimes(other, long, long)

	pruneLogs(dir, time.Now().Add(-logRetention))

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("the old log was kept")
	}
	// A recent log stays, and so does a file that is not a job log, whatever its age.
	for _, f := range []string{recent, other} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s was deleted", filepath.Base(f))
		}
	}

	pruneLogs(filepath.Join(dir, "missing"), time.Now()) // a folder that does not exist is not an error
}

func TestTail(t *testing.T) {
	if out, cut := tail("short", 10); out != "short" || cut {
		t.Errorf("short text: %q %v", out, cut)
	}
	if out, cut := tail("first line\nsecond line\nthird line\n", 18); out != "third line\n" || !cut {
		t.Errorf("long text: %q %v", out, cut)
	}
}
