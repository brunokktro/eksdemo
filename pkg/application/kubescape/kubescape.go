package kubescape

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://kubescape.io/docs/operator/
// GitHub:  https://github.com/kubescape/helm-charts
// Helm:    https://github.com/kubescape/helm-charts/tree/main/charts/kubescape-operator
// Repo:    quay.io/kubescape/kubescape
// Version: Latest is Chart 1.43.0, App 1.43.0 (as of 12/24/26)

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "kubescape",
			Description: "Security posture of the cluster: every workload scanned against the hardening frameworks",
			Aliases:     []string{"kubescape-operator"},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "kubescape-operator",
				ReleaseName:   "kubescape",
				RepositoryURL: "https://kubescape.github.io/helm-charts",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
			},
			After: cleanup,
		},

		Options: &application.ApplicationOptions{
			Namespace: "kubescape",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.43.0",
				Latest:        "1.43.0",
				PreviousChart: "1.42.0",
				Previous:      "1.42.0",
			},
			// The names of the service accounts are fixed in the chart.
			DisableServiceAccountFlag: true,
		},
	}
}

// The chart of Kubescape turns on everything by default: configuration scans, image vulnerability scans, an
// agent on every node that watches the containers, network policy suggestions. This application is the first of
// those, which is what a posture demo shows, and nothing that needs a node agent or a volume:
//
//   - configurationScan only. A scan runs on the schedule of the chart, and a demo asks for one right away with
//     "kubectl -n kubescape create job --from=cronjob/kubescape-scheduler <name>". continuousScan stays off: in
//     the validation of this application a changed workload had no new result 2.5 minutes later with it on, so
//     the demo does not depend on it;
//   - no persistence: the results live in memory, in the storage component of Kubescape. A cluster with no default
//     StorageClass would otherwise leave it pending.
//
// Nothing is sent outside the cluster: no account and no server are set.
//
// The version of the application has to stay the one of the chart: the chart refuses to render when its own
// defaults do not carry the application version it was given.
const valuesTemplate = `---
clusterName: {{ .ClusterName }}
capabilities:
  configurationScan: enable
  continuousScan: disable
  nodeScan: disable
  vulnerabilityScan: disable
  relevancy: disable
  nodeSbomGeneration: disable
  runtimeObservability: disable
  networkPolicyService: disable
  networkEventsStreaming: disable
  nodeProfileService: disable
  admissionController: disable
  httpDetection: disable
  seccompProfileService: disable
configurations:
  persistence: disable
`
