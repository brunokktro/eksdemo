package vscode

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/cloudformation_stack"
	"github.com/brunokktro/eksdemo/pkg/resource/ssm/session"
	"github.com/spf13/cobra"
)

const (
	// The instance reports to a CloudFormation wait condition when its bootstrap ends. The template allows 30 minutes.
	createTimeout = 35 * time.Minute
	// Port the IDE listens on, bound to the loopback interface of the instance.
	remotePort = 8080
	// Folder the IDE opens, the same one its terminal starts in.
	ideFolder = "/home/ec2-user/demo"
	// Time allowed for a stopped instance to start and register with Systems Manager.
	startTimeout = 5 * time.Minute

	secretReferencePrefix = "/aws/reference/secretsmanager/"
	stackNamePrefix       = "eksdemo-vscode-"
)

type Manager struct {
	DryRun bool

	cloudformationClient *aws.CloudformationClient
	cloudformationGetter *cloudformation_stack.Getter
	ec2Client            *aws.EC2Client
	ssmClient            *aws.SSMClient
}

func (m *Manager) Init() {
	if m.cloudformationClient == nil {
		m.cloudformationClient = aws.NewCloudformationClient()
	}
	if m.ec2Client == nil {
		m.ec2Client = aws.NewEC2Client()
	}
	if m.ssmClient == nil {
		m.ssmClient = aws.NewSSMClient()
	}
	m.cloudformationGetter = cloudformation_stack.NewGetter(m.cloudformationClient)
}

func (m *Manager) Create(o resource.Options) error {
	options, ok := o.(*Options)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to vscode.Options")
	}

	name := options.Common().Name
	stackName := StackName(name)

	stack, err := m.getStack(stackName)
	if err != nil {
		return err
	}
	if stack != nil {
		if stack.StackStatus == cfntypes.StackStatusCreateComplete {
			fmt.Printf("VS Code IDE %q already exists, connect with: eksdemo connect vscode %s\n", name, name)
			return nil
		}
		return fmt.Errorf("CloudFormation stack %q exists with status %s, delete it first with: eksdemo delete vscode %s",
			stackName, stack.StackStatus, name)
	}

	subnet, err := m.findSubnet(options)
	if err != nil {
		return err
	}

	params := map[string]string{
		"AdditionalPolicyArn": options.PolicyARN,
		"ClusterName":         options.ClusterName,
		"EksdemoRef":          options.EksdemoRef,
		"IdleTimeoutMinutes":  strconv.Itoa(int(options.IdleTimeout.Minutes())),
		"InstanceType":        options.InstanceType,
		"SubnetId":            awssdk.ToString(subnet.SubnetId),
		"VolumeSize":          strconv.Itoa(options.VolumeSize),
		"VpcId":               awssdk.ToString(subnet.VpcId),
	}

	if m.DryRun {
		return m.dryRun(stackName, params)
	}

	fmt.Printf("Creating VS Code IDE %q in subnet %s (%s)\n", name, params["SubnetId"], awssdk.ToString(subnet.AvailabilityZone))
	fmt.Printf("The instance installs its tools on first boot, this takes about 13 minutes...")

	err = m.cloudformationClient.CreateStackWithTimeout(stackName, Template, params,
		[]cfntypes.Capability{cfntypes.CapabilityCapabilityIam}, createTimeout)
	if err != nil {
		fmt.Println()
		if events, evErr := m.cloudformationClient.DescribeStackEvents(stackName); evErr == nil {
			if reason := failureReason(events); reason != "" {
				return fmt.Errorf("failed to create VS Code IDE %q: %s\nclean up with: eksdemo delete vscode %s", name, reason, name)
			}
		}
		return aws.FormatError(err)
	}
	fmt.Println("done")
	fmt.Printf("Connect with: eksdemo connect vscode %s\n", name)

	return nil
}

func (m *Manager) Delete(o resource.Options) error {
	name := o.Common().Name
	stackName := StackName(name)

	stack, err := m.getStack(stackName)
	if err != nil {
		return err
	}
	if stack == nil {
		fmt.Printf("VS Code IDE %q does not exist\n", name)
		return nil
	}

	fmt.Printf("Deleting VS Code IDE %q (CloudFormation stack %q)\n", name, stackName)

	return m.cloudformationClient.DeleteStack(stackName)
}

func (m *Manager) SetDryRun() {
	m.DryRun = true
}

func (m *Manager) Update(_ resource.Options, _ *cobra.Command) error {
	return fmt.Errorf("feature not supported")
}

// Connect opens a port forwarding session to the IDE and blocks until the session ends.
// A stopped instance, for example after the idle timeout, is started first.
func (m *Manager) Connect(name string, localPort int) error {
	stackName := StackName(name)

	stack, err := m.getStack(stackName)
	if err != nil {
		return err
	}
	if stack == nil {
		return fmt.Errorf("VS Code IDE %q not found, create it with: eksdemo create vscode %s", name, name)
	}
	if stack.StackStatus != cfntypes.StackStatusCreateComplete {
		return fmt.Errorf("VS Code IDE %q is not ready, CloudFormation stack %q has status %s", name, stackName, stack.StackStatus)
	}

	instanceID := stackOutput(stack, "InstanceId")
	secretARN := stackOutput(stack, "PasswordSecretArn")
	if instanceID == "" || secretARN == "" {
		return fmt.Errorf("CloudFormation stack %q is missing the InstanceId or PasswordSecretArn output", stackName)
	}

	if err := m.ensureRunning(instanceID); err != nil {
		return err
	}

	secret, err := secretName(secretARN)
	if err != nil {
		return err
	}
	password, err := m.ssmClient.GetParameterWithDecryption(secretReferencePrefix + secret)
	if err != nil {
		return fmt.Errorf("failed to read the IDE password: %w", aws.FormatErrorAsMessageOnly(err))
	}

	fmt.Printf("VS Code IDE %q, open this URL (it signs you in, the password is the tkn value):\n", name)
	fmt.Printf("  %s\n", ideURL(localPort, awssdk.ToString(password.Value)))
	fmt.Println("Press Ctrl+C to close the tunnel.")

	return (&session.Manager{}).Create(&session.SessionOptions{
		CommonOptions:    resource.CommonOptions{Name: instanceID},
		DocumentName:     "AWS-StartPortForwardingSession",
		PortForward:      remotePort,
		PortForwardLocal: localPort,
	})
}

func (m *Manager) dryRun(stackName string, params map[string]string) error {
	fmt.Println("\nVS Code IDE Resource Manager Dry Run:")
	fmt.Printf("CloudFormation API Call %q with stack name %q and parameters:\n", "CreateStack", stackName)

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%s: %q\n", k, params[k])
	}
	fmt.Println("The template is pkg/resource/vscode/vscode-server.yaml")

	return nil
}

// ensureRunning starts a stopped instance and waits until Systems Manager can reach it.
func (m *Manager) ensureRunning(instanceID string) error {
	deadline := time.Now().Add(startTimeout)
	started := false

	for {
		state, err := m.instanceState(instanceID)
		if err != nil {
			return err
		}

		switch state {
		case ec2types.InstanceStateNameRunning:
			online, err := m.ssmOnline(instanceID)
			if err != nil {
				return err
			}
			if online {
				if started {
					fmt.Println("done")
				}
				return nil
			}
		case ec2types.InstanceStateNameStopped:
			if started {
				break
			}
			fmt.Printf("Instance %s is stopped, starting it...", instanceID)
			if err := m.ec2Client.StartInstances(instanceID); err != nil {
				fmt.Println()
				return aws.FormatError(err)
			}
			started = true
		case ec2types.InstanceStateNamePending, ec2types.InstanceStateNameStopping:
			// Wait for the transition to end.
		default:
			return fmt.Errorf("instance %s is %s", instanceID, state)
		}

		if time.Now().After(deadline) {
			if started {
				fmt.Println()
			}
			return fmt.Errorf("instance %s is %s but Systems Manager cannot reach it after %s", instanceID, state, startTimeout)
		}
		time.Sleep(5 * time.Second)
	}
}

// findSubnet returns the subnet given by the user or picks a public one: from the cluster VPC
// when a cluster is given, otherwise from the default VPC.
func (m *Manager) findSubnet(options *Options) (ec2types.Subnet, error) {
	var filter ec2types.Filter
	var where string

	switch {
	case options.SubnetID != "":
		filter, where = aws.NewEC2SubnetFilter(options.SubnetID), fmt.Sprintf("subnet %q", options.SubnetID)
	case options.Cluster != nil && options.Cluster.ResourcesVpcConfig != nil:
		vpcID := awssdk.ToString(options.Cluster.ResourcesVpcConfig.VpcId)
		filter, where = aws.NewEC2VpcFilter(vpcID), fmt.Sprintf("VPC %q of cluster %q", vpcID, options.ClusterName)
	default:
		filter = ec2types.Filter{Name: awssdk.String("default-for-az"), Values: []string{"true"}}
		where = fmt.Sprintf("the default VPC of region %q", aws.Region())
	}

	subnets, err := m.ec2Client.DescribeSubnets([]ec2types.Filter{filter})
	if err != nil {
		return ec2types.Subnet{}, aws.FormatError(err)
	}

	if options.SubnetID != "" {
		if len(subnets) == 0 {
			return ec2types.Subnet{}, &resource.NotFoundByIDError{Type: "subnet", ID: options.SubnetID}
		}
		return subnets[0], nil
	}

	subnet, ok := pickPublicSubnet(subnets)
	if !ok {
		return ec2types.Subnet{}, fmt.Errorf("no public subnet found in %s, use the %q flag with a subnet that has outbound internet access",
			where, "subnet-id")
	}

	return subnet, nil
}

// getStack returns nil when the stack does not exist.
func (m *Manager) getStack(stackName string) (*cfntypes.Stack, error) {
	stacks, err := m.cloudformationGetter.GetStacks(stackName)
	if err != nil {
		if _, ok := err.(resource.NotFoundError); ok {
			return nil, nil
		}
		return nil, err
	}
	if len(stacks) == 0 {
		return nil, nil
	}

	return &stacks[0], nil
}

func (m *Manager) instanceState(instanceID string) (ec2types.InstanceStateName, error) {
	reservations, err := m.ec2Client.DescribeInstances([]ec2types.Filter{aws.NewEC2InstanceIdFilter(instanceID)})
	if err != nil {
		return "", aws.FormatError(err)
	}

	for _, r := range reservations {
		for _, i := range r.Instances {
			if i.State != nil {
				return i.State.Name, nil
			}
		}
	}

	return "", &resource.NotFoundByIDError{Type: "ec2-instance", ID: instanceID}
}

func (m *Manager) ssmOnline(instanceID string) (bool, error) {
	nodes, err := m.ssmClient.DescribeInstanceInformation(instanceID)
	if err != nil {
		return false, aws.FormatError(err)
	}

	return len(nodes) > 0 && nodes[0].PingStatus == ssmtypes.PingStatusOnline, nil
}

// ideURL returns the local URL of the IDE with the password as the tkn query parameter.
// The IDE answers a matching tkn with the session cookie, so there is no login page.
func ideURL(localPort int, password string) string {
	query := url.Values{}
	query.Set("folder", ideFolder)
	query.Set("tkn", password)

	return fmt.Sprintf("http://localhost:%d/?%s", localPort, query.Encode())
}

// StackName returns the CloudFormation stack name of the IDE with the given name.
func StackName(name string) string {
	return stackNamePrefix + name
}

// failureReason returns the first failure of a stack creation. Events come newest first, and the
// failures after the first one are only the cancellation of the remaining resources.
func failureReason(events []cfntypes.StackEvent) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].ResourceStatus == cfntypes.ResourceStatusCreateFailed {
			return fmt.Sprintf("%s: %s", awssdk.ToString(events[i].LogicalResourceId), awssdk.ToString(events[i].ResourceStatusReason))
		}
	}

	return ""
}

// pickPublicSubnet returns the first public subnet in Availability Zone order, so the choice is stable.
func pickPublicSubnet(subnets []ec2types.Subnet) (ec2types.Subnet, bool) {
	public := make([]ec2types.Subnet, 0, len(subnets))
	for _, s := range subnets {
		if awssdk.ToBool(s.MapPublicIpOnLaunch) {
			public = append(public, s)
		}
	}
	if len(public) == 0 {
		return ec2types.Subnet{}, false
	}

	sort.Slice(public, func(i, j int) bool {
		azI, azJ := awssdk.ToString(public[i].AvailabilityZone), awssdk.ToString(public[j].AvailabilityZone)
		if azI != azJ {
			return azI < azJ
		}
		return awssdk.ToString(public[i].SubnetId) < awssdk.ToString(public[j].SubnetId)
	})

	return public[0], true
}

// secretName extracts the secret name from its ARN. Parameter Store references a secret by name,
// and the ARN is the name followed by a hyphen and 6 random characters.
func secretName(arn string) (string, error) {
	const marker = ":secret:"

	i := strings.LastIndex(arn, marker)
	if i < 0 {
		return "", fmt.Errorf("%q is not a Secrets Manager secret ARN", arn)
	}

	id := arn[i+len(marker):]
	if len(id) < 8 || id[len(id)-7] != '-' {
		return "", fmt.Errorf("%q is not a Secrets Manager secret ARN", arn)
	}

	return id[:len(id)-7], nil
}

func stackOutput(stack *cfntypes.Stack, key string) string {
	for _, o := range stack.Outputs {
		if awssdk.ToString(o.OutputKey) == key {
			return awssdk.ToString(o.OutputValue)
		}
	}

	return ""
}
