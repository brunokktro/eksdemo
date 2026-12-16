package acm_certificate

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/acm/types"
)

// statuses returns a describe function that answers with each status in turn, and with the last one from then on.
func statuses(calls *int, seq ...types.CertificateStatus) func(string) (*types.CertificateDetail, error) {
	return func(string) (*types.CertificateDetail, error) {
		s := seq[min(*calls, len(seq)-1)]
		*calls++
		return &types.CertificateDetail{Status: s, FailureReason: types.FailureReasonCaaError}, nil
	}
}

// The defect: the command printed "done" with the domain validated and the certificate still PENDING_VALIDATION,
// and `get acm-certificate` right after it showed a certificate that a load balancer could not use yet.
func TestWaitUntilIssuedWaitsForTheStatus(t *testing.T) {
	calls := 0
	describe := statuses(&calls, types.CertificateStatusPendingValidation, types.CertificateStatusPendingValidation, types.CertificateStatusIssued)

	if err := waitUntilIssued(describe, "arn", time.Second, time.Millisecond); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 3 {
		t.Errorf("returned after %d call(s), want 3: two pending and the one that says ISSUED", calls)
	}
}

func TestWaitUntilIssuedStops(t *testing.T) {
	calls := 0
	err := waitUntilIssued(statuses(&calls, types.CertificateStatusFailed), "arn", time.Second, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "FAILED") {
		t.Errorf("failed certificate: error = %v, want one with the status", err)
	}

	calls = 0
	err = waitUntilIssued(statuses(&calls, types.CertificateStatusPendingValidation), "arn", 20*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still PENDING_VALIDATION") {
		t.Errorf("never issued: error = %v, want one that says it is still pending", err)
	}

	err = waitUntilIssued(func(string) (*types.CertificateDetail, error) { return nil, errors.New("denied") }, "arn", time.Second, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Errorf("describe error: error = %v, want the cause", err)
	}
}
