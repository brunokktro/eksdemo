package nginx

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://kubernetes.github.io/ingress-nginx/
// GitHub:  https://github.com/kubernetes/ingress-nginx
// Helm:    https://github.com/kubernetes/ingress-nginx/tree/main/charts/ingress-nginx
// Repo:    registry.k8s.io/ingress-nginx/controller
// Version: Latest is Chart 4.15.1, App v1.15.1 (as of 12/11/26)

func NewApp() *application.Application {
	app := &application.Application{
		Command: cmd.Command{
			Parent:      "ingress",
			Name:        "nginx",
			Description: "Ingress NGINX Controller",
		},

		Installer: &installer.HelmInstaller{
			ChartName: "ingress-nginx",
			// The install returns when the Pods are ready. The next step of a demo creates objects that the admission
			// webhook of this application has to answer for, and a webhook with no Pod behind it refuses them.
			Wait:          true,
			ReleaseName:   "ingress-nginx",
			RepositoryURL: "https://kubernetes.github.io/ingress-nginx",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
		},
	}
	app.Options, app.Flags = newOptions()

	return app
}

// Service annoations from: https://kubernetes.github.io/ingress-nginx/deploy/#aws
// Added `service.beta.kubernetes.io/aws-load-balancer-scheme: internet-facing` annotation
// Because the new AWS LB Controller webhook will default to an internal load balancer
const valuesTemplate = `---
controller:
  image:
    tag: {{ .Version }}
  replicaCount: {{ .Replicas }}
  service:
    annotations:
      service.beta.kubernetes.io/aws-load-balancer-backend-protocol: tcp
      service.beta.kubernetes.io/aws-load-balancer-cross-zone-load-balancing-enabled: "true"
      service.beta.kubernetes.io/aws-load-balancer-scheme: internet-facing
      service.beta.kubernetes.io/aws-load-balancer-type: nlb
    externalTrafficPolicy: Local
serviceAccount:
  name: {{ .ServiceAccount }}
`
