package dotnet

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

// GitHub: https://github.com/dotnet/dotnet-docker/tree/main/samples
// Image:  https://mcr.microsoft.com/artifact/mar/dotnet/samples

// Microsoft publishes the ASP.NET Core sample as one multi-platform tag for each .NET version. The tag
// of .NET 10 has Linux for x86 and Arm plus Windows Server 2022, and the tag of .NET 11 is the first one
// with Windows Server 2025. So the image follows the operating system of the nodes, and there is no
// version flag: every combination that can be chosen exists.
const (
	imageRepository = "mcr.microsoft.com/dotnet/samples"
	tagDefault      = "aspnetapp-10.0"
	tagWindows2025  = "aspnetapp-11.0"
)

type Options struct {
	application.ApplicationOptions

	Arch           string
	OS             string
	Replicas       int
	WindowsVersion string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "dotnet",
			DefaultVersion: &application.LatestPrevious{
				Latest:   tagDefault,
				Previous: tagDefault,
			},
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
		},
		OS:             "linux",
		Replicas:       1,
		WindowsVersion: "2022",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "dotnet",
			Description: "ASP.NET Core sample app on Linux (x86 or Graviton) or Windows nodes",
			Aliases:     []string{"aspnet", "aspnetapp"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "arch",
					Description: "CPU architecture of the nodes that will run the pods: amd64 or arm64 (default is any)",
					// Not a list of choices, because the default is no choice at all.
					Validate: func(_ *cobra.Command, _ []string) error {
						switch options.Arch {
						case "", "amd64":
							return nil
						case "arm64":
							if options.OS == "windows" {
								return fmt.Errorf("%q flag cannot be %q with %q: Windows nodes are x86 only", "arch", "arm64", "--os windows")
							}
							return nil
						}
						return fmt.Errorf("--arch must be one of: amd64, arm64")
					},
				},
				Option: &options.Arch,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "os",
					Description: "operating system of the nodes that will run the pods",
				},
				Choices: []string{"linux", "windows"},
				Option:  &options.OS,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "number of replicas for the deployment",
				},
				Option: &options.Replicas,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "windows-version",
					Description: "Windows Server version of the nodes that will run the pods (only with --os windows)",
				},
				Choices: []string{"2022", "2025"},
				Option:  &options.WindowsVersion,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-dotnet",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// Image is the sample image for the operating system of the nodes.
func (o *Options) Image() string {
	if o.OS == "windows" && o.WindowsVersion == "2025" {
		return imageRepository + ":" + tagWindows2025
	}
	return imageRepository + ":" + tagDefault
}

// WindowsBuild is the value of the node label "node.kubernetes.io/windows-build" for the Windows Server version.
func (o *Options) WindowsBuild() string {
	if o.WindowsVersion == "2025" {
		return "10.0.26100"
	}
	return "10.0.20348"
}

// A Windows container image must match the Windows Server version of the node, so on Windows the
// Deployment selects nodes by build as well as by operating system. The node selector on the operating
// system is always set, because Windows nodes have no taint that keeps Linux Pods away.
const manifestTemplate = `---
apiVersion: apps/v1
kind: Deployment
metadata:
  namespace: {{ .Namespace }}
  name: dotnet
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: dotnet
  replicas: {{ .Replicas }}
{{- if eq .OS "windows" }}
  # Windows images are large; the first pull on a new node can take longer than the 10 minute default.
  progressDeadlineSeconds: 1800
{{- end }}
  template:
    metadata:
      labels:
        app.kubernetes.io/name: dotnet
    spec:
      nodeSelector:
        kubernetes.io/os: {{ .OS }}
{{- if .Arch }}
        kubernetes.io/arch: {{ .Arch }}
{{- end }}
{{- if eq .OS "windows" }}
        node.kubernetes.io/windows-build: "{{ .WindowsBuild }}"
      # The taint that eksdemo puts on Windows node groups, so that Linux Pods stay off them.
      tolerations:
      - key: os
        operator: Equal
        value: windows
        effect: NoSchedule
{{- end }}
      containers:
      - name: aspnetapp
        image: {{ .Image }}
        ports:
        - name: http
          containerPort: 8080
        readinessProbe:
          httpGet:
            path: /healthz
            port: http
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            memory: 256Mi
---
apiVersion: v1
kind: Service
metadata:
  namespace: {{ .Namespace }}
  name: dotnet
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
spec:
  ports:
    - port: 80
      targetPort: http
      protocol: TCP
  type: {{ .ServiceType }}
  selector:
    app.kubernetes.io/name: dotnet
{{- if .IngressHost }}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  namespace: {{ .Namespace }}
  name: dotnet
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
              name: dotnet
              port:
                number: 80
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: dotnet-tls
  {{- end }}
{{- end }}
`
