package nopcommerce

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// GitHub: https://github.com/nopSolutions/nopCommerce
// Image:  https://hub.docker.com/r/nopcommerceteam/nopcommerce
// Docs:   https://docs.nopcommerce.com/en/installation-and-upgrading/installing-nopcommerce/installing-on-linux.html

// Version is the release of nopCommerce. The installer below fills the form of this release, so there is
// no version flag: a new release has to be run before it becomes the default.
const Version = "5.00.2"

type Options struct {
	application.ApplicationOptions

	AdminEmail    string
	AdminPassword string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			ExposeIngressAndLoadBalancer: true,
			Namespace:                    "nopcommerce",
			DefaultVersion: &application.LatestPrevious{
				Latest:   Version,
				Previous: Version,
			},
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
		},
		AdminEmail: "admin@example.com",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "nopcommerce",
			Description: "nopCommerce online store (.NET) with a PostgreSQL database and sample products",
			Aliases:     []string{"nop"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "admin-email",
					Description: "email of the store administrator, used to log in",
				},
				Option: &options.AdminEmail,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "admin-pass",
					Description: "password of the store administrator",
					Required:    true,
					Shorthand:   "P",
				},
				Option: &options.AdminPassword,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-nopcommerce",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// nopCommerce has no unattended installation: the first visit shows a form that asks for the database
// and the administrator, and the store only exists after that form is sent. The "install" container
// sends it, with the same fields a person would fill, and then asks for the restart that the form ends
// with. Nothing else is different from a manual installation.
//
// The store, its database and the installer are in ONE Pod on purpose. The answers of the form are kept
// in a file next to the application, and the database is in a volume of the Pod. In separate Pods, a new
// store Pod would show the form again in front of a database that is already filled, and the store would
// stay broken. In one Pod they start and end together: when the Pod is replaced, the store installs
// itself again, empty of orders but working. The annotation asks Karpenter and EKS Auto Mode not to
// replace the Pod while consolidating nodes.
//
// PostgreSQL listens only inside the Pod, so its sample password is not reachable from other Pods.
const manifestTemplate = `---
apiVersion: v1
kind: Secret
metadata:
  namespace: {{ .Namespace }}
  name: nopcommerce
stringData:
  admin-email: {{ .AdminEmail | quote }}
  admin-password: {{ .AdminPassword | quote }}
  db-password: nopCommerce_db_password
---
apiVersion: v1
kind: ConfigMap
metadata:
  namespace: {{ .Namespace }}
  name: nopcommerce-install
data:
  install.sh: |
    set -eu
    U=http://localhost

    # The form answers 200 while there is no store. When the store is installed and running, the same
    # address redirects to the home page (302). During the restart nothing answers.
    form() { curl -s -o /dev/null -w '%{http_code}' "$U/install"; }

    until (echo > /dev/tcp/localhost/5432) 2>/dev/null; do sleep 2; done
    until [ "$(form)" = 200 ] || [ "$(form)" = 302 ]; do sleep 3; done

    if [ "$(form)" = 200 ]; then
      echo "Sending the installation form of nopCommerce..."
      token=$(curl -fsS -c /tmp/cookies "$U/install" | tr '\n' ' ' |
        grep -o 'name="__RequestVerificationToken" type="hidden" value="[^"]*"' | head -n 1 |
        sed 's/.*value="//; s/"$//')

      cookie=$(awk '$6 == ".Nop.Antiforgery" { print $6 "=" $7 }' /tmp/cookies)

      # nopCommerce takes the address of the store from this request and writes it in the sample data
      # (the two banners of the home page link to it). So the request carries the host name that the
      # visitor will use, not "localhost" on port 80. Two details, both found on a real cluster:
      # the cookie of the form is passed by hand, because curl keeps it for "localhost" and does not
      # send it with another host name; and the scheme stays http. With an Ingress, TLS ends at the load
      # balancer and the store sees plain http: it writes http links, and the load balancer redirects
      # them to https. Telling nopCommerce about https was tried twice (X-Forwarded-Proto on the form,
      # and its proxy setting): the first made it refuse the form, with the second the store never
      # answered through the load balancer.
      curl -fsS -m 900 -o /tmp/result.html -H "Host: $STORE_HOST" -H "Cookie: $cookie" \
        --data-urlencode "__RequestVerificationToken=$token" \
        --data-urlencode "AdminEmail=$ADMIN_EMAIL" \
        --data-urlencode "AdminPassword=$ADMIN_PASSWORD" \
        --data-urlencode "ConfirmPassword=$ADMIN_PASSWORD" \
        --data-urlencode "Password=$DB_PASSWORD" \
        -d Country=US-en-US -d InstallSampleData=true -d SubscribeNewsletters=false \
        -d DataProvider=3 -d CreateDatabaseIfNotExists=true -d ConnectionStringRaw=false \
        -d ServerName=localhost -d DatabaseName=nopcommerce -d Username=postgres \
        -d IntegratedSecurity=false -d UseCustomCollation=false "$U/install"

      # The page that follows a good installation is the only one that asks for the restart.
      if ! grep -q restartapplication /tmp/result.html; then
        echo "The installation failed. Messages of the form:"
        tr '\n' ' ' < /tmp/result.html | grep -o '<div class="message-error[^>]*>.*</ul>' | sed 's/<[^>]*>/ /g' || true
        exit 1
      fi

      curl -s -o /dev/null "$U/install/restartapplication" || true
      echo "nopCommerce is installed. Waiting for the store to restart..."
    else
      echo "nopCommerce is already installed."
    fi

    # The file tells the readiness probe. The home page is not opened to check, on purpose: nopCommerce
    # keeps links and image addresses in a cache with the host name of the first visitor, and that has to
    # be the person who opens the store, not this script on "localhost".
    until [ "$(form)" = 302 ]; do sleep 3; done
    touch /app-data/.eksdemo-installed
    echo "The store is ready."

    exec sleep infinity
---
apiVersion: apps/v1
kind: Deployment
metadata:
  namespace: {{ .Namespace }}
  name: nopcommerce
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app.kubernetes.io/name: nopcommerce
  template:
    metadata:
      labels:
        app.kubernetes.io/name: nopcommerce
      annotations:
        karpenter.sh/do-not-disrupt: "true"
    spec:
      nodeSelector:
        kubernetes.io/os: linux
      initContainers:
      # App_Data is where nopCommerce writes its settings. It goes to a volume so that the settings are
      # still there after the restart that ends the installation.
      - name: app-data
        image: nopcommerceteam/nopcommerce:` + Version + `
        command: ["sh", "-c", "cp -a /app/App_Data/. /data/"]
        volumeMounts:
        - name: app-data
          mountPath: /data
      containers:
      - name: nopcommerce
        image: nopcommerceteam/nopcommerce:` + Version + `
        ports:
        - name: http
          containerPort: 80
        # Ready means installed: before that there is no store to show. The file is written by the
        # "install" container. The probe does not open a page, for the reason given in the install script.
        readinessProbe:
          exec:
            command: ["sh", "-c", "test -f /app/App_Data/.eksdemo-installed && nc -z localhost 80"]
          periodSeconds: 10
        resources:
          requests:
            cpu: 250m
            memory: 512Mi
        volumeMounts:
        - name: app-data
          mountPath: /app/App_Data
      - name: postgres
        image: public.ecr.aws/docker/library/postgres:17
        args: ["-c", "listen_addresses=localhost"]
        env:
        - name: POSTGRES_PASSWORD
          valueFrom:
            secretKeyRef:
              name: nopcommerce
              key: db-password
        - name: PGDATA
          value: /var/lib/postgresql/data/pgdata
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
        volumeMounts:
        - name: db
          mountPath: /var/lib/postgresql/data
      - name: install
        image: public.ecr.aws/nginx/nginx:stable
        command: ["bash", "/install/install.sh"]
        env:
        - name: ADMIN_EMAIL
          valueFrom:
            secretKeyRef:
              name: nopcommerce
              key: admin-email
        - name: ADMIN_PASSWORD
          valueFrom:
            secretKeyRef:
              name: nopcommerce
              key: admin-password
        - name: DB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: nopcommerce
              key: db-password
        # The address of the store: the host name of the Ingress, or the port-forward of the tutorial.
        - name: STORE_HOST
          value: {{ if .IngressHost }}{{ .IngressHost }}{{ else }}localhost:8080{{ end }}
        resources:
          requests:
            cpu: 10m
            memory: 16Mi
        volumeMounts:
        - name: install
          mountPath: /install
        - name: app-data
          mountPath: /app-data
      volumes:
      - name: app-data
        emptyDir: {}
      - name: db
        emptyDir: {}
      - name: install
        configMap:
          name: nopcommerce-install
---
apiVersion: v1
kind: Service
metadata:
  namespace: {{ .Namespace }}
  name: nopcommerce
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
spec:
  ports:
    - port: 80
      targetPort: http
      protocol: TCP
  type: {{ .ServiceType }}
  selector:
    app.kubernetes.io/name: nopcommerce
{{- if .IngressHost }}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  namespace: {{ .Namespace }}
  name: nopcommerce
  annotations:
    {{- .IngressAnnotations | nindent 4 }}
  {{- if eq .IngressClass "alb" }}
    # A file, not a page: the health check comes with the IP address of the Pod as the host name, and a
    # page would put that address in the cache of links (see the install script).
    alb.ingress.kubernetes.io/healthcheck-path: /lib_npm/jquery/jquery.min.js
  {{- end }}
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
              name: nopcommerce
              port:
                number: 80
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: nopcommerce-tls
  {{- end }}
{{- end }}
`
