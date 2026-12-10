package application

import (
	"strings"
	"testing"
)

func TestServiceType(t *testing.T) {
	tests := []struct {
		name            string
		host            string
		public, nlb     bool
		wantType        string
		wantAnnotations string // substring expected in the Service annotations, "{}" means none
	}{
		{name: "default is not exposed", wantType: "ClusterIP", wantAnnotations: "{}"},
		{name: "public flag", public: true, wantType: "LoadBalancer", wantAnnotations: "internet-facing"},
		{name: "nlb flag", nlb: true, wantType: "LoadBalancer", wantAnnotations: "aws-load-balancer-type: external"},
		{name: "ingress fronts a ClusterIP Service", host: "app.example.com", wantType: "ClusterIP", wantAnnotations: "{}"},
		{name: "ingress wins over public", host: "app.example.com", public: true, wantType: "ClusterIP", wantAnnotations: "{}"},
	}

	for _, tt := range tests {
		o := NewIngressOptions(false)
		o.IngressHost, o.Public, o.NLB = tt.host, tt.public, tt.nlb

		if got := o.ServiceType(); got != tt.wantType {
			t.Errorf("%s: ServiceType() = %q, want %q", tt.name, got, tt.wantType)
		}

		annotations, err := o.ServiceAnnotations()
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tt.name, err)
		}
		if !strings.Contains(annotations, tt.wantAnnotations) {
			t.Errorf("%s: ServiceAnnotations() = %q, want it to contain %q", tt.name, annotations, tt.wantAnnotations)
		}
		if tt.wantAnnotations == "{}" && annotations != "{}" {
			t.Errorf("%s: ServiceAnnotations() = %q, want no annotations", tt.name, annotations)
		}
	}
}
