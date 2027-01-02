package gitea

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

// Docs:    https://docs.gitea.com/
// GitHub:  https://github.com/go-gitea/gitea
// Helm:    https://gitea.com/gitea/helm-gitea
// Repo:    docker.gitea.com/gitea
// Version: Latest stable Chart is 12.7.0, Gitea 1.27.0 (as of 01/02/27). Chart 13 is a release candidate.

const releaseName = "gitea"

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "12.7.0",
				Latest:        "1.27.0",
				PreviousChart: "12.6.0",
				Previous:      "1.26.1",
			},
			DisableServiceAccountFlag:    true,
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "gitea",
		},
		AdminUser: "gitea_admin",
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "gitea",
			Description: "Git service in the cluster: repositories for a GitOps demo with no account anywhere",
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "admin-pass",
					Description: "password of the administrator, 8 characters or more",
					Required:    true,
					Shorthand:   "P",
					Validate: func(_ *cobra.Command, _ []string) error {
						if len(options.AdminPassword) < 8 {
							return fmt.Errorf("the password has %d characters, and Gitea asks for 8 or more", len(options.AdminPassword))
						}
						return nil
					},
				},
				Option: &options.AdminPassword,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "admin-user",
					Description: "name of the administrator (\"admin\" is reserved by Gitea)",
					Validate: func(_ *cobra.Command, _ []string) error {
						if options.AdminUser == "admin" {
							return fmt.Errorf("%q is a name that Gitea keeps for itself: choose another one", "admin")
						}
						return nil
					},
				},
				Option: &options.AdminUser,
			},
		},

		Installer: &installer.HelmInstaller{
			ChartName:     "gitea",
			ReleaseName:   releaseName,
			RepositoryURL: "https://dl.gitea.com/charts/",
			ValuesTemplate: &template.TextTemplate{
				Template: valuesTemplate,
			},
			// The install returns when Gitea answers: a demo creates a repository right after.
			Wait: true,
		},

		Options: options,
	}
}

type Options struct {
	application.ApplicationOptions

	AdminPassword string
	AdminUser     string
}

// RootURL is the address that Gitea shows in its pages and in the clone URL of a repository. With an Ingress
// it is the host name. Without one it is the name of the Service, which is what Argo CD or Flux in the same
// cluster clone from.
func (o *Options) RootURL() string {
	if o.IngressHost != "" {
		return "https://" + o.IngressHost + "/"
	}
	return fmt.Sprintf("http://%s-http.%s.svc.cluster.local:3000/", releaseName, o.Namespace)
}

// The chart is made for a Gitea of many Pods, with a PostgreSQL cluster and a Valkey cluster next to it: 11
// Pods for a demo. This is the one Pod configuration of its README: SQLite on the volume, and the cache, the
// sessions and the queue in the Pod.
//
// Three things are not the defaults of the chart:
//   - The Service of the web page has a cluster address. The chart makes it headless, and a load balancer
//     cannot be of a headless Service.
//   - The volume claim is deleted with the release. The chart tells Helm to keep it.
//   - The strategy is Recreate: the volume can be in one Pod at a time.
//
// https://gitea.com/gitea/helm-gitea/src/branch/main/values.yaml
const valuesTemplate = `---
fullnameOverride: {{ "` + releaseName + `" }}
image:
  tag: {{ .Version }}
strategy:
  type: Recreate
postgresql-ha:
  enabled: false
postgresql:
  enabled: false
valkey-cluster:
  enabled: false
valkey:
  enabled: false
persistence:
  enabled: true
  annotations:
    helm.sh/resource-policy: null
test:
  enabled: false
gitea:
  admin:
    username: {{ .AdminUser }}
    password: {{ .AdminPassword | quote }}
    email: {{ .AdminUser }}@example.com
    passwordMode: keepUpdated
  config:
    server:
      ROOT_URL: {{ .RootURL }}
    database:
      DB_TYPE: sqlite3
    session:
      PROVIDER: memory
    cache:
      ADAPTER: memory
    queue:
      TYPE: level
    service:
      DISABLE_REGISTRATION: true
service:
  http:
    type: {{ .ServiceType }}
    clusterIP: ""
    annotations:
      {{- .ServiceAnnotations | nindent 6 }}
{{- if .IngressHost }}
ingress:
  enabled: true
  className: {{ .IngressClass }}
  annotations:
    {{- .IngressAnnotations | nindent 4 }}
  hosts:
  - host: {{ .IngressHost }}
    paths:
    - path: /
  tls:
  - hosts:
    - {{ .IngressHost }}
{{- if ne .IngressClass "alb" }}
    secretName: gitea-tls
{{- end }}
{{- end }}
`
