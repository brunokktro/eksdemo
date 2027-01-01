package kubecost

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/kustomize"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
	"sigs.k8s.io/yaml"
)

// cluster is a cluster of account 123456789012 in us-east-2.
func cluster() *application.ApplicationOptions {
	return &application.ApplicationOptions{Account: "123456789012", Partition: "aws", Region: "us-east-2", ClusterName: "demo"}
}

const payerRole = "arn:aws:iam::111122223333:role/kubecost-cur-access"

// report returns the flags of a report in another account, changed by the caller.
func report(change func(*CloudIntegration)) *CloudIntegration {
	c := NewCloudIntegration("kubecost-eks")
	c.AthenaDatabase, c.AthenaTable, c.AthenaBucket = "kubecost_cur", "my_report", "s3://athena-results"
	c.AthenaRegion, c.CURRoleARN = "us-east-1", payerRole
	if change != nil {
		change(c)
	}

	return c
}

func TestTheFlagsOfTheReport(t *testing.T) {
	cases := []struct {
		name    string
		flags   *CloudIntegration
		wantErr string
		check   func(*testing.T, *CloudIntegration)
	}{
		{name: "no flag", flags: NewCloudIntegration("kubecost-eks"), check: func(t *testing.T, c *CloudIntegration) {
			if c.Athena() || c.Spot() {
				t.Error("an install with no flag reads something of the account")
			}
		}},
		{name: "another account", flags: report(nil), check: func(t *testing.T, c *CloudIntegration) {
			// The account comes from the role, and the bucket of the results keeps one s3:// before it.
			if c.CURAccount != "111122223333" || c.AthenaBucket != "s3://athena-results" || c.AthenaWorkgroup != "primary" {
				t.Errorf("account %q, bucket %q, workgroup %q", c.CURAccount, c.AthenaBucket, c.AthenaWorkgroup)
			}
		}},
		{name: "the bucket with no s3:// and a slash", flags: report(func(c *CloudIntegration) { c.AthenaBucket = "athena-results/" }),
			check: func(t *testing.T, c *CloudIntegration) {
				if c.AthenaBucket != "s3://athena-results" {
					t.Errorf("bucket %q", c.AthenaBucket)
				}
			}},
		{name: "the region of the cluster", flags: report(func(c *CloudIntegration) { c.AthenaRegion = "" }),
			check: func(t *testing.T, c *CloudIntegration) {
				if c.AthenaRegion != "us-east-2" {
					t.Errorf("region %q", c.AthenaRegion)
				}
			}},
		{name: "no table", flags: report(func(c *CloudIntegration) { c.AthenaTable = "" }), wantErr: "needs three flags"},
		{name: "no bucket", flags: report(func(c *CloudIntegration) { c.AthenaBucket = "" }), wantErr: "needs three flags"},
		{name: "a table and no database", flags: report(func(c *CloudIntegration) { c.AthenaDatabase = "" }),
			wantErr: "needs --cur-athena-database with it"},
		{name: "a bucket that is a path", flags: report(func(c *CloudIntegration) { c.AthenaBucket = "s3://athena-results/kubecost" }),
			wantErr: "--cur-athena-bucket is the name of a bucket"},
		// A name goes into a JSON document and into a policy: a quote in it would end the string.
		{name: "a quote in the table", flags: report(func(c *CloudIntegration) { c.AthenaTable = `t","x":"` }),
			wantErr: "--cur-athena-table is a name of Athena"},
		{name: "a role that is not a role", flags: report(func(c *CloudIntegration) { c.CURRoleARN = "kubecost-cur-access" }),
			wantErr: "--cur-role-arn is the ARN of an IAM role"},
		{name: "the role of another account than --cur-account", flags: report(func(c *CloudIntegration) { c.CURAccount = "444455556666" }),
			wantErr: "--cur-account is 444455556666 and the role of --cur-role-arn is of account 111122223333"},
		{name: "another account and no role", flags: report(func(c *CloudIntegration) { c.CURRoleARN, c.CURAccount = "", "111122223333" }),
			wantErr: "give --cur-role-arn"},

		{name: "the account of the cluster", flags: report(func(c *CloudIntegration) { c.CURRoleARN, c.CURBucket = "", "s3://my-cur/" }),
			check: func(t *testing.T, c *CloudIntegration) {
				if c.CURAccount != "123456789012" || c.CURBucket != "my-cur" {
					t.Errorf("account %q, bucket of the report %q", c.CURAccount, c.CURBucket)
				}
			}},
		{name: "the account of the cluster, no bucket of the report", flags: report(func(c *CloudIntegration) { c.CURRoleARN = "" }),
			wantErr: "--cur-bucket names its bucket"},
		{name: "results in the bucket of the report", flags: report(func(c *CloudIntegration) { c.CURRoleARN, c.CURBucket = "", "athena-results" }),
			wantErr: "are the same bucket"},

		{name: "spot", flags: func() *CloudIntegration {
			c := NewCloudIntegration("kubecost-eks")
			c.SpotBucket, c.SpotPrefix = "s3://my-spot-feed/", "feed"

			return c
		}(), check: func(t *testing.T, c *CloudIntegration) {
			if !c.Spot() || c.Athena() || c.SpotBucket != "my-spot-feed" || c.SpotRegion != "us-east-2" {
				t.Errorf("spot %v, bucket %q, region %q", c.Spot(), c.SpotBucket, c.SpotRegion)
			}
		}},
		{name: "a spot prefix and no bucket", flags: func() *CloudIntegration {
			c := NewCloudIntegration("kubecost-eks")
			c.SpotPrefix = "feed"

			return c
		}(), wantErr: "need --spot-data-bucket"},
	}

	for _, c := range cases {
		err := c.flags.Prepare(cluster())
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%s: the error is %v, want one with %q", c.name, err, c.wantErr)
			}

			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)

			continue
		}
		c.check(t, c.flags)
	}
}

func policy(t *testing.T, text string) []map[string]any {
	t.Helper()
	var doc struct {
		Version   string
		Statement []map[string]any
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, text)
	}
	if doc.Version != "2012-10-17" || len(doc.Statement) == 0 {
		t.Fatalf("not a policy: %s", text)
	}

	return doc.Statement
}

func rendered(t *testing.T, c *CloudIntegration) (athena, spot string) {
	t.Helper()
	athena, err := c.athena.PolicyDocTemplate.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	spot, err = c.spot.PolicyDocTemplate.Render(nil)
	if err != nil {
		t.Fatal(err)
	}

	return athena, spot
}

// What each role may do. With the report in another account the role of the cluster assumes one role and no
// more: what is read is decided in the account that has the report.
func TestThePoliciesOfTheRoles(t *testing.T) {
	c := report(nil)
	if err := c.Prepare(cluster()); err != nil {
		t.Fatal(err)
	}
	athena, spot := rendered(t, c)
	statements := policy(t, athena)
	if len(statements) != 1 || statements[0]["Action"] != "sts:AssumeRole" || statements[0]["Resource"] != payerRole {
		t.Errorf("the role of a report in another account: %v", statements)
	}
	// No flag of the Spot data feed: its role is not created, and the policy that an uninstall renders allows nothing.
	if statements := policy(t, spot); statements[0]["Effect"] != "Deny" {
		t.Errorf("the policy of a role that was not asked for: %v", statements)
	}

	c = report(func(c *CloudIntegration) { c.CURRoleARN, c.CURBucket = "", "my-cur" })
	if err := c.Prepare(cluster()); err != nil {
		t.Fatal(err)
	}
	athena, _ = rendered(t, c)
	for _, want := range []string{
		`"arn:aws:glue:us-east-1:123456789012:table/kubecost_cur/my_report"`,
		`"arn:aws:athena:us-east-1:123456789012:workgroup/primary"`,
		`"arn:aws:s3:::athena-results/*"`,
		`"arn:aws:s3:::my-cur/*"`,
	} {
		if !strings.Contains(athena, want) {
			t.Errorf("the role of a report in the account of the cluster has no %s", want)
		}
	}
	for _, s := range policy(t, athena) {
		if s["Sid"] == "ReadTheReport" && strings.Contains(strings.Join(actions(s), " "), "Put") {
			t.Errorf("the role may write to the bucket of the report: %v", s)
		}
		if resources, _ := s["Resource"].([]any); len(resources) == 0 || resources[0] == "*" {
			t.Errorf("a statement with no resource of its own: %v", s)
		}
	}

	c = NewCloudIntegration("kubecost-eks")
	c.SpotBucket, c.SpotPrefix = "my-spot-feed", "feed/"
	if err := c.Prepare(cluster()); err != nil {
		t.Fatal(err)
	}
	_, spot = rendered(t, c)
	if !strings.Contains(spot, `"arn:aws:s3:::my-spot-feed/feed/*"`) || strings.Contains(spot, "Put") {
		t.Errorf("the role of the agent reads the files of the feed, under its prefix, and writes nothing: %s", spot)
	}
}

func actions(statement map[string]any) []string {
	var out []string
	list, _ := statement["Action"].([]any)
	for _, a := range list {
		out = append(out, a.(string))
	}

	return out
}

// The document that Kubecost reads. The role to assume is there only when there is one.
func TestTheCloudIntegrationDocument(t *testing.T) {
	read := func(c *CloudIntegration) map[string]string {
		if err := c.Prepare(cluster()); err != nil {
			t.Fatal(err)
		}
		text, err := c.IntegrationJSON()
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string][]map[string]string
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("not valid JSON: %v\n%s", err, text)
		}
		if len(doc["aws"]) != 1 {
			t.Fatalf("the document has %d integrations: %s", len(doc["aws"]), text)
		}

		return doc["aws"][0]
	}

	got := read(report(nil))
	want := map[string]string{"athenaBucketName": "s3://athena-results", "athenaRegion": "us-east-1", "athenaDatabase": "kubecost_cur",
		"athenaTable": "my_report", "athenaWorkgroup": "primary", "projectID": "111122223333", "masterPayerARN": payerRole}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s is %q, want %q", key, got[key], value)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the document has fields that Kubecost does not know: %v", got)
	}

	got = read(report(func(c *CloudIntegration) { c.CURRoleARN, c.CURBucket = "", "my-cur" }))
	if _, found := got["masterPayerARN"]; found || got["projectID"] != "123456789012" {
		t.Errorf("a report in the account of the cluster: %v", got)
	}
}

// manager counts what reaches the manager of a role.
type manager struct {
	resource.EmptyInit
	resource.DryRun
	created, deleted int
}

func (m *manager) Create(resource.Options) error { m.created++; return nil }
func (m *manager) Delete(resource.Options) error { m.deleted++; return nil }
func (m *manager) Update(resource.Options, *cobra.Command) error {
	return errors.New("not supported")
}

// A role is created only when its flags ask for it. It is always deleted: an uninstall has no flags.
func TestARoleIsCreatedOnlyWhenAskedFor(t *testing.T) {
	wanted := false
	inner := &manager{}
	res := onlyWhen(&resource.Resource{Manager: inner, Options: &resource.CommonOptions{}}, func() bool { return wanted }, "no flag")

	if err := res.Create(); err != nil || inner.created != 0 {
		t.Errorf("not asked for: %v, created %d times", err, inner.created)
	}
	wanted = true
	if err := res.Create(); err != nil || inner.created != 1 {
		t.Errorf("asked for: %v, created %d times", err, inner.created)
	}
	wanted = false
	if err := res.Delete(); err != nil || inner.deleted != 1 {
		t.Errorf("an uninstall, which has no flags: %v, deleted %d times", err, inner.deleted)
	}

	// The two roles of an install: the one of the report is for the service account of the application, and the
	// one of the Spot data feed for the service account of the agent of this release.
	c := NewCloudIntegration("kubecost-eks")
	deps := c.Dependencies()
	if len(deps) != 2 || c.athena.ServiceAccount != "" || c.spot.ServiceAccount != "kubecost-eks-finopsagent" {
		t.Errorf("%d roles, for %q and %q", len(deps), c.athena.ServiceAccount, c.spot.ServiceAccount)
	}
}

// What chart 3.3.2 renders for the agent with the values of the Spot data feed, and another object of the chart.
const chartManifest = `apiVersion: v1
kind: ConfigMap
metadata:
  name: pricing-configs
  namespace: kubecost
data:
  projectID: "123456789012"
  spotDataBucket: "my-spot-feed"
  spotDataPrefix: "feed"
  spotDataRegion: "us-east-2"
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: network-costs-config
  namespace: kubecost
data:
  spotDataBucket: "not the agent's"
`

// patched renders SpotFeedPatch with these flags and applies it to a manifest, as the Helm installer does.
func patched(t *testing.T, c *CloudIntegration, manifest string) (kustomization string, objects map[string]map[string]any) {
	t.Helper()
	if err := c.Prepare(cluster()); err != nil {
		t.Fatal(err)
	}
	options := &Options{ApplicationOptions: application.ApplicationOptions{Namespace: "kubecost"}, Cloud: c}
	kustomization, err := (&template.TextTemplate{Template: SpotFeedPatch}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(kustomization) == "" {
		return kustomization, nil
	}
	out, err := kustomize.Kustomize(manifest, kustomization)
	if err != nil {
		t.Fatalf("%v\n%s", err, kustomization)
	}
	objects = map[string]map[string]any{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var o struct {
			Metadata struct{ Name string }
			Data     map[string]any
		}
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatal(err)
		}
		objects[o.Metadata.Name] = o.Data
	}

	return kustomization, objects
}

// The agent reads awsSpotDataBucket, and chart 3.3.2 writes spotDataBucket, which the agent refuses. The patch
// gives the agent the keys it reads, takes out the ones it refuses, and touches nothing else.
func TestTheSpotFeedPatchWritesTheKeysTheAgentReads(t *testing.T) {
	c := NewCloudIntegration("kubecost-eks")
	c.SpotBucket, c.SpotPrefix = "my-spot-feed", "feed"
	_, objects := patched(t, c, chartManifest)

	want := map[string]any{"projectID": "123456789012", "awsSpotDataBucket": "my-spot-feed", "awsSpotDataPrefix": "feed", "awsSpotDataRegion": "us-east-2"}
	got := objects["pricing-configs"]
	if len(got) != len(want) {
		t.Errorf("the ConfigMap of the agent has %v, want %v", got, want)
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s is %#v, want %#v", key, got[key], value)
		}
	}
	if other := objects["network-costs-config"]; len(other) != 1 || other["spotDataBucket"] != "not the agent's" {
		t.Errorf("another ConfigMap of the chart was changed: %v", other)
	}
}

// No prefix: the patch writes no empty prefix, and a chart that already writes the right keys stays as it is.
func TestTheSpotFeedPatchOnAChartThatIsRight(t *testing.T) {
	c := NewCloudIntegration("kubecost-eks")
	c.SpotBucket = "my-spot-feed"
	right := strings.NewReplacer("spotDataBucket: \"my", "awsSpotDataBucket: \"my", "  spotDataRegion", "  awsSpotDataRegion",
		"  spotDataPrefix: \"feed\"\n", "").Replace(chartManifest)
	_, objects := patched(t, c, right)

	got := objects["pricing-configs"]
	if len(got) != 3 || got["awsSpotDataBucket"] != "my-spot-feed" || got["awsSpotDataRegion"] != "us-east-2" || got["projectID"] != "123456789012" {
		t.Errorf("the ConfigMap of the agent has %v", got)
	}
}

// Without the Spot data feed there is no patch at all, so the chart is installed as it renders.
func TestNoSpotFeedPatchUnlessAskedFor(t *testing.T) {
	if kustomization, _ := patched(t, report(nil), chartManifest); strings.TrimSpace(kustomization) != "" {
		t.Errorf("an install with no Spot data feed patches the chart:\n%s", kustomization)
	}
}
