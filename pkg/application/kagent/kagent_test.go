package kagent

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// Measured: with Helm 4.2.3 on the PATH the installer of kagent 1.1.0 failed, with Helm 3.22.2 it worked.
func TestHelmSupported(t *testing.T) {
	for version, wantErr := range map[string]bool{
		"v3.22.2+g408a021\n": false,
		"v3.17.0":            false,
		"v4.2.3+g43e8b7f":    true,
		"v2.17.0":            true,
		"not a version":      true,
	} {
		if err := helmSupported(version); (err != nil) != wantErr {
			t.Errorf("%q: error %v, want error %v", strings.TrimSpace(version), err, wantErr)
		}
	}
}

func TestChartValues(t *testing.T) {
	values := chartValues(&Options{BedrockModel: "us.anthropic.claude-haiku-4-5-20251001-v1:0"}, "us-east-2")
	for _, want := range []string{
		"default: bedrock",
		"provider: Bedrock",
		"model: us.anthropic.claude-haiku-4-5-20251001-v1:0",
		"apiKeySecretRef: kagent-bedrock",
		"region: us-east-2",
	} {
		if !strings.Contains(values, want) {
			t.Errorf("the values do not have %q:\n%s", want, values)
		}
	}
	// The key goes in a Secret, never in the values file that is written to disk
	if strings.Contains(values, "apiKey:") || strings.Contains(values, "bedrock-api-key-") {
		t.Errorf("the values carry the key:\n%s", values)
	}
}

func TestHours(t *testing.T) {
	if got := hours(1); got != "1 hour" {
		t.Errorf("hours(1) = %q", got)
	}
	if got := hours(12); got != "12 hours" {
		t.Errorf("hours(12) = %q", got)
	}
}

func TestCheckNodes(t *testing.T) {
	if err := checkNodes(false, "demo"); err != nil {
		t.Errorf("a cluster with node groups was refused: %v", err)
	}

	err := checkNodes(true, "demo")
	if err == nil || !strings.Contains(err.Error(), `"demo" runs EKS Auto Mode`) || !strings.Contains(err.Error(), "node groups") {
		t.Errorf("EKS Auto Mode: got %v, want a refusal that names the cluster and says where kagent runs", err)
	}
}

func TestCheckStorageClass(t *testing.T) {
	class := func(name, isDefault string) *storagev1.StorageClass {
		return &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{defaultClassAnnotation: isDefault}}}
	}

	if err := checkStorageClass(fake.NewSimpleClientset(class("gp2", "false"), class("gp3", "true")), "demo"); err != nil {
		t.Errorf("a cluster with a default StorageClass was refused: %v", err)
	}

	err := checkStorageClass(fake.NewSimpleClientset(class("gp2", "false")), "demo")
	if err == nil || !strings.Contains(err.Error(), "eksdemo install storage-ebs-csi -c demo") {
		t.Errorf("no default StorageClass: got %v, want the command that installs one", err)
	}
}

func TestApplyKeySecret(t *testing.T) {
	client := fake.NewSimpleClientset()
	ctx := context.Background()

	if err := applyKeySecret(client, "kagent", "first"); err != nil {
		t.Fatal(err)
	}
	// A second install renews the key and does not fail on the namespace or the Secret that exist
	if err := applyKeySecret(client, "kagent", "second"); err != nil {
		t.Fatal(err)
	}

	secret, err := client.CoreV1().Secrets("kagent").Get(ctx, keySecret, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if secret.StringData[keySecretName] != "second" {
		t.Errorf("the Secret has %q under %s, want the second key", secret.StringData[keySecretName], keySecretName)
	}
	var _ *corev1.Secret = secret
}
