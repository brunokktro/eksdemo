package irsa

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/podidentity"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

// Docs: https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html
//       https://docs.aws.amazon.com/eks/latest/eksctl/pod-identity-associations.html

// manager creates the IAM role of a service account in one of two ways. The default is an IAM role for service
// accounts: the role trusts the OIDC provider of the cluster, and the service account names the role in an
// annotation. With PodIdentity in the options it is EKS Pod Identity: the role trusts pods.eks.amazonaws.com,
// and an association, which is an object of the EKS API, links it to the service account. The policy of the
// role is the same in both.
type manager struct {
	irsa        *eksctl.ResourceManager
	podIdentity *eksctl.ResourceManager

	dryRun bool
	resource.EmptyInit
}

func newManager() *manager {
	return &manager{
		irsa: &eksctl.ResourceManager{
			Resource: "iamserviceaccount",
			ConfigTemplate: &template.TextTemplate{
				Template: eksctl.EksctlHeader + eksctlIamHeader + EksctlTemplate,
			},
			ApproveCreate: true,
			ApproveDelete: true,
		},
		podIdentity: &eksctl.ResourceManager{
			Resource: "podidentityassociation",
			ConfigTemplate: &template.TextTemplate{
				Template: eksctl.EksctlHeader + podIdentityHeader + PodIdentityTemplate,
			},
		},
	}
}

const podIdentityHeader = `
iam:
  podIdentityAssociations:`

// The role is created by eksctl with the association, and deleted with it.
const PodIdentityTemplate = `
  - namespace: {{ .Namespace }}
    serviceAccountName: {{ .ServiceAccount }}
    roleName: {{ .PodIdentityRoleName }}
{{- if .PolicyType | .IsPolicyDocument }}
    permissionPolicy:
{{- .PolicyDocTemplate.Render . | indent 6 }}
{{- end }}
{{- if .PolicyType | .IsPolicyARN }}
    permissionPolicyARNs:
  {{- range .Policy }}
    - {{ . }}
  {{- end }}
{{- end }}`

func (m *manager) Create(options resource.Options) error {
	o, ok := options.(*IrsaOptions)
	if !ok || !o.PodIdentity {
		return m.irsa.Create(options)
	}

	if m.dryRun {
		fmt.Printf("\nEKS Pod Identity Agent Dry Run:\nWill create the EKS add-on %q unless the cluster has it or runs EKS Auto Mode\n",
			podidentity.AgentAddon)
		return m.podIdentity.Create(options)
	}

	// An association that exists is left as it is, as eksctl leaves an IAM role for service accounts that exists.
	existing, err := aws.NewEKSClient().ListPodIdentityAssociations(o.ClusterName, o.Namespace, o.ServiceAccount)
	if err != nil {
		return fmt.Errorf("failed to list the Pod Identity associations: %w", err)
	}
	if len(existing) > 0 {
		fmt.Printf("Pod Identity association of service account %q in namespace %q already exists\n", o.ServiceAccount, o.Namespace)
		return nil
	}

	if err := podidentity.EnsureAgent(o.Cluster, o.ClusterName); err != nil {
		return err
	}

	return m.podIdentity.Create(options)
}

// Delete removes whichever of the two the service account has. It asks EKS and not the options: an uninstall
// is not told how the application was installed.
func (m *manager) Delete(options resource.Options) error {
	o := options.Common()

	existing, err := aws.NewEKSClient().ListPodIdentityAssociations(o.ClusterName, o.Namespace, o.ServiceAccount)
	if err != nil {
		return fmt.Errorf("failed to list the Pod Identity associations: %w", err)
	}
	if len(existing) > 0 {
		fmt.Printf("Deleting the Pod Identity association of service account %q in namespace %q, and its role\n",
			o.ServiceAccount, o.Namespace)
		if err := m.podIdentity.Delete(options); err != nil {
			return err
		}
	}

	return m.irsa.Delete(options)
}

func (m *manager) SetDryRun() {
	m.dryRun = true
	m.irsa.SetDryRun()
	m.podIdentity.SetDryRun()
}

func (m *manager) Update(_ resource.Options, _ *cobra.Command) error {
	return fmt.Errorf("feature not supported")
}
