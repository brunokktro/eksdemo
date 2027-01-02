package irsa

import (
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

type IrsaOptions struct {
	resource.CommonOptions

	PolicyType
	Policy []string

	// Used for flags
	PolicyARNs        []string
	PolicyDocTemplate template.Template

	// PodIdentity makes the role one of EKS Pod Identity, with an association, in the place of an IAM role
	// for service accounts.
	PodIdentity bool
}

type PolicyType int

const (
	None PolicyType = iota
	PolicyARNs
	PolicyDocument
)

func addOptions(res *resource.Resource) *resource.Resource {
	options := &IrsaOptions{
		CommonOptions: resource.CommonOptions{
			Namespace:     "default",
			NamespaceFlag: true,
		},
	}

	res.Options = options

	res.CreateFlags = cmd.Flags{
		&cmd.StringSliceFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "attach-arns",
				Description: "ARNs",
				Validate: func(cmd *cobra.Command, args []string) error {
					if len(options.PolicyARNs) == 0 {
						return nil
					}

					if len(options.Policy) > 0 {
						return fmt.Errorf("can only use one policy flag")
					}

					options.PolicyType = PolicyARNs
					options.Policy = options.PolicyARNs

					return nil
				},
			},
			Option: &options.PolicyARNs,
		},
	}

	return res
}

func (o *IrsaOptions) ClusterOIDCProvider() (string, error) {
	issuer := aws.ToString(o.Cluster.Identity.Oidc.Issuer)

	slices := strings.Split(issuer, "//")
	if len(slices) < 2 {
		return "", fmt.Errorf("failed to parse Cluster OIDC Provider URL")
	}

	return slices[1], nil
}

func (o *IrsaOptions) IrsaAnnotation() string {
	return fmt.Sprintf("eks.amazonaws.com/role-arn: arn:%s:iam::%s:role/%s", o.Partition, o.Account, o.RoleName())
}

func (o *IrsaOptions) IsPolicyDocument(t PolicyType) bool {
	return t == PolicyDocument
}

func (o *IrsaOptions) IsPolicyARN(t PolicyType) bool {
	return t == PolicyARNs
}

func (o *IrsaOptions) RoleName() string {
	return o.TruncateUnique(64, fmt.Sprintf("eksdemo.%s.%s.%s.%s", o.Region, o.ClusterName, o.Namespace, o.ServiceAccount))
}

const podIdentitySuffix = ".pod-id"

// PodIdentityRoleName is the name of the role of EKS Pod Identity. It is not the name of the IAM role for
// service accounts: a cluster can have that one already, and the two trust different principals.
func (o *IrsaOptions) PodIdentityRoleName() string {
	base := fmt.Sprintf("eksdemo.%s.%s.%s.%s", o.Region, o.ClusterName, o.Namespace, o.ServiceAccount)

	// The suffix stays at the end of a name that is cut to the 64 characters of IAM: it is what tells the two
	// roles apart for whoever reads the list of roles.
	return o.TruncateUnique(64-len(podIdentitySuffix), base) + podIdentitySuffix
}

// PodIdentityAnnotation is what a service account gets in the place of the annotation with the role: a note
// for whoever reads it. EKS Pod Identity needs no annotation, and the one of an IAM role for service accounts
// must not be there, since the AWS SDKs try that role first.
func (o *IrsaOptions) PodIdentityAnnotation() string {
	return fmt.Sprintf("eksdemo.io/pod-identity-role: %s", o.PodIdentityRoleName())
}

func (o *IrsaOptions) SetName(name string) {
	o.ServiceAccount = name
}
