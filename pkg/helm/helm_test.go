package helm

import (
	"errors"
	"testing"
)

func TestIsECRPublicAuthError(t *testing.T) {
	const ecr = "oci://public.ecr.aws/karpenter/karpenter"
	// Seen on 2026-12-13 with `eksdemo install karpenter` and an old Docker login for public.ecr.aws.
	expired := errors.New(`failed to perform "FetchReference" on source: GET "https://public.ecr.aws/v2/karpenter/karpenter/manifests/1.15.4": ` +
		`response status code 403: denied: Your authorization token has expired. Reauthenticate and try again.`)

	tests := []struct {
		name string
		repo string
		err  error
		want bool
	}{
		{"expired login, message of the current registry client", ecr, expired, true},
		{"expired login, message of the older registry client", ecr, errors.New("unexpected status code 403 Forbidden"), true},
		{"no error", ecr, nil, false},
		{"another registry", "oci://registry.k8s.io/kro/charts/kro", expired, false},
		{"an HTTP repository", "https://charts.jetstack.io", expired, false},
		{"not found is not a login problem", ecr, errors.New("response status code 404: not found"), false},
		{"too many requests is not a login problem", ecr, errors.New("response status code 429: toomanyrequests"), false},
	}

	for _, tt := range tests {
		h := &Helm{RepositoryURL: tt.repo}
		if got := h.isECRPublicAuthError(tt.err); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
