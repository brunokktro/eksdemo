package nitro_sandbox

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs:       https://docs.aws.amazon.com/eks/latest/userguide/sandboxing.html
// Blueprints: https://github.com/aws-samples/sample-eks-nitro-sandbox (the comparison of a regular Pod, a sandboxed
//             Pod and a Pod without network follows its "hello sandbox" blueprint)
// Repo:       https://gallery.ecr.aws/amazonlinux/amazonlinux

// Nitro Sandboxes need this Kubernetes minor version or a later one.
const minKubernetesMinor = 36

type Options struct {
	application.ApplicationOptions

	CPU          string
	Memory       string
	RuntimeClass string
	WarmPool     int
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "nitro-sandbox",
		},
		RuntimeClass: "isolated-sandbox",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "nitro-sandbox",
			Description: "Three Pods side by side: regular, in a Nitro Sandbox, and in a Nitro Sandbox without network",
			Aliases:     []string{"nitrosandbox", "sandbox"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "cpu",
					Description: "CPU request and limit of each Pod, which is also the size of the sandbox (default is the small default sandbox)",
				},
				Option: &options.CPU,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "memory",
					Description: "memory request and limit of each Pod, which is also the size of the sandbox, for example 1Gi",
				},
				Option: &options.Memory,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "runtime-class",
					Description: "RuntimeClass of the two sandboxed Pods",
				},
				Option: &options.RuntimeClass,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "warm-pool",
					Description: "also keep this number of sandboxes booted and waiting to be claimed " +
						"(needs `eksdemo install agent-sandbox` first)",
				},
				Option: &options.WarmPool,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-nitro-sandbox",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

// PreInstall stops on a cluster that is too old for Nitro Sandboxes: there the Pods would be refused with
// "RuntimeClass not found", which does not say why.
func (o *Options) PreInstall() error {
	if err := supported(o.Cluster); err != nil {
		return err
	}

	if o.WarmPool == 0 || o.DryRun {
		return nil
	}

	// Without the kind, Helm fails with "no matches for kind SandboxWarmPool", which does not say what to install.
	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if _, err := dynamicClient.Resource(crdGVR).Get(context.Background(), warmPoolCRD, metav1.GetOptions{}); err != nil {
		return fmt.Errorf("the warm pool needs the agent-sandbox controller, which is not installed. "+
			"Install it with: eksdemo install agent-sandbox -c %s", o.ClusterName)
	}

	return nil
}

const warmPoolCRD = "sandboxwarmpools.extensions.agents.x-k8s.io"

var crdGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

func supported(cluster *types.Cluster) error {
	if cluster == nil {
		return nil
	}

	name, version := awssdk.ToString(cluster.Name), awssdk.ToString(cluster.Version)

	if _, minorText, found := strings.Cut(version, "."); found {
		if minor, err := strconv.Atoi(minorText); err == nil && minor < minKubernetesMinor {
			return fmt.Errorf("cluster %q runs Kubernetes %s, and Nitro Sandboxes need 1.%d or later. "+
				"Create a cluster with: eksdemo create cluster <name> --auto-mode -v 1.%d", name, version, minKubernetesMinor, minKubernetesMinor)
		}
	}

	return nil
}

// Each Pod prints what it can see of the machine it runs on. The three Pods run the same image and the same
// command: the only differences are the runtimeClassName and, for the third one, one annotation.
const report = `echo "machine:  $(cat /sys/class/dmi/id/product_name)"
          echo "kernel:   $(uname -r), up for $(cut -d. -f1 /proc/uptime)s when this container started"
          echo "cpus:     $(nproc)"
          echo "memory:   $(( $(awk '/MemTotal/ {print $2}' /proc/meminfo) / 1024 )) MiB"
          echo "disks:    $(ls /sys/block | tr '\n' ' ')"
          echo "ipv4:     $(awk '/32 host/ {print f} {f=$2}' /proc/net/fib_trie | sort -u | tr '\n' ' ')"
          echo "route:    $(awk 'NR>1 && $2=="00000000" {print "default dev " $1}' /proc/net/route | grep . || echo none)"
          sleep infinity`

const container = `
  # "sleep infinity" does not react to the stop signal: without this, deleting the Pod takes 30 seconds
  terminationGracePeriodSeconds: 1
  containers:
  - name: main
    image: public.ecr.aws/amazonlinux/amazonlinux:2023
    imagePullPolicy: IfNotPresent
    command: ["sh", "-c"]
    args:
    - |
      ` + "REPORT" + `
{{- if or .CPU .Memory }}
    resources:
      requests:
{{- if .CPU }}
        cpu: {{ .CPU | quote }}
{{- end }}
{{- if .Memory }}
        memory: {{ .Memory | quote }}
{{- end }}
      limits:
{{- if .CPU }}
        cpu: {{ .CPU | quote }}
{{- end }}
{{- if .Memory }}
        memory: {{ .Memory | quote }}
{{- end }}
{{- end }}
`

var podBody = strings.Replace(container, "REPORT", strings.ReplaceAll(report, "\n          ", "\n      "), 1)

var manifestTemplate = `---
apiVersion: v1
kind: Pod
metadata:
  name: regular
  namespace: {{ .Namespace }}
  labels:
    app: nitro-sandbox-demo
spec:` + podBody + `---
apiVersion: v1
kind: Pod
metadata:
  name: sandboxed
  namespace: {{ .Namespace }}
  labels:
    app: nitro-sandbox-demo
spec:
  runtimeClassName: {{ .RuntimeClass }}` + podBody + `---
apiVersion: v1
kind: Pod
metadata:
  name: sandboxed-no-network
  namespace: {{ .Namespace }}
  labels:
    app: nitro-sandbox-demo
  annotations:
    sandbox.amazonaws.com/network-isolated: "true"
spec:
  runtimeClassName: {{ .RuntimeClass }}` + podBody + warmPool

// The warm pool follows the "warm pool" blueprint of aws-samples/sample-eks-nitro-sandbox: sandboxes without
// network, booted ahead of time, that a SandboxClaim adopts in about a second.
const warmPool = `
{{- if .WarmPool }}
---
apiVersion: extensions.agents.x-k8s.io/v1beta1
kind: SandboxTemplate
metadata:
  name: nitro-sandbox
  namespace: {{ .Namespace }}
spec:
  podTemplate:
    metadata:
      annotations:
        sandbox.amazonaws.com/network-isolated: "true"
    spec:
      runtimeClassName: {{ .RuntimeClass }}
      terminationGracePeriodSeconds: 1
      containers:
      - name: agent
        image: public.ecr.aws/docker/library/python:3.12-slim
        imagePullPolicy: IfNotPresent
        command: ["sleep", "infinity"]
---
apiVersion: extensions.agents.x-k8s.io/v1beta1
kind: SandboxWarmPool
metadata:
  name: nitro-sandbox-pool
  namespace: {{ .Namespace }}
spec:
  replicas: {{ .WarmPool }}
  sandboxTemplateRef:
    name: nitro-sandbox
{{- end }}
`
