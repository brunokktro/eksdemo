package longhorn

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://longhorn.io/docs/latest/high-availability/node-failure/
// Repo: public.ecr.aws/docker/library/busybox

type Options struct {
	application.ApplicationOptions

	Size string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "stable",
				Previous: "stable",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "longhorn-demo",
		},
		Size: "1Gi",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "longhorn",
			Description: "A Pod that writes a line a second to a Longhorn volume, to lose its node and keep its data",
			Aliases:     []string{"volume"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-longhorn",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Longhorn",
					Message:  "please install \"longhorn\" first",
					Group:    "longhorn.io",
					Resource: "volumes",
					Version:  "v1beta2",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "size",
					Description: "size of the volume",
				},
				Option: &options.Size,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-longhorn",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// A volume of the StorageClass "longhorn" and a Deployment of one Pod that appends a line to a file on it every
// second, with the time and the node it runs on. The file is the evidence of the demo: after the node of the Pod
// is terminated, the Pod starts on another node, and the lines written on the first one are still there.
const manifestTemplate = `---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: data
  namespace: {{ .Namespace }}
spec:
  storageClassName: longhorn
  accessModes:
  - ReadWriteOnce
  resources:
    requests:
      storage: {{ .Size }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: writer
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: writer
  template:
    metadata:
      labels:
        app: writer
    spec:
      terminationGracePeriodSeconds: 5
      containers:
      - name: writer
        image: public.ecr.aws/docker/library/busybox:{{ .Version }}
        env:
        - name: NODE
          valueFrom:
            fieldRef:
              fieldPath: spec.nodeName
        command:
        - sh
        - -c
        - while true; do echo "$(date -u +%H:%M:%S) written on $NODE" >> /data/lines.txt; sync; sleep 1; done
        resources:
          requests:
            cpu: 20m
            memory: 16Mi
        volumeMounts:
        - name: data
          mountPath: /data
      volumes:
      - name: data
        persistentVolumeClaim:
          claimName: data
`
