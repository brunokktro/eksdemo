//go:build live

package mcpserver

// Live test of the MCP server: it starts a built eksdemo binary as an MCP server over standard input and
// output, the way an agent does, and drives it against a real cluster. It creates and removes one small
// application, `example-inflate`.
//
//	EKSDEMO_BIN=/path/to/eksdemo EKSDEMO_CLUSTER=<cluster> go test -tags live -run TestLive -v ./pkg/mcpserver/
//
// It needs AWS credentials and a kubeconfig context for the cluster.

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func liveSession(t *testing.T, serverArgs ...string) *mcp.ClientSession {
	t.Helper()
	bin := os.Getenv("EKSDEMO_BIN")
	if bin == "" || os.Getenv("EKSDEMO_CLUSTER") == "" {
		t.Skip("EKSDEMO_BIN and EKSDEMO_CLUSTER are not set")
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "live-test", Version: "test"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: exec.Command(bin, serverArgs...)}, nil)
	if err != nil {
		t.Fatalf("failed to start %s %v: %v", bin, serverArgs, err)
	}
	t.Cleanup(func() { session.Close() })

	return session
}

func TestLiveReadAndPlan(t *testing.T) {
	session := liveSession(t, "mcp")
	cluster := os.Getenv("EKSDEMO_CLUSTER")

	init := session.InitializeResult()
	t.Logf("server %s %s, protocol %s", init.ServerInfo.Name, init.ServerInfo.Version, init.ProtocolVersion)

	names := toolNames(t, session)
	t.Logf("tools: %v", names)
	if len(names) != 6 || names["create_cluster"] {
		t.Fatalf("a server without --allow-changes offers: %v", names)
	}

	var apps listApplicationsOut
	if errText := call(t, session, "list_applications", nil, &apps); errText != "" {
		t.Fatal(errText)
	}
	t.Logf("catalog: %d applications", len(apps.Applications))
	if len(apps.Applications) < 50 {
		t.Errorf("catalog has %d applications, expected the whole catalog", len(apps.Applications))
	}

	var described describeApplicationOut
	if errText := call(t, session, "describe_application", map[string]any{"application": "example inflate"}, &described); errText != "" {
		t.Fatal(errText)
	}
	t.Logf("example inflate: %s, %d flags", described.Usage, len(described.Flags))

	var got CommandOut
	if errText := call(t, session, "get", map[string]any{"resource": "cluster", "name": cluster}, &got); errText != "" {
		t.Fatal(errText)
	}
	var clusters []map[string]any
	if err := json.Unmarshal([]byte(got.Output), &clusters); err != nil {
		t.Fatalf("get cluster did not return JSON: %v\n%s", err, got.Output)
	}
	if len(clusters) != 1 || clusters[0]["Name"] != cluster {
		t.Errorf("get cluster returned %d clusters: %.300s", len(clusters), got.Output)
	}
	t.Logf("get cluster: name=%v version=%v status=%v", clusters[0]["Name"], clusters[0]["Version"], clusters[0]["Status"])

	var plan CommandOut
	if errText := call(t, session, "plan_install", map[string]any{"application": "example inflate", "cluster": cluster, "args": []string{"--replicas", "1"}}, &plan); errText != "" {
		t.Fatal(errText)
	}
	if !strings.Contains(plan.Output, "kind: Deployment") || !strings.Contains(plan.Output, "replicas: 1") {
		t.Errorf("the plan does not show the Deployment:\n%.600s", plan.Output)
	}
	t.Logf("plan_install ran %q and printed %d bytes", plan.Command, len(plan.Output))

	if errText := call(t, session, "plan_install", map[string]any{"application": "example inflate", "cluster": cluster, "args": []string{"--dry-run=false"}}, nil); errText == "" {
		t.Error("a plan with the dry run turned off was accepted")
	}

	// The plan changed nothing: the Deployment of the application is not on the cluster. The namespace is not
	// a good witness, because an uninstall leaves it.
	out, _ := exec.Command("kubectl", "-n", "inflate", "get", "deployment", "inflate", "--ignore-not-found", "-o", "name").CombinedOutput()
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("after the plan the Deployment exists: %s", out)
	}

	var plannedCluster CommandOut
	if errText := call(t, session, "plan_create_cluster", map[string]any{"name": "mcp-plan-only", "args": []string{"--auto-mode"}}, &plannedCluster); errText != "" {
		t.Fatal(errText)
	}
	if !strings.Contains(plannedCluster.Output, "autoModeConfig") {
		t.Errorf("the cluster plan does not show Auto Mode:\n%.400s", plannedCluster.Output)
	}

	if errText := call(t, session, "install_application", map[string]any{"application": "example inflate", "cluster": cluster}, nil); errText == "" {
		t.Error("a server without --allow-changes ran install_application")
	}
}

func TestLiveChange(t *testing.T) {
	session := liveSession(t, "mcp", "--allow-changes")
	cluster := os.Getenv("EKSDEMO_CLUSTER")

	waitFor := func(id string) Job {
		var status Job
		for deadline := time.Now().Add(5 * time.Minute); time.Now().Before(deadline); time.Sleep(3 * time.Second) {
			if errText := call(t, session, "job_status", map[string]any{"id": id}, &status); errText != "" {
				t.Fatal(errText)
			}
			if status.State != StateRunning {
				break
			}
		}
		t.Logf("job %s: %s after %s: %q", status.ID, status.State, status.Elapsed, strings.TrimSpace(status.Output))

		return status
	}

	var job Job
	if errText := call(t, session, "install_application", map[string]any{"application": "example inflate", "cluster": cluster, "args": []string{"--replicas", "1"}}, &job); errText != "" {
		t.Fatal(errText)
	}
	t.Logf("install started: job %s, %s", job.ID, job.Command)
	if status := waitFor(job.ID); status.State != StateSucceeded {
		t.Fatalf("install job: %+v", status)
	}

	out, err := exec.Command("kubectl", "-n", "inflate", "get", "deployment", "inflate", "-o", "jsonpath={.spec.replicas}").CombinedOutput()
	if err != nil || string(out) != "1" {
		t.Errorf("the Deployment is not on the cluster: %s %v", out, err)
	}

	// A job that fails reports it: the same install again is refused by Helm.
	if errText := call(t, session, "install_application", map[string]any{"application": "example inflate", "cluster": cluster}, &job); errText != "" {
		t.Fatal(errText)
	}
	if status := waitFor(job.ID); status.State != StateFailed || status.Output == "" {
		t.Errorf("second install job: %+v", status)
	}

	if errText := call(t, session, "uninstall_application", map[string]any{"application": "example inflate", "cluster": cluster}, &job); errText != "" {
		t.Fatal(errText)
	}
	if status := waitFor(job.ID); status.State != StateSucceeded {
		t.Fatalf("uninstall job: %+v", status)
	}
	out, _ = exec.Command("kubectl", "-n", "inflate", "get", "deployment", "inflate", "--ignore-not-found", "-o", "name").CombinedOutput()
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("after the uninstall the Deployment is still there: %s", out)
	}

	var all listJobsOut
	call(t, session, "list_jobs", nil, &all)
	if len(all.Jobs) != 3 {
		t.Errorf("list_jobs returned %d jobs, want 3", len(all.Jobs))
	}
}

// TestLiveCluster creates or deletes a real cluster through the change tools. It runs only when asked, because
// a cluster takes about 15 minutes and costs money:
//
//	EKSDEMO_BIN=... EKSDEMO_CLUSTER=<new name> EKSDEMO_CLUSTER_ACTION=create|delete go test -tags live -timeout 60m -run TestLiveCluster -v ./pkg/mcpserver/
func TestLiveCluster(t *testing.T) {
	action := os.Getenv("EKSDEMO_CLUSTER_ACTION")
	if action != "create" && action != "delete" {
		t.Skip("EKSDEMO_CLUSTER_ACTION is not create or delete")
	}
	session := liveSession(t, "mcp", "--allow-changes")
	cluster := os.Getenv("EKSDEMO_CLUSTER")

	args := map[string]any{"name": cluster}
	if action == "create" {
		args["args"] = []string{"--auto-mode", "--version", "1.36"}

		var plan CommandOut
		if errText := call(t, session, "plan_create_cluster", args, &plan); errText != "" {
			t.Fatal(errText)
		}
		if !strings.Contains(plan.Output, "autoModeConfig") {
			t.Fatalf("the plan does not show Auto Mode:\n%.400s", plan.Output)
		}
	}

	var job Job
	if errText := call(t, session, action+"_cluster", args, &job); errText != "" {
		t.Fatal(errText)
	}
	t.Logf("%s started: job %s, %s", action, job.ID, job.Command)

	var status Job
	polls := 0
	for deadline := time.Now().Add(50 * time.Minute); time.Now().Before(deadline); time.Sleep(20 * time.Second) {
		if errText := call(t, session, "job_status", map[string]any{"id": job.ID}, &status); errText != "" {
			t.Fatal(errText)
		}
		polls++
		if status.State != StateRunning {
			break
		}
	}
	lines := strings.Split(strings.TrimSpace(status.Output), "\n")
	t.Logf("job %s: %s after %s and %d status calls, last line: %q", status.ID, status.State, status.Elapsed, polls, lines[len(lines)-1])
	if status.State != StateSucceeded {
		t.Fatalf("%s cluster job: %s\n%s", action, status.Error, status.Output)
	}

	var got CommandOut
	errText := call(t, session, "get", map[string]any{"resource": "cluster", "name": cluster}, &got)
	if action == "create" && (errText != "" || !strings.Contains(got.Output, `"ACTIVE"`)) {
		t.Errorf("after the create, get cluster: %s %.300s", errText, got.Output)
	}
	if action == "delete" && errText == "" && strings.Contains(got.Output, `"ACTIVE"`) {
		t.Errorf("after the delete, the cluster is still active: %.300s", got.Output)
	}
}
