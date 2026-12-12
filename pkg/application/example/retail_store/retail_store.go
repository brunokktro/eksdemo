package retail_store

import (
	_ "embed"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// GitHub:   https://github.com/aws-containers/retail-store-sample-app
// Manifest: https://github.com/aws-containers/retail-store-sample-app/releases/download/v1.6.3/kubernetes.yaml
// Repo:     https://gallery.ecr.aws/aws-containers/retail-store-sample-ui

// Version is the release of the Retail Store Sample App that manifest.yaml was taken from.
const Version = "1.6.3"

// manifest.yaml is the kubernetes.yaml of the release above with four changes, and nothing else:
//
//  1. The "ui" Service takes its type and annotations from the flags of this command. Upstream always
//     creates an internet-facing load balancer; here the default is ClusterIP, like the other examples.
//  2. An Ingress for the "ui" Service is added when --ingress-host is set.
//  3. Redis is pulled from the Docker Official Images mirror on Amazon ECR Public instead of Docker Hub,
//     which limits anonymous pulls. It is the same image.
//  4. Every Pod selects Linux nodes. Windows nodes have no taint, and on a cluster that has them half of
//     the store was scheduled there and never started.
//
// The Helm chart "retail-store-sample-chart" is not used because its last version (0.8.5) installs an
// old release of the application. To move to a new release, download its kubernetes.yaml, apply the
// four changes again and update Version. The tests in this package fail when a change is missing.
//
// The database passwords in the manifest are the sample values of the upstream release. All data lives
// in the cluster, in Pods without volumes, and is lost when the Pods are replaced.
//
//go:embed manifest.yaml
var manifestTemplate string

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "retail-store",
			Description: "Retail Store Sample App (online store with 5 microservices)",
			Aliases:     []string{"retailstore", "retail"},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-retail-store",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: &application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "retail-store",
			DefaultVersion: &application.LatestPrevious{
				Latest:   Version,
				Previous: Version,
			},
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
		},
	}
}
