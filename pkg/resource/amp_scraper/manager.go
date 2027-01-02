package amp_scraper

import (
	"errors"
	"fmt"
	"sort"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/amp"
	"github.com/aws/aws-sdk-go-v2/service/amp/types"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/amp_workspace"
	"github.com/brunokktro/eksdemo/pkg/resource/subnet"
)

const (
	// A scraper takes about twenty minutes to be active, and a few to be deleted.
	createTimeout = 45 * time.Minute
	deleteTimeout = 30 * time.Minute
	// The update of the endpoint of a cluster takes about ten minutes.
	endpointTimeout = 25 * time.Minute
)

type Manager struct {
	resource.DryRun
	resource.UpdateNotSupported

	ampClient *aws.AMPClient
	eksClient *aws.EKSClient
	getter    *Getter
}

func (m *Manager) Init() {
	if m.ampClient == nil {
		m.ampClient = aws.NewAMPClient()
	}
	if m.eksClient == nil {
		m.eksClient = aws.NewEKSClient()
	}
	m.getter = NewGetter(m.ampClient)
}

// checkCluster returns what stops a scraper from reaching the cluster, with the way out in the message. The
// second value is true when the only thing missing is the private endpoint.
func checkCluster(cluster *ekstypes.Cluster, name string) (needsPrivateEndpoint bool, err error) {
	mode := ekstypes.AuthenticationModeConfigMap
	if cluster.AccessConfig != nil {
		mode = cluster.AccessConfig.AuthenticationMode
	}
	if mode != ekstypes.AuthenticationModeApi && mode != ekstypes.AuthenticationModeApiAndConfigMap {
		return false, fmt.Errorf("cluster %q has the authentication mode %s, and the collector gets its access to the cluster "+
			"through an access entry. Change it with: aws eks update-cluster-config --name %s --access-config "+
			"authenticationMode=API_AND_CONFIG_MAP", name, mode, name)
	}

	if cluster.ResourcesVpcConfig == nil || !cluster.ResourcesVpcConfig.EndpointPrivateAccess {
		return true, nil
	}

	return false, nil
}

// scraperSubnets returns the private subnets of the cluster, at most one for each zone. The service asks for
// two zones or more.
func scraperSubnets(subnets []ec2types.Subnet) ([]string, error) {
	byZone := map[string]string{}
	for _, s := range subnets {
		zone, id := awssdk.ToString(s.AvailabilityZone), awssdk.ToString(s.SubnetId)
		if current, found := byZone[zone]; !found || id < current {
			byZone[zone] = id
		}
	}
	if len(byZone) < 2 {
		return nil, fmt.Errorf("the collector needs private subnets in two zones or more, and the cluster has them in %d "+
			"(the private subnets are the ones with the tag kubernetes.io/role/internal-elb)", len(byZone))
	}

	ids := make([]string, 0, len(byZone))
	for _, id := range byZone {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	return ids, nil
}

func (m *Manager) Create(options resource.Options) error {
	o, ok := options.(*Options)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to amp_scraper.Options")
	}
	cluster := o.Cluster

	needsEndpoint, err := checkCluster(cluster, o.ClusterName)
	if err != nil {
		return err
	}
	if needsEndpoint && !o.EnablePrivateEndpoint {
		return fmt.Errorf("the API server of cluster %q has the public endpoint only, and the collector reaches it from inside "+
			"the VPC. Run the command again with --enable-private-endpoint, which turns the private endpoint on and "+
			"leaves the public one as it is (about 10 minutes)", o.ClusterName)
	}

	existing, err := m.getter.ScrapersOfCluster(awssdk.ToString(cluster.Arn))
	if err != nil {
		return aws.FormatError(err)
	}
	if len(existing) > 0 {
		fmt.Printf("Cluster %q already has the collector %q: see it with `eksdemo get amp-scraper -c %s`\n",
			o.ClusterName, awssdk.ToString(existing[0].ScraperId), o.ClusterName)
		return nil
	}

	private, err := subnet.NewGetter(aws.NewEC2Client()).GetPrivateSubnetsForCluster(cluster)
	if err != nil {
		return aws.FormatError(err)
	}
	subnets, err := scraperSubnets(private)
	if err != nil {
		return err
	}
	securityGroup := awssdk.ToString(cluster.ResourcesVpcConfig.ClusterSecurityGroupId)

	config := o.scrapeConfig
	if config == nil {
		if config, err = m.ampClient.GetDefaultScraperConfiguration(); err != nil {
			return fmt.Errorf("reading the default scrape configuration failed: %w", aws.FormatErrorAsMessageOnly(err))
		}
	}

	if m.DryRun.DryRun {
		fmt.Printf("\nAMP Scraper Resource Manager Dry Run:\n")
		if needsEndpoint {
			fmt.Printf("Amazon EKS API Call %q with request parameters:\nname: %q\nendpointPrivateAccess: true\n", "UpdateClusterConfig", o.ClusterName)
		}
		fmt.Printf("Amazon Managed Service for Prometheus API Call %q, unless a workspace has the alias, with request parameters:\n", "CreateWorkspace")
		fmt.Printf("alias: %q\n", o.WorkspaceAlias())
		fmt.Printf("Amazon Managed Service for Prometheus API Call %q with request parameters:\n", "CreateScraper")
		fmt.Printf("alias: %q\nclusterArn: %q\nsubnetIds: %q\nsecurityGroupIds: %q\nscrapeConfiguration: %d bytes, %s\n",
			ScraperAlias(o.ClusterName), awssdk.ToString(cluster.Arn), subnets, []string{securityGroup}, len(config), configSource(o))
		return nil
	}

	if needsEndpoint {
		if err := m.enablePrivateEndpoint(o.ClusterName); err != nil {
			return err
		}
	}

	workspaceARN, workspaceID, err := m.workspace(o.WorkspaceAlias())
	if err != nil {
		return err
	}

	fmt.Printf("Creating the collector of cluster %q, with the %s scrape configuration (can take 20+ min)", o.ClusterName, configSource(o))
	out, err := m.ampClient.CreateScraper(&amp.CreateScraperInput{
		Alias: awssdk.String(ScraperAlias(o.ClusterName)),
		Source: &types.SourceMemberEksConfiguration{Value: types.EksConfiguration{
			ClusterArn:       cluster.Arn,
			SubnetIds:        subnets,
			SecurityGroupIds: []string{securityGroup},
		}},
		Destination: &types.DestinationMemberAmpConfiguration{Value: types.AmpConfiguration{
			WorkspaceArn: awssdk.String(workspaceARN),
		}},
		ScrapeConfiguration: &types.ScrapeConfigurationMemberConfigurationBlob{Value: config},
		Tags:                map[string]string{ClusterTag: o.ClusterName},
	})
	if err != nil {
		fmt.Println()
		return fmt.Errorf("creating the collector failed: %w", aws.FormatErrorAsMessageOnly(err))
	}
	id := awssdk.ToString(out.ScraperId)

	for deadline := time.Now().Add(createTimeout); time.Now().Before(deadline); time.Sleep(15 * time.Second) {
		fmt.Print(".")
		scraper, err := m.ampClient.DescribeScraper(id)
		if err != nil || scraper.Status == nil {
			continue
		}
		switch scraper.Status.StatusCode {
		case types.ScraperStatusCodeActive:
			fmt.Printf("done\nCollector %q is active. Its metrics are in the workspace %q (alias %q):\n", id, workspaceID, o.WorkspaceAlias())
			fmt.Printf("https://aps-workspaces.%s.amazonaws.com/workspaces/%s/\n", o.Region, workspaceID)
			return nil
		case types.ScraperStatusCodeCreationFailed:
			fmt.Println()
			return fmt.Errorf("the collector %q failed to be created: %s. Delete it with: eksdemo delete amp-scraper -c %s",
				id, awssdk.ToString(scraper.StatusReason), o.ClusterName)
		}
	}

	fmt.Println()
	return fmt.Errorf("the collector %q is not active after %s: see it with `eksdemo get amp-scraper -c %s`", id, createTimeout, o.ClusterName)
}

func configSource(o *Options) string {
	if o.scrapeConfig != nil {
		return "given"
	}
	return "default"
}

func (m *Manager) enablePrivateEndpoint(cluster string) error {
	fmt.Printf("Turning on the private endpoint of the API server of cluster %q (about 10 min)", cluster)
	updateID, err := m.eksClient.EnablePrivateEndpoint(cluster)
	if err != nil {
		fmt.Println()
		return fmt.Errorf("the update of the endpoint failed: %w", aws.FormatErrorAsMessageOnly(err))
	}

	for deadline := time.Now().Add(endpointTimeout); time.Now().Before(deadline); time.Sleep(15 * time.Second) {
		fmt.Print(".")
		update, err := m.eksClient.DescribeClusterUpdate(cluster, updateID)
		if err != nil {
			continue
		}
		switch update.Status {
		case ekstypes.UpdateStatusSuccessful:
			fmt.Println("done")
			return nil
		case ekstypes.UpdateStatusFailed, ekstypes.UpdateStatusCancelled:
			fmt.Println()
			return fmt.Errorf("the update of the endpoint of cluster %q ended as %s", cluster, update.Status)
		}
	}

	fmt.Println()
	return fmt.Errorf("the update of the endpoint of cluster %q is not over after %s", cluster, endpointTimeout)
}

// workspace returns the ARN and the id of the workspace with the alias, which it creates when there is none.
func (m *Manager) workspace(alias string) (arn, id string, err error) {
	getter := amp_workspace.NewGetter(m.ampClient)

	found, err := getter.GetAmpByAlias(alias)
	if err == nil {
		fmt.Printf("Using the AMP workspace %q (alias %q)\n", awssdk.ToString(found.Workspace.WorkspaceId), alias)
		return awssdk.ToString(found.Workspace.Arn), awssdk.ToString(found.Workspace.WorkspaceId), nil
	}
	var notFound resource.NotFoundError
	if !errors.As(err, &notFound) {
		return "", "", err
	}

	fmt.Printf("Creating the AMP workspace with alias %q...", alias)
	created, err := m.ampClient.CreateWorkspace(alias)
	if err != nil {
		fmt.Println()
		return "", "", fmt.Errorf("creating the workspace failed: %w", aws.FormatErrorAsMessageOnly(err))
	}
	fmt.Println("done")

	return awssdk.ToString(created.Arn), awssdk.ToString(created.WorkspaceId), nil
}

// Delete deletes the collectors of the cluster and waits until they are gone: while one exists it has
// network interfaces in the subnets of the cluster.
func (m *Manager) Delete(options resource.Options) error {
	o, ok := options.(*Options)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to amp_scraper.Options")
	}

	if err := DeleteScrapersOfCluster(m.ampClient, o.Cluster, o.ClusterName); err != nil {
		return err
	}

	if !o.DeleteWorkspace {
		fmt.Printf("The workspace stays, with the metrics it has. To delete it: eksdemo delete amp-workspace %s\n", o.WorkspaceAlias())
		return nil
	}

	found, err := amp_workspace.NewGetter(m.ampClient).GetAmpByAlias(o.WorkspaceAlias())
	if err != nil {
		var notFound resource.NotFoundError
		if errors.As(err, &notFound) {
			fmt.Printf("No AMP workspace has the alias %q\n", o.WorkspaceAlias())
			return nil
		}
		return err
	}
	if err := m.ampClient.DeleteWorkspace(awssdk.ToString(found.Workspace.WorkspaceId)); err != nil {
		return aws.FormatError(err)
	}
	fmt.Printf("AMP workspace %q (alias %q) deleting...\n", awssdk.ToString(found.Workspace.WorkspaceId), o.WorkspaceAlias())

	return nil
}

// DeleteScrapersOfCluster deletes every collector whose source is the cluster, and waits until they are gone.
// `eksdemo delete cluster` calls it too: a collector left behind keeps network interfaces in the subnets of
// the cluster, and the VPC cannot be deleted.
func DeleteScrapersOfCluster(client *aws.AMPClient, cluster *ekstypes.Cluster, clusterName string) error {
	getter := NewGetter(client)

	scrapers, err := getter.ScrapersOfCluster(awssdk.ToString(cluster.Arn))
	if err != nil {
		return aws.FormatError(err)
	}
	if len(scrapers) == 0 {
		return nil
	}

	for _, scraper := range scrapers {
		fmt.Printf("Deleting the collector %q of cluster %q\n", awssdk.ToString(scraper.ScraperId), clusterName)
		if err := client.DeleteScraper(awssdk.ToString(scraper.ScraperId)); err != nil {
			return fmt.Errorf("deleting the collector failed: %w", aws.FormatErrorAsMessageOnly(err))
		}
	}

	fmt.Print("Waiting for the collector to be gone (a few minutes)")
	for deadline := time.Now().Add(deleteTimeout); time.Now().Before(deadline); time.Sleep(15 * time.Second) {
		fmt.Print(".")
		all, err := client.ListScrapers()
		if err != nil {
			continue
		}
		left := 0
		for _, scraper := range all {
			if sourceCluster(scraper) == awssdk.ToString(cluster.Arn) {
				left++
			}
		}
		if left == 0 {
			fmt.Println("done")
			return nil
		}
	}

	fmt.Println()
	return fmt.Errorf("a collector of cluster %q is still there after %s", clusterName, deleteTimeout)
}
