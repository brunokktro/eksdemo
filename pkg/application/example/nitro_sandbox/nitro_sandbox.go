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

const (
	// public.ecr.aws/amazonlinux/amazonlinux:2023 on 2027-01-02, both architectures.
	confidentialImage = "public.ecr.aws/amazonlinux/amazonlinux@sha256:9e9af0f7601231ecd771b27e649d6a6e857f3b527d269950c648cc5eaf4cfa1f"

	// Made for the Pod "confidential" of this file. The namespace is not part of what it names.
	confidentialPolicy = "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"

	// What the sandbox measures of that policy, as the tool predicted it: a key of AWS KMS can ask for this value.
	confidentialPCR17 = "26452fd1025522759f7653f6903846da2a8f1586039fbe0a6ffee28fa116078e03d84ce4dc904255f9e80754aedb9c64"
)

type Options struct {
	application.ApplicationOptions

	CPU          string
	Memory       string
	RuntimeClass string
	WarmPool     int

	// Confidential adds a fourth Pod, in a confidential sandbox, with the policy that mode asks for.
	Confidential bool
}

// ConfidentialImage is the image of the confidential Pod, by digest: its policy lets in that image and no other.
func (o *Options) ConfidentialImage() string { return confidentialImage }

// ConfidentialPolicy is the policy of the confidential Pod.
func (o *Options) ConfidentialPolicy() string { return confidentialPolicy }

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
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "confidential",
					Description: "also run a Pod in a confidential sandbox, with the policy that mode asks for: the sandbox " +
						"runs that Pod and no other, and refuses kubectl exec",
				},
				Option: &options.Confidential,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "warm-pool",
					Description: "also keep this number of sandboxes booted and waiting to be claimed " +
						"(needs eksdemo install agent-sandbox first)",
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
  runtimeClassName: {{ .RuntimeClass }}` + podBody + confidential + warmPool

// A confidential sandbox starts only a Pod that its policy lets in, and the policy is part of the Pod: an
// annotation that the sandbox reads, and measures, before any container starts. The policy below was made by
// eks-nitro-sandbox-genpolicy, the tool of AWS for it, with the profile "confidential", from this very Pod.
// It names the image by its digest, the command, the arguments and what is mounted, and it denies exec and
// stdin: the refusal of a kubectl exec comes from the agent inside the sandbox, not from the Kubernetes API.
//
// So the Pod and the policy go together. A change to the Pod below, to the text it prints or to the digest of
// the image needs a new policy, and a test fails until there is one. How the policy is made is in
// docs/nitro-sandbox.md.
var confidential = `
{{- if .Confidential }}
---
` + confidentialPod + `
{{- end }}
`

// The Pod without its policy is what the policy is generated from.
var confidentialPod = `apiVersion: v1
kind: Pod
metadata:
  name: confidential
  namespace: {{ .Namespace }}
  labels:
    app: nitro-sandbox-demo
  annotations:
    sandbox.amazonaws.com/policy: {{ .ConfidentialPolicy | quote }}
spec:
  runtimeClassName: confidential-sandbox
  # The policy cannot name what Kubernetes would add by itself: the variables of the Services of the namespace,
  # and the token of the service account.
  enableServiceLinks: false
  automountServiceAccountToken: false
  terminationGracePeriodSeconds: 1
  containers:
  - name: main
    image: {{ .ConfidentialImage }}
    imagePullPolicy: IfNotPresent
    command: ["sh", "-c"]
    args:
    - |
      ` + strings.ReplaceAll(report, "\n          ", "\n      ") + `
    resources:
      limits:
        cpu: "1"
        memory: 512Mi`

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
