package crossplane_webapp

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs: https://docs.crossplane.io/latest/composition/composite-resource-definitions/
// Docs: https://docs.crossplane.io/latest/composition/compositions/
// Docs: https://github.com/crossplane-contrib/function-go-templating

type Options struct {
	application.ApplicationOptions

	APIStyle          string
	TemplatingVersion string
	AutoReadyVersion  string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "default",
		},
		APIStyle:          "v2",
		TemplatingVersion: "v0.13.3",
		AutoReadyVersion:  "v0.7.5",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "crossplane-webapp",
			Description: "WebApp API built with Crossplane: Deployment, Service and an optional S3 bucket",
			Aliases:     []string{"xpwebapp"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-crossplane-2",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Crossplane 2 with the AWS provider family",
					Message:  "this example needs Crossplane 2 and its AWS providers: please install \"crossplane-core\" and \"crossplane-s3-provider\" first",
					Group:    "aws.m.upbound.io",
					Resource: "clusterproviderconfigs",
					Version:  "v1beta1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "api-style",
					Description: "v2: a namespaced WebApp with namespaced resources behind it. " +
						"v1: the Crossplane 1 way, a claim in front of cluster-scoped resources",
				},
				Option:  &options.APIStyle,
				Choices: []string{"v1", "v2"},
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-crossplane-webapp",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// What the manifest installs, in the order a platform team would build it:
//
//  1. Two composition functions: one renders templates, one marks the result ready.
//  2. A ClusterRole that lets Crossplane manage Deployments and Services. Crossplane 2 composes any Kubernetes
//     resource, and it is given the right to do so through this aggregated role.
//  3. The CompositeResourceDefinition: the new API, kind WebApp, namespaced, with no claim in between.
//  4. The Composition: what a WebApp becomes. The S3 bucket is a namespaced managed resource, created only when
//     an instance asks for it. Its name carries the account and the Region because bucket names are global.
//
// With --api-style v1 the same API is built the way Crossplane 1 does it, in a group of its own: a namespaced
// claim (WebApp) in front of a cluster-scoped composite resource (XWebApp), and a cluster-scoped Bucket. Crossplane 2 keeps running this kind of API, which is what an upgrade from 1 relies on.
//
// The templates of the function use [[ ]] as delimiters, so that they do not collide with the ones of eksdemo.
const manifestTemplate = `---
apiVersion: pkg.crossplane.io/v1
kind: Function
metadata:
  name: function-go-templating
spec:
  package: xpkg.crossplane.io/crossplane-contrib/function-go-templating:{{ .TemplatingVersion }}
---
apiVersion: pkg.crossplane.io/v1
kind: Function
metadata:
  name: function-auto-ready
spec:
  package: xpkg.crossplane.io/crossplane-contrib/function-auto-ready:{{ .AutoReadyVersion }}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: eksdemo-webapp-composed-resources
  labels:
    rbac.crossplane.io/aggregate-to-crossplane: "true"
rules:
- apiGroups: ["apps"]
  resources: ["deployments"]
  verbs: ["*"]
- apiGroups: [""]
  resources: ["services"]
  verbs: ["*"]
{{- if eq .APIStyle "v2" }}
---
apiVersion: apiextensions.crossplane.io/v2
kind: CompositeResourceDefinition
metadata:
  name: webapps.eksdemo.io
spec:
  scope: Namespaced
  group: eksdemo.io
  names:
    kind: WebApp
    plural: webapps
  versions:
  - name: v1alpha1
    served: true
    referenceable: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              image:
                type: string
                default: public.ecr.aws/nginx/nginx:stable
              replicas:
                type: integer
                default: 2
                minimum: 1
                maximum: 10
              port:
                type: integer
                default: 80
              bucket:
                type: object
                default: {}
                properties:
                  enabled:
                    type: boolean
                    default: false
          status:
            type: object
            properties:
              availableReplicas:
                type: integer
              clusterIP:
                type: string
              bucketName:
                type: string
---
apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: webapp.eksdemo.io
spec:
  compositeTypeRef:
    apiVersion: eksdemo.io/v1alpha1
    kind: WebApp
  mode: Pipeline
  pipeline:
  - step: render
    functionRef:
      name: function-go-templating
    input:
      apiVersion: gotemplating.fn.crossplane.io/v1beta1
      kind: GoTemplate
      source: Inline
      delims:
        left: "[["
        right: "]]"
      inline:
        template: |
          [[- $xr := .observed.composite.resource ]]
          [[- $name := $xr.metadata.name ]]
          [[- $deployment := getComposedResource . "deployment" ]]
          [[- $service := getComposedResource . "service" ]]
          [[- $bucket := getComposedResource . "bucket" ]]
          [[- $available := 0 ]]
          [[- if $deployment ]][[ $available = dig "status" "availableReplicas" 0 $deployment | int ]][[ end ]]
          ---
          apiVersion: apps/v1
          kind: Deployment
          metadata:
            name: [[ $name ]]
            labels:
              app: [[ $name ]]
            annotations:
              [[ setResourceNameAnnotation "deployment" ]]
              gotemplating.fn.crossplane.io/ready: "[[ if eq $available (int $xr.spec.replicas) ]]True[[ else ]]False[[ end ]]"
          spec:
            replicas: [[ $xr.spec.replicas ]]
            selector:
              matchLabels:
                app: [[ $name ]]
            template:
              metadata:
                labels:
                  app: [[ $name ]]
              spec:
                containers:
                - name: web
                  image: [[ $xr.spec.image ]]
                  ports:
                  - containerPort: [[ $xr.spec.port ]]
          ---
          apiVersion: v1
          kind: Service
          metadata:
            name: [[ $name ]]
            annotations:
              [[ setResourceNameAnnotation "service" ]]
              gotemplating.fn.crossplane.io/ready: "[[ if $service ]]True[[ else ]]False[[ end ]]"
          spec:
            type: ClusterIP
            selector:
              app: [[ $name ]]
            ports:
            - port: 80
              targetPort: [[ $xr.spec.port ]]
          [[- if $xr.spec.bucket.enabled ]]
          ---
          apiVersion: s3.aws.m.upbound.io/v1beta1
          kind: Bucket
          metadata:
            name: [[ $name ]]-assets
            annotations:
              [[ setResourceNameAnnotation "bucket" ]]
              crossplane.io/external-name: [[ $name ]]-assets-{{ .Account }}-{{ .Region }}
          spec:
            forProvider:
              region: {{ .Region }}
              forceDestroy: true
            providerConfigRef:
              kind: ClusterProviderConfig
              name: default
          [[- end ]]
          ---
          apiVersion: eksdemo.io/v1alpha1
          kind: WebApp
          status:
            availableReplicas: [[ $available ]]
            [[- if $service ]]
            clusterIP: [[ dig "spec" "clusterIP" "" $service | quote ]]
            [[- end ]]
            [[- if $bucket ]]
            bucketName: [[ dig "metadata" "annotations" "crossplane.io/external-name" "" $bucket | quote ]]
            [[- end ]]
  - step: ready
    functionRef:
      name: function-auto-ready
{{- else }}
---
apiVersion: apiextensions.crossplane.io/v1
kind: CompositeResourceDefinition
metadata:
  name: xwebapps.legacy.eksdemo.io
spec:
  group: legacy.eksdemo.io
  names:
    kind: XWebApp
    plural: xwebapps
  claimNames:
    kind: WebApp
    plural: webapps
  versions:
  - name: v1alpha1
    served: true
    referenceable: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              image:
                type: string
                default: public.ecr.aws/nginx/nginx:stable
              replicas:
                type: integer
                default: 2
                minimum: 1
                maximum: 10
              port:
                type: integer
                default: 80
              bucket:
                type: object
                default: {}
                properties:
                  enabled:
                    type: boolean
                    default: false
          status:
            type: object
            properties:
              availableReplicas:
                type: integer
              clusterIP:
                type: string
              bucketName:
                type: string
---
apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: xwebapp.legacy.eksdemo.io
spec:
  compositeTypeRef:
    apiVersion: legacy.eksdemo.io/v1alpha1
    kind: XWebApp
  mode: Pipeline
  pipeline:
  - step: render
    functionRef:
      name: function-go-templating
    input:
      apiVersion: gotemplating.fn.crossplane.io/v1beta1
      kind: GoTemplate
      source: Inline
      delims:
        left: "[["
        right: "]]"
      inline:
        template: |
          [[- $xr := .observed.composite.resource ]]
          [[- $name := $xr.spec.claimRef.name ]]
          [[- $namespace := $xr.spec.claimRef.namespace ]]
          [[- $deployment := getComposedResource . "deployment" ]]
          [[- $service := getComposedResource . "service" ]]
          [[- $bucket := getComposedResource . "bucket" ]]
          [[- $available := 0 ]]
          [[- if $deployment ]][[ $available = dig "status" "availableReplicas" 0 $deployment | int ]][[ end ]]
          ---
          apiVersion: apps/v1
          kind: Deployment
          metadata:
            name: [[ $name ]]
            namespace: [[ $namespace ]]
            labels:
              app: [[ $name ]]
            annotations:
              [[ setResourceNameAnnotation "deployment" ]]
              gotemplating.fn.crossplane.io/ready: "[[ if eq $available (int $xr.spec.replicas) ]]True[[ else ]]False[[ end ]]"
          spec:
            replicas: [[ $xr.spec.replicas ]]
            selector:
              matchLabels:
                app: [[ $name ]]
            template:
              metadata:
                labels:
                  app: [[ $name ]]
              spec:
                containers:
                - name: web
                  image: [[ $xr.spec.image ]]
                  ports:
                  - containerPort: [[ $xr.spec.port ]]
          ---
          apiVersion: v1
          kind: Service
          metadata:
            name: [[ $name ]]
            namespace: [[ $namespace ]]
            annotations:
              [[ setResourceNameAnnotation "service" ]]
              gotemplating.fn.crossplane.io/ready: "[[ if $service ]]True[[ else ]]False[[ end ]]"
          spec:
            type: ClusterIP
            selector:
              app: [[ $name ]]
            ports:
            - port: 80
              targetPort: [[ $xr.spec.port ]]
          [[- if $xr.spec.bucket.enabled ]]
          ---
          apiVersion: s3.aws.upbound.io/v1beta2
          kind: Bucket
          metadata:
            name: [[ $xr.metadata.name ]]-assets
            annotations:
              [[ setResourceNameAnnotation "bucket" ]]
              crossplane.io/external-name: [[ $name ]]-[[ $namespace ]]-assets-{{ .Account }}-{{ .Region }}
          spec:
            forProvider:
              region: {{ .Region }}
              forceDestroy: true
            providerConfigRef:
              name: default
          [[- end ]]
          ---
          apiVersion: legacy.eksdemo.io/v1alpha1
          kind: XWebApp
          status:
            availableReplicas: [[ $available ]]
            [[- if $service ]]
            clusterIP: [[ dig "spec" "clusterIP" "" $service | quote ]]
            [[- end ]]
            [[- if $bucket ]]
            bucketName: [[ dig "metadata" "annotations" "crossplane.io/external-name" "" $bucket | quote ]]
            [[- end ]]
  - step: ready
    functionRef:
      name: function-auto-ready
{{- end }}
`
