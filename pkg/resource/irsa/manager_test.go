package irsa

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type config struct {
	IAM struct {
		WithOIDC        *bool `json:"withOIDC"`
		ServiceAccounts []struct {
			RoleName string `json:"roleName"`
		} `json:"serviceAccounts"`
		PodIdentityAssociations []struct {
			Namespace            string         `json:"namespace"`
			ServiceAccountName   string         `json:"serviceAccountName"`
			RoleName             string         `json:"roleName"`
			PermissionPolicy     map[string]any `json:"permissionPolicy"`
			PermissionPolicyARNs []string       `json:"permissionPolicyARNs"`
		} `json:"podIdentityAssociations"`
	} `json:"iam"`
}

func options(change func(*IrsaOptions)) *IrsaOptions {
	o := &IrsaOptions{
		CommonOptions: resource.CommonOptions{
			Account: "123456789012", ClusterName: "blue", Namespace: "awslb", Partition: "aws", Region: "us-east-2",
			ServiceAccount: "aws-load-balancer-controller",
		},
	}
	change(o)
	return o
}

func renderConfig(t *testing.T, tmpl template.Template, o *IrsaOptions) config {
	t.Helper()
	out, err := tmpl.Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var c config
	if err := yaml.Unmarshal([]byte(out), &c); err != nil {
		t.Fatalf("not YAML: %s\n%s", err, out)
	}
	return c
}

const policy = `
Version: '2012-10-17'
Statement:
- Effect: Allow
  Action:
  - ec2:DescribeVpcs
  Resource: "*"
`

func TestPodIdentityConfigWithAPolicyDocument(t *testing.T) {
	o := options(func(o *IrsaOptions) {
		o.PodIdentity = true
		o.PolicyType = PolicyDocument
		o.PolicyDocTemplate = &template.TextTemplate{Template: policy}
	})
	c := renderConfig(t, newManager().podIdentity.ConfigTemplate, o)

	if len(c.IAM.PodIdentityAssociations) != 1 || len(c.IAM.ServiceAccounts) != 0 || c.IAM.WithOIDC != nil {
		t.Fatalf("iam: %+v", c.IAM)
	}
	a := c.IAM.PodIdentityAssociations[0]
	if a.Namespace != "awslb" || a.ServiceAccountName != "aws-load-balancer-controller" {
		t.Errorf("association: %+v", a)
	}
	if a.RoleName != "eksdemo.us-east-2.blue.awslb.aws-load-balancer-controller.pod-id" {
		t.Errorf("role name = %q", a.RoleName)
	}
	if a.PermissionPolicy["Version"] != "2012-10-17" || a.PermissionPolicy["Statement"] == nil || len(a.PermissionPolicyARNs) != 0 {
		t.Errorf("policy: %+v, ARNs: %v", a.PermissionPolicy, a.PermissionPolicyARNs)
	}
}

func TestPodIdentityConfigWithPolicyARNs(t *testing.T) {
	arn := "arn:aws:iam::aws:policy/service-role/AmazonEBSCSIDriverPolicy"
	o := options(func(o *IrsaOptions) {
		o.PodIdentity = true
		o.PolicyType = PolicyARNs
		o.Policy = []string{arn}
	})
	a := renderConfig(t, newManager().podIdentity.ConfigTemplate, o).IAM.PodIdentityAssociations[0]

	if len(a.PermissionPolicyARNs) != 1 || a.PermissionPolicyARNs[0] != arn || a.PermissionPolicy != nil {
		t.Errorf("policy: %+v, ARNs: %v", a.PermissionPolicy, a.PermissionPolicyARNs)
	}
}

// The role of EKS Pod Identity and the IAM role for service accounts of one service account have different
// names: a cluster created by eksdemo has the second one already, and it trusts another principal.
func TestTheTwoRolesHaveDifferentNames(t *testing.T) {
	o := options(func(_ *IrsaOptions) {})
	if o.PodIdentityRoleName() == o.RoleName() {
		t.Errorf("both are %q", o.RoleName())
	}

	long := options(func(o *IrsaOptions) {
		o.ClusterName = "a-cluster-with-a-rather-long-name"
		o.ServiceAccount = "a-service-account-with-a-long-name"
	})
	if len(long.PodIdentityRoleName()) > 64 || len(long.RoleName()) > 64 {
		t.Errorf("a role name is longer than IAM allows: %q, %q", long.PodIdentityRoleName(), long.RoleName())
	}
	if long.PodIdentityRoleName() == long.RoleName() {
		t.Errorf("after the cut both are %q", long.RoleName())
	}
}

func TestAnnotations(t *testing.T) {
	o := options(func(_ *IrsaOptions) {})

	if got := o.IrsaAnnotation(); got != "eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.awslb.aws-load-balancer-controller" {
		t.Errorf("annotation of the IAM role for service accounts = %q", got)
	}

	got := o.PodIdentityAnnotation()
	if strings.Contains(got, "eks.amazonaws.com") || strings.Contains(got, "role-arn") {
		t.Errorf("the annotation of Pod Identity would make the AWS SDK assume a role with a web identity: %q", got)
	}
	var parsed map[string]string
	if err := yaml.Unmarshal([]byte(got), &parsed); err != nil || len(parsed) != 1 {
		t.Errorf("the annotation is not one key and one value: %q (%v)", got, err)
	}
}

// Without the option the configuration is the one of an IAM role for service accounts, as before.
func TestDefaultIsAnIAMRoleForServiceAccounts(t *testing.T) {
	o := options(func(o *IrsaOptions) {
		o.PolicyType = PolicyDocument
		o.PolicyDocTemplate = &template.TextTemplate{Template: policy}
	})
	c := renderConfig(t, newManager().irsa.ConfigTemplate, o)

	if len(c.IAM.ServiceAccounts) != 1 || len(c.IAM.PodIdentityAssociations) != 0 || c.IAM.WithOIDC == nil || !*c.IAM.WithOIDC {
		t.Fatalf("iam: %+v", c.IAM)
	}
	if c.IAM.ServiceAccounts[0].RoleName != o.RoleName() {
		t.Errorf("role name = %q", c.IAM.ServiceAccounts[0].RoleName)
	}
	if m := newManager(); m.irsa.Resource != "iamserviceaccount" || !m.irsa.ApproveCreate || !m.irsa.ApproveDelete {
		t.Errorf("the eksctl command of the default changed: %+v", m.irsa)
	}
}

// The defect: on a cluster with a longer name the role of the AWS Load Balancer Controller was
// "eksdemo.us-east-2.eksdemo-a.awslb.aws-load-balancer-con-a17cf656": cut to 64 characters, with the suffix
// that says what kind of role it is cut away.
func TestPodIdentityRoleNameKeepsItsSuffix(t *testing.T) {
	o := &IrsaOptions{}
	o.Region, o.ClusterName, o.Namespace, o.ServiceAccount = "us-east-2", "eksdemo-a", "awslb", "aws-load-balancer-controller"

	name := o.PodIdentityRoleName()
	if !strings.HasSuffix(name, ".pod-id") || len(name) > 64 {
		t.Errorf("the name %q (%d characters) must end in .pod-id and fit in 64", name, len(name))
	}
	if name == o.RoleName() {
		t.Errorf("the role of EKS Pod Identity has the name of the IAM role for service accounts, %q", name)
	}

	o.ClusterName = "b"
	if got := o.PodIdentityRoleName(); got != "eksdemo.us-east-2.b.awslb.aws-load-balancer-controller.pod-id" {
		t.Errorf("a name that fits is not cut: %q", got)
	}
}
