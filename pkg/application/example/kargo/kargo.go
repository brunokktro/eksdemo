package kargo

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// Docs: https://docs.kargo.io/user-guide/reference-docs/promotion-steps/argocd-update
// Repo: ghcr.io/stefanprodan/podinfo

// The Kargo Project of the example. Kargo keeps the objects of a Project in a namespace of the same name, which it
// creates and deletes itself.
const project = "kargo-demo"

var projectsGVR = schema.GroupVersionResource{Group: "kargo.akuity.io", Version: "v1alpha1", Resource: "projects"}

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "kargo",
			Description: "One image promoted across three stages (dev, staging, prod) by Kargo, each stage an Argo CD Application",
			Aliases:     []string{"promotion"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-argo-cd",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Argo CD",
					Message:  "please install \"argo-cd\" first",
					Group:    "argoproj.io",
					Resource: "applications",
					Version:  "v1alpha1",
				},
			},
			{
				Options: &resource.CommonOptions{
					Name: "check-for-kargo",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Kargo",
					Message:  "please install \"kargo\" first",
					Group:    "kargo.akuity.io",
					Resource: "projects",
					Version:  "v1alpha1",
				},
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.ManifestInstaller{
				AppName: "example-kargo",
				ResourceTemplate: &template.TextTemplate{
					Template: manifestTemplate,
				},
			},
			After: waitForKargo,
		},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			// The namespace of Argo CD: its Applications live there, and it is where Kargo looks for them. The
			// namespace of the Project cannot be the one of this release, because Kargo has to create it.
			Namespace: "argocd",
		},
	}
}

// waitForKargo returns when Kargo has removed the Project. The uninstall deletes the Project, and Kargo then
// removes its Stages, its Warehouse and its namespace, which takes a few seconds. An uninstall of Kargo right
// after this one, as a script or an agent does, would leave them with nobody to finish the removal.
func waitForKargo(options application.Options) error {
	client, err := kubernetes.DynamicClient(options.Common().KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes dynamic client: %w", err)
	}

	return waitForProject(client, 5*time.Minute, 3*time.Second)
}

func waitForProject(client dynamic.Interface, timeout, interval time.Duration) error {
	fmt.Printf("Waiting for Kargo to remove the Project %q...\n", project)
	deadline := time.Now().Add(timeout)
	for {
		_, err := client.Resource(projectsGVR).Get(context.Background(), project, metav1.GetOptions{})
		// No Project, or no Kargo at all: nothing is left to wait for.
		if api_errors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to read the Kargo Project %q: %w", project, err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s Kargo has not removed the Project %q. Keep Kargo installed until it is gone: "+
				"see 'kubectl get project %s -o yaml'", timeout, project, project)
		}
		time.Sleep(interval)
	}
}

// What the example is:
//
//   - Three namespaces and three Argo CD Applications, one for each stage, with the chart of podinfo. An
//     Application has no automated sync: it changes when Kargo promotes something to its stage, so staging and
//     prod are empty until then. The annotation on each one is the consent Kargo asks for before a Stage may
//     change an Application.
//   - A Warehouse that watches the image of podinfo. It finds its four newest versions and makes a piece of
//     Freight of the newest one (seen in the runs: one Freight, not four).
//   - Three Stages in a row. dev takes Freight straight from the Warehouse, and by itself: it is the one Stage
//     with automatic promotion. staging takes only what was in dev, and prod only what was in staging.
//   - A PromotionTask, the same for the three: set the image tag of the Application of the stage and sync it. It
//     changes the Application in the cluster, with no Git repository to write to, so the example needs no
//     credential. Kargo documents this as the simple way, and a promotion that writes to Git as the real one.
//
// An Application has no finalizer on purpose: the namespaces are part of this release, so the uninstall removes
// what is in them, and an Application that waited for Argo CD could be left behind when Argo CD is uninstalled
// next.
//
// The expressions of Kargo are written between double braces after a dollar sign. This manifest goes through two
// template passes, so each one is written the way that survives both.
const manifestTemplate = `---
apiVersion: v1
kind: Namespace
metadata:
  name: kargo-demo-dev
---
apiVersion: v1
kind: Namespace
metadata:
  name: kargo-demo-staging
---
apiVersion: v1
kind: Namespace
metadata:
  name: kargo-demo-prod
{{- range $stage := list "dev" "staging" "prod" }}
---
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: podinfo-{{ $stage }}
  namespace: {{ $.Namespace }}
  annotations:
    kargo.akuity.io/authorized-stage: ` + project + `:{{ $stage }}
spec:
  project: default
  source:
    repoURL: https://stefanprodan.github.io/podinfo
    chart: podinfo
    targetRevision: {{ $.Version }}
    helm:
      values: |
        ui:
          message: "podinfo in {{ $stage }}"
  destination:
    server: https://kubernetes.default.svc
    namespace: kargo-demo-{{ $stage }}
{{- end }}
---
apiVersion: kargo.akuity.io/v1alpha1
kind: Project
metadata:
  name: ` + project + `
---
apiVersion: kargo.akuity.io/v1alpha1
kind: ProjectConfig
metadata:
  name: ` + project + `
  namespace: ` + project + `
spec:
  promotionPolicies:
  - stageSelector:
      name: dev
    autoPromotionEnabled: true
---
apiVersion: kargo.akuity.io/v1alpha1
kind: Warehouse
metadata:
  name: podinfo
  namespace: ` + project + `
spec:
  subscriptions:
  - image:
      repoURL: ghcr.io/stefanprodan/podinfo
      imageSelectionStrategy: SemVer
      discoveryLimit: 4
---
apiVersion: kargo.akuity.io/v1alpha1
kind: PromotionTask
metadata:
  name: promote
  namespace: ` + project + `
spec:
  steps:
  - uses: argocd-update
    config:
      apps:
      - name: podinfo-${{ "{{" }} {{ "{{ ctx.stage }}" | printf "%q" }} {{ "}}" }}
        namespace: {{ .Namespace }}
        sources:
        - repoURL: https://stefanprodan.github.io/podinfo
          chart: podinfo
          helm:
            images:
            - key: image.tag
              value: ${{ "{{" }} {{ "{{ imageFrom(\"ghcr.io/stefanprodan/podinfo\").Tag }}" | printf "%q" }} {{ "}}" }}
---
apiVersion: kargo.akuity.io/v1alpha1
kind: Stage
metadata:
  name: dev
  namespace: ` + project + `
spec:
  requestedFreight:
  - origin:
      kind: Warehouse
      name: podinfo
    sources:
      direct: true
  promotionTemplate:
    spec:
      steps:
      - task:
          name: promote
---
apiVersion: kargo.akuity.io/v1alpha1
kind: Stage
metadata:
  name: staging
  namespace: ` + project + `
spec:
  requestedFreight:
  - origin:
      kind: Warehouse
      name: podinfo
    sources:
      stages:
      - dev
  promotionTemplate:
    spec:
      steps:
      - task:
          name: promote
---
apiVersion: kargo.akuity.io/v1alpha1
kind: Stage
metadata:
  name: prod
  namespace: ` + project + `
spec:
  requestedFreight:
  - origin:
      kind: Warehouse
      name: podinfo
    sources:
      stages:
      - staging
  promotionTemplate:
    spec:
      steps:
      - task:
          name: promote
`
