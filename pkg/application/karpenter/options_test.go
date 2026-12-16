package karpenter

import (
	"strings"
	"testing"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
)

func clusterWithMode(mode ekstypes.AuthenticationMode) *ekstypes.Cluster {
	return &ekstypes.Cluster{AccessConfig: &ekstypes.AccessConfigResponse{AuthenticationMode: mode}}
}

// The node role joins through an access entry. A cluster that only reads the aws-auth ConfigMap would take the
// install and then refuse every node that Karpenter launches, so the install stops before it creates anything.
func TestAccessEntriesSupported(t *testing.T) {
	for _, mode := range []ekstypes.AuthenticationMode{ekstypes.AuthenticationModeApi, ekstypes.AuthenticationModeApiAndConfigMap} {
		if err := accessEntriesSupported(clusterWithMode(mode), "demo"); err != nil {
			t.Errorf("mode %s: unexpected error: %v", mode, err)
		}
	}

	err := accessEntriesSupported(clusterWithMode(ekstypes.AuthenticationModeConfigMap), "demo")
	if err == nil || !strings.Contains(err.Error(), "update-cluster-config --name demo") {
		t.Errorf("mode CONFIG_MAP: error = %v, want one with the command that changes the mode", err)
	}

	// No cluster information, as in a dry run without a cluster: nothing to refuse.
	if err := accessEntriesSupported(nil, "demo"); err != nil {
		t.Errorf("nil cluster: unexpected error: %v", err)
	}
	if err := accessEntriesSupported(&ekstypes.Cluster{}, "demo"); err != nil {
		t.Errorf("cluster without access config: unexpected error: %v", err)
	}
}

// The access entry is part of the stack of the node role, so that it is deleted with it.
func TestNodeRoleTemplateHasTheAccessEntry(t *testing.T) {
	for _, want := range []string{`Type: "AWS::EKS::AccessEntry"`, "Type: EC2_LINUX", "PrincipalArn: !GetAtt KarpenterNodeRole.Arn"} {
		if !strings.Contains(cloudFormationTemplate, want) {
			t.Errorf("the node role template has no %q", want)
		}
	}
}
