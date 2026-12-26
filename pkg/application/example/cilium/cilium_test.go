package cilium

import (
	"context"
	"strings"
	"testing"
	"time"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/template"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/yaml"
)

func render(t *testing.T, o *Options) []map[string]any {
	t.Helper()
	o.Version = "7.1.0"
	rendered, err := (&template.TextTemplate{Template: manifestTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}

	var docs []map[string]any
	for _, doc := range strings.Split(rendered, "\n---\n") {
		object := map[string]any{}
		if err := yaml.Unmarshal([]byte(doc), &object); err != nil {
			t.Fatalf("a document of the manifest is not YAML: %v\n%s", err, doc)
		}
		if len(object) > 0 {
			docs = append(docs, object)
		}
	}

	return docs
}

func kinds(docs []map[string]any) map[string]int {
	out := map[string]int{}
	for _, d := range docs {
		out[d["kind"].(string)]++
	}

	return out
}

func TestTheManifest(t *testing.T) {
	docs := render(t, NewApp().Options.(*Options))
	if got := kinds(docs); got["Deployment"] != 3 || got["Service"] != 2 || got["CiliumNetworkPolicy"] != 2 || len(docs) != 7 {
		t.Fatalf("three services, two of them behind a Service, and two policies: %v", got)
	}

	for _, d := range docs {
		name := d["metadata"].(map[string]any)["name"]
		if d["metadata"].(map[string]any)["namespace"] != "cilium-demo" {
			t.Errorf("%s %s is not in the namespace of the example", d["kind"], name)
		}
		if d["kind"] != "CiliumNetworkPolicy" {
			continue
		}
		spec, _ := yaml.Marshal(d["spec"])
		switch name {
		case "backend":
			// The caller by its labels, and what it may ask by method and path.
			for _, want := range []string{"app: frontend", "method: POST", "path: /echo", "method: GET", "path: /version"} {
				if !strings.Contains(string(spec), want) {
					t.Errorf("the policy of the backend does not have %q", want)
				}
			}
		case "frontend":
			// The name on the internet, and the rule of the DNS server without which Cilium cannot learn its addresses.
			for _, want := range []string{"matchName: aws.amazon.com", "k8s-app: kube-dns", `matchPattern: '*'`, "app: backend"} {
				if !strings.Contains(string(spec), want) {
					t.Errorf("the policy of the frontend does not have %q:\n%s", want, spec)
				}
			}
		default:
			t.Errorf("a policy that the tutorial does not know: %v", name)
		}
	}
}

func TestTheFlags(t *testing.T) {
	o := NewApp().Options.(*Options)
	o.AllowName = "docs.aws.amazon.com"
	found := false
	for _, d := range render(t, o) {
		spec, _ := yaml.Marshal(d["spec"])
		if d["kind"] == "CiliumNetworkPolicy" && strings.Contains(string(spec), "matchName: docs.aws.amazon.com") {
			found = true
		}
		if strings.Contains(string(spec), "matchName: aws.amazon.com") {
			t.Errorf("the default name is still in the policy")
		}
	}
	if !found {
		t.Errorf("--allow-name does not reach the policy of the frontend")
	}

	o = NewApp().Options.(*Options)
	o.NoPolicy = true
	if got := kinds(render(t, o)); got["CiliumNetworkPolicy"] != 0 || got["Deployment"] != 3 || got["Service"] != 2 {
		t.Errorf("--no-policy installs the services and no policy: %v", got)
	}
}

func TestNamesThatAreRefused(t *testing.T) {
	for _, name := range []string{"*.aws.amazon.com", "https://aws.amazon.com", "aws.amazon.com:443", "localhost", "", "docs example.com"} {
		o := &Options{AllowName: name}
		o.DryRun = true
		if err := o.PreInstall(); err == nil || !strings.Contains(err.Error(), "--allow-name") {
			t.Errorf("%q: got %v, want it refused", name, err)
		}
	}
	o := &Options{AllowName: "aws.amazon.com"}
	o.DryRun = true
	if err := o.PreInstall(); err != nil {
		t.Errorf("a plain name: %v", err)
	}
}

func agent(ready int32) *appsv1.DaemonSet {
	return &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Namespace: agentNamespace, Name: agentName},
		Status:     appsv1.DaemonSetStatus{DesiredNumberScheduled: 3, NumberReady: ready},
	}
}

// The policies are objects of the API server: with no agent running they are accepted and nothing enforces them,
// and the demo would show every request going through.
func TestItNeedsCiliumRunning(t *testing.T) {
	if err := requireAgent(fake.NewSimpleClientset(agent(3)), "demo"); err != nil {
		t.Errorf("Cilium is running: %v", err)
	}

	err := requireAgent(fake.NewSimpleClientset(), "demo")
	if err == nil || !strings.Contains(err.Error(), "eksdemo install cilium -c demo --hubble") {
		t.Errorf("no Cilium: the error says how to install it: %v", err)
	}

	for _, ready := range []int32{0, 2} {
		err = requireAgent(fake.NewSimpleClientset(agent(ready)), "demo")
		if err == nil || !strings.Contains(err.Error(), notReady) || !strings.Contains(err.Error(), "of 3") {
			t.Errorf("an agent ready on %d of 3 nodes: %v", ready, err)
		}
	}
}

// The install of Cilium returns before its agents are ready, and a demo runs the example right after it.
func TestItWaitsForAnAgentThatIsStarting(t *testing.T) {
	client := fake.NewSimpleClientset(agent(1))
	go func() {
		time.Sleep(30 * time.Millisecond)
		_, _ = client.AppsV1().DaemonSets(agentNamespace).UpdateStatus(context.Background(), agent(3), metav1.UpdateOptions{})
	}()
	if err := waitForAgent(client, "demo", 2*time.Second, 5*time.Millisecond); err != nil {
		t.Errorf("the agents got ready during the wait: %v", err)
	}

	// Agents that never get ready end the wait with the error, and say how many are.
	err := waitForAgent(fake.NewSimpleClientset(agent(1)), "demo", 30*time.Millisecond, 5*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "1 of 3") {
		t.Errorf("agents that never get ready: %v", err)
	}

	// No Cilium at all is not something to wait for.
	start := time.Now()
	err = waitForAgent(fake.NewSimpleClientset(), "demo", 2*time.Second, 5*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "eksdemo install cilium") || time.Since(start) > time.Second {
		t.Errorf("no Cilium: an error at once, got %v after %s", err, time.Since(start))
	}
}

// On EKS Auto Mode the DNS server is not Pods of the cluster, and the policy of the frontend names Pods: in the
// run the frontend resolved nothing. The example stops there, unless it is installed with no policy.
func TestItStopsOnAutoModeUnlessWithNoPolicy(t *testing.T) {
	enabled := true
	auto := &ekstypes.Cluster{ComputeConfig: &ekstypes.ComputeConfigResponse{Enabled: &enabled}}

	o := &Options{AllowName: "aws.amazon.com"}
	o.ClusterName, o.Cluster, o.DryRun = "demo", auto, true
	err := o.PreInstall()
	if err == nil || !strings.Contains(err.Error(), "EKS Auto Mode") || !strings.Contains(err.Error(), "--no-policy") {
		t.Errorf("with the policies: %v", err)
	}

	o.NoPolicy = true
	if err := o.PreInstall(); err != nil {
		t.Errorf("with --no-policy: %v", err)
	}

	// A cluster with node groups goes on.
	o = &Options{AllowName: "aws.amazon.com"}
	o.ClusterName, o.Cluster, o.DryRun = "demo", &ekstypes.Cluster{}, true
	if err := o.PreInstall(); err != nil {
		t.Errorf("node groups: %v", err)
	}
}
