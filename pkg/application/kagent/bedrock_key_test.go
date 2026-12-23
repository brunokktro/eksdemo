package kagent

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

func testConfig() aws.Config {
	// Made-up credentials: the test only needs something to sign with
	return aws.Config{Credentials: credentials.NewStaticCredentialsProvider("EXAMPLEKEYID", "example-secret", "session-token")}
}

func TestBedrockAPIKeyShape(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	key, err := bedrockAPIKey(context.Background(), testConfig(), "us-east-2", time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}

	encoded, found := strings.CutPrefix(key, "bedrock-api-key-")
	if !found {
		t.Fatalf("the key has no bedrock-api-key- prefix: %s", key[:30])
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	url := string(raw)

	for _, want := range []string{
		"bedrock.amazonaws.com/?",
		"Action=CallWithBearerToken",
		"X-Amz-Expires=3600",
		"X-Amz-Credential=EXAMPLEKEYID%2F20261223%2Fus-east-2%2Fbedrock%2Faws4_request",
		"X-Amz-Security-Token=session-token",
		"X-Amz-SignedHeaders=host",
		"X-Amz-Signature=",
	} {
		if !strings.Contains(url, want) {
			t.Errorf("the key does not have %q: %s", want, url)
		}
	}
	if strings.HasPrefix(url, "https://") || !strings.HasSuffix(url, "&Version=1") {
		t.Errorf("the key must have no scheme and end with &Version=1: %s", url)
	}

	// The same input gives the same key: it is a signature, not a random value
	again, _ := bedrockAPIKey(context.Background(), testConfig(), "us-east-2", time.Hour, now)
	if again != key {
		t.Error("two keys of the same input differ")
	}
}

func TestBedrockAPIKeyLifetime(t *testing.T) {
	for _, lifetime := range []time.Duration{0, -time.Second, 13 * time.Hour} {
		if _, err := bedrockAPIKey(context.Background(), testConfig(), "us-east-2", lifetime, time.Now()); err == nil {
			t.Errorf("a lifetime of %s was accepted", lifetime)
		}
	}
}
