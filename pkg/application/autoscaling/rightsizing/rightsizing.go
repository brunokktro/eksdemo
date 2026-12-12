package rightsizing

import (
	"fmt"
	"strconv"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://docs.aws.amazon.com/eks/latest/userguide/auto-resource-optimization.html

// Resource optimization needs EKS Auto Mode and this Kubernetes minor version or a later one.
const minKubernetesMinor = 36

type Options struct {
	application.ApplicationOptions

	Mode            string
	TargetNamespace string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableNamespaceFlag:      true,
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "default",
		},
		Mode: "Recommend",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "autoscaling",
			Name:        "rightsizing",
			Description: "EKS Auto Mode resource optimization policy (preview)",
			Aliases:     []string{"resource-optimization"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "mode",
					Description: "Recommend only publishes recommended CPU and memory requests, " +
						"Apply also resizes the running Pods in place",
				},
				Choices: []string{"Recommend", "Apply"},
				Option:  &options.Mode,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "target-namespace",
					Description: "manage only the Deployments and StatefulSets of this namespace (default is every namespace)",
				},
				Option: &options.TargetNamespace,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "autoscaling-rightsizing",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// PreInstall stops when the cluster cannot run resource optimization: the policy would be refused by the API
// server with a message that does not say why.
func (o *Options) PreInstall() error {
	return supported(o.Cluster)
}

func supported(cluster *types.Cluster) error {
	if cluster == nil {
		return nil // dry run without a cluster lookup
	}

	name, version := awssdk.ToString(cluster.Name), awssdk.ToString(cluster.Version)

	if !application.IsAutoMode(cluster) {
		return fmt.Errorf("cluster %q does not run EKS Auto Mode, and resource optimization is part of Auto Mode. "+
			"Create a cluster with: eksdemo create cluster <name> --auto-mode -v 1.%d", name, minKubernetesMinor)
	}

	if _, minorText, found := strings.Cut(version, "."); found {
		if minor, err := strconv.Atoi(minorText); err == nil && minor < minKubernetesMinor {
			return fmt.Errorf("cluster %q runs Kubernetes %s, and resource optimization needs 1.%d or later",
				name, version, minKubernetesMinor)
		}
	}

	return nil
}

const manifestTemplate = `---
apiVersion: eks.amazonaws.com/v1beta1
kind: ClusterResourceOptimizationPolicy
metadata:
  name: eksdemo
spec:
  mode: {{ .Mode }}
{{- if .TargetNamespace }}
  namespaceSelector:
    matchLabels:
      kubernetes.io/metadata.name: {{ .TargetNamespace }}
{{- end }}
`
