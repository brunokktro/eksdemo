package secretsstore

import (
	"strings"
	"testing"
)

// The AWS provider reads the token of the Pod from the driver. A driver installed without these audiences
// leaves the Pods of `example-ascp` in ContainerCreating (measured on Kubernetes 1.37 with provider 3.2.0).
func TestValuesAskTheDriverForThePodTokens(t *testing.T) {
	i := strings.Index(valuesTemplate, "tokenRequests:")
	if i < 0 {
		t.Fatal("the values of the driver have no tokenRequests")
	}

	for _, audience := range []string{"sts.amazonaws.com", "pods.eks.amazonaws.com"} {
		if !strings.Contains(valuesTemplate[i:], "- audience: "+audience) {
			t.Errorf("tokenRequests has no audience %q", audience)
		}
	}
}
