package vscode

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

func TestSecretName(t *testing.T) {
	tests := []struct {
		arn     string
		want    string
		wantErr bool
	}{
		{arn: "arn:aws:secretsmanager:us-east-1:111122223333:secret:Password-AbCdEfGh1234-XyZ123", want: "Password-AbCdEfGh1234"},
		{arn: "arn:aws-cn:secretsmanager:cn-north-1:111122223333:secret:a-b-c-AbCdEf", want: "a-b-c"},
		{arn: "arn:aws:secretsmanager:us-east-1:111122223333:secret:x-AbCdEf", want: "x"},
		{arn: "arn:aws:secretsmanager:us-east-1:111122223333:secret:NoSuffix", wantErr: true},
		{arn: "arn:aws:secretsmanager:us-east-1:111122223333:secret:-AbCdEf", wantErr: true},
		{arn: "arn:aws:ssm:us-east-1:111122223333:parameter/name-AbCdEf", wantErr: true},
		{arn: "", wantErr: true},
	}

	for _, tt := range tests {
		got, err := secretName(tt.arn)
		if (err != nil) != tt.wantErr {
			t.Errorf("secretName(%q) error = %v, wantErr %v", tt.arn, err, tt.wantErr)
		}
		if got != tt.want {
			t.Errorf("secretName(%q) = %q, want %q", tt.arn, got, tt.want)
		}
	}
}

func subnet(id, az string, public bool) ec2types.Subnet {
	return ec2types.Subnet{
		SubnetId:            awssdk.String(id),
		AvailabilityZone:    awssdk.String(az),
		MapPublicIpOnLaunch: awssdk.Bool(public),
	}
}

func TestPickPublicSubnet(t *testing.T) {
	tests := []struct {
		name    string
		subnets []ec2types.Subnet
		want    string
	}{
		{name: "no subnets"},
		{name: "only private", subnets: []ec2types.Subnet{subnet("subnet-1", "us-east-1a", false)}},
		{
			name: "private subnets are skipped",
			subnets: []ec2types.Subnet{
				subnet("subnet-1", "us-east-1a", false),
				subnet("subnet-2", "us-east-1b", true),
			},
			want: "subnet-2",
		},
		{
			name: "first Availability Zone wins whatever the input order",
			subnets: []ec2types.Subnet{
				subnet("subnet-9", "us-east-1c", true),
				subnet("subnet-5", "us-east-1a", true),
				subnet("subnet-7", "us-east-1b", true),
			},
			want: "subnet-5",
		},
		{
			name: "subnet ID breaks a tie in the same Availability Zone",
			subnets: []ec2types.Subnet{
				subnet("subnet-b", "us-east-1a", true),
				subnet("subnet-a", "us-east-1a", true),
			},
			want: "subnet-a",
		},
		{name: "nil public flag is private", subnets: []ec2types.Subnet{{SubnetId: awssdk.String("subnet-1")}}},
	}

	for _, tt := range tests {
		got, ok := pickPublicSubnet(tt.subnets)
		if ok != (tt.want != "") {
			t.Errorf("%s: ok = %v, want %v", tt.name, ok, tt.want != "")
		}
		if id := awssdk.ToString(got.SubnetId); id != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, id, tt.want)
		}
	}
}

func event(id string, status cfntypes.ResourceStatus, reason string) cfntypes.StackEvent {
	return cfntypes.StackEvent{
		LogicalResourceId:    awssdk.String(id),
		ResourceStatus:       status,
		ResourceStatusReason: awssdk.String(reason),
	}
}

func TestFailureReason(t *testing.T) {
	// CloudFormation returns events newest first.
	events := []cfntypes.StackEvent{
		event("eksdemo-vscode-demo", cfntypes.ResourceStatusRollbackInProgress, "The following resource(s) failed to create: [Instance]"),
		event("Role", cfntypes.ResourceStatusCreateFailed, "Resource creation cancelled"),
		event("Instance", cfntypes.ResourceStatusCreateFailed, "bootstrap failed at line 42: curl"),
		event("Instance", cfntypes.ResourceStatusCreateInProgress, ""),
	}

	if got, want := failureReason(events), "Instance: bootstrap failed at line 42: curl"; got != want {
		t.Errorf("failureReason() = %q, want %q", got, want)
	}

	if got := failureReason(events[3:]); got != "" {
		t.Errorf("failureReason() without failures = %q, want empty", got)
	}
}

func TestValidate(t *testing.T) {
	cluster := func(mode ekstypes.AuthenticationMode) *ekstypes.Cluster {
		return &ekstypes.Cluster{AccessConfig: &ekstypes.AccessConfigResponse{AuthenticationMode: mode}}
	}

	tests := []struct {
		name    string
		args    []string
		cluster *ekstypes.Cluster
		wantErr string
	}{
		{name: "valid name, no cluster", args: []string{"demo-1"}},
		{name: "no argument (delete and connect validate elsewhere)"},
		{name: "name starting with a digit", args: []string{"1demo"}, wantErr: "not a valid name"},
		{name: "name with underscore", args: []string{"my_ide"}, wantErr: "not a valid name"},
		{name: "name too long", args: []string{strings.Repeat("a", 64)}, wantErr: "not a valid name"},
		{name: "cluster with API", args: []string{"demo"}, cluster: cluster(ekstypes.AuthenticationModeApi)},
		{name: "cluster with API and ConfigMap", args: []string{"demo"}, cluster: cluster(ekstypes.AuthenticationModeApiAndConfigMap)},
		{name: "cluster with ConfigMap only", args: []string{"demo"}, cluster: cluster(ekstypes.AuthenticationModeConfigMap), wantErr: "CONFIG_MAP"},
		{name: "cluster without access config", args: []string{"demo"}, cluster: &ekstypes.Cluster{}},
	}

	for _, tt := range tests {
		o, _ := newOptions()
		o.Cluster = tt.cluster

		err := o.Validate(tt.args)
		switch {
		case tt.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error: %v", tt.name, err)
		case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
			t.Errorf("%s: error = %v, want it to contain %q", tt.name, err, tt.wantErr)
		}
	}
}

func TestIdeURL(t *testing.T) {
	tests := []struct {
		port     int
		password string
		want     string
	}{
		{port: 8080, password: "AbC123", want: "http://localhost:8080/?folder=%2Fhome%2Fec2-user%2Fdemo&tkn=AbC123"},
		{port: 18081, password: "x", want: "http://localhost:18081/?folder=%2Fhome%2Fec2-user%2Fdemo&tkn=x"},
		// A password with reserved characters must not break the query string.
		{port: 8080, password: "a&b=c d", want: "http://localhost:8080/?folder=%2Fhome%2Fec2-user%2Fdemo&tkn=a%26b%3Dc+d"},
	}

	for _, tt := range tests {
		if got := ideURL(tt.port, tt.password); got != tt.want {
			t.Errorf("ideURL(%d, %q) = %q, want %q", tt.port, tt.password, got, tt.want)
		}
	}
}

func TestStackName(t *testing.T) {
	if got, want := StackName("demo"), "eksdemo-vscode-demo"; got != want {
		t.Errorf("StackName() = %q, want %q", got, want)
	}
}

// The template is embedded as is and deployed without rendering, so it must keep the
// parameters and outputs the manager relies on.
func TestTemplateContract(t *testing.T) {
	for _, s := range []string{
		"\n  AdditionalPolicyArn:", "\n  ClusterName:", "\n  EksdemoRef:", "\n  IdleTimeoutMinutes:",
		"\n  InstanceType:", "\n  SubnetId:", "\n  VolumeSize:", "\n  VpcId:",
		"\n  InstanceId:", "\n  PasswordSecretArn:",
	} {
		if !strings.Contains(Template, s) {
			t.Errorf("template is missing %q", strings.TrimSpace(s))
		}
	}
}
