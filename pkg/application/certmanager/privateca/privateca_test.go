package privateca

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

const arn = "arn:aws:acm-pca:us-east-2:123456789012:certificate-authority/12345678-1234-1234-1234-123456789012"

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		arn    string
		create bool
		err    string
	}{
		{name: "neither", err: "--ca-arn <arn> for one that exists, or --create-ca"},
		{name: "both", arn: arn, create: true, err: "do not go together"},
		{name: "an ARN", arn: arn},
		{name: "a new authority", create: true},
		{name: "an ARN of GovCloud", arn: strings.Replace(arn, "arn:aws:", "arn:aws-us-gov:", 1)},
		{name: "the id alone", arn: "12345678-1234-1234-1234-123456789012", err: "certificate-authority/<id>"},
		{name: "the ARN of a certificate", arn: arn + "/certificate/abc", err: "got"},
		{name: "the ARN of another service", arn: "arn:aws:acm:us-east-2:123456789012:certificate/12345678-1234-1234-1234-123456789012", err: "got"},
	}

	for _, c := range cases {
		o := &Options{CAArn: c.arn, CreateCA: c.create}
		err := o.validate()
		if c.err == "" && err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
		}
		if c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: error = %v, want it to contain %q", c.name, err, c.err)
		}
	}
}

type policy struct {
	Statement []struct {
		Effect    string                       `json:"Effect"`
		Action    []string                     `json:"Action"`
		Resource  string                       `json:"Resource"`
		Condition map[string]map[string]string `json:"Condition"`
	} `json:"Statement"`
}

func renderPolicy(t *testing.T, o *Options) policy {
	t.Helper()
	o.role.Account, o.role.Partition, o.role.Region, o.role.ClusterName = "123456789012", "aws", "us-east-2", "blue"
	out, err := o.role.PolicyDocTemplate.Render(o.role)
	if err != nil {
		t.Fatal(err)
	}
	var p policy
	if err := yaml.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("the policy is not YAML: %s\n%s", err, out)
	}
	if len(p.Statement) != 1 || p.Statement[0].Effect != "Allow" ||
		strings.Join(p.Statement[0].Action, ",") != "acm-pca:DescribeCertificateAuthority,acm-pca:GetCertificate,acm-pca:IssueCertificate" {
		t.Fatalf("not the three calls of the issuer: %+v", p.Statement)
	}
	return p
}

func TestPolicyOfAnAuthorityThatExists(t *testing.T) {
	o := NewApp().Options.(*Options)
	o.CAArn, o.DryRun = arn, true
	if err := o.PreDependencies(application.Install); err != nil {
		t.Fatal(err)
	}

	p := renderPolicy(t, o)
	if p.Statement[0].Resource != arn || p.Statement[0].Condition != nil {
		t.Errorf("the role is not for the one authority: %+v", p.Statement[0])
	}
}

func TestPolicyOfANewAuthority(t *testing.T) {
	o := NewApp().Options.(*Options)
	o.CreateCA, o.DryRun = true, true
	if err := o.PreDependencies(application.Install); err != nil {
		t.Fatal(err)
	}

	p := renderPolicy(t, o)
	if p.Statement[0].Resource != "arn:aws:acm-pca:us-east-2:123456789012:certificate-authority/*" {
		t.Errorf("resource = %q", p.Statement[0].Resource)
	}
	if got := p.Statement[0].Condition["StringEquals"]["aws:ResourceTag/eksdemo.io/cluster"]; got != "blue" {
		t.Errorf("the role is not held to the authorities of the cluster: %+v", p.Statement[0].Condition)
	}
}

func TestTemplates(t *testing.T) {
	o := NewApp().Options.(*Options)
	o.ClusterName, o.Region, o.Partition, o.Account, o.Version, o.CAArn = "blue", "us-east-2", "aws", "123456789012", "v1.14.0", arn

	out, err := (&template.TextTemplate{Template: issuerTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var issuer struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Spec struct {
			ARN    string `json:"arn"`
			Region string `json:"region"`
		} `json:"spec"`
	}
	if err := yaml.Unmarshal([]byte(out), &issuer); err != nil {
		t.Fatalf("the issuer is not YAML: %s\n%s", err, out)
	}
	if issuer.Kind != "AWSPCAClusterIssuer" || issuer.Metadata.Name != "aws-privateca" || issuer.Metadata.Namespace != "" ||
		issuer.Spec.ARN != arn || issuer.Spec.Region != "us-east-2" {
		t.Errorf("issuer: %+v", issuer)
	}

	out, err = (&template.TextTemplate{Template: valuesTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var values struct {
		ServiceAccount struct {
			Name        string            `json:"name"`
			Annotations map[string]string `json:"annotations"`
		} `json:"serviceAccount"`
	}
	if err := yaml.Unmarshal([]byte(out), &values); err != nil {
		t.Fatalf("the values are not YAML: %s\n%s", err, out)
	}
	if values.ServiceAccount.Name != "aws-privateca-issuer" ||
		!strings.HasSuffix(values.ServiceAccount.Annotations["eks.amazonaws.com/role-arn"], ".aws-privateca-issuer.aws-privateca-issuer") {
		t.Errorf("service account: %+v", values.ServiceAccount)
	}

	out, err = (&template.TextTemplate{Template: caTemplate}).Render(&resource.CommonOptions{ClusterName: "blue", Partition: "aws"})
	if err != nil {
		t.Fatal(err)
	}
	// CloudFormation reads !Ref and !GetAtt. For this check they are made plain text.
	plain := strings.NewReplacer("!Ref ", "", "!GetAtt ", "").Replace(out)
	var stack struct {
		Description string `json:"Description"`
		Resources   map[string]struct {
			Type       string         `json:"Type"`
			Properties map[string]any `json:"Properties"`
		} `json:"Resources"`
		Outputs map[string]any `json:"Outputs"`
	}
	if err := yaml.Unmarshal([]byte(plain), &stack); err != nil {
		t.Fatalf("the template is not YAML: %s\n%s", err, out)
	}
	if len(stack.Resources) != 3 || stack.Outputs[caOutput] == nil || !strings.Contains(stack.Description, "blue") {
		t.Errorf("stack: %d resources, outputs %v", len(stack.Resources), stack.Outputs)
	}
	ca := stack.Resources["CertificateAuthority"].Properties
	if ca["Type"] != "ROOT" || ca["UsageMode"] != "SHORT_LIVED_CERTIFICATE" {
		t.Errorf("certificate authority: %v", ca)
	}
	tags, _ := ca["Tags"].([]any)
	if len(tags) != 1 || tags[0].(map[string]any)["Key"] != ClusterTag || tags[0].(map[string]any)["Value"] != "blue" {
		t.Errorf("the authority does not have the tag that the role asks for: %v", ca["Tags"])
	}
	if stack.Resources["Activation"].Properties["Status"] != "ACTIVE" {
		t.Errorf("activation: %v", stack.Resources["Activation"].Properties)
	}
}

type recorder struct {
	resource.Manager
	created int
}

func (r *recorder) Create(resource.Options) error { r.created++; return nil }

func TestTheStackIsCreatedOnlyWithCreateCA(t *testing.T) {
	o, rec := &Options{}, &recorder{}
	m := &onlyWithCreateCA{Manager: rec, options: o}

	if err := m.Create(nil); err != nil || rec.created != 0 {
		t.Errorf("without --create-ca: created %d times, %v", rec.created, err)
	}
	o.CreateCA = true
	if err := m.Create(nil); err != nil || rec.created != 1 {
		t.Errorf("with --create-ca: created %d times, %v", rec.created, err)
	}
}
