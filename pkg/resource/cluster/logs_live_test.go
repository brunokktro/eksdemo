//go:build live

package cluster

import (
	"os"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/brunokktro/eksdemo/pkg/aws"
)

// Run against a real account, with the name of a cluster that is already deleted and whose applications left log
// groups behind:
//
//	EKSDEMO_DELETED_CLUSTER=<name> go test -tags live -run TestLiveDeleteApplicationLogGroups -v ./pkg/resource/cluster/
//
// It creates one log group of a cluster whose name starts the same way, as the control that must survive.
func TestLiveDeleteApplicationLogGroups(t *testing.T) {
	cluster := os.Getenv("EKSDEMO_DELETED_CLUSTER")
	if cluster == "" {
		t.Skip("EKSDEMO_DELETED_CLUSTER is not set")
	}
	logs := aws.NewCloudwatchlogsClient()
	list := func(prefix string) ([]string, error) {
		groups, err := logs.DescribeLogGroups(prefix)
		names := []string{}
		for _, g := range groups {
			names = append(names, awssdk.ToString(g.LogGroupName))
		}
		return names, err
	}

	control := "/aws/fluentbit/" + cluster + "2/control"
	if _, err := logs.CreateLogGroup(control); err != nil {
		t.Fatalf("creating the control log group: %v", err)
	}
	defer logs.DeleteLogGroup(control)

	before, _ := list("/aws/fluentbit/" + cluster)
	t.Logf("before: %v", before)
	if len(before) < 2 {
		t.Fatalf("this test needs log groups left by the cluster %q next to the control, found %v", cluster, before)
	}

	deleted, err := deleteLogGroups(applicationLogGroupPrefixes(cluster), list, logs.DeleteLogGroup)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("deleted: %v", deleted)

	after, _ := list("/aws/fluentbit/" + cluster)
	t.Logf("after: %v", after)
	if len(deleted) != len(before)-1 || len(after) != 1 || after[0] != control {
		t.Errorf("after the delete the account has %v, want only the control %q", after, control)
	}
}
