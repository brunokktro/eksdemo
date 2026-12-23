# Serve an open LLM on a GPU node that scales from zero

Show an open model from Hugging Face, DeepSeek, GLM or Kimi, answering inside the cluster, on a GPU node that
exists only while the model does. [vLLM](https://docs.vllm.ai/) serves the model with the API of OpenAI, so
any client of that API works with it.

* `eksdemo install example-llm` creates a Karpenter `NodePool` only for GPU nodes, a Deployment of vLLM with
  one GPU, and a `ClusterIP` Service on port 8000.
* The `NodePool` has a taint, so nothing else lands on the GPU node, and a limit of 8 GPUs, so a mistake cannot
  start a fleet.
* The model is downloaded from Hugging Face when the Pod starts. There is no image to build and no volume to
  keep.
* `eksdemo uninstall example-llm` removes the Pod, and the GPU node goes with it.

Everything below was run on 2026-12-23 on real clusters (us-east-2, Kubernetes 1.37, vLLM v0.35.0). The results
are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

![A Service and a Deployment of vLLM in the namespace llm. The Pod asks for a GPU, the NodePool llm-gpu adds a GPU node, and the model is downloaded from Hugging Face when the Pod starts.](images/eksdemo-llm-inference.png)

*Drawn from what `describe_architecture` of the [MCP server](mcp.md#draw-the-architecture-of-an-application) returns for this application. Source: [`architecture/eksdemo-llm-inference.drawio`](architecture/eksdemo-llm-inference.drawio).*

1. [Install](#install)
2. [Ask the model](#ask-the-model)
3. [The models](#the-models)
4. [A larger model on two GPUs](#a-larger-model-on-two-gpus)
5. [What it costs](#what-it-costs)
6. [What to point out during the demo](#what-to-point-out-during-the-demo)
7. [Clean up](#clean-up)
8. [The large models](#the-large-models)
9. [Good to know](#good-to-know)

## Install

On EKS Auto Mode there is nothing to install first: Auto Mode adds the node, and its GPU nodes come with the
NVIDIA driver and device plugin.

```
eksdemo create cluster demo --auto-mode
eksdemo install example-llm -c demo
```

On a cluster with node groups the node is added by Karpenter, and the install stops with a message when it is
not there:

```
eksdemo create cluster demo
eksdemo install karpenter -c demo
eksdemo install example-llm -c demo
```

Watch the node arrive and the model load:

```
kubectl get nodeclaims -w
kubectl -n llm get pods -w
```

In the run on Auto Mode the `NodeClaim` existed 7 seconds after the install and the node, a `g6e.xlarge` with
one NVIDIA L40S of 48 GiB, was `Ready` in about a minute. The Pod was ready 383 seconds after the install:
most of that is the image of vLLM, 10 GB compressed, and the download of the model.

On node groups, with Karpenter 1.15.4, the node was a `g6e.xlarge` with Bottlerocket, `Ready` in 66 seconds, and
the Pod with the `glm` preset was ready 671 seconds after the install.

## Ask the model

```
kubectl -n llm port-forward service/vllm 8000
```

```
curl -s http://localhost:8000/v1/chat/completions -H 'Content-Type: application/json' -d '{
  "model": "DeepSeek-R1-Distill-Qwen-7B",
  "messages": [{"role": "user", "content": "In one sentence, what is Amazon EKS?"}]
}'
```

The name of the model in the API is the part of the Hugging Face id after the organization.
`curl -s http://localhost:8000/v1/models` lists it.

## The models

`--model` takes a preset or any Hugging Face id that vLLM can serve and that fits the GPUs.

| `--model` | Model on Hugging Face | Size | Ready after the install | Answer to the question above |
|---|---|---|---|---|
| `deepseek` (default) | [`deepseek-ai/DeepSeek-R1-Distill-Qwen-7B`](https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-Qwen-7B) | 7.6 billion parameters | 383 s | 6 s, it reasons before it answers |
| `glm` | [`zai-org/glm-4-9b-chat-hf`](https://huggingface.co/zai-org/glm-4-9b-chat-hf) | 9.4 billion | 416 s | 1 s |
| `kimi` | [`moonshotai/Kimi-VL-A3B-Instruct`](https://huggingface.co/moonshotai/Kimi-VL-A3B-Instruct) | 16.4 billion, text and images | 527 s | 1 s |

The three are the small models of each family, the ones that fit one GPU of 48 GiB. The large ones are
[below](#the-large-models).

## A larger model on two GPUs

`--gpus` gives the Pod more than one GPU of the same node, and vLLM splits the model across them.
[`deepseek-ai/DeepSeek-R1-Distill-Qwen-32B`](https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-Qwen-32B),
32.8 billion parameters, does not fit one GPU of 48 GiB:

```
eksdemo install example-llm -c demo --model deepseek-ai/DeepSeek-R1-Distill-Qwen-32B --gpus 2 --max-model-len 32768
```

What the run found, in the order it happened:

| | |
|---|---|
| The node | `g6e` has no instance with two GPUs, so the node was a `g6e.12xlarge` with four, 10.49 USD an hour on demand in us-east-2 |
| Capacity | That size was not always there. The Pod had the event `InsufficientInstanceCapacity` for one Availability Zone after another, and the node came when capacity did: in about 5 minutes, in about 8, and once after about half an hour |
| Without `--max-model-len` | The weights loaded on the two GPUs and vLLM stopped: the model has a context of 131,072 tokens, whose cache needs 16 GiB, and 12.97 GiB were left. The message of vLLM says so, in `kubectl -n llm logs deploy/vllm --previous` |
| With `--max-model-len 32768` | The model answered, with about 43 GiB used on each of the two GPUs |

`--max-model-len` is the argument of vLLM with the same name. Use it when the weights fit and the context does
not.

## What it costs

| | |
|---|---|
| GPU node | `g6e.xlarge`, 1.861 USD an hour on demand in us-east-2 |
| While the model is installed | the node runs, with or without requests |
| After the uninstall | the node is gone: in the runs, 6 to 8 minutes after the command |

A demo of one hour costs about 2 USD of GPU. The `NodePool` only uses On-Demand capacity, so that the model is
not interrupted in the middle of a demo.

## What to point out during the demo

* **The GPU is asked for, not installed.** The Pod asks for `nvidia.com/gpu: 1` and the cluster adds a node that
  has it. On EKS Auto Mode the driver and the device plugin are part of the node. On node groups the node runs
  Bottlerocket, whose NVIDIA variant has both.
* **The API is the one of OpenAI.** An application that already calls that API changes one URL to use the model
  in the cluster.
* **The model is not on the internet.** The Service is a `ClusterIP`, and there is no flag to make it public: an
  inference endpoint without authentication does not go on a load balancer.
* **Zero when not in use.** No GPU node exists before the install or after the uninstall.

## Clean up

```
eksdemo uninstall example-llm -c demo
```

In the runs the GPU node was gone 376 to 454 seconds after the uninstall, and no GPU instance was left running
in the Region. Check it yourself:

```
kubectl get nodeclaims
aws ec2 describe-instances --filters Name=instance-type,Values='g*,p*' Name=instance-state-name,Values=running --query 'Reservations[].Instances[].[InstanceId,InstanceType]' --output text
```

## The large models

The models that make the news are much larger than the presets, and this example does not serve them. They are
described here so that the gap is clear.

| Model | Size, as Hugging Face reports it |
|---|---|
| [`deepseek-ai/DeepSeek-V3.2`](https://huggingface.co/deepseek-ai/DeepSeek-V3.2) | 685 billion parameters |
| [`zai-org/GLM-5.3`](https://huggingface.co/zai-org/GLM-5.3) | 753 billion |
| [`moonshotai/Kimi-K2-Instruct`](https://huggingface.co/moonshotai/Kimi-K2-Instruct) | 1,026 billion |
| [`moonshotai/Kimi-K3`](https://huggingface.co/moonshotai/Kimi-K3) | 2,780 billion |

Take Kimi-K2 as the example. Its
[deployment guide](https://huggingface.co/moonshotai/Kimi-K2-Instruct/blob/main/docs/deploy_guidance.md) says
that the smallest deployment is 16 GPUs of the H200 class, split over two nodes, with vLLM in tensor parallel
across them. On AWS that is two `p5en.48xlarge`, 8 NVIDIA H200 each: 63.296 USD an hour each on demand in
us-east-2, about 127 USD an hour for the pair, and capacity that is usually reserved ahead of time.

That is a different kind of deployment from this one:

* `example-llm` runs one Pod on one node. `--gpus` goes up to the GPUs of one node, as in the
  [run with two](#a-larger-model-on-two-gpus), and a model that needs two nodes needs a leader and worker set of
  Pods, not a Deployment.
* The weights are hundreds of gigabytes, so they are kept on a volume or in Amazon S3 instead of being
  downloaded at every start.
* At that price the node is not an On-Demand node that comes and goes with a demo.

Kimi-K2 was not run for this tutorial. The preset `kimi` is the model of the same family that fits one GPU.

## Good to know

* `--instance-family` changes the GPU. The default, `g6e`, has NVIDIA L40S GPUs of 48 GiB.
* When no node comes, read the events of the Pod: `kubectl -n llm describe pod -l app=vllm`. An
  `InsufficientInstanceCapacity` event means that AWS had no instance of that size at that moment, and the
  cluster keeps trying.
* The model is downloaded at every start of the Pod, because it is kept in the Pod and not on a volume. That
  keeps the example free of leftovers and makes every start as slow as the first.
* The DeepSeek preset starts vLLM with `--reasoning-parser deepseek_r1`, which puts the reasoning of the model
  in a field of its own, apart from the answer.
* The `kimi` preset starts vLLM with `--trust-remote-code`, because the model needs it: Python code that comes
  with the model runs in the Pod. The other two presets do not. Read the code of a model you do not know before
  you serve it this way.
* The presets are not gated on Hugging Face. A gated model needs a token, which this example does not handle.
* Your account needs a quota for the instance family: "Running On-Demand G and VT instances" for `g6e`, counted
  in vCPUs.
