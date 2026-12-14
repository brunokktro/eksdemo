package ghost

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/template"
)

// Docs:    https://ghost.org/docs/
// Repo:    https://gallery.ecr.aws/docker/library/ghost (the Docker Official Image)
// Repo:    https://gallery.ecr.aws/docker/library/mysql (the Docker Official Image)
// Version: Latest is Ghost 6.83.0, MySQL 8.4.13 (as of 12/14/26)

func New() *application.Application {
	options, flags := newOptions()

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "ghost",
			Description: "Turn your audience into a business",
		},

		Flags: flags,

		Installer: &installer.ManifestInstaller{
			AppName: "example-ghost",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// Ghost and MySQL from the Docker Official Images, one Pod and one volume each.
//
// The official Ghost image starts with the setup form of the administrator. The "setup" Job fills it through
// the Admin API, so that the administrator of the flags can sign in when the Job has ended.
//
// Ghost only answers on the address it was given (url), and redirects plain http to it. The probe and the Job
// say that they come through https, the way the load balancer of the Ingress does.
const manifestTemplate = `
{{- $dbPassword := randAlphaNum 24 }}
---
apiVersion: v1
kind: Secret
metadata:
  name: ghost
  namespace: {{ .Namespace }}
stringData:
  db-password: {{ $dbPassword }}
  admin-password: {{ .GhostPassword | quote }}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: ghost-mysql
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
  name: ghost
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
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ghost-mysql
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: ghost-mysql
  template:
    metadata:
      labels:
        app: ghost-mysql
    spec:
      securityContext:
        fsGroup: 999
      containers:
      - name: mysql
        image: public.ecr.aws/docker/library/mysql:{{ .MySQLVersion }}
        env:
        - name: MYSQL_DATABASE
          value: ghost
        - name: MYSQL_USER
          value: ghost
        - name: MYSQL_PASSWORD
          valueFrom:
            secretKeyRef:
              name: ghost
              key: db-password
        - name: MYSQL_RANDOM_ROOT_PASSWORD
          value: "yes"
        ports:
        - name: mysql
          containerPort: 3306
        readinessProbe:
          exec:
            command: ["/bin/sh", "-c", "mysqladmin ping -h 127.0.0.1 -u ghost -p\"$MYSQL_PASSWORD\""]
          periodSeconds: 5
        volumeMounts:
        - name: data
          mountPath: /var/lib/mysql
      volumes:
      - name: data
        persistentVolumeClaim:
          claimName: ghost-mysql
---
apiVersion: v1
kind: Service
metadata:
  name: ghost-mysql
  namespace: {{ .Namespace }}
spec:
  selector:
    app: ghost-mysql
  ports:
  - port: 3306
    targetPort: mysql
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ghost
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: ghost
  template:
    metadata:
      labels:
        app: ghost
    spec:
      securityContext:
        fsGroup: 1000
      containers:
      - name: ghost
        image: public.ecr.aws/docker/library/ghost:{{ .Version }}-alpine
        env:
        - name: url
          value: https://{{ .IngressHost }}
        - name: database__client
          value: mysql
        - name: database__connection__host
          value: ghost-mysql
        - name: database__connection__database
          value: ghost
        - name: database__connection__user
          value: ghost
        - name: database__connection__password
          valueFrom:
            secretKeyRef:
              name: ghost
              key: db-password
        # Ghost sends a code by email at each sign-in from a new device. A demo has no mail server.
        - name: security__staffDeviceVerification
          value: "false"
        ports:
        - name: http
          containerPort: 2368
        readinessProbe:
          httpGet:
            path: /ghost/api/admin/site/
            port: http
            httpHeaders:
            - name: X-Forwarded-Proto
              value: https
          periodSeconds: 5
        volumeMounts:
        - name: content
          mountPath: /var/lib/ghost/content
      volumes:
      - name: content
        persistentVolumeClaim:
          claimName: ghost
---
apiVersion: v1
kind: Service
metadata:
  name: ghost
  namespace: {{ .Namespace }}
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
spec:
  type: {{ .ServiceType }}
  selector:
    app: ghost
  ports:
  - port: 80
    targetPort: http
---
apiVersion: batch/v1
kind: Job
metadata:
  name: ghost-setup
  namespace: {{ .Namespace }}
spec:
  backoffLimit: 3
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: setup
        image: public.ecr.aws/docker/library/busybox:stable
        env:
        - name: ADMIN_PASSWORD
          valueFrom:
            secretKeyRef:
              name: ghost
              key: admin-password
        command:
        - /bin/sh
        - -c
        - |
          api=http://ghost/ghost/api/admin/authentication/setup/
          until wget -q -O /tmp/status --header 'X-Forwarded-Proto: https' "$api"; do
            echo "waiting for Ghost"; sleep 5
          done
          if grep -q '"status":true' /tmp/status; then
            echo "Ghost already has an administrator"; exit 0
          fi
          password=$(printf '%s' "$ADMIN_PASSWORD" | sed 's/\\/\\\\/g; s/"/\\"/g')
          wget -q -O- --header 'X-Forwarded-Proto: https' --header 'Content-Type: application/json' \
            --post-data "{\"setup\":[{\"name\":\"Admin\",\"email\":\"{{ .AdminEmail }}\",\"password\":\"$password\",\"blogTitle\":\"eksdemo\"}]}" \
            "$api" >/dev/null || {
            echo "Ghost refused the setup. The usual reason is a password that Ghost considers insecure (a common one, or"
            echo "one too simple). Uninstall example-ghost and install it again with another --ghost-pass."
            exit 1
          }
          echo "the administrator is {{ .AdminEmail }}"
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: ghost
  namespace: {{ .Namespace }}
  annotations:
    {{- .IngressAnnotations | nindent 4 }}
  {{- if eq .IngressClass "alb" }}
    # The health check comes over plain http, which Ghost redirects to its https address.
    alb.ingress.kubernetes.io/success-codes: 200,301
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
            name: ghost
            port:
              number: 80
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: ghost-tls
  {{- end }}
`
