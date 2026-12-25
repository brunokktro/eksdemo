package longhorn

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://longhorn.io/docs/
// GitHub:  https://github.com/longhorn/longhorn
// Helm:    https://github.com/longhorn/longhorn/tree/master/chart
// Repo:    docker.io/longhornio/longhorn-manager
// Version: Latest is Chart 1.13.1, App v1.13.1 (as of 12/24/26)

type Options struct {
	application.ApplicationOptions

	Replicas int
}

// Longhorn keeps the replicas of a volume on the disks of the nodes and attaches a volume to a Pod with iSCSI.
// The Amazon Linux 2023 nodes of EKS do not have the iSCSI initiator, so this application is two releases: a
// DaemonSet that installs and starts it on every node, and then the chart of Longhorn.
func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			Namespace: "longhorn-system",
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "1.13.1",
				Latest:        "v1.13.1",
				PreviousChart: "1.13.0",
				Previous:      "v1.13.0",
			},
			// The names of the service accounts are fixed in the chart.
			DisableServiceAccountFlag: true,
		},
		Replicas: 3,
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "longhorn",
			Description: "Distributed block storage on the disks of the nodes: volumes with replicas on several nodes",
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "number of copies of each volume, each on a different node",
				},
				Option: &options.Replicas,
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.Sequence{
				Installers: []application.Installer{
					&installer.ManifestInstaller{
						AppName:          "longhorn-iscsi",
						ResourceTemplate: &template.TextTemplate{Template: iscsiTemplate},
					},
					&installer.HelmInstaller{
						ChartName:      "longhorn",
						ReleaseName:    "longhorn",
						RepositoryURL:  "https://charts.longhorn.io",
						ValuesTemplate: &template.TextTemplate{Template: valuesTemplate},
						Wait:           true,
					},
				},
			},
			After: cleanup,
		},

		Options: options,
	}
}

// PreInstall stops on EKS Auto Mode: its nodes run Bottlerocket, where no package can be installed, so the
// iSCSI initiator that Longhorn needs cannot be put on them.
func (o *Options) PreInstall() error {
	if application.IsAutoMode(o.Cluster) {
		return fmt.Errorf("cluster %q runs EKS Auto Mode. Longhorn attaches its volumes with iSCSI, which has to be "+
			"installed on the nodes, and the nodes of Auto Mode do not take packages. Use a cluster with node groups "+
			"on Amazon Linux 2023. Auto Mode has block storage built in, with Amazon EBS", o.ClusterName)
	}
	if o.Replicas < 1 {
		return fmt.Errorf("--replicas must be 1 or more")
	}

	return nil
}

// One Pod per node. Its init container enters the mount namespace of the node, installs the package of the
// iSCSI initiator if it is not there, starts its service and loads the kernel module. The image is busybox for its
// nsenter: the shell and the commands that run are the ones of the node. The second container does
// nothing: it keeps the Pod, so that a node that joins later gets the same.
const iscsiTemplate = `---
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: longhorn-iscsi
  namespace: {{ .Namespace }}
spec:
  selector:
    matchLabels:
      app: longhorn-iscsi
  template:
    metadata:
      labels:
        app: longhorn-iscsi
    spec:
      hostPID: true
      nodeSelector:
        kubernetes.io/os: linux
      tolerations:
      - operator: Exists
      initContainers:
      - name: install
        image: public.ecr.aws/docker/library/busybox:stable
        securityContext:
          privileged: true
        command:
        - nsenter
        - -t
        - "1"
        - -m
        - --
        - /bin/sh
        - -c
        - |
          set -e
          rpm -q iscsi-initiator-utils >/dev/null 2>&1 || dnf install -y iscsi-initiator-utils
          systemctl enable --now iscsid
          modprobe iscsi_tcp
          echo "iscsid is $(systemctl is-active iscsid), module: $(lsmod | grep -c '^iscsi_tcp')"
      containers:
      - name: pause
        image: public.ecr.aws/eks-distro/kubernetes/pause:3.7
        resources:
          requests:
            cpu: 5m
            memory: 8Mi
`

// What differs from the chart as it comes:
//
//   - The StorageClass "longhorn" is not made the default one of the cluster: a demo adds Longhorn next to what the
//     cluster has, and a volume asks for it by name.
//   - A Pod whose node is gone is deleted by Longhorn, so that its Deployment or StatefulSet starts it on another
//     node with the same volume. As the chart comes, the Pod stays, waiting for a node that does not come back.
//   - The uninstall is allowed. Longhorn refuses to be uninstalled unless a setting says so, because the
//     uninstall deletes every volume. A demo cluster is made to be taken down.
//   - One replica of the UI and of the CSI components instead of two and three.
const valuesTemplate = `---
persistence:
  defaultClass: false
  defaultClassReplicaCount: {{ .Replicas }}
defaultSettings:
  defaultReplicaCount: {{ .Replicas }}
  nodeDownPodDeletionPolicy: delete-both-statefulset-and-deployment-pod
  deletingConfirmationFlag: true
longhornUI:
  replicas: 1
csi:
  attacherReplicaCount: 1
  provisionerReplicaCount: 1
  resizerReplicaCount: 1
  snapshotterReplicaCount: 1
`
