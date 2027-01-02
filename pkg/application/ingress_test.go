package application

import (
	"os"
	"path/filepath"
	"regexp"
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

func TestInternal(t *testing.T) {
	tests := []struct {
		name        string
		host        string
		class       string
		public, nlb bool
		wantType    string
		wantService []string
		wantIngress []string
		wantErr     string
	}{
		{name: "alone is a Service of type LoadBalancer", wantType: "LoadBalancer",
			wantService: []string{"aws-load-balancer-scheme: internal", `aws-load-balancer-internal: "true"`}},
		{name: "with nlb", nlb: true, wantType: "LoadBalancer",
			wantService: []string{"aws-load-balancer-scheme: internal", `aws-load-balancer-internal: "true"`,
				"aws-load-balancer-type: external", "aws-load-balancer-nlb-target-type: ip"}},
		{name: "with an Ingress of the AWS Load Balancer Controller", host: "app.example.com", wantType: "ClusterIP",
			wantService: []string{"{}"}, wantIngress: []string{"alb.ingress.kubernetes.io/scheme: internal"}},
		{name: "with public", public: true, wantErr: `"--internal" and "--public" do not go together`},
		{name: "with the Ingress of another controller", host: "app.example.com", class: "nginx",
			wantErr: "the load balancer is the one of the ingress controller"},
	}

	for _, tt := range tests {
		o := NewIngressOptions(false)
		o.Internal, o.IngressHost, o.Public, o.NLB = true, tt.host, tt.public, tt.nlb
		if tt.class != "" {
			o.IngressClass = tt.class
		}

		err := o.validateInternal()
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%s: error = %v, want it to contain %q", tt.name, err, tt.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tt.name, err)
		}

		if got := o.ServiceType(); got != tt.wantType {
			t.Errorf("%s: ServiceType() = %q, want %q", tt.name, got, tt.wantType)
		}

		service, err := o.ServiceAnnotations()
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		ingress, err := o.IngressAnnotations()
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		for _, want := range tt.wantService {
			if !strings.Contains(service, want) {
				t.Errorf("%s: ServiceAnnotations() = %q, want it to contain %q", tt.name, service, want)
			}
		}
		for _, want := range tt.wantIngress {
			if !strings.Contains(ingress, want) {
				t.Errorf("%s: IngressAnnotations() = %q, want it to contain %q", tt.name, ingress, want)
			}
		}
		if strings.Contains(service+ingress, "internet-facing") {
			t.Errorf("%s: an internal load balancer has an internet-facing annotation:\n%s\n%s", tt.name, service, ingress)
		}
	}
}

// Without the flag no annotation sets the scheme: the annotations are the ones of before the flag existed.
func TestNotInternalByDefault(t *testing.T) {
	for _, nlb := range []bool{false, true} {
		o := NewIngressOptions(false)
		o.Public, o.NLB = !nlb, nlb

		service, err := o.ServiceAnnotations()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(service, "internal") || !strings.Contains(service, "aws-load-balancer-scheme: internet-facing") {
			t.Errorf("nlb=%v: %q", nlb, service)
		}
	}

	o := NewIngressOptions(true)
	o.IngressHost = "app.example.com"
	ingress, err := o.IngressAnnotations()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ingress, "alb.ingress.kubernetes.io/scheme: internet-facing") {
		t.Errorf("%q", ingress)
	}
	if err := o.validateInternal(); err != nil {
		t.Errorf("no flag, and an error: %v", err)
	}
}

// An application with the ingress flags has to take its annotations from these options. One that sets the
// type of its Service and writes no annotation would get an internet-facing load balancer with --internal.
func TestEveryApplicationWithIngressFlagsUsesTheAnnotations(t *testing.T) {
	checked := 0

	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path) //nolint:gosec // a test that reads the source of this repository
		if err != nil {
			return err
		}

		both := regexp.MustCompile(`ExposeIngressAndLoadBalancer:\s*true`).Match(source)
		only := regexp.MustCompile(`ExposeIngressOnly:\s*true`).Match(source)
		if !both && !only {
			return nil
		}
		checked++

		// The templates are next to the options, or in a folder below them.
		all := ""
		err = filepath.Walk(filepath.Dir(path), func(file string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || strings.HasSuffix(file, "_test.go") {
				return err
			}
			data, err := os.ReadFile(file) //nolint:gosec // a test that reads the source of this repository
			all += string(data)
			return err
		})
		if err != nil {
			return err
		}

		if !strings.Contains(all, ".IngressAnnotations") {
			t.Errorf("%s has the ingress flags and no template with .IngressAnnotations", filepath.Dir(path))
		}
		if both && !strings.Contains(all, ".ServiceAnnotations") {
			t.Errorf("%s can be a Service of type LoadBalancer and no template has .ServiceAnnotations", filepath.Dir(path))
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 15 {
		t.Fatalf("only %d applications with ingress flags were found, so the walk missed them", checked)
	}
}
