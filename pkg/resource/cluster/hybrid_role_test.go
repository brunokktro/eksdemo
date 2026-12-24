package cluster

import (
	"encoding/json"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
)

func TestHybridRoleName(t *testing.T) {
	output := func(key, value string) cfntypes.Output {
		return cfntypes.Output{OutputKey: awssdk.String(key), OutputValue: awssdk.String(value)}
	}

	hybrid := []cfntypes.Stack{{Outputs: []cfntypes.Output{
		output("VPC", "vpc-0123456789abcdef0"),
		output("RemoteNodesRoleARN", "arn:aws:iam::123456789012:role/eksctl-demo-cluster-HybridNodesSSMRole-AbCdEf123456"),
	}}}
	if got, want := hybridRoleName(hybrid), "eksctl-demo-cluster-HybridNodesSSMRole-AbCdEf123456"; got != want {
		t.Errorf("hybridRoleName = %q, want %q", got, want)
	}

	plain := []cfntypes.Stack{{Outputs: []cfntypes.Output{output("VPC", "vpc-0123456789abcdef0")}}}
	if got := hybridRoleName(plain); got != "" {
		t.Errorf("a cluster with no hybrid nodes gave the role %q", got)
	}

	if got := hybridRoleName(nil); got != "" {
		t.Errorf("no stack gave the role %q", got)
	}
}

func TestHybridAccessPolicyIsOneActionOnOneCluster(t *testing.T) {
	arn := "arn:aws:eks:us-east-2:123456789012:cluster/demo"

	var doc struct {
		Statement []struct{ Effect, Action, Resource string }
	}
	if err := json.Unmarshal([]byte(hybridAccessPolicy(arn)), &doc); err != nil {
		t.Fatalf("the policy is not JSON: %v", err)
	}

	if len(doc.Statement) != 1 {
		t.Fatalf("got %d statements, want 1", len(doc.Statement))
	}
	s := doc.Statement[0]
	if s.Effect != "Allow" || s.Action != "eks:ListAccessEntries" || s.Resource != arn {
		t.Errorf("got %+v, want Allow eks:ListAccessEntries on %s", s, arn)
	}
}
