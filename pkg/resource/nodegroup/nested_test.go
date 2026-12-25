package nodegroup

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

func instanceWith(features ...string) types.InstanceTypeInfo {
	info := types.InstanceTypeInfo{ProcessorInfo: &types.ProcessorInfo{}}
	for _, f := range features {
		info.ProcessorInfo.SupportedFeatures = append(info.ProcessorInfo.SupportedFeatures,
			types.SupportedAdditionalProcessorFeature(f))
	}
	return info
}

func nestedOptions() *NodegroupOptions {
	o, _, _ := NewOptions()
	o.ClusterName = "demo"
	o.NodegroupName = "kvm"
	o.Region = "us-east-2"
	o.Partition = "aws"
	o.InstanceType = "c8i.xlarge"
	o.NestedVirtualization = true
	return o
}

func TestSupportsNestedVirtualization(t *testing.T) {
	// What EC2 answered for c8i.xlarge and m5.xlarge on 2026-12-25.
	if !supportsNestedVirtualization(instanceWith("nested-virtualization", "metal-compatibility")) {
		t.Error("an instance type that lists nested-virtualization must be accepted")
	}
	if supportsNestedVirtualization(instanceWith()) {
		t.Error("an instance type with no feature must be refused")
	}
	if supportsNestedVirtualization(instanceWith("amd-sev-snp")) {
		t.Error("another feature is not nested virtualization")
	}
	if supportsNestedVirtualization(types.InstanceTypeInfo{}) {
		t.Error("an instance type with no processor information must be refused")
	}
}

func TestCheckNestedVirtualization(t *testing.T) {
	nested := instanceWith("nested-virtualization")

	tests := []struct {
		name    string
		info    types.InstanceTypeInfo
		change  func(*NodegroupOptions)
		wantErr string
	}{
		{name: "an instance type that can, on Amazon Linux 2023", info: nested},
		{name: "an instance type that cannot", info: instanceWith(),
			change:  func(o *NodegroupOptions) { o.InstanceType = "m5.xlarge" },
			wantErr: `"m5.xlarge" cannot run virtual machines`},
		{name: "another operating system", info: nested,
			change:  func(o *NodegroupOptions) { o.OperatingSystem = "Bottlerocket" },
			wantErr: "is for --os AmazonLinux2023, not Bottlerocket"},
		{name: "Spot", info: nested,
			change: func(o *NodegroupOptions) { o.Spot = true }, wantErr: "not for a Spot node group"},
		{name: "a capacity reservation", info: nested,
			change:  func(o *NodegroupOptions) { o.CapacityReservationID = "cr-0123456789abcdef0" },
			wantErr: "--capacity-reservation-id"},
		{name: "EFA", info: nested,
			change: func(o *NodegroupOptions) { o.EnableEFA = true }, wantErr: "--enable-efa"},
	}

	for _, tt := range tests {
		o := nestedOptions()
		if tt.change != nil {
			tt.change(o)
		}
		err := o.checkNestedVirtualization(tt.info)
		switch {
		case tt.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error: %v", tt.name, err)
		case tt.wantErr != "" && err == nil:
			t.Errorf("%s: no error, want one with %q", tt.name, tt.wantErr)
		case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
			t.Errorf("%s: error %q does not say %q", tt.name, err, tt.wantErr)
		}
	}

	// The refusal of an instance type says how to find one that works.
	o := nestedOptions()
	o.InstanceType = "t3.large"
	if err := o.checkNestedVirtualization(instanceWith()); err == nil || !strings.Contains(err.Error(), listNestedInstanceTypes) {
		t.Errorf("the refusal must give the command that lists the instance types, got: %v", err)
	}
}

// The stack must be valid YAML with the CPU option, the size of the volume and the two outputs the node group reads.
func TestLaunchTemplateStack(t *testing.T) {
	o := nestedOptions()
	o.VolumeSize = 120

	body, err := (&template.TextTemplate{Template: launchTemplateStack}).Render(o)
	if err != nil {
		t.Fatal(err)
	}

	// CloudFormation short forms (!Ref) are YAML tags: the parser drops them and keeps the value.
	var stack struct {
		Resources struct {
			LaunchTemplate struct {
				Type       string
				Properties struct {
					LaunchTemplateName string
					LaunchTemplateData struct {
						InstanceType        string
						CpuOptions          struct{ NestedVirtualization string }
						BlockDeviceMappings []struct {
							DeviceName string
							Ebs        struct {
								VolumeSize int
								VolumeType string
								Iops       int
								Encrypted  bool
							}
						}
						MetadataOptions struct{ HttpTokens string }
					}
				}
			}
		}
		Outputs map[string]interface{}
	}
	if err := yaml.Unmarshal([]byte(body), &stack); err != nil {
		t.Fatalf("the stack is not valid YAML: %v\n%s", err, body)
	}

	lt := stack.Resources.LaunchTemplate
	data := lt.Properties.LaunchTemplateData
	if lt.Type != "AWS::EC2::LaunchTemplate" {
		t.Errorf("type %q", lt.Type)
	}
	if lt.Properties.LaunchTemplateName != "eksdemo-demo-nodegroup-kvm" {
		t.Errorf("name %q", lt.Properties.LaunchTemplateName)
	}
	if data.CpuOptions.NestedVirtualization != "enabled" {
		t.Errorf("nested virtualization %q, want enabled", data.CpuOptions.NestedVirtualization)
	}
	if data.InstanceType != "c8i.xlarge" {
		t.Errorf("instance type %q", data.InstanceType)
	}
	if len(data.BlockDeviceMappings) != 1 {
		t.Fatalf("%d volumes, want 1", len(data.BlockDeviceMappings))
	}
	ebs := data.BlockDeviceMappings[0].Ebs
	if ebs.VolumeSize != 120 || ebs.VolumeType != "gp3" || !ebs.Encrypted || ebs.Iops != 0 {
		t.Errorf("volume %+v, want 120 GiB of gp3, encrypted, no IOPS", ebs)
	}
	if data.MetadataOptions.HttpTokens != "required" {
		t.Errorf("IMDS tokens %q, want required", data.MetadataOptions.HttpTokens)
	}
	for _, key := range []string{"LaunchTemplateId", "LaunchTemplateVersion"} {
		if _, ok := stack.Outputs[key]; !ok {
			t.Errorf("no output %s", key)
		}
	}

	o.VolumeType, o.VolumeIOPS = "io2", 4000
	body, _ = (&template.TextTemplate{Template: launchTemplateStack}).Render(o)
	if !strings.Contains(body, "Iops: 4000") {
		t.Errorf("IOPS not in the stack:\n%s", body)
	}
}

// With a launch template, eksctl refuses the settings that belong to it. Without one, nothing changes.
func TestEksctlTemplateWithLaunchTemplate(t *testing.T) {
	render := func(o *NodegroupOptions) map[string]interface{} {
		t.Helper()
		out, err := (&template.TextTemplate{Template: eksctl.EksctlHeader + EksctlTemplate}).Render(o)
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			ManagedNodeGroups []map[string]interface{} `json:"managedNodeGroups"`
		}
		if err := yaml.Unmarshal([]byte(out), &config); err != nil {
			t.Fatalf("not valid YAML: %v\n%s", err, out)
		}
		if len(config.ManagedNodeGroups) != 1 {
			t.Fatalf("%d node groups", len(config.ManagedNodeGroups))
		}
		return config.ManagedNodeGroups[0]
	}

	o := nestedOptions()
	o.AMI = "ami-0123456789abcdef0" // looked up for every Amazon Linux node group
	o.LaunchTemplateID, o.LaunchTemplateVersion = "lt-0123456789abcdef0", "1"
	ng := render(o)

	lt, ok := ng["launchTemplate"].(map[string]interface{})
	if !ok || lt["id"] != "lt-0123456789abcdef0" || lt["version"] != "1" {
		t.Errorf("launchTemplate %v, want the id and the version as a string", ng["launchTemplate"])
	}
	for _, key := range []string{"ami", "instanceType", "volumeSize", "volumeType", "volumeEncrypted", "volumeIOPS", "overrideBootstrapCommand"} {
		if _, has := ng[key]; has {
			t.Errorf("%s is set next to a launch template: eksctl refuses it", key)
		}
	}
	for _, key := range []string{"amiFamily", "desiredCapacity", "minSize", "maxSize", "iam", "privateNetworking"} {
		if _, has := ng[key]; !has {
			t.Errorf("%s is missing", key)
		}
	}

	plain := nestedOptions()
	plain.NestedVirtualization = false
	plain.AMI = "ami-0123456789abcdef0"
	ng = render(plain)
	if _, has := ng["launchTemplate"]; has {
		t.Error("a node group with no nested virtualization got a launch template")
	}
	for _, key := range []string{"ami", "instanceType", "volumeSize", "volumeType", "volumeEncrypted"} {
		if _, has := ng[key]; !has {
			t.Errorf("%s is missing from a node group with no launch template", key)
		}
	}
}

func TestLaunchTemplateOutputs(t *testing.T) {
	stack := cfntypes.Stack{Outputs: []cfntypes.Output{
		{OutputKey: awssdk.String("LaunchTemplateVersion"), OutputValue: awssdk.String("1")},
		{OutputKey: awssdk.String("LaunchTemplateId"), OutputValue: awssdk.String("lt-0123456789abcdef0")},
		{OutputKey: awssdk.String("Other"), OutputValue: awssdk.String("x")},
	}}

	if id, version := launchTemplateOutputs([]cfntypes.Stack{stack}); id != "lt-0123456789abcdef0" || version != "1" {
		t.Errorf("got %q %q", id, version)
	}
	if id, version := launchTemplateOutputs(nil); id != "" || version != "" {
		t.Errorf("no stack must give nothing, got %q %q", id, version)
	}
	if id, _ := launchTemplateOutputs([]cfntypes.Stack{{}}); id != "" {
		t.Errorf("a stack with no output must give nothing, got %q", id)
	}
}

// Only a stack that this package created is deleted with the node group: another stack can have the same name.
func TestIsLaunchTemplateStack(t *testing.T) {
	o := nestedOptions()
	body, err := (&template.TextTemplate{Template: launchTemplateStack}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var rendered struct{ Description string }
	if err := yaml.Unmarshal([]byte(body), &rendered); err != nil {
		t.Fatal(err)
	}

	if !isLaunchTemplateStack(cfntypes.Stack{Description: awssdk.String(rendered.Description)}) {
		t.Errorf("the stack of the template is not recognized by its description %q", rendered.Description)
	}
	if isLaunchTemplateStack(cfntypes.Stack{Description: awssdk.String("EKS Managed Nodes (SSH access: false)")}) {
		t.Error("a stack of eksctl must not be taken for one of ours")
	}
	if isLaunchTemplateStack(cfntypes.Stack{}) {
		t.Error("a stack with no description must not be taken for one of ours")
	}
	if name := o.LaunchTemplateStackName(); name != "eksdemo-demo-nodegroup-kvm" {
		t.Errorf("stack name %q", name)
	}
}
