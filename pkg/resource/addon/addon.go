package addon

import (
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

func NewResource() *resource.Resource {
	res := &resource.Resource{
		Command: cmd.Command{
			Name:        "addon",
			Description: "EKS Managed Addon",
			Aliases:     []string{"addons"},
			CreateArgs:  []string{"NAME"},
			Args:        []string{"NAME"},
		},

		Getter: &Getter{},

		Manager: &eksctl.ResourceManager{
			Resource: "addon",
			ConfigTemplate: &template.TextTemplate{
				Template: eksctl.EksctlHeader + eksctlTemplate,
			},
			DeleteCommand: &template.TextTemplate{
				Template: deleteCommandTemplate,
			},
		},
	}

	res.Options, res.CreateFlags = NewOptions()

	return res
}

const eksctlTemplate = `
addons:
- name: {{ .Name }}
{{- if .Version }}
  version: {{ .Version }}
{{- end }}
`
const deleteCommandTemplate = `--name {{ .Name }} --cluster {{ .ClusterName }} --region {{ .Region }} --preserve`
