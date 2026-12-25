package mcpserver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A change takes from seconds (an uninstall) to a quarter of an hour (a cluster). A tool call that waits that
// long times out in most clients, so a change starts a job and returns its id, and job_status reports on it.
//
// Jobs live in the memory of the server: a new server does not know the jobs of the previous one. The command
// of a job keeps running if the server stops, and its output stays in the log file.

// Job states.
const (
	StateRunning   = "running"
	StateSucceeded = "succeeded"
	StateFailed    = "failed"
)

// Job is one change started by a tool.
type Job struct {
	ID       string   `json:"id"`
	Command  string   `json:"command" jsonschema:"the eksdemo command of the job"`
	State    string   `json:"state" jsonschema:"running, succeeded or failed"`
	Started  string   `json:"started"`
	Elapsed  string   `json:"elapsed"`
	Error    string   `json:"error,omitempty"`
	LogFile  string   `json:"log_file" jsonschema:"file with everything the command printed"`
	Steps    []string `json:"steps,omitempty" jsonschema:"the commands of a job that runs several, in order"`
	Step     int      `json:"step,omitempty" jsonschema:"the number of the command that is running, or that failed"`
	Skipped  []string `json:"skipped,omitempty" jsonschema:"commands that did not run to the end and why that is fine, such as an application that was already installed"`
	Output   string   `json:"output,omitempty" jsonschema:"the end of what the command printed so far"`
	started  time.Time
	finished time.Time
}

type jobs struct {
	runner Runner
	dir    string

	mu   sync.Mutex
	next int
	all  map[string]*Job
}

func newJobs(runner Runner, dir string) *jobs {
	return &jobs{runner: runner, dir: dir, all: map[string]*Job{}}
}

// How long the log of a job is kept. Nothing reads a log after its server is gone, except a person who is
// looking into a failure, so the folder would otherwise grow by one file per change, forever.
const logRetention = 14 * 24 * time.Hour

// pruneLogs deletes the job logs in dir that were last written before the cutoff. It is best effort.
func pruneLogs(dir string, cutoff time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".log" {
			continue
		}
		if info, err := entry.Info(); err == nil && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

// start runs eksdemo with args in the background.
func (j *jobs) start(args []string) (Job, error) {
	return j.startSequence([][]string{args}, nil)
}

// startSequence runs several eksdemo commands in the background, one after the other, as one job. It stops at
// the first command that fails, unless skip says, from what the command printed, that the failure is fine: the
// reason goes to the log and the next command runs.
func (j *jobs) startSequence(commands [][]string, skip func(output string) (reason string, ok bool)) (Job, error) {
	if len(commands) == 0 {
		return Job{}, fmt.Errorf("nothing to run")
	}
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return Job{}, fmt.Errorf("failed to create the job folder: %w", err)
	}
	pruneLogs(j.dir, time.Now().Add(-logRetention))

	j.mu.Lock()
	j.next++
	id := fmt.Sprintf("%s-%d", time.Now().Format("20060102-150405"), j.next)
	j.mu.Unlock()

	logFile := filepath.Join(j.dir, id+".log")
	log, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return Job{}, fmt.Errorf("failed to create the job log: %w", err)
	}

	// The first command starts here, so that a binary that cannot run is an error of the tool call, not of a job.
	var first bytes.Buffer
	wait, err := j.runner.Start(commands[0], io.MultiWriter(log, &first))
	if err != nil {
		log.Close()
		return Job{}, fmt.Errorf("failed to start eksdemo: %w", err)
	}

	job := &Job{
		ID:      id,
		Command: "eksdemo " + strings.Join(commands[0], " "),
		State:   StateRunning,
		LogFile: logFile,
		started: time.Now(),
	}
	if len(commands) > 1 {
		for _, args := range commands {
			job.Steps = append(job.Steps, "eksdemo "+strings.Join(args, " "))
		}
		job.Command = fmt.Sprintf("%d commands, starting with: %s", len(commands), job.Steps[0])
		job.Step = 1
	}

	j.mu.Lock()
	j.all[id] = job
	j.mu.Unlock()

	go func() {
		defer log.Close()

		output := &first
		var failure error
		for n := range commands {
			if n > 0 {
				j.mu.Lock()
				job.Step = n + 1
				j.mu.Unlock()
				fmt.Fprintf(log, "\n=== command %d of %d: %s\n", n+1, len(commands), job.Steps[n])

				output = &bytes.Buffer{}
				if wait, failure = j.runner.Start(commands[n], io.MultiWriter(log, output)); failure != nil {
					break
				}
			}

			if failure = wait(); failure == nil {
				continue
			}
			reason, ok := "", false
			if skip != nil {
				reason, ok = skip(output.String())
			}
			if !ok {
				break
			}
			fmt.Fprintf(log, "=== skipped: %s\n", reason)
			j.mu.Lock()
			job.Skipped = append(job.Skipped, fmt.Sprintf("eksdemo %s: %s", strings.Join(commands[n], " "), reason))
			j.mu.Unlock()
			failure = nil
		}

		j.mu.Lock()
		defer j.mu.Unlock()
		job.finished = time.Now()
		job.State = StateSucceeded
		if failure != nil {
			job.State, job.Error = StateFailed, failure.Error()
			if len(commands) > 1 {
				job.Error = fmt.Sprintf("command %d of %d failed (%s): %v", job.Step, len(commands), job.Steps[job.Step-1], failure)
			}
		}
	}()

	return j.view(job, 0), nil
}

// view copies a job for the outside, with its times and the last logBytes of its output.
func (j *jobs) view(job *Job, logBytes int) Job {
	j.mu.Lock()
	out := *job
	j.mu.Unlock()

	end := out.finished
	if end.IsZero() {
		end = time.Now()
	}
	out.Started = out.started.Format(time.RFC3339)
	out.Elapsed = end.Sub(out.started).Round(time.Second).String()

	if logBytes > 0 {
		if data, err := os.ReadFile(out.LogFile); err == nil {
			out.Output, _ = tail(string(data), logBytes)
		}
	}

	return out
}

func (j *jobs) get(id string) (*Job, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	job, ok := j.all[id]

	return job, ok
}

func (j *jobs) list() []Job {
	j.mu.Lock()
	all := make([]*Job, 0, len(j.all))
	for _, job := range j.all {
		all = append(all, job)
	}
	j.mu.Unlock()

	out := make([]Job, 0, len(all))
	for _, job := range all {
		out = append(out, j.view(job, 0))
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })

	return out
}

type jobStatusIn struct {
	ID string `json:"id" jsonschema:"the id returned by the tool that started the job"`
}

type listJobsOut struct {
	Jobs []Job `json:"jobs"`
}

func (s *server) addChangeTools(srv *mcp.Server) {
	destructive, notDestructive := true, false
	change := &mcp.ToolAnnotations{DestructiveHint: &notDestructive}
	remove := &mcp.ToolAnnotations{DestructiveHint: &destructive}

	mcp.AddTool(srv, &mcp.Tool{
		Name: "install_application",
		Description: "Install an application of the catalog on a cluster with 'eksdemo install'. Creates AWS and " +
			"Kubernetes resources. Starts a background job and returns its id: poll job_status. Call plan_install first.",
		Annotations: change,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in planInstallIn) (*mcp.CallToolResult, Job, error) {
		args, err := s.installArgs("install", in)
		if err != nil {
			return nil, Job{}, err
		}
		job, err := s.jobs.start(args)

		return nil, job, err
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name: "uninstall_application",
		Description: "Uninstall an application from a cluster with 'eksdemo uninstall'. " +
			"Starts a background job and returns its id: poll job_status.",
		Annotations: remove,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in planInstallIn) (*mcp.CallToolResult, Job, error) {
		args, err := s.installArgs("uninstall", in)
		if err != nil {
			return nil, Job{}, err
		}
		job, err := s.jobs.start(args)

		return nil, job, err
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name: "create_cluster",
		Description: "Create an Amazon EKS cluster with 'eksdemo create cluster'. It takes about 15 minutes and the " +
			"cluster costs money while it exists. Starts a background job and returns its id: poll job_status. " +
			"Call plan_create_cluster first.",
		Annotations: change,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in clusterIn) (*mcp.CallToolResult, Job, error) {
		args, err := clusterArgs("create", in)
		if err != nil {
			return nil, Job{}, err
		}
		job, err := s.jobs.start(args)

		return nil, job, err
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name: "delete_cluster",
		Description: "Delete an Amazon EKS cluster and everything eksdemo created for it with 'eksdemo delete " +
			"cluster'. It cannot be undone. Starts a background job and returns its id: poll job_status.",
		Annotations: remove,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in clusterIn) (*mcp.CallToolResult, Job, error) {
		args, err := clusterArgs("delete", in)
		if err != nil {
			return nil, Job{}, err
		}
		job, err := s.jobs.start(args)

		return nil, job, err
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "job_status",
		Description: "Report on a background job: running, succeeded or failed, how long it has run and the end of its output.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in jobStatusIn) (*mcp.CallToolResult, Job, error) {
		job, ok := s.jobs.get(in.ID)
		if !ok {
			return nil, Job{}, fmt.Errorf("no job %q in this server: call list_jobs. A server that was restarted does not know earlier jobs", in.ID)
		}

		return nil, s.jobs.view(job, 8*1024), nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_jobs",
		Description: "List the background jobs started by this server.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listJobsOut, error) {
		return nil, listJobsOut{Jobs: s.jobs.list()}, nil
	})

	s.addDemoChangeTools(srv, change, remove)
}
