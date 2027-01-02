package mcpserver

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The guide that tells an agent how to turn the components of an install into an AWS architecture diagram. It is
// one Markdown file, returned by the describe_architecture tool and by the draw_architecture prompt, so that a
// client that only knows tools gets it too.
//
//go:embed architecture_guide.md
var architectureGuide string

// Component is one thing that an install creates, as the dry run of the install prints it.
type Component struct {
	Type           string   `json:"type" jsonschema:"iam-role, cloudformation-stack, helm-release, kubernetes-object, aws-api-call, eks-addon, prerequisite or external-installer"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind,omitempty" jsonschema:"for a kubernetes-object, its kind"`
	Namespace      string   `json:"namespace,omitempty"`
	ServiceAccount string   `json:"serviceAccount,omitempty" jsonschema:"for an iam-role, the Kubernetes service account that assumes it, as namespace/name"`
	AWSServices    []string `json:"awsServices,omitempty" jsonschema:"for an iam-role, the AWS services its policies name, taken from the action prefixes and the managed policies"`
	ResourceTypes  []string `json:"resourceTypes,omitempty" jsonschema:"for a cloudformation-stack, the resource types of its template"`
	Chart          string   `json:"chart,omitempty" jsonschema:"for a helm-release, the chart and its version"`
	Step           string   `json:"step,omitempty" jsonschema:"the dependency or post-install step of eksdemo that creates it"`
	Steps          []string `json:"steps,omitempty" jsonschema:"for an external-installer, what eksdemo does and the command it runs, in order"`
}

type describeArchitectureOut struct {
	Application string      `json:"application"`
	Cluster     string      `json:"cluster"`
	Command     string      `json:"command" jsonschema:"the eksdemo command whose output was read"`
	Components  []Component `json:"components" jsonschema:"what the install creates, in the order it creates it. The Kubernetes objects inside a Helm chart are not listed: the helm-release stands for them"`
	Guide       string      `json:"guide" jsonschema:"how to draw these components as an AWS architecture diagram"`
}

func (s *server) addArchitecture(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "describe_architecture",
		Description: "List what 'eksdemo install' would create for an application, as components to draw: IAM roles with " +
			"the AWS services they reach, CloudFormation stacks with their resource types, Helm releases, Kubernetes " +
			"objects and AWS API calls, plus a guide to draw them as an AWS architecture diagram. " +
			"Runs with --dry-run and changes nothing.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.describeArchitecture)

	srv.AddPrompt(&mcp.Prompt{
		Name:        "draw_architecture",
		Title:       "Draw the architecture of an eksdemo application",
		Description: "Draw an AWS architecture diagram of what an application of the catalog creates on a cluster.",
		Arguments: []*mcp.PromptArgument{
			{Name: "application", Description: "the application name as returned by list_applications", Required: true},
			{Name: "cluster", Description: "the EKS cluster the application is, or would be, installed on", Required: true},
		},
	}, drawArchitecturePrompt)
}

func (s *server) describeArchitecture(ctx context.Context, _ *mcp.CallToolRequest, in planInstallIn) (*mcp.CallToolResult, describeArchitectureOut, error) {
	args, err := s.installArgs("install", in)
	if err != nil {
		return nil, describeArchitectureOut{}, err
	}
	args = append(args, "--dry-run")

	// The whole output, not its tail: the first dependencies are at the top.
	output, err := s.options.Runner.Run(ctx, args)
	command := "eksdemo " + strings.Join(args, " ")
	if err != nil {
		text, _ := tail(output, maxOutput)
		return nil, describeArchitectureOut{}, fmt.Errorf("%s failed: %w\n%s", command, err, text)
	}

	// An empty list, not null: a client that iterates over the components must not fail on a dry run that had none.
	found := components(output)
	if found == nil {
		found = []Component{}
	}

	return nil, describeArchitectureOut{
		Application: in.Application,
		Cluster:     in.Cluster,
		Command:     command,
		Components:  found,
		Guide:       architectureGuide,
	}, nil
}

func drawArchitecturePrompt(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	app, cluster := req.Params.Arguments["application"], req.Params.Arguments["cluster"]
	if app == "" || cluster == "" {
		return nil, fmt.Errorf("the arguments application and cluster are required")
	}

	text := fmt.Sprintf("Draw an AWS architecture diagram of the eksdemo application %q on the EKS cluster %q.\n\n"+
		"1. Call the describe_architecture tool with that application and cluster. Its components are the only "+
		"source of what goes in the diagram: do not add a service that is not in them.\n"+
		"2. If the application is installed, you may call the get tool to read names that exist, for example "+
		"the load balancer or the nodes.\n"+
		"3. Draw it with the diagram tool you have, following this guide.\n\n%s", app, cluster, architectureGuide)

	return &mcp.GetPromptResult{
		Description: "Draw the architecture of " + app,
		Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
	}, nil
}

var (
	sectionRe   = regexp.MustCompile(`^(.+) Dry Run:\s*$`)
	stepRe      = regexp.MustCompile(`^Creating (?:dependency|post-install resource): (\S+)`)
	stackRe     = regexp.MustCompile(`^Stack name "([^"]+)" template:`)
	cfnTypeRe   = regexp.MustCompile(`^\s+Type: ["']?(AWS::[A-Za-z0-9]+::[A-Za-z0-9]+)["']?\s*$`)
	apiCallRe   = regexp.MustCompile(`^(.+) API Call "([^"]+)" with request parameters:`)
	addonRe     = regexp.MustCompile(`^Will create the EKS add-on "([^"]+)"`)
	checkRe     = regexp.MustCompile(`^Will check for:\s+(.+?)\s*$`)
	helmRowRe   = regexp.MustCompile(`^\| (Application Version|Chart Version|Chart Name|Release Name|Namespace)\s+\| (.*?)\s+\|$`)
	roleNameRe  = regexp.MustCompile(`^\s+roleName: (\S+)`)
	actionRe    = regexp.MustCompile(`^\s+(?:-|Action:) ["']?([a-z0-9-]+):[A-Za-z0-9*]+["']?\s*$`)
	managedRe   = regexp.MustCompile(`^\s+- "?arn:[a-z-]+:iam::(?:aws|\d+):policy/(?:.*/)?([A-Za-z0-9_+=,.@-]+)"?\s*$`)
	topKindRe   = regexp.MustCompile(`^kind: (\S+)`)
	metaNameRe  = regexp.MustCompile(`^  name: "?([^"\s]+)"?\s*$`)
	metaSpaceRe = regexp.MustCompile(`^  namespace: "?([^"\s]+)"?\s*$`)
	saNameRe    = regexp.MustCompile(`^\s+name: (\S+)`)
	saSpaceRe   = regexp.MustCompile(`^\s+namespace: (\S+)`)
	numberedRe  = regexp.MustCompile(`^\d+\. (.+?)\s*$`)
)

// components reads the dry run of an install and returns what it would create. The dry run is made of sections,
// each one starting with a line that ends in "Dry Run:", and each kind of section has its own shape.
func components(dryRun string) []Component {
	var out []Component
	var section, step string
	var body []string

	flush := func() {
		if section != "" {
			out = append(out, sectionComponents(section, step, body)...)
		}
		body = nil
	}

	for _, line := range strings.Split(dryRun, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := stepRe.FindStringSubmatch(line); m != nil {
			flush()
			section, step = "", m[1]
			continue
		}
		if m := sectionRe.FindStringSubmatch(line); m != nil {
			flush()
			section = m[1]
			// The chart or the manifests of the application itself are not a step: they come after the
			// dependencies, and the last step line does not belong to them.
			if section == "Helm Installer" || strings.HasPrefix(section, "Manifest Installer") {
				step = ""
			}
			continue
		}
		if strings.HasPrefix(line, "Creating ") {
			flush()
			section = ""
			continue
		}
		body = append(body, line)
	}
	flush()

	return out
}

func sectionComponents(section, step string, body []string) []Component {
	switch {
	case strings.HasPrefix(section, "Eksctl Resource Manager"):
		return iamRoles(step, body)
	case strings.HasPrefix(section, "CloudFormation Resource Manager"):
		return stacks(step, body)
	case section == "Helm Installer":
		return helmRelease(body)
	case strings.HasPrefix(section, "Manifest Installer"), strings.HasPrefix(section, "Kubernetes Resource Manager"),
		section == "Helm Installer Extra Resources":
		return kubernetesObjects(step, body)
	case strings.HasPrefix(section, "Check Resource Manager"):
		for _, line := range body {
			if m := checkRe.FindStringSubmatch(line); m != nil {
				return []Component{{Type: "prerequisite", Name: m[1], Step: step}}
			}
		}
	case strings.HasSuffix(section, " CLI Installer"):
		// An application that its own installer installs (kagent): the dry run lists what eksdemo does around it,
		// not what that installer creates.
		c := Component{Type: "external-installer", Name: strings.TrimSuffix(section, " Installer"), Step: step}
		for _, line := range body {
			if m := numberedRe.FindStringSubmatch(line); m != nil {
				c.Steps = append(c.Steps, m[1])
			}
		}
		return []Component{c}
	}

	// Sections that call an AWS API directly: an AMP workspace, a Pod Identity association, an EKS add-on
	var out []Component
	for _, line := range body {
		if m := apiCallRe.FindStringSubmatch(line); m != nil {
			out = append(out, Component{Type: "aws-api-call", Name: m[2], Kind: m[1], Step: step})
		}
		if m := addonRe.FindStringSubmatch(line); m != nil {
			out = append(out, Component{Type: "eks-addon", Name: m[1], Step: step})
		}
	}
	return out
}

// iamRoles reads the eksctl configuration of IAM roles for service accounts. The service account comes first
// ("- metadata:" with its name and namespace), then the role name and its policies.
func iamRoles(step string, body []string) []Component {
	var out []Component
	var name, namespace string
	var current *Component
	services := map[string]bool{}

	finish := func() {
		if current == nil {
			return
		}
		for s := range services {
			current.AWSServices = append(current.AWSServices, s)
		}
		sort.Strings(current.AWSServices)
		out = append(out, *current)
		current, services = nil, map[string]bool{}
	}

	inAccounts := false
	for _, line := range body {
		trimmed := strings.TrimSpace(line)
		if trimmed == "serviceAccounts:" {
			inAccounts = true
			continue
		}
		if !inAccounts {
			continue
		}
		if trimmed == "- metadata:" {
			finish()
			name, namespace = "", ""
			continue
		}
		if m := roleNameRe.FindStringSubmatch(line); m != nil {
			current = &Component{Type: "iam-role", Name: m[1], Step: step}
			if name != "" {
				current.ServiceAccount = namespace + "/" + name
				current.Namespace = namespace
			}
			continue
		}
		if current == nil {
			if m := saNameRe.FindStringSubmatch(line); m != nil && name == "" {
				name = m[1]
			} else if m := saSpaceRe.FindStringSubmatch(line); m != nil && namespace == "" {
				namespace = m[1]
			}
			continue
		}
		if m := managedRe.FindStringSubmatch(line); m != nil {
			services[m[1]] = true
		} else if m := actionRe.FindStringSubmatch(line); m != nil {
			services[m[1]] = true
		}
	}
	finish()

	return out
}

func stacks(step string, body []string) []Component {
	var out []Component
	var current *Component
	seen := map[string]bool{}

	for _, line := range body {
		if m := stackRe.FindStringSubmatch(line); m != nil {
			if current != nil {
				out = append(out, *current)
			}
			current, seen = &Component{Type: "cloudformation-stack", Name: m[1], Step: step}, map[string]bool{}
			continue
		}
		if current == nil {
			continue
		}
		if m := cfnTypeRe.FindStringSubmatch(line); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			current.ResourceTypes = append(current.ResourceTypes, m[1])
		}
	}
	if current != nil {
		out = append(out, *current)
	}

	return out
}

func helmRelease(body []string) []Component {
	fields := map[string]string{}
	for _, line := range body {
		if m := helmRowRe.FindStringSubmatch(line); m != nil {
			fields[m[1]] = m[2]
		}
	}
	if fields["Release Name"] == "" {
		return nil
	}

	chart := fields["Chart Name"]
	if v := fields["Chart Version"]; v != "" {
		chart = strings.TrimSpace(chart + " " + v)
	}

	return []Component{{Type: "helm-release", Name: fields["Release Name"], Namespace: fields["Namespace"], Chart: chart}}
}

// kubernetesObjects reads YAML documents. Only the kind at the start of a line and the name and namespace right
// under "metadata:" count, so that a kind or a name deeper in the object is not taken for the object itself.
func kubernetesObjects(step string, body []string) []Component {
	var out []Component
	var current *Component
	inMetadata := false

	finish := func() {
		if current != nil && current.Kind != "" && current.Name != "" {
			out = append(out, *current)
		}
		current, inMetadata = nil, false
	}

	for _, line := range body {
		if strings.HasPrefix(line, "---") {
			finish()
			current = &Component{Type: "kubernetes-object", Step: step}
			continue
		}
		// A section with one object may start at the object, with no line of three dashes before it.
		if current == nil && strings.HasPrefix(line, "apiVersion:") {
			current = &Component{Type: "kubernetes-object", Step: step}
			continue
		}
		if current == nil {
			continue
		}
		if m := topKindRe.FindStringSubmatch(line); m != nil {
			current.Kind = m[1]
			continue
		}
		if line == "metadata:" {
			inMetadata = true
			continue
		}
		if line != "" && !strings.HasPrefix(line, " ") {
			inMetadata = false
			continue
		}
		if !inMetadata {
			continue
		}
		if m := metaNameRe.FindStringSubmatch(line); m != nil && current.Name == "" {
			current.Name = m[1]
		} else if m := metaSpaceRe.FindStringSubmatch(line); m != nil && current.Namespace == "" {
			current.Namespace = m[1]
		}
	}
	finish()

	return out
}
