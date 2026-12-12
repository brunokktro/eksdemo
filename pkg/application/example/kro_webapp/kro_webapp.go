package kro_webapp

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://kro.run/docs/concepts/resource-group-definitions
// Docs: https://aws-controllers-k8s.github.io/community/reference/s3/v1alpha1/bucket/

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "kro-webapp",
			Description: "WebApp API built with kro: Deployment, Service and an optional S3 bucket through ACK",
			Aliases:     []string{"krowebapp"},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-kro-webapp",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "default",
		},
	}
}

// The ResourceGraphDefinition creates a new API, kind WebApp. The S3 bucket is only created when an
// instance asks for it, and its name carries the account and Region because bucket names are global.
const manifestTemplate = `---
apiVersion: kro.run/v1alpha1
kind: ResourceGraphDefinition
metadata:
  name: webapp.eksdemo
spec:
  schema:
    apiVersion: v1alpha1
    kind: WebApp
    spec:
      image: string | default="public.ecr.aws/nginx/nginx:stable"
      replicas: integer | default=2
      port: integer | default=80
      bucket:
        enabled: boolean | default=false
    status:
      availableReplicas: ${deployment.status.availableReplicas}
      clusterIP: ${service.spec.clusterIP}
  resources:
    - id: deployment
      template:
        apiVersion: apps/v1
        kind: Deployment
        metadata:
          name: ${schema.metadata.name}
          labels:
            app: ${schema.metadata.name}
        spec:
          replicas: ${schema.spec.replicas}
          selector:
            matchLabels:
              app: ${schema.metadata.name}
          template:
            metadata:
              labels:
                app: ${schema.metadata.name}
            spec:
              containers:
                - name: web
                  image: ${schema.spec.image}
                  ports:
                    - containerPort: ${schema.spec.port}
    - id: service
      template:
        apiVersion: v1
        kind: Service
        metadata:
          name: ${schema.metadata.name}
        spec:
          type: ClusterIP
          selector:
            app: ${schema.metadata.name}
          ports:
            - port: 80
              targetPort: ${schema.spec.port}
    - id: bucket
      includeWhen:
        - ${schema.spec.bucket.enabled}
      template:
        apiVersion: s3.services.k8s.aws/v1alpha1
        kind: Bucket
        metadata:
          name: ${schema.metadata.name}-assets
        spec:
          name: ${schema.metadata.name}-assets-{{ .Account }}-{{ .Region }}
`
