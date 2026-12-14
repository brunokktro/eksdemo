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

// Two objects with the same job. The ProviderConfig serves the cluster-scoped managed resources, the kind that
// Crossplane 1 has. The ClusterProviderConfig serves the namespaced managed resources of Crossplane 2.
const providerConfigManifest = `---
apiVersion: aws.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: IRSA
---
apiVersion: aws.m.upbound.io/v1beta1
kind: ClusterProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: IRSA
`
