package cluster

import (
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/eksctl"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/nodegroup"
	"github.com/brunokktro/eksdemo/pkg/template"
)

func NewResource() *resource.Resource {
	resManager := &eksctl.ResourceManager{
		Resource: "cluster",
		ConfigTemplate: &template.TextTemplate{
			Template: eksctl.EksctlHeader + EksctlTemplate + "{{- if .NodegroupWithCluster }}" + nodegroup.EksctlTemplate + "{{- end }}",
		},
		DeleteFlags: []string{"--disable-nodegroup-eviction"},
	}
	res := &resource.Resource{
		Command: cmd.Command{
			Name:        "cluster",
			Description: "EKS Cluster",
			Aliases:     []string{"clusters"},
			CreateArgs:  []string{"NAME"},
			Args:        []string{"NAME"},
		},
		Getter:  &Getter{},
		Manager: resManager,
	}

	return addOptions(res, resManager)
}

const EksctlTemplate = `
{{- if .AutoMode }}

autoModeConfig:
  enabled: true
{{- if .Addons }}

addons:
{{- range .Addons }}
- name: {{ . }}
  version: latest
{{- end }}
{{- end }}
{{- else }}

addons:
- name: vpc-cni
  version: latest
  configurationValues: |-
  {{- if and (ne .KubernetesVersion "1.24") (not .DisableNetworkPolicy) }}
    enableNetworkPolicy: "true"
  {{- end }}
    env:
      ENABLE_PREFIX_DELEGATION: {{ printf "%t" .PrefixAssignment | printf "%q" }}
{{- if .IPv6 }}
- name: coredns
- name: kube-proxy
{{- end }}
{{- range .Addons }}
- name: {{ . }}
  version: latest
{{- end }}
{{- end }}

cloudWatch:
  clusterLogging:
    enableTypes: ["*"]
{{- if .Fargate }}

fargateProfiles:
- name: default
  selectors:
    - namespace: fargate
{{- end }}
{{- if not .NoRoles }}

iam:
  withOIDC: true
  serviceAccounts:
{{- range .IrsaRoles }}
{{- $.IrsaTemplate.Render .Options }}
{{- end }}
{{- end }}
{{- if .IPv6 }}

kubernetesNetworkConfig:
  ipFamily: IPv6
{{- end }}
{{- if .Private }}

privateCluster:
  enabled: true
{{- end }}
{{- if .HybridNodeCIDRs }}

remoteNetworkConfig:
{{- if .HybridGatewayID }}
  vpcGatewayID: {{ .HybridGatewayID }}
{{- end }}
  remoteNodeNetworks:
  - cidrs: [{{ range $i, $cidr := .HybridNodeCIDRs }}{{ if $i }}, {{ end }}{{ $cidr | printf "%q" }}{{ end }}]
{{- if .HybridPodCIDRs }}
  remotePodNetworks:
  - cidrs: [{{ range $i, $cidr := .HybridPodCIDRs }}{{ if $i }}, {{ end }}{{ $cidr | printf "%q" }}{{ end }}]
{{- end }}
{{- end }}
{{- if .KMSKeyArn }}

secretsEncryption:
  keyARN: {{ .KMSKeyArn }}
{{- end }}

vpc:
  cidr: {{ .VpcCidr }}
  hostnameType: {{ .HostnameType }}
{{- if .RegionalNAT }}
  # No NAT gateway from eksctl, which has no regional one. eksdemo creates it once the VPC exists, and the
  # node group after it.
  nat:
    gateway: Disable
{{- end }}
{{- if .PublicAccessCIDRs }}
  # The nodes are in private subnets and would reach a restricted public endpoint through the NAT gateway,
  # whose address is not in the list. With private access they reach it inside the VPC.
  clusterEndpoints:
    publicAccess: true
    privateAccess: true
  publicAccessCIDRs:
{{- range .PublicAccessCIDRs }}
  - {{ . }}
{{- end }}
{{- end }}

{{- if .Zones }}
availabilityZones:
{{- range .Zones }}
- {{.}}
{{- end }}
{{- end }}
`
