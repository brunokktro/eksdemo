package nodegroup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/spf13/cobra"
	"sigs.k8s.io/yaml"
)

// /aws/service/eks/optimized-ami/<eks-version>/amazon-linux-2/recommended/image_id
const eksOptmizedAmiPath = "/aws/service/eks/optimized-ami/%s/amazon-linux-2/recommended/image_id"

// /aws/service/eks/optimized-ami/<eks-version>/amazon-linux-2-arm64/recommended/image_id
const eksOptmizedArmAmiPath = "/aws/service/eks/optimized-ami/%s/amazon-linux-2-arm64/recommended/image_id"

// /aws/service/eks/optimized-ami/<eks-version>/amazon-linux-2-gpu/recommended/image_id
const eksOptmizedGpuAmiPath = "/aws/service/eks/optimized-ami/%s/amazon-linux-2-gpu/recommended/image_id"

// /aws/service/eks/optimized-ami/<eks-version>/amazon-linux-2023/x86_64/standard/recommended/image_id
const eksOptimized2023AmiPath = "/aws/service/eks/optimized-ami/%s/amazon-linux-2023/x86_64/standard/recommended/image_id"

// /aws/service/eks/optimized-ami/<eks-version>/amazon-linux-2023/x86_64/nvidia/recommended/image_id
const eksOptimized2023GpuAmiPath = "/aws/service/eks/optimized-ami/%s/amazon-linux-2023/x86_64/nvidia/recommended/image_id"

// /aws/service/eks/optimized-ami/<eks-version>/amazon-linux-2023/arm64/standard/recommended/image_id
const eksOptimized2023ArmAmiPath = "/aws/service/eks/optimized-ami/%s/amazon-linux-2023/arm64/standard/recommended/image_id"

// supportedOperatingSystems are the eksctl amiFamily values this fork exposes.
// AmazonLinux2 is kept for clusters on Kubernetes 1.32 or older: AWS stopped
// publishing the EKS optimized AL2 AMI after 1.32 (no SSM parameter exists for 1.33+).
var supportedOperatingSystems = []string{
	"AmazonLinux2023", "Bottlerocket", "Ubuntu2404", "Ubuntu2204", "AmazonLinux2",
	"WindowsServer2022FullContainer", "WindowsServer2022CoreContainer",
	"WindowsServer2025FullContainer", "WindowsServer2025CoreContainer",
}

// WindowsTaint keeps Linux Pods off Windows nodes. A Pod for Windows needs a toleration for it.
var WindowsTaint = Taint{Key: "os", Value: "windows", Effect: "NoSchedule"}

// keepLinuxPodsOffWindows taints a Windows node group and leaves its nodes out of the load balancers of Services,
// unless --no-taints is set. Without the taint, a Linux Pod that does not select its operating system can be
// scheduled on a Windows node, where it never starts. Without the label, a Classic Load Balancer registers the
// Windows nodes, and the requests that go through them time out.
func (o *NodegroupOptions) keepLinuxPodsOffWindows() {
	if !o.IsWindows() || o.NoTaints {
		return
	}
	o.Taints = append(o.Taints, WindowsTaint)
	o.NoExternalLoadBalancers = true
}

// IsWindows reports whether the node group runs a Windows Server AMI family.
func (o *NodegroupOptions) IsWindows() bool {
	return strings.HasPrefix(o.OperatingSystem, "Windows")
}

type NodegroupOptions struct {
	*resource.CommonOptions

	AMI                   string
	CapacityReservationID string
	IsCapacityBlockforML  bool
	EnableEFA             bool
	InstanceType          string
	IsClusterPrivate      bool
	DesiredCapacity       int
	MinSize               int
	MaxSize               int
	NodegroupName         string
	// The nodes can run virtual machines: the node group gets a launch template with the CPU option, in a
	// CloudFormation stack of its own. The id and the version are those of that launch template.
	NestedVirtualization  bool
	LaunchTemplateID      string
	LaunchTemplateVersion string
	NoTaints              bool
	// The nodes are left out of the load balancers that Kubernetes creates for Services. Set for Windows nodes.
	NoExternalLoadBalancers bool
	OperatingSystem         string
	Spot                    bool
	SpotvCPUs               int
	SpotMemory              int
	Taints                  []Taint
	VolumeIOPS              int
	VolumeSize              int
	VolumeType              string

	UpdateDesired int
	UpdateMin     int
	UpdateMax     int
}

type Taint struct {
	Key    string
	Value  string
	Effect string
}

func NewOptions() (options *NodegroupOptions, createFlags, updateFlags cmd.Flags) {
	options = &NodegroupOptions{
		CommonOptions:   &resource.CommonOptions{},
		InstanceType:    "t3.large",
		DesiredCapacity: 1,
		MinSize:         0,
		MaxSize:         10,
		OperatingSystem: "AmazonLinux2023",
		SpotvCPUs:       2,
		SpotMemory:      4,
		VolumeSize:      80,
		VolumeType:      "gp3",
	}

	createFlags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "instance",
				Description: "instance type",
				Shorthand:   "i",
				Validate: func(cmd *cobra.Command, args []string) error {
					options.InstanceType = strings.ToLower(options.InstanceType)
					return nil
				},
			},
			Option: &options.InstanceType,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "max",
				Description: "max nodes",
			},
			Option: &options.MaxSize,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "min",
				Description: "min nodes",
				Validate: func(cmd *cobra.Command, args []string) error {
					if options.MinSize >= options.MaxSize {
						return fmt.Errorf("min nodes must be less than max nodes")
					}
					return nil
				},
			},
			Option: &options.MinSize,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "capacity-reservation-id",
				Description: "capacity reservation ID for ODCR or ML Capacity Blocks",
			},
			Option: &options.CapacityReservationID,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "volume-size",
				Description: "volume size in GiB",
			},
			Option: &options.VolumeSize,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "volume-type",
				Description: "volume type (one of gp2/gp3/io1/io2/sc1/st1 etc)",
			},
			Option: &options.VolumeType,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "volume-iops",
				Description: "IOPS for io1/io2 volumes",
				Validate: func(_ *cobra.Command, _ []string) error {
					if options.VolumeType == "io1" || options.VolumeType == "io2" {
						if options.VolumeIOPS < 100 || options.VolumeIOPS > 64000 {
							return fmt.Errorf("IOPS must be between 100 and 64000")
						}
					}
					return nil
				},
			},
			Option: &options.VolumeIOPS,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "nodes",
				Description: "desired number of nodes",
				Shorthand:   "N",
				Validate: func(cmd *cobra.Command, args []string) error {
					if options.DesiredCapacity > options.MaxSize {
						options.MaxSize = options.DesiredCapacity
					}
					if options.DesiredCapacity < options.MinSize {
						options.MinSize = options.DesiredCapacity
					}
					return nil
				},
			},
			Option: &options.DesiredCapacity,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "no-taints",
				Description: "don't taint nodes with GPUs, Neuron cores or Windows",
			},
			Option: &options.NoTaints,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "os",
				Description: "Operating System",
				Validate: func(cmd *cobra.Command, args []string) error {
					for _, osName := range supportedOperatingSystems {
						if strings.EqualFold(options.OperatingSystem, osName) {
							options.OperatingSystem = osName
							return nil
						}
					}
					return nil
				},
			},
			Option:  &options.OperatingSystem,
			Choices: supportedOperatingSystems,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "enable-efa",
				Description: "Enable Elastic Fabric Adapter",
			},
			Option: &options.EnableEFA,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "nested-virtualization",
				Description: "nodes that can run virtual machines, as KubeVirt needs (use an instance type as c8i.xlarge)",
			},
			Option: &options.NestedVirtualization,
		},
	}

	updateFlags = cmd.Flags{
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "max",
				Description: "max nodes",
			},
			Option: &options.UpdateMax,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "min",
				Description: "min nodes",
			},
			Option: &options.UpdateMin,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "nodes",
				Description: "desired number of nodes",
				Shorthand:   "N",
			},
			Option: &options.UpdateDesired,
		},
	}

	return
}

// PreCreate checks the node group and looks up what eksctl needs. The launch template of a node group with
// nested virtualization is created last, after every check: nothing is created for a command that is refused.
func (o *NodegroupOptions) PreCreate() error {
	if err := checkAutoMode(o.Cluster, o.ClusterName, aws.NewEKSClient().ListAddons); err != nil {
		return err
	}
	if err := o.checkAndLookUp(); err != nil {
		return err
	}

	if o.NestedVirtualization {
		return o.createLaunchTemplate()
	}

	return nil
}

func (o *NodegroupOptions) checkAndLookUp() error {
	instanceTypes, err := aws.NewEC2Client().DescribeInstanceTypes(
		[]types.Filter{aws.NewEC2InstanceTypeFilter(o.InstanceType)},
	)
	if err != nil {
		return fmt.Errorf("failed to describe instance types: %w", err)
	}

	if len(instanceTypes) != 1 {
		return fmt.Errorf("%q is not a valid instance type in region %q", o.InstanceType, o.Region)
	}

	var isGraviton, isNeuron, isNvidia bool
	instType := strings.Split(o.InstanceType, ".")[0]

	switch {
	case strings.HasPrefix(instType, "g"),
		strings.HasPrefix(instType, "p"):

		isNvidia = true

	case strings.HasPrefix(instType, "inf"),
		strings.HasPrefix(instType, "trn"):

		isNeuron = true

	case strings.HasSuffix(instType, "g"),
		strings.HasSuffix(instType, "gd"),
		strings.HasSuffix(instType, "gn"),
		strings.HasSuffix(instType, "gen"):

		isGraviton = true
	}

	if o.NestedVirtualization {
		if err := o.checkNestedVirtualization(instanceTypes[0]); err != nil {
			return err
		}
	}

	if o.IsWindows() && (isGraviton || isNeuron) {
		return fmt.Errorf("%s needs an x86_64 instance type; %q is not supported", o.OperatingSystem, o.InstanceType)
	}

	if o.IsWindows() {
		if err := o.enableWindowsIPAM(); err != nil {
			return err
		}
	}

	o.keepLinuxPodsOffWindows()

	if isNeuron && !o.NoTaints {
		o.Taints = append(o.Taints, Taint{Key: "aws.amazon.com/neuron", Effect: "NoSchedule"})
	}

	if isNvidia && !o.NoTaints {
		o.Taints = append(o.Taints, Taint{Key: "nvidia.com/gpu", Effect: "NoSchedule"})
	}

	if o.OperatingSystem == "AmazonLinux2" && kubernetesMinorAtLeast(o.KubernetesVersion, 33) {
		return fmt.Errorf("AmazonLinux2 has no EKS optimized AMI for Kubernetes %s; use --os AmazonLinux2023", o.KubernetesVersion)
	}

	// AMI Lookup is currently only for Amazon Linux 2 / Amazon Linux 2023 EKS Optimized AMI
	// and clusters that aren't fully private
	if !strings.HasPrefix(o.OperatingSystem, "AmazonLinux") || o.IsClusterPrivate {
		return nil
	}

	ssmClient := aws.NewSSMClient()

	switch {
	case instType == "g5g":
		return fmt.Errorf("%q instance type is not supported with the EKS optimized Amazon Linux AMI", "G5g")

	case isNeuron, isNvidia:
		path := eksOptmizedGpuAmiPath
		if o.OperatingSystem == "AmazonLinux2023" {
			path = eksOptimized2023GpuAmiPath
		}
		param, err := ssmClient.GetParameter(fmt.Sprintf(path, o.KubernetesVersion))
		if err != nil {
			return fmt.Errorf("failed to lookup EKS optimized accelerated AMI for instance type %s: %w", o.InstanceType, err)
		}

		o.AMI = awssdk.ToString(param.Value)

	case isGraviton:
		path := eksOptmizedArmAmiPath
		if o.OperatingSystem == "AmazonLinux2023" {
			path = eksOptimized2023ArmAmiPath
		}
		param, err := ssmClient.GetParameter(fmt.Sprintf(path, o.KubernetesVersion))
		if err != nil {
			return fmt.Errorf("failed to lookup EKS optimized ARM AMI for instance type %s: %w", o.InstanceType, err)
		}

		o.AMI = awssdk.ToString(param.Value)

	default:
		path := eksOptmizedAmiPath
		if o.OperatingSystem == "AmazonLinux2023" {
			path = eksOptimized2023AmiPath
		}
		param, err := ssmClient.GetParameter(fmt.Sprintf(path, o.KubernetesVersion))
		if err != nil {
			return fmt.Errorf("failed to lookup EKS optimized AMI for instance type %s: %w", o.InstanceType, err)
		}

		o.AMI = awssdk.ToString(param.Value)
	}

	if len(o.CapacityReservationID) > 0 {
		reservationsResponse, err := aws.NewEC2Client().DescribeCapacityReservations(context.TODO(), &ec2.DescribeCapacityReservationsInput{
			CapacityReservationIds: []string{o.CapacityReservationID},
		})
		if err != nil {
			return fmt.Errorf("failed to lookup capacity reservation id %s: %w", o.CapacityReservationID, err)
		}
		if len(reservationsResponse.CapacityReservations) == 0 {
			return fmt.Errorf("could not find capacity reservation id %s", o.CapacityReservationID)
		}
		if reservationsResponse.CapacityReservations[0].ReservationType == types.CapacityReservationTypeCapacityBlock {
			o.IsCapacityBlockforML = true
		}
	}

	return nil
}

func (o *NodegroupOptions) SetName(name string) {
	o.NodegroupName = name
}

// kubernetesMinorAtLeast reports whether a "1.NN" version string has a minor of at least wantMinor.
func kubernetesMinorAtLeast(version string, wantMinor int) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	return err == nil && minor >= wantMinor
}

// enableWindowsIPAM turns on Windows IP address management in the vpc-cni EKS add-on.
// eksctl patches the amazon-vpc-cni ConfigMap when it creates a Windows node group, but a managed
// add-on owns that ConfigMap and keeps "enable-windows-ipam" at "false". Without it, Windows pods
// stay in ContainerCreating with FailedCreatePodSandBox because no IP address can be assigned.
func (o *NodegroupOptions) enableWindowsIPAM() error {
	const addonName = "vpc-cni"

	eksClient := aws.NewEKSClient()

	addon, err := eksClient.DescribeAddon(o.ClusterName, addonName)
	if err != nil {
		var notFound *ekstypes.ResourceNotFoundException
		if errors.As(err, &notFound) {
			// Self-managed VPC CNI: the ConfigMap patch made by eksctl is enough.
			return nil
		}
		return fmt.Errorf("failed to describe the %s add-on: %w", addonName, err)
	}

	values, enabled, err := windowsIPAMConfig(awssdk.ToString(addon.ConfigurationValues))
	if err != nil {
		return fmt.Errorf("failed to parse the %s add-on configuration: %w", addonName, err)
	}
	if enabled {
		return nil
	}

	if o.DryRun {
		fmt.Printf("Dry run: would set enableWindowsIpam=\"true\" in the %s add-on configuration\n", addonName)
		return nil
	}

	fmt.Printf("Enabling Windows IP address management in the %s add-on...\n", addonName)
	updateID, err := eksClient.UpdateAddonConfiguration(o.ClusterName, addonName, values)
	if err != nil {
		return fmt.Errorf("failed to enable Windows IPAM in the %s add-on: %w", addonName, err)
	}

	// Follow this update, not the add-on status: the add-on still reports ACTIVE for a
	// moment after the update is accepted, which would end the wait before the change is applied.
	for i := 0; i < 60; i++ {
		time.Sleep(5 * time.Second)

		update, err := eksClient.DescribeAddonUpdate(o.ClusterName, addonName, updateID)
		if err != nil {
			return fmt.Errorf("failed to describe update %s of the %s add-on: %w", updateID, addonName, err)
		}

		switch update.Status {
		case ekstypes.UpdateStatusSuccessful:
			return o.verifyWindowsIPAM(eksClient, addonName)
		case ekstypes.UpdateStatusFailed, ekstypes.UpdateStatusCancelled:
			return fmt.Errorf("update %s of the %s add-on ended as %s%s", updateID, addonName, update.Status, updateErrors(update.Errors))
		}
	}

	return fmt.Errorf("timed out waiting for update %s of the %s add-on", updateID, addonName)
}

// verifyWindowsIPAM reads the add-on back and confirms the setting is there.
func (o *NodegroupOptions) verifyWindowsIPAM(eksClient *aws.EKSClient, addonName string) error {
	addon, err := eksClient.DescribeAddon(o.ClusterName, addonName)
	if err != nil {
		return fmt.Errorf("failed to describe the %s add-on: %w", addonName, err)
	}

	_, enabled, err := windowsIPAMConfig(awssdk.ToString(addon.ConfigurationValues))
	if err != nil {
		return fmt.Errorf("failed to parse the %s add-on configuration: %w", addonName, err)
	}
	if !enabled {
		return fmt.Errorf("the %s add-on update succeeded but enableWindowsIpam is still not \"true\"", addonName)
	}

	return nil
}

// windowsIPAMConfig returns the add-on configuration values, as JSON, with Windows IPAM enabled
// and every other value kept. It also reports whether Windows IPAM was already enabled.
// The current values can be JSON or YAML, or empty.
func windowsIPAMConfig(current string) (values string, enabled bool, err error) {
	config := map[string]interface{}{}
	if strings.TrimSpace(current) != "" {
		if err := yaml.Unmarshal([]byte(current), &config); err != nil {
			return "", false, err
		}
	}

	// The add-on schema declares a string, but accept a boolean written by hand.
	if v := config["enableWindowsIpam"]; v == "true" || v == true {
		return current, true, nil
	}

	config["enableWindowsIpam"] = "true"
	out, err := json.Marshal(config)
	if err != nil {
		return "", false, err
	}

	return string(out), false, nil
}

func updateErrors(details []ekstypes.ErrorDetail) string {
	if len(details) == 0 {
		return ""
	}

	messages := make([]string, 0, len(details))
	for _, d := range details {
		messages = append(messages, fmt.Sprintf("%s: %s", d.ErrorCode, awssdk.ToString(d.ErrorMessage)))
	}

	return ": " + strings.Join(messages, "; ")
}
