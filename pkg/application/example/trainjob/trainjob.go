package trainjob

import (
	"fmt"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/application/karpenter"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/brunokktro/eksdemo/pkg/version"
)

// Docs:    https://www.kubeflow.org/docs/components/trainer/user-guides/pytorch/
// Example: https://github.com/kubeflow/trainer/blob/master/examples/pytorch/image-classification/mnist.ipynb
// Repo:    https://hub.docker.com/r/pytorch/pytorch
// Version: Latest is the image of the torch-distributed runtime of Kubeflow Trainer v2.4.0 (as of 12/25/26)

type Options struct {
	application.ApplicationOptions

	Epochs         int
	InstanceFamily string
	Nodes          int

	// Set by PreInstall, used by the template
	AutoMode bool
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "2.15.0-cuda13.4-cudnn9-runtime",
				Previous: "2.15.0-cuda13.4-cudnn9-runtime",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "training",
		},
		Epochs:         3,
		InstanceFamily: "g6",
		Nodes:          2,
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "trainjob",
			Description: "A PyTorch model trained on two GPU nodes that appear for the job and go away after it",
			Aliases:     []string{"training", "kubeflow"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: "check-for-kubeflow-trainer",
				},
				Manager: &core.CheckResourceManager{
					Name:     "Kubeflow Trainer",
					Message:  "please install \"kubeflow-trainer\" first",
					Group:    "trainer.kubeflow.org",
					Resource: "trainjobs",
					Version:  "v1alpha1",
				},
			},
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "epochs",
					Description: "passes over the training data",
				},
				Option: &options.Epochs,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "instance-family",
					Description: "EC2 instance family of the GPU nodes",
				},
				Option: &options.InstanceFamily,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "nodes",
					Description: "Pods of the job, each with one GPU, each on a node of its own",
				},
				Option: &options.Nodes,
			},
		},

		// Two releases, and a wait between them. The admission webhook of Kubeflow Trainer refuses a TrainJob whose
		// runtime it does not know yet. Seen on 2026-12-25 with both in one release: "TrainingRuntime torch-gpu not
		// found: specified trainingRuntime must be created before the TrainJob is created", and no job.
		Installer: &installer.Sequence{
			Installers: []application.Installer{
				&installer.ManifestInstaller{
					AppName:          "example-trainjob-runtime",
					ResourceTemplate: &template.TextTemplate{Template: runtimeTemplate},
				},
				&untilAccepted{},
				&installer.ManifestInstaller{
					AppName:          "example-trainjob",
					ResourceTemplate: &template.TextTemplate{Template: trainJobTemplate},
				},
			},
		},

		Options: options,
	}
}

// EksdemoVersion is the tag that eksdemo puts on what it creates, here on the GPU instances.
func (o *Options) EksdemoVersion() string {
	return version.GetVersion()
}

// PreInstall picks who adds the GPU nodes, as the example of the LLM does. EKS Auto Mode does it with its own
// Karpenter. On a cluster with node groups it is the Karpenter that "eksdemo install karpenter" installs, and
// without it the Pods of the job would stay Pending with nothing that says why.
func (o *Options) PreInstall() error {
	if o.Nodes < 1 || o.Nodes > 8 {
		return fmt.Errorf("--nodes is from 1 to 8: the NodePool of the example stops at 8 GPUs")
	}
	if o.Epochs < 1 {
		return fmt.Errorf("--epochs must be 1 or more")
	}

	o.AutoMode = application.IsAutoMode(o.Cluster)
	if o.AutoMode || o.DryRun {
		return nil
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	return karpenter.RequireController(client, o.ClusterName, "the GPU nodes of the job are")
}

// What the example is, in the order of the manifest:
//
//   - A NodePool only for GPU nodes, with a taint so that nothing else lands on them and a limit of 8 GPUs. A node
//     with no Pod is removed after a minute, so the nodes of the job go away when it ends. On a cluster with node
//     groups the nodes run Bottlerocket, whose NVIDIA variant has the driver and the device plugin.
//   - The training script, in a ConfigMap. It is the Fashion-MNIST example of Kubeflow Trainer with the accuracy
//     on the test images at the end, and the time of each pass.
//   - A TrainingRuntime: the blueprint of the job, written once by who runs the platform. It says which image,
//     that the Pods go to the GPU nodes, and that it is PyTorch distributed, which is what makes Kubeflow Trainer
//     give each Pod the address of the others.
//   - A TrainJob: what a person who trains a model writes. The runtime, how many nodes, one GPU each, the command.
//
// The anti-affinity puts each Pod on a node of its own, so that the demo shows as many nodes as --nodes says:
// without it Karpenter could pick one instance with several GPUs.
const runtimeTemplate = `---
apiVersion: karpenter.sh/v1
kind: NodePool
metadata:
  name: training-gpu
spec:
  template:
    metadata:
      labels:
        eksdemo.io/training-gpu: "true"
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
        name: training-gpu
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
  name: training-gpu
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
      volumeSize: 100Gi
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
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: train-script
  namespace: {{ .Namespace }}
data:
  train.py: |
    import os
    import time

    import torch
    import torch.distributed as dist
    import torch.nn.functional as F
    from torch import nn
    from torch.utils.data import DataLoader, DistributedSampler
    from torchvision import datasets, transforms


    class Net(nn.Module):
        def __init__(self):
            super().__init__()
            self.conv1 = nn.Conv2d(1, 20, 5, 1)
            self.conv2 = nn.Conv2d(20, 50, 5, 1)
            self.fc1 = nn.Linear(4 * 4 * 50, 500)
            self.fc2 = nn.Linear(500, 10)

        def forward(self, x):
            x = F.max_pool2d(F.relu(self.conv1(x)), 2, 2)
            x = F.max_pool2d(F.relu(self.conv2(x)), 2, 2)
            x = F.relu(self.fc1(x.view(-1, 4 * 4 * 50)))
            return F.log_softmax(self.fc2(x), dim=1)


    epochs = int(os.getenv("EPOCHS", "3"))
    device, backend = ("cuda", "nccl") if torch.cuda.is_available() else ("cpu", "gloo")
    dist.init_process_group(backend=backend)
    rank, world = dist.get_rank(), dist.get_world_size()
    name = torch.cuda.get_device_name(0) if device == "cuda" else "no GPU"
    print(f"rank {rank} of {world} on {os.getenv('NODE_NAME', 'a node')}: {device} ({name}), backend {backend}", flush=True)

    model = nn.parallel.DistributedDataParallel(Net().to(device))
    optimizer = torch.optim.SGD(model.parameters(), lr=0.1, momentum=0.9)

    # Every Pod has its own disk, so every rank downloads the images.
    to_tensor = transforms.Compose([transforms.ToTensor()])
    train = datasets.FashionMNIST("/tmp/data", train=True, download=True, transform=to_tensor)
    test = datasets.FashionMNIST("/tmp/data", train=False, download=True, transform=to_tensor)
    sampler = DistributedSampler(train)
    loader = DataLoader(train, batch_size=100, sampler=sampler)

    dist.barrier()
    start = time.time()
    for epoch in range(1, epochs + 1):
        sampler.set_epoch(epoch)
        model.train()
        began = time.time()
        for inputs, labels in loader:
            inputs, labels = inputs.to(device), labels.to(device)
            loss = F.nll_loss(model(inputs), labels)
            optimizer.zero_grad()
            loss.backward()
            optimizer.step()
        if rank == 0:
            print(f"epoch {epoch} of {epochs}: loss {loss.item():.4f}, {time.time() - began:.1f} s, "
                  f"{len(sampler)} images on each of {world} nodes", flush=True)

    dist.barrier()
    if rank == 0:
        model.eval()
        correct = 0
        with torch.no_grad():
            for inputs, labels in DataLoader(test, batch_size=1000):
                correct += (model(inputs.to(device)).argmax(dim=1).cpu() == labels).sum().item()
        print(f"training is finished: {epochs} epochs in {time.time() - start:.1f} s on {world} nodes, "
              f"accuracy on the {len(test)} test images {100 * correct / len(test):.1f}%", flush=True)
    dist.destroy_process_group()
---
apiVersion: trainer.kubeflow.org/v1alpha1
kind: TrainingRuntime
metadata:
  name: torch-gpu
  namespace: {{ .Namespace }}
  labels:
    trainer.kubeflow.org/framework: torch
spec:
  mlPolicy:
    numNodes: 1
    torch: {}
  template:
    spec:
      replicatedJobs:
      - name: node
        template:
          metadata:
            labels:
              trainer.kubeflow.org/trainjob-ancestor-step: trainer
          spec:
            template:
              metadata:
                labels:
                  app: fashion-mnist
              spec:
                nodeSelector:
                  eksdemo.io/training-gpu: "true"
                tolerations:
                - key: nvidia.com/gpu
                  operator: Exists
                  effect: NoSchedule
                affinity:
                  podAntiAffinity:
                    requiredDuringSchedulingIgnoredDuringExecution:
                    - topologyKey: kubernetes.io/hostname
                      labelSelector:
                        matchLabels:
                          app: fashion-mnist
                containers:
                - name: node
                  image: pytorch/pytorch:{{ .Version }}
                  env:
                  - name: NODE_NAME
                    valueFrom:
                      fieldRef:
                        fieldPath: spec.nodeName
                  volumeMounts:
                  - name: script
                    mountPath: /train
                volumes:
                - name: script
                  configMap:
                    name: train-script
`

// What a person who trains a model writes: the runtime, how many nodes, one GPU each, the command.
const trainJobTemplate = `---
apiVersion: trainer.kubeflow.org/v1alpha1
kind: TrainJob
metadata:
  name: fashion-mnist
  namespace: {{ .Namespace }}
spec:
  runtimeRef:
    apiGroup: trainer.kubeflow.org
    kind: TrainingRuntime
    name: torch-gpu
  trainer:
    numNodes: {{ .Nodes }}
    command:
    - torchrun
    - /train/train.py
    env:
    - name: EPOCHS
      value: {{ .Epochs | quote }}
    resourcesPerNode:
      requests:
        cpu: "2"
        memory: 8Gi
      limits:
        nvidia.com/gpu: 1
`
