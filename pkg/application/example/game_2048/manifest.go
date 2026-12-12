package game_2048

// The game is the open source 2048 by Gabriele Cirulli (MIT license), fetched at a pinned commit and served by the
// official NGINX image, which is multi-architecture. The image public.ecr.aws/l6m2t8p7/docker-2048 that this
// example used before is no longer published.
//
// GitHub: https://github.com/gabrielecirulli/2048
// Repo:   https://gallery.ecr.aws/nginx/nginx
const gameCommit = "478b6ec346e3787f589e4af751378d06ded4cbbc"

const gameManifestTemplate = `---
apiVersion: apps/v1
kind: Deployment
metadata:
  namespace: {{ .Namespace }}
  name: deployment-2048
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: app-2048
  replicas: {{ .Replicas }}
  template:
    metadata:
      labels:
        app.kubernetes.io/name: app-2048
    spec:
{{- if .RuntimeClass }}
      runtimeClassName: {{ .RuntimeClass }}
{{- end }}
      initContainers:
      - image: public.ecr.aws/nginx/nginx:{{ or .Version "stable" }}
        name: fetch-game
        command:
        - sh
        - -c
        - curl -fsSL --retry 5 --retry-delay 3 https://codeload.github.com/gabrielecirulli/2048/tar.gz/` + gameCommit + ` | tar -xz --strip-components=1 -C /game
        volumeMounts:
        - name: game
          mountPath: /game
      containers:
      - image: public.ecr.aws/nginx/nginx:{{ or .Version "stable" }}
        name: app-2048
        ports:
        - containerPort: 80
        volumeMounts:
        - name: game
          mountPath: /usr/share/nginx/html
          readOnly: true
      volumes:
      - name: game
        emptyDir: {}
---
apiVersion: v1
kind: Service
metadata:
  namespace: {{ .Namespace }}
  name: service-2048
  annotations:
    {{- .ServiceAnnotations | nindent 4 }}
spec:
  ports:
    - port: 80
      targetPort: 80
      protocol: TCP
  type: {{ .ServiceType }}
  selector:
    app.kubernetes.io/name: app-2048
{{- if .IngressHost }}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  namespace: {{ .Namespace }}
  name: ingress-2048
  annotations:
   {{- .IngressAnnotations | nindent 4 }}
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
              name: service-2048
              port:
                number: 80
  tls:
  - hosts:
    - {{ .IngressHost }}
  {{- if ne .IngressClass "alb" }}
    secretName: ingress-2048-tls
  {{- end }}
{{- end }}
{{- if eq .IngressClass "ambassador" }}
---
# Workaround due to issue "Emissary can't find tlsSecret for Ingress resource"
# https://github.com/emissary-ingress/emissary/issues/3959
apiVersion: getambassador.io/v3alpha1
kind: TLSContext
metadata:
  namespace: {{ .Namespace }}
  name: ingress-tls
spec:
  hosts:
    - ingress-2048-0-0
  secret: ingress-2048-cert
{{- end }}
`
