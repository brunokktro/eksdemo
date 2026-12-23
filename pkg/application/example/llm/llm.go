package llm

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/brunokktro/eksdemo/pkg/version"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs:    https://docs.vllm.ai/en/stable/deployment/k8s/
// GitHub:  https://github.com/vllm-project/vllm
// Repo:    https://hub.docker.com/r/vllm/vllm-openai
// Models:  https://huggingface.co/deepseek-ai, https://huggingface.co/zai-org, https://huggingface.co/moonshotai
// Version: Latest is vLLM v0.35.0 (as of 12/23/26)

// preset is an open model from Hugging Face that fits one GPU of 48 GiB, with the arguments vLLM needs for it.
type preset struct {
	Model string
	Args  []string
	About string
}

// The models are the small ones of each family: the large ones (DeepSeek-V3, GLM-5, Kimi-K2) have from 685 to
// 2,780 billion parameters and need a node with eight large GPUs.
var presets = map[string]preset{
	"deepseek": {
		Model: "deepseek-ai/DeepSeek-R1-Distill-Qwen-7B",
		// Without the parser the reasoning of the model comes mixed with its answer in "content"
		Args:  []string{"--reasoning-parser", "deepseek_r1"},
		About: "DeepSeek R1 distilled into Qwen, 7.6 billion parameters, with its reasoning in the answer",
	},
	"glm": {
		Model: "zai-org/glm-4-9b-chat-hf",
		About: "GLM-4 9B chat of Z.ai, 9.4 billion parameters",
	},
	"kimi": {
		Model: "moonshotai/Kimi-VL-A3B-Instruct",
		Args:  []string{"--trust-remote-code"},
		About: "Kimi-VL of Moonshot AI, 16.4 billion parameters, text and images",
	},
}

type Options struct {
	application.ApplicationOptions

	GPUs           int
	InstanceFamily string
	MaxModelLen    int
	Model          string

	// Set by PreInstall, used by the template
	AutoMode    bool
	ModelID     string
	ModelArgs   []string
	ServedModel string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			Namespace:                 "llm",
			DefaultVersion: &application.LatestPrevious{
				Latest:   "v0.35.0",
				Previous: "v0.34.1",
			},
		},
		GPUs:           1,
		InstanceFamily: "g6e",
		Model:          "deepseek",
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "llm",
			Description: "An open LLM from Hugging Face (DeepSeek, GLM, Kimi) served by vLLM on a GPU node that scales from zero",
			Aliases:     []string{"vllm", "inference"},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "model",
					Description: "a preset (" + presetNames() + ") or any Hugging Face model id that vLLM can serve",
				},
				Option: &options.Model,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "gpus",
					Description: "GPUs for the model, which vLLM splits it across",
				},
				Option: &options.GPUs,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "instance-family",
					Description: "EC2 instance family of the GPU node (g6e has GPUs of 48 GiB)",
				},
				Option: &options.InstanceFamily,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "max-model-len",
					Description: "longest context in tokens, for a model whose own maximum does not fit the memory of the GPUs " +
						"(default is the maximum of the model)",
				},
				Option: &options.MaxModelLen,
			},
		},

		Installer: &installer.ManifestInstaller{
			AppName: "example-llm",
			ResourceTemplate: &template.TextTemplate{
				Template: manifestTemplate,
			},
		},

		Options: options,
	}
}

func presetNames() string {
	names := make([]string, 0, len(presets))
	for name := range presets {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// resolve turns "--model" into the Hugging Face id, the extra arguments of vLLM and the name the API serves.
func (o *Options) resolve() error {
	if o.GPUs < 1 {
		return fmt.Errorf("--gpus must be 1 or more")
	}
	if o.MaxModelLen < 0 {
		return fmt.Errorf("--max-model-len must be a number of tokens, 0 for the maximum of the model")
	}

	if p, ok := presets[strings.ToLower(o.Model)]; ok {
		o.ModelID, o.ModelArgs = p.Model, p.Args
	} else if strings.Count(o.Model, "/") == 1 && !strings.ContainsAny(o.Model, " \t\"'") {
		o.ModelID, o.ModelArgs = o.Model, nil
	} else {
		return fmt.Errorf("--model %q is not a preset (%s) nor a Hugging Face id like organization/name", o.Model, presetNames())
	}

	// vLLM stops when the key-value cache of the longest context does not fit what the weights left of the GPUs
	if o.MaxModelLen > 0 {
		o.ModelArgs = append(append([]string{}, o.ModelArgs...), "--max-model-len", strconv.Itoa(o.MaxModelLen))
	}

	// The name in the API is the part after the organization, so that a request does not need the full id
	o.ServedModel = o.ModelID[strings.Index(o.ModelID, "/")+1:]

	return nil
}

// EksdemoVersion is the tag that eksdemo puts on what it creates, here on the GPU instances.
func (o *Options) EksdemoVersion() string {
	return version.GetVersion()
}

var crdGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

const karpenterNodePoolCRD = "nodepools.karpenter.sh"

// PreInstall picks who adds the GPU node. EKS Auto Mode does it with its own Karpenter and has the NVIDIA device
// plugin in the node. On a cluster with node groups it is the Karpenter that "eksdemo install karpenter" installs,
// and without it the Pod would stay Pending with nothing that says why.
func (o *Options) PreInstall() error {
	if err := o.resolve(); err != nil {
		return err
	}

	o.AutoMode = application.IsAutoMode(o.Cluster)
	if o.AutoMode || o.DryRun {
		return nil
	}

	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if _, err := dynamicClient.Resource(crdGVR).Get(context.Background(), karpenterNodePoolCRD, metav1.GetOptions{}); err != nil {
		return fmt.Errorf("the GPU node of the model is added by Karpenter, which is not installed. "+
			"Install it with: eksdemo install karpenter -c %s", o.ClusterName)
	}

	return nil
}

// One NodePool only for GPU nodes, with a taint so that nothing else lands on them, and a limit of GPUs so that a
// mistake cannot start a fleet. The node goes away when the application is uninstalled.
//
// On EKS Auto Mode the node uses the NodeClass "default" of the cluster, and Auto Mode brings the driver and the
// device plugin. On a cluster with node groups the node runs Bottlerocket: its NVIDIA variant has the driver and the device
// plugin, so there is nothing to install for "nvidia.com/gpu" to exist. The data volume holds the image of vLLM
// (10 GB compressed) and the model.
const nodePool = `---
apiVersion: karpenter.sh/v1
kind: NodePool
metadata:
  name: llm-gpu
spec:
  template:
    metadata:
      labels:
        eksdemo.io/llm-gpu: "true"
    spec:
      taints:
      - key: nvidia.com/gpu
        value: "true"
        effect: NoSchedule
      requirements:
{{- if .AutoMode }}
      - key: eks.amazonaws.com/instance-family
        operator: In
        values: [{{ .InstanceFamily | quote }}]
      - key: karpenter.sh/capacity-type
        operator: In
        values: ["on-demand"]
      nodeClassRef:
        group: eks.amazonaws.com
        kind: NodeClass
        name: default
{{- else }}
      - key: karpenter.k8s.aws/instance-family
        operator: In
        values: [{{ .InstanceFamily | quote }}]
      - key: karpenter.sh/capacity-type
        operator: In
        values: ["on-demand"]
      nodeClassRef:
        group: karpenter.k8s.aws
        kind: EC2NodeClass
        name: llm-gpu
{{- end }}
  limits:
    nvidia.com/gpu: 8
  disruption:
    consolidationPolicy: WhenEmpty
    consolidateAfter: 1m
{{- if not .AutoMode }}
---
apiVersion: karpenter.k8s.aws/v1
kind: EC2NodeClass
metadata:
  name: llm-gpu
spec:
  amiSelectorTerms:
  - alias: bottlerocket@latest
  role: KarpenterNodeRole-{{ .ClusterName }}
  blockDeviceMappings:
  - deviceName: /dev/xvda
    ebs:
      volumeSize: 20Gi
      volumeType: gp3
      encrypted: true
  - deviceName: /dev/xvdb
    ebs:
      volumeSize: 200Gi
      volumeType: gp3
      encrypted: true
  subnetSelectorTerms:
  - tags:
      Name: eksctl-{{ .ClusterName }}-cluster/SubnetPrivate*
  securityGroupSelectorTerms:
  - tags:
      aws:eks:cluster-name: {{ .ClusterName }}
  tags:
    eksdemo.io/version: {{ .EksdemoVersion }}
{{- end }}
`

// vLLM answers with the API of OpenAI on port 8000. The model is downloaded from Hugging Face when the Pod starts,
// which is why the startup probe waits for up to 30 minutes. The Service is a ClusterIP: an inference endpoint
// with no authentication does not go on the internet.
const manifestTemplate = nodePool + `---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vllm
  namespace: {{ .Namespace }}
  labels:
    app: vllm
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: vllm
  template:
    metadata:
      labels:
        app: vllm
    spec:
      # A Service named "vllm" makes Kubernetes set VLLM_PORT=tcp://... in the Pods of the namespace. vLLM reads
      # VLLM_PORT as its own setting and stops with "VLLM_PORT appears to be a URI".
      enableServiceLinks: false
      nodeSelector:
        eksdemo.io/llm-gpu: "true"
      tolerations:
      - key: nvidia.com/gpu
        operator: Exists
        effect: NoSchedule
      containers:
      - name: vllm
        image: docker.io/vllm/vllm-openai:{{ .Version }}
        imagePullPolicy: IfNotPresent
        args:
        - --model
        - {{ .ModelID }}
        - --served-model-name
        - {{ .ServedModel }}
        - --tensor-parallel-size
        - {{ .GPUs | quote }}
{{- range .ModelArgs }}
        - {{ . | quote }}
{{- end }}
        ports:
        - name: http
          containerPort: 8000
        resources:
          limits:
            nvidia.com/gpu: {{ .GPUs }}
        startupProbe:
          httpGet:
            path: /health
            port: http
          periodSeconds: 10
          failureThreshold: 180
        readinessProbe:
          httpGet:
            path: /health
            port: http
          periodSeconds: 10
        volumeMounts:
        - name: model-cache
          mountPath: /root/.cache/huggingface
        - name: shm
          mountPath: /dev/shm
      volumes:
      - name: model-cache
        emptyDir: {}
      - name: shm
        emptyDir:
          medium: Memory
          sizeLimit: 8Gi
---
apiVersion: v1
kind: Service
metadata:
  name: vllm
  namespace: {{ .Namespace }}
  labels:
    app: vllm
spec:
  type: ClusterIP
  selector:
    app: vllm
  ports:
  - name: http
    port: 8000
    targetPort: http
`
