package core

import (
	"github.com/brunokktro/eksdemo/pkg/manifest"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

func defaultProviderConfig() *resource.Resource {
	res := &resource.Resource{
		Options: &resource.CommonOptions{
			Name: "default-aws-provider-config",
		},

		Manager: &manifest.ResourceManager{
			Template: &template.TextTemplate{
				Template: providerConfigManifest,
			},
		},
	}
	return res
}

const providerConfigManifest = `---
apiVersion: aws.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: IRSA
`
