package cilium

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// Docs:  https://docs.cilium.io/en/stable/security/policy/language/
// Repo:  ghcr.io/stefanprodan/podinfo

type Options struct {
	application.ApplicationOptions

	AllowName string
	NoPolicy  bool
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "cilium-demo",
		},
		AllowName: "aws.amazon.com",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "cilium",
			Description: "Three small services under Cilium network policies: by identity, by HTTP request and by DNS name",
			Aliases:     []string{"cilium-policy", "network-policy"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "allow-name",
					Description: "the one DNS name on the internet that the frontend may call, on port 443",
				},
				Option: &options.AllowName,
			},
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "no-policy",
					Description: "install the services with no policy, to apply the policies by hand and see each one change the flows",
				},
				Option: &options.NoPolicy,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-cilium",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// The DaemonSet of the agent of Cilium, as its chart names it.
const (
	agentNamespace = "kube-system"
	agentName      = "cilium"
)

// PreInstall stops when Cilium is not running. Its CRDs are no proof: they stay after an uninstall, and the
// policies of the example would then be accepted by the API server and enforced by nothing.
func (o *Options) PreInstall() error {
	if strings.ContainsAny(o.AllowName, "*/: ") || !strings.Contains(o.AllowName, ".") {
		return fmt.Errorf("--allow-name %q is not a DNS name as aws.amazon.com", o.AllowName)
	}
	// Seen on 2026-12-26: Cilium installs on EKS Auto Mode, and there the rules by identity and by HTTP request
	// held. The rule by DNS name did not. Auto Mode answers DNS from the node, with no kube-dns Pods or Service in
	// the cluster for the policy of the frontend to name, so the frontend could resolve no name at all.
	if application.IsAutoMode(o.Cluster) && !o.NoPolicy {
		return fmt.Errorf("cluster %q runs EKS Auto Mode, where the DNS server is on the node and not in Pods that "+
			"the policy of the frontend can name: the frontend would resolve no name. Use a cluster with node "+
			"groups, or install the services with --no-policy and write the policies for that cluster", o.ClusterName)
	}
	if o.DryRun {
		return nil
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return waitForAgent(client, o.ClusterName, 3*time.Minute, 3*time.Second)
}

// waitForAgent gives the agents of Cilium the time to get ready. The install of Cilium returns when its chart is
// in the cluster, a few seconds before the agents are ready, and a demo runs the two installs one after the other.
// Seen on 2026-12-26 through the MCP server: the example was refused right after a good install of Cilium.
func waitForAgent(client k8s.Interface, cluster string, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		err := requireAgent(client, cluster)
		if err == nil || !strings.Contains(err.Error(), notReady) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(interval)
	}
}

// What the error says when Cilium is installed and not ready on every node yet: the one case worth a wait.
const notReady = "is not ready on every node"

func requireAgent(client k8s.Interface, cluster string) error {
	install := fmt.Sprintf("install it first with: eksdemo install cilium -c %s --hubble", cluster)

	agent, err := client.AppsV1().DaemonSets(agentNamespace).Get(context.Background(), agentName, metav1.GetOptions{})
	if api_errors.IsNotFound(err) {
		return fmt.Errorf("Cilium is not installed in cluster %q, so nothing would enforce the policies of the example: %s", cluster, install)
	}
	if err != nil {
		return fmt.Errorf("failed to get the DaemonSet of the agent of Cilium: %w", err)
	}
	// Every node: a Pod of the example that lands on a node with no agent is under no policy.
	if agent.Status.NumberReady == 0 || agent.Status.NumberReady < agent.Status.DesiredNumberScheduled {
		return fmt.Errorf("the agent of Cilium %s in cluster %q (%d of %d), so the policies of the example would not "+
			"be enforced everywhere. Look at it with `kubectl -n %s get pods -l k8s-app=cilium`",
			notReady, cluster, agent.Status.NumberReady, agent.Status.DesiredNumberScheduled, agentNamespace)
	}

	return nil
}

// Three Deployments of the same image. The frontend calls the backend when it gets a POST on /echo, so one request
// from the client crosses two hops. The image has curl, so every Pod can play the client of another.
//
// The two policies are what Cilium adds to a Kubernetes NetworkPolicy:
//
//   - backend: who may call it is said by the labels of the caller, not by an address, and what the caller may ask
//     is said by HTTP method and path. Another request of the same caller gets a 403 from the proxy of Cilium.
//   - frontend: what it may call outside the cluster is said by DNS name. Cilium reads the answers of the DNS
//     server to learn the addresses of the name, so the rule of the DNS server is part of the policy.
//
// The client has no policy: it is the one that tries what is not allowed.
const manifestTemplate = `---
{{- range $name := list "client" "frontend" "backend" }}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
spec:
  replicas: {{ if eq $name "backend" }}2{{ else }}1{{ end }}
  selector:
    matchLabels:
      app: {{ $name }}
  template:
    metadata:
      labels:
        app: {{ $name }}
    spec:
      containers:
      - name: podinfo
        image: ghcr.io/stefanprodan/podinfo:{{ $.Version }}
        command:
        - ./podinfo
        - --port=9898
        {{- if eq $name "frontend" }}
        - --backend-url=http://backend:9898/echo
        {{- end }}
        ports:
        - name: http
          containerPort: 9898
        readinessProbe:
          httpGet:
            path: /readyz
            port: http
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
---
{{- end }}
{{- range $name := list "frontend" "backend" }}
apiVersion: v1
kind: Service
metadata:
  name: {{ $name }}
  namespace: {{ $.Namespace }}
spec:
  type: ClusterIP
  selector:
    app: {{ $name }}
  ports:
  - name: http
    port: 9898
    targetPort: http
---
{{- end }}
{{- if not .NoPolicy }}
apiVersion: cilium.io/v2
kind: CiliumNetworkPolicy
metadata:
  name: backend
  namespace: {{ .Namespace }}
spec:
  description: Only the frontend calls the backend, and only with the two requests it needs
  endpointSelector:
    matchLabels:
      app: backend
  ingress:
  - fromEndpoints:
    - matchLabels:
        app: frontend
    toPorts:
    - ports:
      - port: "9898"
        protocol: TCP
      rules:
        http:
        - method: POST
          path: /echo
        - method: GET
          path: /version
---
apiVersion: cilium.io/v2
kind: CiliumNetworkPolicy
metadata:
  name: frontend
  namespace: {{ .Namespace }}
spec:
  description: The frontend reaches the backend and one name on the internet, and nothing else
  endpointSelector:
    matchLabels:
      app: frontend
  egress:
  - toEndpoints:
    - matchLabels:
        app: backend
    toPorts:
    - ports:
      - port: "9898"
        protocol: TCP
  - toEndpoints:
    - matchLabels:
        k8s:io.kubernetes.pod.namespace: kube-system
        k8s-app: kube-dns
    toPorts:
    - ports:
      - port: "53"
        protocol: ANY
      rules:
        dns:
        - matchPattern: "*"
  - toFQDNs:
    - matchName: {{ .AllowName }}
    toPorts:
    - ports:
      - port: "443"
        protocol: TCP
---
{{- end }}
`
