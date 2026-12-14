package windows_iis

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:  https://docs.aws.amazon.com/eks/latest/userguide/windows-support.html
// Image: https://mcr.microsoft.com/product/windows/servercore/iis

func NewApp() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "windows-iis",
			Description: "Example IIS web server on Windows nodes",
			Aliases:     []string{"iis", "windows"},
		},

		Flags: flags,

		Installer: &installer.ManifestInstaller{
			AppName: "example-windows-iis",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// The container image must match the Windows Server version of the node, so the Deployment
// selects nodes by OS and by Windows build, and the image tag follows the same version.
const manifestTemplate = `---
apiVersion: apps/v1
kind: Deployment
metadata:
  namespace: {{ .Namespace }}
  name: windows-iis
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: windows-iis
  replicas: {{ .Replicas }}
  # Windows images are large; the first pull on a new node can take longer than the 10 minute default.
  progressDeadlineSeconds: 1800
  template:
    metadata:
      labels:
        app.kubernetes.io/name: windows-iis
    spec:
      nodeSelector:
        kubernetes.io/os: windows
        node.kubernetes.io/windows-build: {{ if eq .WindowsVersion "2025" }}"10.0.26100"{{ else }}"10.0.20348"{{ end }}
      # The taint that eksdemo puts on Windows node groups, so that Linux Pods stay off them.
      tolerations:
      - key: os
        operator: Equal
        value: windows
        effect: NoSchedule
      containers:
      - name: iis
        image: mcr.microsoft.com/windows/servercore/iis:windowsservercore-ltsc{{ .WindowsVersion }}
        ports:
        - containerPort: 80
        resources:
          requests:
            cpu: 500m
            memory: 512Mi
---
apiVersion: v1
kind: Service
metadata:
  namespace: {{ .Namespace }}
  name: windows-iis
spec:
  ports:
    - port: 80
      targetPort: 80
      protocol: TCP
  type: ClusterIP
  selector:
    app.kubernetes.io/name: windows-iis
`
