package nodegroup

import (
	"fmt"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/cloudformation_stack"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// nestedVirtualizationFeature is how EC2 names, in DescribeInstanceTypes, an instance type that can run a
// hypervisor of its own.
const nestedVirtualizationFeature = "nested-virtualization"

// listNestedInstanceTypes is the command that lists the instance types that take --nested-virtualization.
const listNestedInstanceTypes = "aws ec2 describe-instance-types " +
	"--filters Name=processor-info.supported-features,Values=nested-virtualization " +
	"--query 'InstanceTypes[].InstanceType' --output text"

// launchTemplateStack is the CloudFormation stack that holds the launch template of a node group with nested
// virtualization. A managed node group has no setting for it: the CPU option exists in a launch template only.
// The stack is the owner of the launch template, so `delete nodegroup` and `delete cluster` remove it.
const launchTemplateStack = `AWSTemplateFormatVersion: "2010-09-09"
Description: Launch template of the node group {{ .NodegroupName }} of the EKS cluster {{ .ClusterName }}, with nested virtualization
Resources:
  LaunchTemplate:
    Type: AWS::EC2::LaunchTemplate
    Properties:
      LaunchTemplateName: {{ .LaunchTemplateStackName }}
      LaunchTemplateData:
        InstanceType: {{ .InstanceType }}
        CpuOptions:
          NestedVirtualization: enabled
        BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs:
            VolumeSize: {{ .VolumeSize }}
            VolumeType: {{ .VolumeType }}
{{- if gt .VolumeIOPS 0 }}
            Iops: {{ .VolumeIOPS }}
{{- end }}
            Encrypted: true
        MetadataOptions:
          HttpTokens: required
          HttpPutResponseHopLimit: 2
Outputs:
  LaunchTemplateId:
    Value: !Ref LaunchTemplate
  LaunchTemplateVersion:
    Value: !GetAtt LaunchTemplate.LatestVersionNumber
`

// LaunchTemplateStackName is the name of the stack and of the launch template in it: eksdemo-<cluster>-nodegroup-<name>.
func (o *NodegroupOptions) LaunchTemplateStackName() string {
	return fmt.Sprintf("eksdemo-%s-nodegroup-%s", o.ClusterName, o.NodegroupName)
}

// supportsNestedVirtualization reports whether EC2 lists nested virtualization for the instance type.
func supportsNestedVirtualization(info types.InstanceTypeInfo) bool {
	if info.ProcessorInfo == nil {
		return false
	}
	for _, feature := range info.ProcessorInfo.SupportedFeatures {
		if string(feature) == nestedVirtualizationFeature {
			return true
		}
	}
	return false
}

// checkNestedVirtualization refuses, before anything is created, what a node group with nested virtualization
// cannot be. Each refusal says what to use.
func (o *NodegroupOptions) checkNestedVirtualization(info types.InstanceTypeInfo) error {
	const flag = "--nested-virtualization"

	switch {
	case !supportsNestedVirtualization(info):
		return fmt.Errorf("%s: the instance type %q cannot run virtual machines of its own. "+
			"Use one that can, as c8i.xlarge or m8i.xlarge (--instance c8i.xlarge). The whole list:\n  %s",
			flag, o.InstanceType, listNestedInstanceTypes)
	case o.OperatingSystem != "AmazonLinux2023":
		return fmt.Errorf("%s is for --os AmazonLinux2023, not %s", flag, o.OperatingSystem)
	case o.Spot:
		return fmt.Errorf("%s is not for a Spot node group, which picks its instance types by size", flag)
	case o.CapacityReservationID != "":
		return fmt.Errorf("%s cannot be used with --capacity-reservation-id", flag)
	case o.EnableEFA:
		return fmt.Errorf("%s cannot be used with --enable-efa", flag)
	}

	return nil
}

// createLaunchTemplate creates the stack with the launch template and keeps its id and version for eksctl.
// A stack that exists is used as it is, so the command can be run again after a failure of eksctl.
func (o *NodegroupOptions) createLaunchTemplate() error {
	stackName := o.LaunchTemplateStackName()

	body, err := (&template.TextTemplate{Template: launchTemplateStack}).Render(o)
	if err != nil {
		return err
	}

	if o.DryRun {
		fmt.Printf("\nDry run: would create the CloudFormation stack %q with the launch template:\n%s\n", stackName, body)
		o.LaunchTemplateID, o.LaunchTemplateVersion = "lt-dryrun", "1"
		return nil
	}

	client := aws.NewCloudformationClient()

	stacks, err := cloudformation_stack.NewGetter(client).GetStacks(stackName)
	if err != nil {
		if _, ok := err.(resource.NotFoundError); !ok {
			return err
		}
	}

	if len(stacks) == 0 {
		fmt.Printf("Creating CloudFormation stack %q with the launch template for nested virtualization...", stackName)
		if err := client.CreateStack(stackName, body, nil, nil); err != nil {
			fmt.Println()
			return fmt.Errorf("failed to create the stack %q: %w", stackName, err)
		}
		fmt.Println("done")

		if stacks, err = client.DescribeStacks(stackName); err != nil {
			return err
		}
	}

	o.LaunchTemplateID, o.LaunchTemplateVersion = launchTemplateOutputs(stacks)
	if o.LaunchTemplateID == "" || o.LaunchTemplateVersion == "" {
		return fmt.Errorf("the stack %q has no launch template to use: delete it with "+
			"`eksdemo delete cloudformation-stack %s` and run the command again", stackName, stackName)
	}

	return nil
}

// launchTemplateOutputs reads the id and the version of the launch template from the outputs of its stack.
func launchTemplateOutputs(stacks []cfntypes.Stack) (id, version string) {
	if len(stacks) == 0 {
		return "", ""
	}
	for _, out := range stacks[0].Outputs {
		switch awssdk.ToString(out.OutputKey) {
		case "LaunchTemplateId":
			id = awssdk.ToString(out.OutputValue)
		case "LaunchTemplateVersion":
			version = awssdk.ToString(out.OutputValue)
		}
	}
	return id, version
}

// PostDelete removes the stack with the launch template, when the node group had one. EKS keeps a copy of the
// launch template for the node group, so the node group does not need this one to finish its deletion.
func (o *NodegroupOptions) PostDelete() error {
	stackName := o.LaunchTemplateStackName()
	client := aws.NewCloudformationClient()

	stacks, err := cloudformation_stack.NewGetter(client).GetStacks(stackName)
	if err != nil {
		if _, ok := err.(resource.NotFoundError); ok {
			return nil
		}
		return fmt.Errorf("failed to look for the stack %q of the launch template: %w", stackName, err)
	}
	if len(stacks) == 0 || !isLaunchTemplateStack(stacks[0]) {
		return nil
	}

	fmt.Printf("Deleting CloudFormation stack %q with the launch template of the node group\n", stackName)
	if err := client.DeleteStack(stackName); err != nil {
		return fmt.Errorf("failed to delete the stack %q: %w\nremove it with: eksdemo delete cloudformation-stack %s",
			stackName, err, stackName)
	}

	return nil
}

// isLaunchTemplateStack reports whether a stack is one that this file created: only such a stack is deleted
// with the node group.
func isLaunchTemplateStack(stack cfntypes.Stack) bool {
	return strings.HasPrefix(awssdk.ToString(stack.Description), "Launch template of the node group ")
}
