package irsa

import (
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

func NewResource() *resource.Resource {
	res := &resource.Resource{
		Command: cmd.Command{
			Name:        "irsa",
			Description: "IAM Role for a Service Account",
			Args:        []string{"SERVICEACCOUNT"},
		},

		Manager: &eksctl.ResourceManager{
			Resource: "iamserviceaccount",
			ConfigTemplate: &template.TextTemplate{
				Template: eksctl.EksctlHeader + eksctlIamHeader + EksctlTemplate,
			},
			ApproveCreate: true,
			ApproveDelete: true,
		},
	}
	return addOptions(res)
}

func NewResourceWithOptions(options *IrsaOptions) *resource.Resource {
	res := NewResource()
	res.Options = options
	return res
}

const eksctlIamHeader = `
iam:
  withOIDC: true
  serviceAccounts:`

const EksctlTemplate = `
  - metadata:
      name: {{ .ServiceAccount }}
      namespace: {{ .Namespace }}
    roleName: {{ .RoleName }}
    roleOnly: true
{{- if .PolicyType | .IsPolicyDocument }}
    attachPolicy:
{{- .PolicyDocTemplate.Render . | indent 6 }}
{{- end }}
{{- if .PolicyType | .IsPolicyARN }}
    attachPolicyARNs:
  {{- range .Policy }}
    - {{ . }}
  {{- end }}
{{- end }}`
