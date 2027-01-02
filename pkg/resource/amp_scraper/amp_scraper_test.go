package amp_scraper

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/amp/types"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

func cluster(mode ekstypes.AuthenticationMode, private bool) *ekstypes.Cluster {
	c := &ekstypes.Cluster{ResourcesVpcConfig: &ekstypes.VpcConfigResponse{EndpointPrivateAccess: private, EndpointPublicAccess: true}}
	if mode != "" {
		c.AccessConfig = &ekstypes.AccessConfigResponse{AuthenticationMode: mode}
	}
	return c
}

func TestCheckCluster(t *testing.T) {
	cases := []struct {
		name     string
		cluster  *ekstypes.Cluster
		endpoint bool
		err      string
	}{
		{name: "access entries and the private endpoint", cluster: cluster(ekstypes.AuthenticationModeApiAndConfigMap, true)},
		{name: "access entries only", cluster: cluster(ekstypes.AuthenticationModeApi, true)},
		{name: "the public endpoint only", cluster: cluster(ekstypes.AuthenticationModeApiAndConfigMap, false), endpoint: true},
		{name: "the ConfigMap only", cluster: cluster(ekstypes.AuthenticationModeConfigMap, true), err: "authenticationMode=API_AND_CONFIG_MAP"},
		{name: "no access configuration is the ConfigMap", cluster: cluster("", true), err: "authentication mode CONFIG_MAP"},
		{name: "the ConfigMap is said before the endpoint", cluster: cluster(ekstypes.AuthenticationModeConfigMap, false), err: "access entry"},
		{name: "no VPC configuration", cluster: &ekstypes.Cluster{AccessConfig: &ekstypes.AccessConfigResponse{AuthenticationMode: ekstypes.AuthenticationModeApi}}, endpoint: true},
	}

	for _, c := range cases {
		endpoint, err := checkCluster(c.cluster, "blue")
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: error = %v, want it to contain %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil || endpoint != c.endpoint {
			t.Errorf("%s: needs the endpoint = %v, error = %v", c.name, endpoint, err)
		}
	}
}

func sub(id, zone string) ec2types.Subnet {
	return ec2types.Subnet{SubnetId: awssdk.String(id), AvailabilityZone: awssdk.String(zone)}
}

func TestScraperSubnets(t *testing.T) {
	got, err := scraperSubnets([]ec2types.Subnet{sub("subnet-c", "us-east-2c"), sub("subnet-a", "us-east-2a"), sub("subnet-b", "us-east-2b")})
	if err != nil || strings.Join(got, ",") != "subnet-a,subnet-b,subnet-c" {
		t.Errorf("three zones: %v, %v", got, err)
	}

	// Two subnets of one zone count as one, and the same one every time.
	got, err = scraperSubnets([]ec2types.Subnet{sub("subnet-z", "us-east-2a"), sub("subnet-b", "us-east-2b"), sub("subnet-a", "us-east-2a")})
	if err != nil || strings.Join(got, ",") != "subnet-a,subnet-b" {
		t.Errorf("two subnets in a zone: %v, %v", got, err)
	}

	for _, subnets := range [][]ec2types.Subnet{nil, {sub("subnet-a", "us-east-2a")}, {sub("subnet-a", "us-east-2a"), sub("subnet-b", "us-east-2a")}} {
		if _, err := scraperSubnets(subnets); err == nil || !strings.Contains(err.Error(), "two zones or more") {
			t.Errorf("%d subnets of fewer than two zones: %v", len(subnets), err)
		}
	}
}

func scraper(id, clusterARN string, status types.ScraperStatusCode) types.ScraperSummary {
	return types.ScraperSummary{
		ScraperId: awssdk.String(id),
		Status:    &types.ScraperStatus{StatusCode: status},
		Source:    &types.SourceMemberEksConfiguration{Value: types.EksConfiguration{ClusterArn: awssdk.String(clusterARN)}},
		Destination: &types.DestinationMemberAmpConfiguration{Value: types.AmpConfiguration{
			WorkspaceArn: awssdk.String("arn:aws:aps:us-east-2:123456789012:workspace/ws-1234"),
		}},
	}
}

func TestOfCluster(t *testing.T) {
	blue, green := "arn:aws:eks:us-east-2:123456789012:cluster/blue", "arn:aws:eks:us-east-2:123456789012:cluster/green"
	all := []types.ScraperSummary{
		scraper("s-1", blue, types.ScraperStatusCodeActive),
		scraper("s-2", green, types.ScraperStatusCodeActive),
		scraper("s-3", blue, types.ScraperStatusCodeDeleting),
		scraper("s-4", blue, types.ScraperStatusCodeCreating),
		{ScraperId: awssdk.String("s-5")},
	}

	got := ofCluster(all, blue)
	if len(got) != 2 || awssdk.ToString(got[0].ScraperId) != "s-1" || awssdk.ToString(got[1].ScraperId) != "s-4" {
		t.Errorf("scrapers of blue: %d", len(got))
	}
	if got := ofCluster(all, "arn:aws:eks:us-east-2:123456789012:cluster/red"); len(got) != 0 {
		t.Errorf("scrapers of a cluster with none: %d", len(got))
	}
	if got := destinationWorkspace(all[0]); got != "ws-1234" {
		t.Errorf("workspace = %q", got)
	}
	if sourceCluster(all[4]) != "" || destinationWorkspace(all[4]) != "" {
		t.Error("a scraper with no source or destination has one")
	}
}

func TestAliases(t *testing.T) {
	o := &Options{}
	o.ClusterName = "blue"
	if ScraperAlias("blue") != "eksdemo-blue" || o.WorkspaceAlias() != "eksdemo-blue" {
		t.Errorf("aliases: %q, %q", ScraperAlias("blue"), o.WorkspaceAlias())
	}
	o.Workspace = "metrics"
	if o.WorkspaceAlias() != "metrics" {
		t.Errorf("the workspace that was asked for is not used: %q", o.WorkspaceAlias())
	}
}
