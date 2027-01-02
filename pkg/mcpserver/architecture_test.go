package mcpserver

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/dry-run-" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func find(cs []Component, kind, name string) *Component {
	for i := range cs {
		if cs[i].Type == kind && cs[i].Name == name {
			return &cs[i]
		}
	}
	return nil
}

func has(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// The fixtures are real outputs of `eksdemo install <application> --dry-run`, with the account replaced.
func TestComponentsOfKarpenter(t *testing.T) {
	cs := components(fixture(t, "karpenter"))

	role := find(cs, "iam-role", "eksdemo.us-east-2.demo.karpenter.karpenter")
	if role == nil {
		t.Fatalf("the controller role is missing: %+v", cs)
	}
	if role.ServiceAccount != "karpenter/karpenter" || role.Step != "karpenter-irsa" {
		t.Errorf("role: service account %q, step %q", role.ServiceAccount, role.Step)
	}
	for _, service := range []string{"ec2", "sqs", "iam", "eks"} {
		if !has(role.AWSServices, service) {
			t.Errorf("the role does not list the service %q: %v", service, role.AWSServices)
		}
	}

	nodeRole := find(cs, "cloudformation-stack", "eksdemo-demo-karpenter-node-role")
	if nodeRole == nil || !has(nodeRole.ResourceTypes, "AWS::IAM::Role") || !has(nodeRole.ResourceTypes, "AWS::EKS::AccessEntry") {
		t.Errorf("node role stack: %+v", nodeRole)
	}
	queue := find(cs, "cloudformation-stack", "eksdemo-demo-karpenter-sqs-queue")
	if queue == nil || !has(queue.ResourceTypes, "AWS::SQS::Queue") || !has(queue.ResourceTypes, "AWS::Events::Rule") {
		t.Errorf("queue stack: %+v", queue)
	}

	release := find(cs, "helm-release", "karpenter")
	if release == nil || release.Namespace != "karpenter" || !strings.HasPrefix(release.Chart, "karpenter ") || release.Step != "" {
		t.Errorf("helm release: %+v", release)
	}

	pool := find(cs, "kubernetes-object", "default")
	if pool == nil || pool.Step != "karpenter-default-nodepool" {
		t.Fatalf("default NodePool: %+v", pool)
	}
	kinds := map[string]bool{}
	for _, c := range cs {
		if c.Type == "kubernetes-object" {
			kinds[c.Kind] = true
		}
	}
	// "kind: EC2NodeClass" also appears inside the NodePool, as its nodeClassRef: it must be counted once, as an object
	if !kinds["NodePool"] || !kinds["EC2NodeClass"] || len(kinds) != 2 {
		t.Errorf("Kubernetes kinds: %v", kinds)
	}
}

func TestComponentsOfPodIdentity(t *testing.T) {
	cs := components(fixture(t, "example-pod-identity"))

	if find(cs, "eks-addon", "eks-pod-identity-agent") == nil {
		t.Error("the add-on is missing")
	}
	call := find(cs, "aws-api-call", "CreatePodIdentityAssociation")
	if call == nil || call.Kind != "EKS" || call.Step != "pod-identity-association" {
		t.Errorf("association: %+v", call)
	}
	sa := find(cs, "kubernetes-object", "with-identity")
	if sa == nil || sa.Kind != "ServiceAccount" || sa.Namespace != "pod-identity" || sa.Step != "" {
		t.Errorf("service account: %+v", sa)
	}
}

func TestComponentsOfManagedPrometheus(t *testing.T) {
	cs := components(fixture(t, "kube-prometheus-stack-amp"))

	ws := find(cs, "aws-api-call", "CreateWorkspace")
	if ws == nil || ws.Kind != "Amazon Managed Service for Prometheus" {
		t.Errorf("workspace: %+v", ws)
	}
	// An inline policy gives the service of its actions, a managed policy gives its name
	role := find(cs, "iam-role", "eksdemo.us-east-2.demo.monitoring.prometheus-prometheus")
	if role == nil || !has(role.AWSServices, "aps") {
		t.Errorf("prometheus role: %+v", role)
	}
	grafana := find(cs, "iam-role", "eksdemo.us-east-2.demo.monitoring.prometheus-grafana")
	if grafana == nil || !has(grafana.AWSServices, "AmazonPrometheusQueryAccess") || grafana.ServiceAccount != "monitoring/prometheus-grafana" {
		t.Errorf("grafana role: %+v", grafana)
	}
	if find(cs, "helm-release", "kube-prometheus-stack-amp") == nil {
		t.Error("the helm release is missing")
	}
}

func TestComponentsOfKedaExample(t *testing.T) {
	cs := components(fixture(t, "example-keda-sqs"))

	if find(cs, "prerequisite", "KEDA") == nil {
		t.Errorf("the KEDA prerequisite is missing: %+v", cs)
	}
	queue := find(cs, "cloudformation-stack", "eksdemo-demo-keda-sqs-queue")
	if queue == nil || !has(queue.ResourceTypes, "AWS::SQS::Queue") {
		t.Errorf("queue: %+v", queue)
	}
}

// The defect: the Secret that `install vault --tls` adds to the release was not a component. Its section starts
// at the object, with no line of three dashes before it, and the reader only started an object at such a line.
func TestComponentsOfAHelmReleaseWithExtraResources(t *testing.T) {
	cs := components(fixture(t, "vault-tls"))

	if find(cs, "helm-release", "vault") == nil {
		t.Errorf("the release is missing: %+v", cs)
	}
	secret := find(cs, "kubernetes-object", "vault-tls")
	if secret == nil || secret.Kind != "Secret" || secret.Namespace != "vault" {
		t.Errorf("the Secret of the certificate: %+v, of %+v", secret, cs)
	}
	if len(cs) != 2 {
		t.Errorf("%d components, want the release and the Secret: %+v", len(cs), cs)
	}
}

// The defect: kagent is installed by its own CLI, its dry run has no chart and no manifest, and the tool answered
// with "components": null.
func TestComponentsOfAnExternalInstaller(t *testing.T) {
	cs := components(fixture(t, "kagent"))

	installer := find(cs, "external-installer", "kagent CLI")
	if installer == nil || len(cs) != 1 {
		t.Fatalf("components: %+v", cs)
	}
	if len(installer.Steps) != 3 || !strings.Contains(installer.Steps[1], `Secret "kagent-bedrock"`) ||
		!strings.HasPrefix(installer.Steps[2], "Run: kagent install --provider Bedrock") {
		t.Errorf("steps: %q", installer.Steps)
	}
}

func TestDescribeArchitectureWithNoComponentsIsAnEmptyList(t *testing.T) {
	session, runner := connect(t, false)
	runner.output = "nothing that the parser knows\n"

	var out map[string]any
	if errText := call(t, session, "describe_architecture", map[string]any{"application": "karpenter", "cluster": "demo"}, &out); errText != "" {
		t.Fatal(errText)
	}
	if list, ok := out["components"].([]any); !ok || len(list) != 0 {
		t.Errorf("components = %#v, want an empty list", out["components"])
	}
}

func TestComponentsOfNothing(t *testing.T) {
	if cs := components("Error: cluster not found\n"); len(cs) != 0 {
		t.Errorf("an error message gave components: %+v", cs)
	}
}

func TestDescribeArchitectureTool(t *testing.T) {
	session, runner := connect(t, false)
	runner.output = fixture(t, "example-keda-sqs")

	var out describeArchitectureOut
	if errText := call(t, session, "describe_architecture", map[string]any{"application": "autoscaling keda", "cluster": "demo"}, &out); errText != "" {
		t.Fatal(errText)
	}

	if got := strings.Join(runner.last(), " "); got != "install autoscaling keda --cluster demo --dry-run" {
		t.Errorf("ran %q", got)
	}
	if find(out.Components, "prerequisite", "KEDA") == nil || len(out.Components) < 3 {
		t.Errorf("components: %+v", out.Components)
	}
	if !strings.Contains(out.Guide, "How to draw an eksdemo architecture") {
		t.Error("the result has no guide")
	}

	// It is a plan: the caller cannot turn the dry run off
	if errText := call(t, session, "describe_architecture", map[string]any{"application": "karpenter", "cluster": "demo", "args": []string{"--dry-run=false"}}, nil); errText == "" {
		t.Error("--dry-run=false was accepted")
	}
}

func TestDrawArchitecturePrompt(t *testing.T) {
	session, _ := connect(t, false)

	res, err := session.GetPrompt(context.Background(), &mcp.GetPromptParams{
		Name:      "draw_architecture",
		Arguments: map[string]string{"application": "karpenter", "cluster": "demo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Messages[0].Content.(*mcp.TextContent).Text
	for _, want := range []string{`"karpenter"`, `"demo"`, "describe_architecture", "Nest the groups the AWS way"} {
		if !strings.Contains(text, want) {
			t.Errorf("the prompt does not have %s", want)
		}
	}

	if _, err := session.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: "draw_architecture"}); err == nil {
		t.Error("a prompt with no application was accepted")
	}
}
