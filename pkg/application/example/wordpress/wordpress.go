package wordpress

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://wordpress.org/documentation/
// Repo:    https://gallery.ecr.aws/docker/library/wordpress (the Docker Official Image)
// Repo:    https://gallery.ecr.aws/docker/library/mariadb (the Docker Official Image)
// Version: Latest is WordPress 7.2.0, WP-CLI 3.0.1, MariaDB 11.8.10 (as of 12/14/26)

func NewApp() *application.Application {
	options, flags := NewOptions()

	app := &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "wordpress",
			Description: "WordPress Blog",
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-wordpress",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},
	}

	app.Options = options
	app.Flags = flags

	return app
}

// WordPress and MariaDB from the Docker Official Images, one Pod and one volume each.
//
// The official WordPress image starts with the installation form. The "install" container fills it with WP-CLI,
// so that the site is ready, with the administrator of the flags, when the Pod is ready. It shares the volume of
// the WordPress files and runs as the user of the web server (33): the WP-CLI image has another default user.
//
// The address of the site is not fixed: WordPress takes it from each request, so that the same install works
// through kubectl port-forward, a load balancer or an Ingress.
const manifestTemplate = `
{{- $dbPassword := randAlphaNum 24 }}
---
apiVersion: v1
kind: Secret
metadata:
  name: wordpress
  namespace: {{ .Namespace }}
stringData:
  db-password: {{ $dbPassword }}
  admin-password: {{ .WordpressPassword | quote }}
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: wordpress
  namespace: {{ .Namespace }}
data:
  config-extra: |
    if (isset($_SERVER['HTTP_HOST'])) {
      $scheme = (!empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off') ? 'https' : 'http';
      define('WP_HOME', $scheme . '://' . $_SERVER['HTTP_HOST']);
      define('WP_SITEURL', WP_HOME);
    }
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: wordpress-mariadb
  namespace: {{ .Namespace }}
spec:
  accessModes: ["ReadWriteOnce"]
{{- if .StorageClass }}
  storageClassName: {{ .StorageClass }}
{{- end }}
  resources:
    requests:
      storage: 8Gi
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: wordpress
  namespace: {{ .Namespace }}
spec:
  accessModes: ["ReadWriteOnce"]
{{- if .StorageClass }}
  storageClassName: {{ .StorageClass }}
{{- end }}
  resources:
    requests:
      storage: 10Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: wordpress-mariadb
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: wordpress-mariadb
  template:
    metadata:
      labels:
        app: wordpress-mariadb
    spec:
      securityContext:
        fsGroup: 999
      containers:
      - name: mariadb
        image: public.ecr.aws/docker/library/mariadb:{{ .MariaDBVersion }}
        env:
        - name: MARIADB_DATABASE
          value: wordpress
        - name: MARIADB_USER
          value: wordpress
        - name: MARIADB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: wordpress
              key: db-password
        - name: MARIADB_RANDOM_ROOT_PASSWORD
          value: "1"
        ports:
        - name: mysql
          containerPort: 3306
        readinessProbe:
          exec:
            command: ["healthcheck.sh", "--connect", "--innodb_initialized"]
          periodSeconds: 5
        volumeMounts:
        - name: data
          mountPath: /var/lib/mysql
      volumes:
      - name: data
        persistentVolumeClaim:
          claimName: wordpress-mariadb
---
apiVersion: v1
kind: Service
metadata:
  name: wordpress-mariadb
  namespace: {{ .Namespace }}
spec:
  selector:
    app: wordpress-mariadb
  ports:
  - port: 3306
    targetPort: mysql
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: wordpress
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: wordpress
  template:
    metadata:
      labels:
        app: wordpress
    spec:
      securityContext:
        fsGroup: 33
      containers:
      - name: wordpress
        image: public.ecr.aws/docker/library/wordpress:{{ .Version }}-apache
        env:
        - name: WORDPRESS_DB_HOST
          value: wordpress-mariadb
        - name: WORDPRESS_DB_NAME
          value: wordpress
        - name: WORDPRESS_DB_USER
          value: wordpress
        - name: WORDPRESS_DB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: wordpress
              key: db-password
        - name: WORDPRESS_CONFIG_EXTRA
          valueFrom:
            configMapKeyRef:
              name: wordpress
              key: config-extra
        ports:
        - name: http
          containerPort: 80
        readinessProbe:
          httpGet:
            path: /wp-login.php
            port: http
          periodSeconds: 5
        volumeMounts:
        - name: html
          mountPath: /var/www/html
      - name: install
        image: public.ecr.aws/docker/library/wordpress:cli-{{ .CLIVersion }}
        securityContext:
          runAsUser: 33
          runAsGroup: 33
        env:
        - name: WORDPRESS_DB_HOST
          value: wordpress-mariadb
        - name: WORDPRESS_DB_NAME
          value: wordpress
        - name: WORDPRESS_DB_USER
          value: wordpress
        - name: WORDPRESS_DB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: wordpress
              key: db-password
        - name: WORDPRESS_CONFIG_EXTRA
          valueFrom:
            configMapKeyRef:
              name: wordpress
              key: config-extra
        - name: ADMIN_PASSWORD
          valueFrom:
            secretKeyRef:
              name: wordpress
              key: admin-password
        command:
        - /bin/sh
        - -c
        - |
          until wp core is-installed 2>/dev/null; do
            if [ -f wp-config.php ] && wp db check >/dev/null 2>&1; then
              wp core install --url="{{ .SiteURL }}" --title="eksdemo" --admin_user=admin \
                --admin_password="$ADMIN_PASSWORD" --admin_email=admin@example.com --skip-email
            fi
            sleep 3
          done
          echo "WordPress is installed, the administrator is admin"
          exec sleep infinity
        readinessProbe:
          exec:
            command: ["wp", "core", "is-installed"]
          periodSeconds: 5
        volumeMounts:
        - name: html
          mountPath: /var/www/html
      volumes:
      - name: html
        persistentVolumeClaim:
          claimName: wordpress
---
apiVersion: v1
kind: Service
metadata:
  name: wordpress
  namespace: {{ .Namespace }}
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
spec:
  type: {{ .ServiceType }}
  selector:
    app: wordpress
  ports:
  - port: 80
    targetPort: http
{{- if .IngressHost }}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: wordpress
  namespace: {{ .Namespace }}
  annotations:
    {{- .IngressAnnotations | nindent 4 }}
  {{- if eq .IngressClass "alb" }}
    alb.ingress.kubernetes.io/healthcheck-path: /wp-login.php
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
            name: wordpress
            port:
              number: 80
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: wordpress-tls
  {{- end }}
{{- end }}
`
