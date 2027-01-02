package helm

import (
	"errors"
	"strings"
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

// A second install of an application says that it is installed and what to do, and keeps the sentence of Helm,
// which the MCP server looks for.
func TestInstallError(t *testing.T) {
	err := installError(errors.New("cannot re-use a name that is still in use"), "kro", "kro")
	for _, want := range []string{`"kro" is already installed in namespace "kro"`, "cannot re-use a name that is still in use",
		"eksdemo uninstall"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error %q does not have %q", err, want)
		}
	}

	err = installError(errors.New("timed out waiting for the condition"), "kro", "kro")
	if err.Error() != "helm install failed: timed out waiting for the condition" {
		t.Errorf("another error changed: %q", err)
	}
}
