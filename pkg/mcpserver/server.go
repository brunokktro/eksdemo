// Package mcpserver exposes eksdemo to AI agents through the Model Context Protocol.
//
// The server runs the eksdemo binary as a child process for every tool call. It does not call the Go packages
// of the CLI in process, for two reasons: the commands print to standard output, which is the protocol channel
// of a stdio server, and a child process keeps one call from changing the state of the next one.
//
// The tools come in three groups:
//
//   - read: the catalog of applications, and `eksdemo get`
//   - plan: `eksdemo install` and `eksdemo create cluster` with --dry-run, which print what they would do, and
//     describe_architecture, which reads that plan into components to draw
//   - change: install, uninstall, create cluster and delete cluster, registered only when the server is started
//     with changes allowed. They run in the background and return a job id.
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

// Options configure the server.
type Options struct {
	// Version of eksdemo, reported to the client.
	Version string
	// AllowChanges registers the tools that create, install, uninstall and delete.
	AllowChanges bool
	// Root is the eksdemo command tree. The catalog tools read names, descriptions and flags from it.
	Root *cobra.Command
	// Runner runs eksdemo. Tests replace it.
	Runner Runner
	// JobDir is where the output of background jobs is written.
	JobDir string
	// Demos are the demos the server offers. Nil means the ones of the README. Tests replace them.
	Demos []demo.Demo
}

// Application is one entry of the catalog: something `eksdemo install` can install.
type Application struct {
	Name        string `json:"name" jsonschema:"the words after 'eksdemo install', for example 'karpenter' or 'autoscaling keda'"`
	Description string `json:"description"`
	Group       string `json:"group,omitempty" jsonschema:"the command group of the application, when it has one"`
}

// Flag is one option of a command.
type Flag struct {
	Name        string `json:"name"`
	Shorthand   string `json:"shorthand,omitempty"`
	Type        string `json:"type"`
	Default     string `json:"default,omitempty"`
	Description string `json:"description"`
}

type listApplicationsIn struct {
	Search string `json:"search,omitempty" jsonschema:"only applications whose name or description contains this text"`
}

type listApplicationsOut struct {
	Applications []Application `json:"applications"`
}

type describeApplicationIn struct {
	Application string `json:"application" jsonschema:"the application name as returned by list_applications"`
}

type describeApplicationOut struct {
	Application Application `json:"application"`
	Usage       string      `json:"usage"`
	Flags       []Flag      `json:"flags"`
}

type listResourcesOut struct {
	Resources []Application `json:"resources" jsonschema:"the kinds of AWS and Kubernetes resources that the get tool can read"`
}

type getIn struct {
	Resource string   `json:"resource" jsonschema:"the kind of resource, as returned by list_resources, for example 'cluster', 'node' or 'application'"`
	Name     string   `json:"name,omitempty" jsonschema:"the name or id of one resource"`
	Cluster  string   `json:"cluster,omitempty" jsonschema:"the EKS cluster, for resources that belong to one"`
	Region   string   `json:"region,omitempty" jsonschema:"the AWS Region, when it is not the default one"`
	Args     []string `json:"args,omitempty" jsonschema:"extra flags of the get command, one item per word"`
}

type planInstallIn struct {
	Application string   `json:"application" jsonschema:"the application name as returned by list_applications"`
	Cluster     string   `json:"cluster" jsonschema:"the EKS cluster to install on"`
	Region      string   `json:"region,omitempty" jsonschema:"the AWS Region, when it is not the default one"`
	Args        []string `json:"args,omitempty" jsonschema:"extra flags of the application, as returned by describe_application, one item per word"`
}

type clusterIn struct {
	Name   string   `json:"name" jsonschema:"the name of the EKS cluster"`
	Region string   `json:"region,omitempty" jsonschema:"the AWS Region, when it is not the default one"`
	Args   []string `json:"args,omitempty" jsonschema:"extra flags of the command, one item per word, for example ['--auto-mode', '--version', '1.36']"`
}

// CommandOut is the result of an eksdemo command that ran to the end.
type CommandOut struct {
	Command   string `json:"command" jsonschema:"the eksdemo command that ran"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated,omitempty" jsonschema:"true when the output was longer than the limit and only its end is returned"`
}

// New builds the server.
func New(o Options) (*mcp.Server, error) {
	if o.Root == nil || o.Runner == nil {
		return nil, fmt.Errorf("mcpserver: Root and Runner are required")
	}

	install := findCommand(o.Root, "install")
	get := findCommand(o.Root, "get")
	if install == nil || get == nil {
		return nil, fmt.Errorf("mcpserver: the command tree has no install or get command")
	}

	demos := o.Demos
	if demos == nil {
		all, err := demo.All()
		if err != nil {
			return nil, err
		}
		demos = all
	}

	s := &server{options: o, install: install, get: get, jobs: newJobs(o.Runner, o.JobDir), demos: demos}

	srv := mcp.NewServer(&mcp.Implementation{Name: "eksdemo", Title: "eksdemo", Version: o.Version}, &mcp.ServerOptions{
		Instructions: instructions(o.AllowChanges),
	})

	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_applications",
		Description: "List the applications that eksdemo can install on an Amazon EKS cluster. Reads the catalog built into the CLI, calls nothing.",
		Annotations: readOnly,
	}, s.listApplications)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "describe_application",
		Description: "Show the usage and the flags of one application of the catalog. Reads the CLI, calls nothing.",
		Annotations: readOnly,
	}, s.describeApplication)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_resources",
		Description: "List the kinds of resources that the get tool can read.",
		Annotations: readOnly,
	}, s.listResources)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get",
		Description: "Read AWS and Kubernetes resources with 'eksdemo get', as JSON. Read-only.",
		Annotations: readOnly,
	}, s.getResource)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "plan_install",
		Description: "Print everything 'eksdemo install' would do for an application on a cluster: the IAM roles, " +
			"the Helm chart and its values or the manifests. Runs with --dry-run and changes nothing.",
		Annotations: readOnly,
	}, s.planInstall)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "plan_create_cluster",
		Description: "Print the eksctl configuration that 'eksdemo create cluster' would use. " +
			"Runs with --dry-run and changes nothing.",
		Annotations: readOnly,
	}, s.planCreateCluster)

	s.addArchitecture(srv)
	s.addDemoTools(srv)

	if o.AllowChanges {
		s.addChangeTools(srv)
	}

	return srv, nil
}

func instructions(allowChanges bool) string {
	text := "eksdemo creates Amazon EKS clusters for demos and installs applications on them. " +
		"When the person asks to show something, start with list_demos: a demo is one or more applications in " +
		"order, with the commands to see the result. describe_demo gives its steps and the flags that change it, " +
		"and plan_demo shows what bringing it up would do. " +
		"Use list_applications and describe_application to find an application and its flags, get to read what " +
		"exists, and plan_install or plan_create_cluster to see what a command would do before it runs. " +
		"To draw what an application creates, call describe_architecture and follow its guide. "

	if allowChanges {
		return text + "The tools that change things (create_cluster, delete_cluster, install_application, " +
			"uninstall_application, run_demo, cleanup_demo) start a background job and return its id: poll " +
			"job_status until it ends. run_demo takes several demos at once and runs their commands in order. " +
			"Creating a cluster takes about 15 minutes. Show the plan to the person and get their agreement before a change."
	}

	return text + "This server was started without changes allowed: it can read and plan, not create, install or delete. " +
		"To allow changes, the person starts it with 'eksdemo mcp --allow-changes'."
}

type server struct {
	options Options
	install *cobra.Command
	get     *cobra.Command
	jobs    *jobs
	demos   []demo.Demo
}

func (s *server) listApplications(_ context.Context, _ *mcp.CallToolRequest, in listApplicationsIn) (*mcp.CallToolResult, listApplicationsOut, error) {
	apps := leaves(s.install)
	search := strings.ToLower(in.Search)

	out := listApplicationsOut{Applications: []Application{}}
	for _, a := range apps {
		if search == "" || strings.Contains(strings.ToLower(a.Name+" "+a.Description), search) {
			out.Applications = append(out.Applications, a)
		}
	}

	return nil, out, nil
}

func (s *server) describeApplication(_ context.Context, _ *mcp.CallToolRequest, in describeApplicationIn) (*mcp.CallToolResult, describeApplicationOut, error) {
	cmd, err := s.application(in.Application)
	if err != nil {
		return nil, describeApplicationOut{}, err
	}

	out := describeApplicationOut{
		Application: Application{Name: in.Application, Description: cmd.Short},
		Usage:       cmd.UseLine(),
		Flags:       []Flag{},
	}
	if cmd.Parent() != s.install {
		out.Application.Group = cmd.Parent().Name()
	}

	for _, f := range flagsOf(cmd) {
		out.Flags = append(out.Flags, f)
	}

	return nil, out, nil
}

func (s *server) listResources(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listResourcesOut, error) {
	return nil, listResourcesOut{Resources: leaves(s.get)}, nil
}

func (s *server) getResource(ctx context.Context, _ *mcp.CallToolRequest, in getIn) (*mcp.CallToolResult, CommandOut, error) {
	words, err := commandWords(s.get, in.Resource, "resource", "list_resources")
	if err != nil {
		return nil, CommandOut{}, err
	}
	if err := refuse(in.Args, "output", "o"); err != nil {
		return nil, CommandOut{}, err
	}

	args := append([]string{"get"}, words...)
	if in.Name != "" {
		args = append(args, in.Name)
	}
	if in.Cluster != "" {
		args = append(args, "--cluster", in.Cluster)
	}
	args = append(args, "--output", "json")

	return s.run(ctx, withRegion(args, in.Region, in.Args))
}

func (s *server) planInstall(ctx context.Context, _ *mcp.CallToolRequest, in planInstallIn) (*mcp.CallToolResult, CommandOut, error) {
	args, err := s.installArgs("install", in)
	if err != nil {
		return nil, CommandOut{}, err
	}

	return s.run(ctx, append(args, "--dry-run"))
}

func (s *server) planCreateCluster(ctx context.Context, _ *mcp.CallToolRequest, in clusterIn) (*mcp.CallToolResult, CommandOut, error) {
	args, err := clusterArgs("create", in)
	if err != nil {
		return nil, CommandOut{}, err
	}

	return s.run(ctx, append(args, "--dry-run"))
}

// installArgs builds `install|uninstall <application> --cluster <cluster> [args]`, without the dry-run flag.
func (s *server) installArgs(verb string, in planInstallIn) ([]string, error) {
	words, err := commandWords(s.install, in.Application, "application", "list_applications")
	if err != nil {
		return nil, err
	}
	if in.Cluster == "" {
		return nil, fmt.Errorf("cluster is required")
	}
	// The caller never sets the dry-run flag: the plan tool adds it and the change tool must not have it.
	if err := refuse(in.Args, "dry-run", "cluster", "c"); err != nil {
		return nil, err
	}

	args := append([]string{verb}, words...)
	args = append(args, "--cluster", in.Cluster)

	return withRegion(args, in.Region, in.Args), nil
}

// clusterArgs builds `create|delete cluster <name> [args]`, without the dry-run flag.
func clusterArgs(verb string, in clusterIn) ([]string, error) {
	if in.Name == "" || strings.HasPrefix(in.Name, "-") {
		return nil, fmt.Errorf("name is required and cannot start with a dash")
	}
	if err := refuse(in.Args, "dry-run"); err != nil {
		return nil, err
	}

	return withRegion([]string{verb, "cluster", in.Name}, in.Region, in.Args), nil
}

func (s *server) run(ctx context.Context, args []string) (*mcp.CallToolResult, CommandOut, error) {
	output, err := s.options.Runner.Run(ctx, args)
	out := CommandOut{Command: "eksdemo " + strings.Join(args, " ")}
	out.Output, out.Truncated = tail(output, maxOutput)

	if err != nil {
		return nil, CommandOut{}, fmt.Errorf("%s failed: %w\n%s", out.Command, err, out.Output)
	}

	return nil, out, nil
}

func (s *server) application(name string) (*cobra.Command, error) {
	words, err := commandWords(s.install, name, "application", "list_applications")
	if err != nil {
		return nil, err
	}

	cmd, _, _ := s.install.Find(words)

	return cmd, nil
}

// commandWords checks that name is a runnable sub-command of parent and returns its words.
// It is what keeps a tool call inside its verb: "karpenter --dry-run=false" or "../delete" is not a command.
func commandWords(parent *cobra.Command, name, what, listTool string) ([]string, error) {
	words := strings.Fields(name)
	if len(words) == 0 {
		return nil, fmt.Errorf("%s is required", what)
	}

	known := map[string]bool{}
	for _, a := range leaves(parent) {
		known[a.Name] = true
	}

	// The dash form of a grouped name ("autoscaling-keda") is how the documentation writes it. In the command tree
	// it is a hidden copy of the grouped command, so it is turned into the words of the listed one.
	if len(words) == 1 && !known[words[0]] {
		for name := range known {
			if strings.ReplaceAll(name, " ", "-") == words[0] {
				words = strings.Fields(name)
				break
			}
		}
	}

	// An alias is accepted when cobra resolves it to a command that is listed.
	if !known[strings.Join(words, " ")] {
		cmd, rest, err := parent.Find(words)
		if err != nil || cmd == parent || len(rest) > 0 || !cmd.Runnable() || cmd.Hidden {
			return nil, fmt.Errorf("unknown %s %q: call %s for the names", what, name, listTool)
		}
	}

	for _, w := range words {
		if strings.HasPrefix(w, "-") {
			return nil, fmt.Errorf("unknown %s %q: call %s for the names", what, name, listTool)
		}
	}

	return words, nil
}

// refuse returns an error when args sets one of the flags, in any spelling: --flag, --flag=value, -f, -fvalue.
func refuse(args []string, flags ...string) error {
	for _, a := range args {
		for _, f := range flags {
			long, short := "--"+f, "-"+f
			if len(f) > 1 && (a == long || strings.HasPrefix(a, long+"=")) {
				return fmt.Errorf("the flag %s is set by the tool and cannot be passed in args", long)
			}
			if len(f) == 1 && strings.HasPrefix(a, short) && !strings.HasPrefix(a, "--") {
				return fmt.Errorf("the flag %s is set by the tool and cannot be passed in args", short)
			}
		}
	}

	return nil
}

func withRegion(args []string, region string, extra []string) []string {
	if region != "" {
		args = append(args, "--region", region)
	}

	return append(args, extra...)
}

func findCommand(root *cobra.Command, name string) *cobra.Command {
	for _, c := range root.Commands() {
		if c.Name() == name {
			return c
		}
	}

	return nil
}

// leaves lists the runnable sub-commands of a command, with the words that select each one.
func leaves(parent *cobra.Command) []Application {
	out := []Application{}

	var walk func(c *cobra.Command, words []string)
	walk = func(c *cobra.Command, words []string) {
		for _, sub := range c.Commands() {
			if sub.Hidden {
				continue
			}
			path := append(append([]string{}, words...), sub.Name())
			if sub.HasSubCommands() {
				walk(sub, path)
				continue
			}
			a := Application{Name: strings.Join(path, " "), Description: sub.Short}
			if len(words) > 0 {
				a.Group = words[0]
			}
			out = append(out, a)
		}
	}
	walk(parent, nil)

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	return out
}
