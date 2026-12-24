package ambient

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://istio.io/latest/docs/ambient/getting-started/
// Repo: ghcr.io/stefanprodan/podinfo

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "ambient",
			Description: "Three small services to put in a service mesh: a client, a frontend and a backend",
			Aliases:     []string{"mesh"},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-ambient",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "ambient",
		},
	}
}

// Three Deployments of the same image, each with a service account of its own, because the identity that a mesh
// gives to a workload is its service account. The frontend calls the backend when it gets a POST on /echo, so one
// request from the client crosses two hops. The image has curl, so the client needs no image of its own.
//
// Nothing here knows about a mesh: the namespace has no label and the Pods have no sidecar. The demo adds the
// namespace to the mesh afterwards, with the Pods running.
const manifestTemplate = `---
{{- range $name := list "client" "frontend" "backend" }}
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: {{ $name }}
  template:
    metadata:
      labels:
        app: {{ $name }}
    spec:
      serviceAccountName: {{ $name }}
      containers:
      - name: podinfo
        image: ghcr.io/stefanprodan/podinfo:{{ $.Version }}
        command:
        - ./podinfo
        - --port=9898
        {{- if eq $name "frontend" }}
        - --backend-url=http://backend:9898/echo
        {{- end }}
        ports:
        - name: http
          containerPort: 9898
        readinessProbe:
          httpGet:
            path: /readyz
            port: http
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
---
{{- end }}
{{- range $name := list "frontend" "backend" }}
apiVersion: v1
kind: Service
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
spec:
  type: ClusterIP
  selector:
    app: {{ $name }}
  ports:
  - name: http
    port: 9898
    targetPort: http
---
{{- end }}
`
