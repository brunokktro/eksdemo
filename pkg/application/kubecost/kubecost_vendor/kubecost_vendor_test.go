package kubecost_vendor

import (
	"encoding/json"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/kubecost"
	"github.com/brunokktro/eksdemo/pkg/template"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// values returns the Helm values of an install on a cluster of account 123456789012, with the flags that set makes.
func values(t *testing.T, set func(*kubecost.CloudIntegration)) map[string]any {
	t.Helper()
	options := NewApp().Options.(*kubecost.Options)
	options.Account, options.Partition, options.Region, options.ClusterName = "123456789012", "aws", "us-east-2", "demo"
	options.Version = options.LatestVersion("")
	if set != nil {
		set(options.Cloud)
	}
	// What the install command does before it renders the values.
	if err := options.PreDependencies(application.Uninstall); err != nil {
		t.Fatal(err)
	}
	if err := options.Cloud.Prepare(&options.ApplicationOptions); err != nil {
		t.Fatal(err)
	}
	var err error
	if options.CloudIntegrationJSON, err = options.Cloud.IntegrationJSON(); err != nil {
		t.Fatal(err)
	}

	out, err := (&template.TextTemplate{Template: valuesTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := yaml.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, out)
	}

	return v
}

// With no flag of the cloud integration the values are the ones of before: no role on any service account, no
// configuration for the cloud cost part, and the agent as the chart has it.
func TestNoCloudIntegrationUnlessAskedFor(t *testing.T) {
	v := values(t, nil)

	for _, path := range [][]string{
		{"cloudCost", "cloudIntegrationJSON"}, {"serviceAccount", "annotations"},
		{"clusterController", "serviceAccount"}, {"finopsagent", "serviceAccount"}, {"finopsagent", "agent"},
	} {
		if _, found, _ := unstructured.NestedFieldNoCopy(v, path...); found {
			t.Errorf("%v is set by an install with no flag", path)
		}
	}
}

func TestTheReportReachesTheCloudCostPart(t *testing.T) {
	v := values(t, func(c *kubecost.CloudIntegration) {
		c.AthenaDatabase, c.AthenaTable, c.AthenaBucket = "kubecost_cur", "my_report", "athena-results"
		c.CURRoleARN = "arn:aws:iam::111122223333:role/kubecost-cur-access"
	})

	text, _, _ := unstructured.NestedString(v, "cloudCost", "cloudIntegrationJSON")
	var doc map[string][]map[string]string
	if err := json.Unmarshal([]byte(text), &doc); err != nil || len(doc["aws"]) != 1 {
		t.Fatalf("the configuration of the cloud cost part is not the document of Kubecost: %v\n%s", err, text)
	}
	if doc["aws"][0]["athenaTable"] != "my_report" || doc["aws"][0]["masterPayerARN"] != "arn:aws:iam::111122223333:role/kubecost-cur-access" {
		t.Errorf("the document: %v", doc["aws"][0])
	}

	// The service account that the cloud cost part runs with has the role of this cluster for it.
	role, _, _ := unstructured.NestedString(v, "serviceAccount", "annotations", "eks.amazonaws.com/role-arn")
	if role != "arn:aws:iam::123456789012:role/eksdemo.us-east-2.demo.kubecost.kubecost" {
		t.Errorf("the role of the service account is %q", role)
	}
	// The chart copies those annotations to the service account of the cluster controller unless it has its own.
	// The role does not trust that one, so it has an annotation that names no role.
	other, _, _ := unstructured.NestedStringMap(v, "clusterController", "serviceAccount", "annotations")
	if _, has := other["eks.amazonaws.com/role-arn"]; has || len(other) == 0 {
		t.Errorf("the cluster controller would be given a role that it cannot assume: %v", other)
	}
	// Nothing of the Spot data feed was asked for.
	if _, found, _ := unstructured.NestedFieldNoCopy(v, "finopsagent", "agent"); found {
		t.Error("the agent is given a Spot data feed that no flag named")
	}
}

func TestTheSpotDataFeedReachesTheAgent(t *testing.T) {
	v := values(t, func(c *kubecost.CloudIntegration) { c.SpotBucket, c.SpotPrefix = "my-spot-feed", "feed" })

	agent, _, _ := unstructured.NestedMap(v, "finopsagent", "agent", "kubecost")
	want := map[string]any{"projectID": "123456789012", "awsSpotDataBucket": "my-spot-feed", "awsSpotDataRegion": "us-east-2", "awsSpotDataPrefix": "feed"}
	for key, value := range want {
		// The account is a string: as a number, an account that starts with 0 loses its first digit.
		if agent[key] != value {
			t.Errorf("%s is %#v, want %#v", key, agent[key], value)
		}
	}
	role, _, _ := unstructured.NestedString(v, "finopsagent", "serviceAccount", "annotations", "eks.amazonaws.com/role-arn")
	if role != "arn:aws:iam::123456789012:role/eksdemo.us-east-2.demo.kubecost.kubecost-vendor-finopsagent" {
		t.Errorf("the role of the agent is %q", role)
	}
	// The report was not asked for: the service account of the application has no role.
	if _, found, _ := unstructured.NestedFieldNoCopy(v, "serviceAccount", "annotations"); found {
		t.Error("the application is given a role that no flag asked for")
	}

	// No prefix: the key is left out, and the chart then reads the whole bucket.
	v = values(t, func(c *kubecost.CloudIntegration) { c.SpotBucket = "my-spot-feed" })
	if _, found, _ := unstructured.NestedFieldNoCopy(v, "finopsagent", "agent", "kubecost", "awsSpotDataPrefix"); found {
		t.Error("an empty prefix is sent to the chart")
	}
}
