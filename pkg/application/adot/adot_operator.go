package adot

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://opentelemetry.io/docs/
// Docs:    https://github.com/open-telemetry/opentelemetry-operator/blob/main/docs/api.md
// GitHub:  https://github.com/aws-observability/aws-otel-collector/
// GitHub:  https://github.com/open-telemetry/opentelemetry-operator
// Helm:    https://github.com/open-telemetry/opentelemetry-helm-charts/tree/main/charts/opentelemetry-operator
// Repo:    https://gallery.ecr.aws/aws-observability/adot-operator
// Version: Latest is ADOT add-on v0.158.0-eksbuild.2: OTEL Operator 0.158.0 (chart 0.122.1), ADOT Collector v0.51.0
//          (as of 12/16/26)

// Update process
// 1. Find the latest ADOT Collector version and identify the version of the OTEL Operator/Collector
// 2. Identify OTEL Operator Chart version that matches the OTEL Operator version
// 3. Install the latest ADOT Addon and review Pod flags and upate values.yaml

func NewApp() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Name:        "adot-operator",
			Description: "AWS Distro for OpenTelemetry (ADOT) Operator",
			Aliases:     []string{"adot"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name:           "adot-collector-irsa",
					ServiceAccount: options.CollectorServiceAccount,
				},
				PolicyType: irsa.PolicyARNs,
				Policy: []string{
					"arn:aws:iam::aws:policy/AmazonPrometheusRemoteWriteAccess",
					"arn:aws:iam::aws:policy/AWSXrayWriteOnlyAccess",
					"arn:aws:iam::aws:policy/CloudWatchAgentServerPolicy",
				},
			}),
		},

		Flags: flags,

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName: "opentelemetry-operator",
				// The install returns when the Pods are ready. The next step of a demo creates objects that the admission
				// webhook of this application has to answer for, and a webhook with no Pod behind it refuses them.
				Wait:          true,
				ReleaseName:   "adot-operator",
				RepositoryURL: "https://open-telemetry.github.io/opentelemetry-helm-charts",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
			},
			After: func(application.Options) error { return cleanup(options) },
		},

		Options: options,

		PostInstallResources: []*resource.Resource{
			collectorServiceAccount(options),
		},
	}
}

// This values file is configured to match the ADOT configuration of the EKS Managed Addon. The image tags below are
// the ones that the add-on v0.158.0-eksbuild.2 runs with, read from its Deployment on a Kubernetes 1.37 cluster.
// One difference on purpose: the add-on needs cert-manager for the certificate of its webhook, and here Helm
// generates that certificate, so that the application installs on a cluster with nothing else in it.
// https://github.com/open-telemetry/opentelemetry-helm-charts/blob/main/charts/opentelemetry-operator/values.yaml
const valuesTemplate = `---
replicaCount: 1
nameOverride: adot-operator
manager:
  image:
    repository: public.ecr.aws/aws-observability/adot-operator
    tag: {{ .Version }}
  collectorImage:
    # Images:   gallery.ecr.aws/aws-observability/aws-otel-collector
    repository: public.ecr.aws/aws-observability/aws-otel-collector
    tag: v0.51.0
  opampBridgeImage:
    # Images:   gallery.ecr.aws/aws-observability/adot-operator-opamp-bridge
    repository: public.ecr.aws/aws-observability/adot-operator-opamp-bridge
    tag: {{ .Version }}
  targetAllocatorImage:
    # Docs:     https://github.com/open-telemetry/opentelemetry-operator#target-allocator
    # Docs:     https://github.com/open-telemetry/opentelemetry-operator/blob/main/cmd/otel-allocator/README.md
    # Images:   gallery.ecr.aws/aws-observability/adot-operator-targetallocator
    repository: public.ecr.aws/aws-observability/adot-operator-targetallocator
    tag: {{ .Version }}
  autoInstrumentationImage:
    java:
      # Images:   gallery.ecr.aws/aws-observability/adot-autoinstrumentation-java
      # The 1.x agent sent its traces with gRPC to the HTTP port that an Instrumentation names, so nothing arrived,
      # and it made no span for a server written with the HTTP server of the JDK (seen on 2026-12-31).
      repository: public.ecr.aws/aws-observability/adot-autoinstrumentation-java
      tag: v2.33.0
    nodejs:
      # Images:   gallery.ecr.aws/aws-observability/adot-operator-autoinstrumentation-nodejs
      repository: public.ecr.aws/aws-observability/adot-operator-autoinstrumentation-nodejs
      tag: 0.78.0
    python:
      # Images:   gallery.ecr.aws/aws-observability/adot-operator-autoinstrumentation-python
      repository: public.ecr.aws/aws-observability/adot-operator-autoinstrumentation-python
      tag: 0.64b0
    dotnet:
      # Images:   github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-dotnet
      # The image of the OpenTelemetry project, not the one of ADOT. Since July 2026 the operator points the .NET
      # runtime at the profiler in the directory "linux" or "linux-musl" of the agent. The newest ADOT image,
      # adot-operator-autoinstrumentation-dotnet 1.16.0, only has "linux-x64" and "linux-musl-x64": the agent did
      # not load, on glibc and on musl, and the application ran with no trace and nothing in its log (seen on
      # 2026-12-31).
      repository: ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-dotnet
      tag: 1.20.0
    apacheHttpd:
      # Images:   gallery.ecr.aws/aws-observability/adot-operator-autoinstrumentation-apache-httpd
      repository: public.ecr.aws/aws-observability/adot-operator-autoinstrumentation-apache-httpd
      tag: 1.0.4
  serviceAccount:
    name: {{ .ServiceAccount }}
  featureGatesMap:
    operator.networkpolicy: false
admissionWebhooks:
  certManager:
    enabled: false
  autoGenerateCert:
    enabled: true
`
