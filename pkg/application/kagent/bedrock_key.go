package kagent

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// The SHA-256 of an empty body, which is what the presigned request has.
const emptyPayloadHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

const maxKeyLifetime = 12 * time.Hour

// bedrockAPIKey makes a short-term Amazon Bedrock API key from the credentials of the caller: a presigned
// CallWithBearerToken request, base64 encoded, the same construction as the aws-bedrock-token-generator libraries.
// The key has the permissions of the caller and stops working after the lifetime, or when the credentials that
// signed it expire, whichever comes first. Nothing is created in IAM, so there is nothing to delete afterwards.
//
// Docs: https://docs.aws.amazon.com/bedrock/latest/userguide/api-keys.html
func bedrockAPIKey(ctx context.Context, cfg aws.Config, region string, lifetime time.Duration, now time.Time) (string, error) {
	if lifetime <= 0 || lifetime > maxKeyLifetime {
		return "", fmt.Errorf("the lifetime of a short-term Bedrock API key is from 1 second to %s, got %s", maxKeyLifetime, lifetime)
	}

	creds, err := cfg.Credentials.Retrieve(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get AWS credentials for the Bedrock API key: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://bedrock.amazonaws.com/", nil)
	if err != nil {
		return "", err
	}
	query := req.URL.Query()
	query.Set("Action", "CallWithBearerToken")
	query.Set("X-Amz-Expires", strconv.Itoa(int(lifetime.Seconds())))
	req.URL.RawQuery = query.Encode()

	signed, _, err := v4.NewSigner().PresignHTTP(ctx, creds, req, emptyPayloadHash, "bedrock", region, now)
	if err != nil {
		return "", fmt.Errorf("failed to sign the Bedrock API key: %w", err)
	}

	token := strings.TrimPrefix(signed, "https://") + "&Version=1"

	return "bedrock-api-key-" + base64.StdEncoding.EncodeToString([]byte(token)), nil
}
