package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/demo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

// The catalog tools work on one application. A demo is what a person asks for: "show a canary", "show the cost
// by namespace". It is one to three applications in an order, with the flags that make the point, and a few
// commands to look at the result. These tools read the demos of pkg/demo and run them: one demo or several, as
// they are or with other flags, and they bring them down again.

// Site is where the tutorials are published.
const Site = "https://brunokktro.github.io/eksdemo/"

// DemoSummary is one demo in a list.
type DemoSummary struct {
	ID           string      `json:"id" jsonschema:"the name to pass to describe_demo, plan_demo, run_demo and cleanup_demo"`
	Name         string      `json:"name"`
	Category     string      `json:"category"`
	Shows        string      `json:"shows" jsonschema:"what a person sees in the demo"`
	Cluster      string      `json:"cluster" jsonschema:"the kind of cluster it runs on: any, node-groups or auto-mode"`
	Applications []string    `json:"applications,omitempty" jsonschema:"the applications of the catalog that the demo installs"`
	Ready        *demo.Ready `json:"ready,omitempty" jsonschema:"set when the demo has nothing to show the moment its Pods are ready: how long it takes, as measured, and what it needs in the cluster. Start such a demo ahead of time"`
	Checked      []string    `json:"checked,omitempty" jsonschema:"the kinds of cluster, node-groups and auto-mode, where the demo was run on a real cluster and passed"`
	ClusterNote  string      `json:"cluster_note,omitempty" jsonschema:"why the demo is not for the other kind of cluster, or what differs there"`
}

// DemoStep is one eksdemo command of a demo, with what can be changed in it.
type DemoStep struct {
	Command     string `json:"command" jsonschema:"the eksdemo command of the step, as the demo runs it"`
	Application string `json:"application,omitempty" jsonschema:"the application the step installs: the key to use in options"`
	Optional    bool   `json:"optional,omitempty" jsonschema:"true when the step runs only if its application is named in include"`
	Sample      bool   `json:"sample,omitempty" jsonschema:"true when the step is the application that the demo reads. It runs with the demo, unless its application is named in exclude because the cluster already has an application"`
	Note        string `json:"note,omitempty"`
	Required    []Flag `json:"required,omitempty" jsonschema:"flags with no default that the caller has to give in options, such as a password"`
	Flags       []Flag `json:"flags,omitempty" jsonschema:"the other flags of the application, to change the demo"`
}

type listDemosIn struct {
	Category string `json:"category,omitempty" jsonschema:"only the demos of this category"`
	Search   string `json:"search,omitempty" jsonschema:"only the demos whose name or description contains this text"`
}

type listDemosOut struct {
	Categories []string      `json:"categories"`
	Demos      []DemoSummary `json:"demos"`
}

type describeDemoIn struct {
	Demo string `json:"demo" jsonschema:"the id of the demo, as returned by list_demos"`
}

type describeDemoOut struct {
	Demo          DemoSummary `json:"demo"`
	CreateCluster string      `json:"create_cluster,omitempty" jsonschema:"the command that creates a cluster for this demo, when a plain one is not enough"`
	ClusterNote   string      `json:"cluster_note,omitempty"`
	Steps         []DemoStep  `json:"steps" jsonschema:"what run_demo runs, in order"`
	Then          []string    `json:"then,omitempty" jsonschema:"commands for the person, or for an agent with a shell, to see the demo once the steps are done"`
	Cleanup       []string    `json:"cleanup,omitempty" jsonschema:"what cleanup_demo runs, in order"`
	Tutorial      string      `json:"tutorial,omitempty" jsonschema:"the page with the whole walk-through and what was measured"`
	SameAs        []string    `json:"same_as,omitempty" jsonschema:"demos that install the same sample with other options: bring this one down before one of them goes up"`
}

type demosIn struct {
	Demos   []string            `json:"demos" jsonschema:"the ids of one or more demos, as returned by list_demos"`
	Cluster string              `json:"cluster" jsonschema:"the EKS cluster"`
	Region  string              `json:"region,omitempty" jsonschema:"the AWS Region, when it is not the default one"`
	Options map[string][]string `json:"options,omitempty" jsonschema:"flags to add to a step, by application name as in describe_demo, one item per word, for example {'example-rollout': ['--replicas', '6']}"`
	Include []string            `json:"include,omitempty" jsonschema:"applications of optional steps to run too"`
	Exclude []string            `json:"exclude,omitempty" jsonschema:"applications of sample steps to leave out, when the cluster already has an application for the demo to read"`
}

type cleanupDemosIn struct {
	Demos              []string `json:"demos" jsonschema:"the ids of one or more demos"`
	Cluster            string   `json:"cluster" jsonschema:"the EKS cluster"`
	Region             string   `json:"region,omitempty" jsonschema:"the AWS Region, when it is not the default one"`
	DeleteDependencies bool     `json:"delete_dependencies,omitempty" jsonschema:"also delete the IAM roles, queues and buckets that the installs created"`
	Keep               []string `json:"keep,omitempty" jsonschema:"applications of these demos to leave installed: the ones that were in the cluster before the demo, or that a demo still up uses"`
}

type planDemosOut struct {
	Commands []string     `json:"commands" jsonschema:"the eksdemo commands that run_demo would run, in order"`
	Plans    []CommandOut `json:"plans" jsonschema:"the dry run of each command"`
	Then     []string     `json:"then,omitempty"`
}

type runDemosOut struct {
	Job   Job      `json:"job"`
	Then  []string `json:"then,omitempty" jsonschema:"commands to see the demos once the job has succeeded"`
	Ready []string `json:"ready,omitempty" jsonschema:"for the demos that are not ready to show when the job ends: how long each one takes and what it needs. Tell the person"`
}

func (s *server) addDemoTools(srv *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(srv, &mcp.Tool{
		Name: "list_demos",
		Description: "List the ready-made demos: what each one shows, its category and the applications it installs. " +
			"Start here when the person asks to show something, such as a canary release, a service mesh or the cost of a namespace.",
		Annotations: readOnly,
	}, s.listDemos)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "describe_demo",
		Description: "Describe one demo: the commands it runs in order, the flags that can change it, the flags it " +
			"needs from the person (a password), the commands to see it, how to remove it and the page of its tutorial.",
		Annotations: readOnly,
	}, s.describeDemo)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "plan_demo",
		Description: "Show what run_demo would do for one or more demos on a cluster: every command in order, each " +
			"one run with --dry-run. Changes nothing.",
		Annotations: readOnly,
	}, s.planDemos)

	srv.AddPrompt(&mcp.Prompt{
		Name:        "present_demo",
		Title:       "Present an eksdemo demo",
		Description: "Bring up one demo on a cluster and walk the person through it: plan, run, what to look at, clean up.",
		Arguments: []*mcp.PromptArgument{
			{Name: "demo", Description: "the id of the demo, as returned by list_demos", Required: true},
			{Name: "cluster", Description: "the EKS cluster to run it on", Required: true},
		},
	}, s.presentDemoPrompt)
}

// presentDemoPrompt is the walk through a demo for an agent: what to read, what to ask the person, what to run
// and what to show. It is the same text with or without the tools that change things: the agent is told to stop
// at the plan when run_demo is not offered.
func (s *server) presentDemoPrompt(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	name, cluster := req.Params.Arguments["demo"], req.Params.Arguments["cluster"]
	if name == "" || cluster == "" {
		return nil, fmt.Errorf("the arguments demo and cluster are required")
	}
	d, err := s.findDemo(name)
	if err != nil {
		return nil, err
	}

	text := fmt.Sprintf("Present the eksdemo demo %q (%s) on the EKS cluster %q. It shows: %s.\n\n"+
		"1. Call describe_demo for %q. Read its steps, the flags it needs from the person, its cluster note and, if "+
		"it has one, its 'ready' note: how long the demo takes to have something to show and what it needs in the "+
		"cluster.\n"+
		"2. Call the get tool for the cluster. If the demo needs another kind of cluster, say so and stop.\n"+
		"3. Ask the person for every required flag, such as a password, and whether they want to change any other "+
		"flag of the steps. Do not invent a value. A step marked 'sample' is an application for the demo to read: "+
		"it runs with the demo, because a demo that reads what runs in the cluster shows nothing on an empty one. "+
		"If the cluster already has an application that the person wants to show, leave the sample out (the "+
		"'exclude' of plan_demo and run_demo). A step marked 'optional' runs only when asked for (the 'include').\n"+
		"4. Call plan_demo with those options and show the commands it would run.\n"+
		"5. With the agreement of the person, call run_demo and poll job_status until the job ends. If run_demo is "+
		"not offered, the server is read-only: give the person the commands of the plan to run, and stop here.\n"+
		"6. When the job has succeeded, give the person the commands of 'then', in order, and say what each one "+
		"shows. If the answer of run_demo has a 'ready' note, say first how long the demo takes to have something "+
		"to show, so that the person does not open an empty page. If you have a shell, offer to run the commands "+
		"that only read.\n"+
		"7. Give the link of the tutorial, which has what was measured and what to point out.\n"+
		"8. When the person is done, offer cleanup_demo, and say that it removes every application of the demo. "+
		"Name in 'keep' the ones that were in the cluster before the demo, or that a demo still up uses.\n",
		d.ID, d.Name, cluster, d.Shows, d.ID)

	return &mcp.GetPromptResult{
		Description: "Present the demo " + d.Name,
		Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
	}, nil
}

func (s *server) addDemoChangeTools(srv *mcp.Server, change, remove *mcp.ToolAnnotations) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "run_demo",
		Description: "Bring up one or more demos on a cluster: runs their commands in order as one background job and " +
			"returns its id, with the commands to see the result. A step that is already installed, or that the " +
			"cluster already does the job of, is skipped. A demo that reads what runs in the cluster brings a sample " +
			"application with it: leave it out with exclude when the cluster has one. Poll job_status. Call plan_demo first.",
		Annotations: change,
	}, s.runDemos)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "cleanup_demo",
		Description: "Bring down one or more demos: uninstalls what run_demo installed, in the reverse order, as one " +
			"background job. An application that another demo still needs is removed too: name it in keep, with the " +
			"ones that were in the cluster before the demo.",
		Annotations: remove,
	}, s.cleanupDemos)
}

func summary(d demo.Demo) DemoSummary {
	out := DemoSummary{ID: d.ID, Name: d.Name, Category: d.Category, Shows: d.Shows, Cluster: d.Cluster, Ready: d.Ready,
		Checked: d.Checked, ClusterNote: d.ClusterNote}
	for _, step := range d.Steps {
		if step.Install != "" && !step.Optional {
			out.Applications = append(out.Applications, step.Install)
		}
	}

	return out
}

func (s *server) listDemos(_ context.Context, _ *mcp.CallToolRequest, in listDemosIn) (*mcp.CallToolResult, listDemosOut, error) {
	out := listDemosOut{Categories: []string{}, Demos: []DemoSummary{}}
	search := strings.ToLower(in.Search)

	for _, d := range s.demos {
		if len(out.Categories) == 0 || out.Categories[len(out.Categories)-1] != d.Category {
			out.Categories = append(out.Categories, d.Category)
		}
		if in.Category != "" && !strings.EqualFold(in.Category, d.Category) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(d.Name+" "+d.Shows+" "+d.ID), search) {
			continue
		}
		out.Demos = append(out.Demos, summary(d))
	}

	return nil, out, nil
}

func (s *server) findDemo(name string) (demo.Demo, error) {
	d, ok := demo.Find(s.demos, name)
	if !ok {
		return demo.Demo{}, fmt.Errorf("unknown demo %q: call list_demos for the ids", name)
	}

	return d, nil
}

func (s *server) describeDemo(_ context.Context, _ *mcp.CallToolRequest, in describeDemoIn) (*mcp.CallToolResult, describeDemoOut, error) {
	d, err := s.findDemo(in.Demo)
	if err != nil {
		return nil, describeDemoOut{}, err
	}

	out := describeDemoOut{Demo: summary(d), ClusterNote: d.ClusterNote, Then: d.Then, SameAs: d.SameAs, Steps: []DemoStep{}}
	if len(d.ClusterArgs) > 0 {
		out.CreateCluster = "eksdemo create cluster <cluster> " + strings.Join(d.ClusterArgs, " ")
	}
	if d.Tutorial != "" {
		out.Tutorial = Site + d.Tutorial
	}

	for _, step := range d.Steps {
		ds := DemoStep{Optional: step.Optional, Sample: step.Sample, Note: step.Note}
		if step.Install == "" {
			ds.Command = "eksdemo " + strings.Join(demo.Words(step.Run, "<cluster>"), " ")
			out.Steps = append(out.Steps, ds)
			continue
		}

		cmd, err := s.application(step.Install)
		if err != nil {
			return nil, describeDemoOut{}, err
		}
		ds.Application = step.Install
		ds.Command = strings.TrimSpace("eksdemo install " + step.Install + " --cluster <cluster> " + strings.Join(step.Args, " "))
		for _, f := range flagsOf(cmd) {
			if required(cmd, f.Name) {
				ds.Required = append(ds.Required, f)
			} else {
				ds.Flags = append(ds.Flags, f)
			}
		}
		out.Steps = append(out.Steps, ds)
	}

	commands, err := s.cleanupCommands([]demo.Demo{d}, "<cluster>", "", false, nil)
	if err != nil {
		return nil, describeDemoOut{}, err
	}
	for _, args := range commands {
		out.Cleanup = append(out.Cleanup, "eksdemo "+strings.Join(args, " "))
	}

	return nil, out, nil
}

// required reports whether the command refuses to run without the flag. The cluster is not counted: the tools
// always set it.
func required(cmd *cobra.Command, name string) bool {
	f := cmd.Flags().Lookup(name)
	if f == nil || name == "cluster" {
		return false
	}
	_, ok := f.Annotations[cobra.BashCompOneRequiredFlag]

	return ok
}

// sets reports whether args gives a value to the flag, in its long or short form.
func sets(args []string, cmd *cobra.Command, name string) bool {
	f := cmd.Flags().Lookup(name)
	for _, a := range args {
		if a == "--"+name || strings.HasPrefix(a, "--"+name+"=") {
			return true
		}
		if f != nil && f.Shorthand != "" && strings.HasPrefix(a, "-"+f.Shorthand) && !strings.HasPrefix(a, "--") {
			return true
		}
	}

	return false
}

// runCommands returns the eksdemo commands that bring the demos up, in order, each command once.
func (s *server) runCommands(in demosIn) (commands [][]string, then []string, err error) {
	if len(in.Demos) == 0 {
		return nil, nil, fmt.Errorf("demos is required: call list_demos for the ids")
	}
	if in.Cluster == "" || strings.HasPrefix(in.Cluster, "-") {
		return nil, nil, fmt.Errorf("cluster is required and cannot start with a dash")
	}

	include := map[string]bool{}
	for _, name := range in.Include {
		include[name] = true
	}
	exclude := map[string]bool{}
	for _, name := range in.Exclude {
		exclude[name] = true
	}
	samples := map[string]bool{}
	used := map[string]bool{}
	installed := map[string]string{} // application -> the flags of the demo that asked for it first
	owner := map[string]string{}     // application -> that demo

	for _, name := range in.Demos {
		d, err := s.findDemo(name)
		if err != nil {
			return nil, nil, err
		}
		if len(d.Steps) == 0 {
			return nil, nil, fmt.Errorf("the demo %q has no command to run on a cluster: describe_demo says what it is", d.ID)
		}

		for _, step := range d.Steps {
			if step.Install == "" {
				commands = append(commands, withRegion(demo.Words(step.Run, in.Cluster), in.Region, nil))
				continue
			}
			if step.Optional && !include[step.Install] {
				continue
			}
			if step.Sample {
				samples[step.Install] = true
				if exclude[step.Install] {
					continue
				}
			}

			cmd, err := s.application(step.Install)
			if err != nil {
				return nil, nil, err
			}
			extra := in.Options[step.Install]
			used[step.Install] = true
			if err := refuse(extra, "dry-run", "cluster", "c"); err != nil {
				return nil, nil, fmt.Errorf("options of %q: %w", step.Install, err)
			}

			flags := append(append([]string{}, step.Args...), extra...)
			for _, f := range flagsOf(cmd) {
				if required(cmd, f.Name) && !sets(flags, cmd, f.Name) {
					return nil, nil, fmt.Errorf("the demo %q needs the flag --%s of %q (%s): pass it in options, as {%q: [\"--%s\", \"<value>\"]}",
						d.ID, f.Name, step.Install, f.Description, step.Install, f.Name)
				}
			}

			// Two demos that share an application (Prometheus, Karpenter) install it once. When they ask for it with
			// different flags they are two versions of the same sample, and only one can be up.
			asked := strings.Join(step.Args, " ")
			if first, ok := installed[step.Install]; ok {
				if first != asked {
					return nil, nil, fmt.Errorf("the demos %q and %q install %q with different flags: run one of them, "+
						"or bring the first down with cleanup_demo before the second", owner[step.Install], d.ID, step.Install)
				}
				continue
			}
			installed[step.Install], owner[step.Install] = asked, d.ID

			words, _ := commandWords(s.install, step.Install, "application", "list_applications")
			args := append([]string{"install"}, words...)
			args = append(args, "--cluster", in.Cluster)
			commands = append(commands, withRegion(args, in.Region, flags))
		}
		then = append(then, d.Then...)
	}

	// Only a sample can be left out: without one of its other steps a demo is not that demo.
	var notSamples []string
	for name := range exclude {
		if !samples[name] {
			notSamples = append(notSamples, name)
		}
	}
	if len(notSamples) > 0 {
		sort.Strings(notSamples)
		return nil, nil, fmt.Errorf("exclude names applications that are not a sample of these demos: %s. describe_demo marks the sample steps",
			strings.Join(notSamples, ", "))
	}

	var unknown []string
	for name := range in.Options {
		if !used[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, nil, fmt.Errorf("options names applications that these demos do not install: %s. describe_demo lists the applications of a demo",
			strings.Join(unknown, ", "))
	}

	return commands, then, nil
}

// cleanupCommands returns the eksdemo commands that bring the demos down: the last step first.
func (s *server) cleanupCommands(demos []demo.Demo, cluster, region string, deleteDependencies bool, keep []string) ([][]string, error) {
	var commands [][]string
	seen := map[string]bool{}
	kept := map[string]bool{}
	for _, name := range keep {
		kept[name] = false
	}

	for n := len(demos) - 1; n >= 0; n-- {
		d := demos[n]
		for i := len(d.Steps) - 1; i >= 0; i-- {
			step := d.Steps[i]
			if step.Install == "" {
				if len(step.Undo) > 0 {
					commands = append(commands, withRegion(demo.Words(step.Undo, cluster), region, nil))
				}
				continue
			}
			if seen[step.Install] {
				continue
			}
			seen[step.Install] = true
			if _, ok := kept[step.Install]; ok {
				kept[step.Install] = true
				continue
			}

			words, err := commandWords(s.install, step.Install, "application", "list_applications")
			if err != nil {
				return nil, err
			}
			args := append([]string{"uninstall"}, words...)
			args = append(args, "--cluster", cluster)
			args = withRegion(args, region, nil)
			if deleteDependencies && s.uninstallHas(words, "delete-dependencies") {
				args = append(args, "--delete-dependencies")
			}
			commands = append(commands, args)
		}
	}

	var unknown []string
	for name, found := range kept {
		if !found {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("keep names applications that these demos do not install: %s. describe_demo lists the applications of a demo",
			strings.Join(unknown, ", "))
	}

	return commands, nil
}

// uninstallHas reports whether `eksdemo uninstall <application>` has the flag. Only the applications that create
// something outside the cluster have --delete-dependencies.
func (s *server) uninstallHas(words []string, flag string) bool {
	uninstall := findCommand(s.options.Root, "uninstall")
	if uninstall == nil {
		return false
	}
	cmd, rest, err := uninstall.Find(words)
	if err != nil || cmd == uninstall || len(rest) > 0 {
		return false
	}

	return cmd.Flags().Lookup(flag) != nil
}

func (s *server) planDemos(ctx context.Context, _ *mcp.CallToolRequest, in demosIn) (*mcp.CallToolResult, planDemosOut, error) {
	commands, then, err := s.runCommands(in)
	if err != nil {
		return nil, planDemosOut{}, err
	}

	out := planDemosOut{Then: then}
	for _, args := range commands {
		out.Commands = append(out.Commands, "eksdemo "+strings.Join(args, " "))

		if !s.hasDryRun(args) {
			out.Plans = append(out.Plans, CommandOut{
				Command: "eksdemo " + strings.Join(args, " "),
				Output:  "this command has no dry run: run_demo runs it as it is written here",
			})
			continue
		}

		output, err := s.options.Runner.Run(ctx, append(append([]string{}, args...), "--dry-run"))
		plan := CommandOut{Command: "eksdemo " + strings.Join(args, " ") + " --dry-run"}
		plan.Output, plan.Truncated = tail(output, maxOutput/4)
		if err != nil {
			// The plan of a later step can fail because an earlier step is not there yet (a check for a
			// definition that the first step installs). That is said, and the other plans are still shown.
			plan.Output = fmt.Sprintf("the dry run ended with an error: %v\n%s", err, plan.Output)
		}
		out.Plans = append(out.Plans, plan)
	}

	return nil, out, nil
}

// hasDryRun reports whether the eksdemo command that args starts with has a --dry-run flag.
func (s *server) hasDryRun(args []string) bool {
	cmd, _, err := s.options.Root.Find(args)
	if err != nil || cmd == s.options.Root {
		return false
	}

	return cmd.Flags().Lookup("dry-run") != nil
}

func (s *server) runDemos(_ context.Context, _ *mcp.CallToolRequest, in demosIn) (*mcp.CallToolResult, runDemosOut, error) {
	commands, then, err := s.runCommands(in)
	if err != nil {
		return nil, runDemosOut{}, err
	}

	job, err := s.jobs.startSequence(commands, skippable)

	return nil, runDemosOut{Job: job, Then: then, Ready: s.readyHints(in.Demos)}, err
}

// readyHints says, for each demo that has nothing to show the moment its Pods are ready, how long it takes and what
// it needs in the cluster, so that the agent tells the person instead of opening an empty page.
func (s *server) readyHints(names []string) []string {
	var hints []string
	for _, name := range names {
		d, ok := demo.Find(s.demos, name)
		if !ok || d.Ready == nil {
			continue
		}
		hint := fmt.Sprintf("%s: has something to show %s", d.ID, d.Ready.After)
		if d.Ready.Needs != "" {
			hint += ". " + d.Ready.Needs
		}
		hints = append(hints, hint)
	}

	return hints
}

func (s *server) cleanupDemos(_ context.Context, _ *mcp.CallToolRequest, in cleanupDemosIn) (*mcp.CallToolResult, Job, error) {
	if len(in.Demos) == 0 {
		return nil, Job{}, fmt.Errorf("demos is required: call list_demos for the ids")
	}
	if in.Cluster == "" || strings.HasPrefix(in.Cluster, "-") {
		return nil, Job{}, fmt.Errorf("cluster is required and cannot start with a dash")
	}

	var demos []demo.Demo
	for _, name := range in.Demos {
		d, err := s.findDemo(name)
		if err != nil {
			return nil, Job{}, err
		}
		demos = append(demos, d)
	}

	commands, err := s.cleanupCommands(demos, in.Cluster, in.Region, in.DeleteDependencies, in.Keep)
	if err != nil {
		return nil, Job{}, err
	}
	if len(commands) == 0 {
		return nil, Job{}, fmt.Errorf("these demos have nothing to uninstall")
	}

	job, err := s.jobs.startSequence(commands, missing)

	return nil, job, err
}

// skippable says when a failed install is not a failure of the demo: the application is already there, or the
// cluster does its job. The text is what eksdemo and Helm print in those two cases.
func skippable(output string) (string, bool) {
	switch {
	case strings.Contains(output, "cannot re-use a name that is still in use"):
		return "already installed, kept as it is", true
	case strings.Contains(output, "nothing to install"):
		return "the cluster already does the job of this application", true
	}

	return "", false
}

// missing says when a failed uninstall is not a failure of the cleanup: the application is not installed.
func missing(output string) (string, bool) {
	if strings.Contains(output, "release: not found") || strings.Contains(output, "Release not loaded") {
		return "not installed, nothing to remove", true
	}

	return "", false
}
