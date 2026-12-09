package windows_iis

import (
	"github.com/awslabs/eksdemo/pkg/application"
	"github.com/awslabs/eksdemo/pkg/cmd"
	"github.com/awslabs/eksdemo/pkg/installer"
	"github.com/awslabs/eksdemo/pkg/template"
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
  template:
    metadata:
      labels:
        app.kubernetes.io/name: windows-iis
    spec:
      nodeSelector:
        kubernetes.io/os: windows
        node.kubernetes.io/windows-build: {{ if eq .WindowsVersion "2025" }}"10.0.26100"{{ else }}"10.0.20348"{{ end }}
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
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
spec:
  ports:
    - port: 80
      targetPort: 80
      protocol: TCP
  type: {{ .ServiceType }}
  selector:
    app.kubernetes.io/name: windows-iis
{{- if .IngressHost }}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  namespace: {{ .Namespace }}
  name: windows-iis
  annotations:
   {{- .IngressAnnotations | nindent 4 }}
spec:
  ingressClassName: {{ .IngressClass }}
  rules:
    - host: {{ .IngressHost }}
      http:
        paths:
        - path: /
          pathType: Prefix
          backend:
            service:
              name: windows-iis
              port:
                number: 80
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: windows-iis-tls
  {{- end }}
{{- end }}
`
