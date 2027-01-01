package kubecost

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

// Docs: https://www.ibm.com/docs/en/kubecost/self-hosted/3.x?topic=integrations-aws-cloud-billing-integration
//       https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/spot-data-feeds.html

// CloudIntegration is what Kubecost 3 can read of the AWS account to put what was paid in the place of public
// prices: the Cost and Usage Report, which it queries through Amazon Athena, and the Spot data feed.
//
// Neither is created here. A report takes up to a day to have its first delivery, it belongs to the payer account
// of an organization, and an account has one Spot data feed. The flags say where they are, and the install
// creates the one thing that is of the cluster: the IAM role that each part of Kubecost reads them with.
//
// Two parts of Kubecost read, with two service accounts, so there are two roles. The cloud cost part queries
// the report. The agent reads the Spot data feed.
type CloudIntegration struct {
	AthenaDatabase  string
	AthenaTable     string
	AthenaBucket    string
	AthenaRegion    string
	AthenaWorkgroup string
	// The account that has the report and Athena, and the role of that account that Kubecost assumes when it is
	// not the account of the cluster.
	CURAccount string
	CURRoleARN string
	// The bucket of the report. Needed only with no role to assume: then the role of the cluster reads it.
	CURBucket string

	SpotBucket string
	SpotPrefix string
	SpotRegion string

	// The service account of the agent, which the chart names after the release.
	AgentServiceAccount string

	athena *irsa.IrsaOptions
	spot   *irsa.IrsaOptions
}

// NewCloudIntegration is the cloud integration of the Kubecost release with this name.
func NewCloudIntegration(release string) *CloudIntegration {
	c := &CloudIntegration{
		AthenaWorkgroup:     "primary",
		AgentServiceAccount: release + "-finopsagent",
	}
	// The policies are written when the flags are known. Until then each role has one that allows nothing, which
	// is what an uninstall renders, since it has no flags.
	c.athena = &irsa.IrsaOptions{
		CommonOptions:     resource.CommonOptions{Name: "kubecost-cost-and-usage-report-irsa"},
		PolicyType:        irsa.PolicyDocument,
		PolicyDocTemplate: &template.TextTemplate{Template: nothingAllowed},
	}
	c.spot = &irsa.IrsaOptions{
		CommonOptions:     resource.CommonOptions{Name: "kubecost-spot-data-feed-irsa", ServiceAccount: c.AgentServiceAccount},
		PolicyType:        irsa.PolicyDocument,
		PolicyDocTemplate: &template.TextTemplate{Template: nothingAllowed},
	}

	return c
}

// Athena reports whether Kubecost reads a Cost and Usage Report.
func (c *CloudIntegration) Athena() bool {
	return c.AthenaDatabase != ""
}

// Spot reports whether Kubecost reads the Spot data feed.
func (c *CloudIntegration) Spot() bool {
	return c.SpotBucket != ""
}

func (c *CloudIntegration) Flags() cmd.Flags {
	text := func(name, description string, option *string) *cmd.StringFlag {
		return &cmd.StringFlag{CommandFlag: cmd.CommandFlag{Name: name, Description: description}, Option: option}
	}

	return cmd.Flags{
		text("cur-athena-database", "Athena database of the Cost and Usage Report: Kubecost then shows what was paid, not public prices", &c.AthenaDatabase),
		text("cur-athena-table", "Athena table of the Cost and Usage Report", &c.AthenaTable),
		text("cur-athena-bucket", "bucket for the results of the Athena queries, which cannot be the bucket of the report", &c.AthenaBucket),
		text("cur-athena-region", "region of the Athena database (default is the region of the cluster)", &c.AthenaRegion),
		text("cur-athena-workgroup", "Athena workgroup", &c.AthenaWorkgroup),
		text("cur-account", "account that has the Cost and Usage Report (default is the account of the cluster)", &c.CURAccount),
		text("cur-role-arn", "role that Kubecost assumes to query the report, when it is in another account, as the payer account", &c.CURRoleARN),
		text("cur-bucket", "bucket of the Cost and Usage Report, when it is in the account of the cluster and there is no role to assume", &c.CURBucket),
		text("spot-data-bucket", "bucket of the Spot data feed of the account: Kubecost then prices Spot nodes at what they cost", &c.SpotBucket),
		text("spot-data-prefix", "prefix of the Spot data feed in its bucket", &c.SpotPrefix),
		text("spot-data-region", "region of the bucket of the Spot data feed (default is the region of the cluster)", &c.SpotRegion),
	}
}

// Dependencies are the two roles. Each is created only when its flags ask for it, and an uninstall with
// --delete-dependencies deletes the ones that exist.
func (c *CloudIntegration) Dependencies() []*resource.Resource {
	return []*resource.Resource{
		onlyWhen(irsa.NewResourceWithOptions(c.athena), c.Athena, "no --cur-athena-database"),
		onlyWhen(irsa.NewResourceWithOptions(c.spot), c.Spot, "no --spot-data-bucket"),
	}
}

var (
	roleARN    = regexp.MustCompile(`^arn:[a-z-]+:iam::([0-9]{12}):role/[A-Za-z0-9+=,.@_/-]+$`)
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	// Names of Athena: what a database, a table and a workgroup can be called.
	athenaName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	accountID  = regexp.MustCompile(`^[0-9]{12}$`)
)

// Prepare checks the flags against each other, fills in what the cluster gives, and writes the policies of the
// two roles. It runs before the dependencies are created.
func (c *CloudIntegration) Prepare(o *application.ApplicationOptions) error {
	if !c.Athena() {
		for flag, value := range map[string]string{"--cur-athena-table": c.AthenaTable, "--cur-athena-bucket": c.AthenaBucket,
			"--cur-role-arn": c.CURRoleARN, "--cur-account": c.CURAccount, "--cur-bucket": c.CURBucket, "--cur-athena-region": c.AthenaRegion} {
			if value != "" {
				return fmt.Errorf("%s says where the Cost and Usage Report is, and needs --cur-athena-database with it", flag)
			}
		}
	}
	if !c.Spot() && (c.SpotPrefix != "" || c.SpotRegion != "") {
		return fmt.Errorf("--spot-data-prefix and --spot-data-region need --spot-data-bucket")
	}

	if c.Athena() {
		if err := c.prepareAthena(o); err != nil {
			return err
		}
	}

	if c.Spot() {
		c.SpotBucket = strings.TrimSuffix(strings.TrimPrefix(c.SpotBucket, "s3://"), "/")
		if !bucketName.MatchString(c.SpotBucket) {
			return fmt.Errorf("--spot-data-bucket is the name of a bucket: got %q", c.SpotBucket)
		}
		if c.SpotRegion == "" {
			c.SpotRegion = o.Region
		}
		c.spot.PolicyDocTemplate = &template.TextTemplate{Template: spotPolicy(o.Partition, c.SpotBucket, c.SpotPrefix)}
	}

	return nil
}

func (c *CloudIntegration) prepareAthena(o *application.ApplicationOptions) error {
	if c.AthenaTable == "" || c.AthenaBucket == "" {
		return fmt.Errorf("a Cost and Usage Report needs three flags: --cur-athena-database, --cur-athena-table and " +
			"--cur-athena-bucket, the bucket for the results of the queries")
	}

	for flag, value := range map[string]string{"--cur-athena-database": c.AthenaDatabase, "--cur-athena-table": c.AthenaTable,
		"--cur-athena-workgroup": c.AthenaWorkgroup} {
		if !athenaName.MatchString(value) {
			return fmt.Errorf("%s is a name of Athena, with letters, digits, _ . and -: got %q", flag, value)
		}
	}
	if c.CURAccount != "" && !accountID.MatchString(c.CURAccount) {
		return fmt.Errorf("--cur-account is an account id of 12 digits: got %q", c.CURAccount)
	}

	results := strings.TrimSuffix(strings.TrimPrefix(c.AthenaBucket, "s3://"), "/")
	if !bucketName.MatchString(results) {
		return fmt.Errorf("--cur-athena-bucket is the name of a bucket, with or without s3:// before it: got %q", c.AthenaBucket)
	}
	c.AthenaBucket = "s3://" + results

	if c.AthenaRegion == "" {
		c.AthenaRegion = o.Region
	}

	if c.CURRoleARN != "" {
		match := roleARN.FindStringSubmatch(c.CURRoleARN)
		if match == nil {
			return fmt.Errorf("--cur-role-arn is the ARN of an IAM role: got %q", c.CURRoleARN)
		}
		if c.CURAccount == "" {
			c.CURAccount = match[1]
		}
		if c.CURAccount != match[1] {
			return fmt.Errorf("--cur-account is %s and the role of --cur-role-arn is of account %s: the role to assume "+
				"is one of the account that has the report", c.CURAccount, match[1])
		}
		c.athena.PolicyDocTemplate = &template.TextTemplate{Template: assumeRolePolicy(c.CURRoleARN)}

		return nil
	}

	if c.CURAccount == "" {
		c.CURAccount = o.Account
	}
	if c.CURAccount != o.Account {
		return fmt.Errorf("--cur-account %s is not the account of the cluster, %s: Kubecost reads the report of another "+
			"account through a role of that account, so give --cur-role-arn", c.CURAccount, o.Account)
	}

	report := strings.TrimSuffix(strings.TrimPrefix(c.CURBucket, "s3://"), "/")
	if !bucketName.MatchString(report) {
		return fmt.Errorf("with the report in the account of the cluster, --cur-bucket names its bucket, which the " +
			"role of Kubecost gets to read. For a report in another account, give --cur-role-arn")
	}
	if report == results {
		return fmt.Errorf("--cur-athena-bucket and --cur-bucket are the same bucket, %s: Kubecost asks for the results "+
			"of the queries in a bucket that is not the one of the report", report)
	}
	c.CURBucket = report
	c.athena.PolicyDocTemplate = &template.TextTemplate{
		Template: athenaPolicy(o.Partition, c.AthenaRegion, c.CURAccount, c.AthenaDatabase, c.AthenaTable, c.AthenaWorkgroup, results, report),
	}

	return nil
}

// IntegrationJSON is the cloud-integration.json of Kubecost, in one line.
func (c *CloudIntegration) IntegrationJSON() (string, error) {
	type athena struct {
		Bucket    string `json:"athenaBucketName"`
		Region    string `json:"athenaRegion"`
		Database  string `json:"athenaDatabase"`
		Table     string `json:"athenaTable"`
		Workgroup string `json:"athenaWorkgroup"`
		Account   string `json:"projectID"`
		Role      string `json:"masterPayerARN,omitempty"`
	}

	out, err := json.Marshal(map[string][]athena{"aws": {{
		Bucket: c.AthenaBucket, Region: c.AthenaRegion, Database: c.AthenaDatabase, Table: c.AthenaTable,
		Workgroup: c.AthenaWorkgroup, Account: c.CURAccount, Role: c.CURRoleARN,
	}}})

	return string(out), err
}

const nothingAllowed = `
Version: "2012-10-17"
Statement:
- Effect: Deny
  Action: "*"
  Resource: "*"
`

// The role of the cluster only assumes the role of the account that has the report. What that role may read is
// decided in that account.
func assumeRolePolicy(role string) string {
	return fmt.Sprintf(`
Version: "2012-10-17"
Statement:
- Effect: Allow
  Action: sts:AssumeRole
  Resource: %q
`, role)
}

// The policy that Kubecost documents for a report in the same account: read the database and the table, run
// queries in the workgroup, write and read their results, and read the files of the report.
func athenaPolicy(partition, region, account, database, table, workgroup, results, report string) string {
	return fmt.Sprintf(`
Version: "2012-10-17"
Statement:
- Sid: QueryTheReport
  Effect: Allow
  Action:
  - glue:GetDatabase*
  - glue:GetPartition*
  - glue:GetTable
  - athena:StartQueryExecution
  - athena:GetQueryExecution
  - athena:GetQueryResults
  Resource:
  - "arn:%[1]s:glue:%[2]s:%[3]s:catalog"
  - "arn:%[1]s:glue:%[2]s:%[3]s:database/%[4]s"
  - "arn:%[1]s:glue:%[2]s:%[3]s:table/%[4]s/%[5]s"
  - "arn:%[1]s:athena:%[2]s:%[3]s:workgroup/%[6]s"
- Sid: WriteAndReadTheResults
  Effect: Allow
  Action:
  - s3:GetObject
  - s3:PutObject
  - s3:ListBucket
  - s3:GetBucketLocation
  Resource:
  - "arn:%[1]s:s3:::%[7]s"
  - "arn:%[1]s:s3:::%[7]s/*"
- Sid: ReadTheReport
  Effect: Allow
  Action:
  - s3:GetObject
  - s3:ListBucket
  - s3:GetBucketLocation
  Resource:
  - "arn:%[1]s:s3:::%[8]s"
  - "arn:%[1]s:s3:::%[8]s/*"
`, partition, region, account, database, table, workgroup, results, report)
}

// The agent lists the bucket of the Spot data feed and reads its files.
func spotPolicy(partition, bucket, prefix string) string {
	return fmt.Sprintf(`
Version: "2012-10-17"
Statement:
- Effect: Allow
  Action:
  - s3:ListBucket
  - s3:GetBucketLocation
  Resource: "arn:%[1]s:s3:::%[2]s"
- Effect: Allow
  Action: s3:GetObject
  Resource: "arn:%[1]s:s3:::%[2]s/%[3]s*"
`, partition, bucket, strings.TrimPrefix(prefix, "/"))
}

// onlyWhen makes a dependency that is created only when wanted says so. It is always deleted: an uninstall has no
// flags to say what the install had, and the delete of a role that is not there does nothing.
func onlyWhen(res *resource.Resource, wanted func() bool, otherwise string) *resource.Resource {
	res.Manager = &optional{Manager: res.Manager, wanted: wanted, otherwise: otherwise}

	return res
}

type optional struct {
	resource.Manager
	wanted    func() bool
	otherwise string
}

func (m *optional) Create(options resource.Options) error {
	if !m.wanted() {
		fmt.Printf("Not needed: %s\n", m.otherwise)

		return nil
	}

	return m.Manager.Create(options)
}

func (m *optional) Update(options resource.Options, cmd *cobra.Command) error {
	return m.Manager.Update(options, cmd)
}

// SpotFeedPatch is a kustomization for the chart of Kubecost 3.3: with the Spot data feed, it gives the ConfigMap
// of the agent the keys that the agent reads.
//
// The chart writes the values agent.kubecost.awsSpotData* to the ConfigMap "pricing-configs" as spotDataBucket,
// spotDataRegion and spotDataPrefix. The agent turns each key into the name of a field of its configuration, and
// the fields are AwsSpotDataBucket, AwsSpotDataRegion and AwsSpotDataPrefix: it logs "no such field:
// SpotDataBucket" and stays with public prices. Seen with chart 3.3.2, agent 1.0.34. The patch writes the keys
// with the names the agent has and takes the other three out. A chart that writes the right names is not
// changed by it.
const SpotFeedPatch = `
{{- if .Cloud.Spot -}}
---
resources:
- manifest.yaml
patches:
- patch: |-
    apiVersion: v1
    kind: ConfigMap
    metadata:
      name: pricing-configs
      namespace: {{ .Namespace }}
    data:
      awsSpotDataBucket: {{ .Cloud.SpotBucket | quote }}
      awsSpotDataRegion: {{ .Cloud.SpotRegion | quote }}
      {{- if .Cloud.SpotPrefix }}
      awsSpotDataPrefix: {{ .Cloud.SpotPrefix | quote }}
      {{- end }}
      spotDataBucket: null
      spotDataRegion: null
      spotDataPrefix: null
{{- end -}}
`
