package iam_policy

import (
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
)

// Each policy document has to hold only its own text. A buffer shared by all documents made the second one start
// with the first one ("}{" in the middle of the output of "get iam-policy -o yaml").
func TestPrettyPrintKeepsDocumentsApart(t *testing.T) {
	doc := func(action string) string { return `{"Statement":[{"Action":["` + action + `"]}]}` }

	p := NewRolePolicyPrinter(&RolePolicies{
		InlinePolicies: []InlinePolicy{{Name: "a", PolicyDocument: doc("s3:Get")}, {Name: "b", PolicyDocument: doc("s3:Put")}},
		ManagedPolicies: []ManagedPolicy{
			{PolicyVersion: &types.PolicyVersion{Document: aws.String(doc("aps:RemoteWrite"))}},
			{PolicyVersion: &types.PolicyVersion{Document: aws.String(doc("aps:QueryMetrics"))}},
		},
	})
	if err := p.prettyPrintPolicyDocuments(); err != nil {
		t.Fatal(err)
	}

	docs := []string{
		p.InlinePolicies[0].PolicyDocument, p.InlinePolicies[1].PolicyDocument,
		aws.ToString(p.ManagedPolicies[0].PolicyVersion.Document), aws.ToString(p.ManagedPolicies[1].PolicyVersion.Document),
	}
	for i, d := range docs {
		if n := strings.Count(d, `"Statement"`); n != 1 {
			t.Errorf("document %d has %d statements blocks, want 1:\n%s", i, n, d)
		}
	}
	if strings.Contains(docs[3], "RemoteWrite") || strings.Contains(docs[1], "s3:Get") {
		t.Error("the second document of a kind carries the text of the first")
	}
}
