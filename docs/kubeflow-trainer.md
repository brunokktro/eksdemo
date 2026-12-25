# Train a model on two GPU nodes with Kubeflow Trainer

Show distributed training as a Kubernetes object: one `TrainJob`, two GPU nodes that appear for it, two Pods that
train the same model together, and the nodes gone when the job ends.

[Kubeflow Trainer](https://www.kubeflow.org/docs/components/trainer/) separates two people. Who runs the platform
writes a *runtime* once: which image, which nodes, which framework. Who trains a model writes a `TrainJob`: the
runtime, how many nodes, how many GPUs each, the command. The trainer turns that into Pods and gives each one the
address of the others, which is the part that PyTorch needs to train on more than one machine.

* `eksdemo install kubeflow-trainer` installs the controller of Kubeflow Trainer and JobSet, which it uses to run
  the Pods of a job as a group.
* `eksdemo install example-trainjob` creates a NodePool only for GPU nodes, a runtime `torch-gpu`, and the TrainJob
  `fashion-mnist` in the namespace `training`: a small image classifier trained on the
  [Fashion-MNIST](https://github.com/zalandoresearch/fashion-mnist) images by two Pods, each with one GPU, each on
  a node of its own.

Everything below was run on 2026-12-25 on real clusters (us-east-2, Kubernetes 1.37, Kubeflow Trainer 2.4.0,
`g6.xlarge` nodes with one NVIDIA L4 each), one with managed node groups and one with EKS Auto Mode. Where two
numbers are given, the first is of the node group cluster. The results are in
[VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Run it

The GPU nodes are added by Karpenter. EKS Auto Mode has it built in. On a cluster with node groups, install it
first:

```
eksdemo create cluster demo
eksdemo install karpenter -c demo
eksdemo install kubeflow-trainer -c demo
eksdemo install example-trainjob -c demo
```

On Auto Mode leave the second line out. Without a Karpenter the example stops before it creates anything, and says
which command installs it.

Follow the nodes and the log while the job runs. The log goes away with the nodes, which start to leave a minute
after the job ends:

```
kubectl get nodes -l eksdemo.io/training-gpu=true -w
kubectl -n training logs -f -l app=fashion-mnist --prefix
```

In the runs the two GPU nodes were in the cluster 59 and 74 seconds after the install of the example, the two
Pods were running after 135 and 125 seconds, most of that the image of PyTorch, and the job was complete after 165
and 155 seconds:

```
[pod/fashion-mnist-node-0-0-jvzn4/node] rank 0 of 2 on i-0cd989af0123aabdb.us-east-2.compute.internal: cuda (NVIDIA L4), backend nccl
[pod/fashion-mnist-node-0-1-rdfxr/node] rank 1 of 2 on i-019d932c0d38d15e4.us-east-2.compute.internal: cuda (NVIDIA L4), backend nccl
[pod/fashion-mnist-node-0-0-jvzn4/node] epoch 1 of 3: loss 0.2373, 3.7 s, 30000 images on each of 2 nodes
[pod/fashion-mnist-node-0-0-jvzn4/node] epoch 2 of 3: loss 0.3448, 3.2 s, 30000 images on each of 2 nodes
[pod/fashion-mnist-node-0-0-jvzn4/node] epoch 3 of 3: loss 0.2761, 3.2 s, 30000 images on each of 2 nodes
[pod/fashion-mnist-node-0-0-jvzn4/node] training is finished: 3 epochs in 10.8 s on 2 nodes, accuracy on the 10000 test images 87.4%
```

What to point out:

* **Two ranks, two nodes, two GPUs.** Each Pod says which node it is on and that it found a GPU. `nccl` is the
  NVIDIA library that the two processes use to exchange gradients.
* **The work is split.** The 60,000 training images are 30,000 on each node for every pass.
* **Nobody wrote the addresses.** The TrainJob says `numNodes: 2` and `torchrun`. Kubeflow Trainer told each Pod
  how many processes there are and where the first one is.

The job, and what it became:

```
kubectl -n training get trainjob,jobset,pods
kubectl -n training get trainjob fashion-mnist -o yaml
```

## The nodes go away

The NodePool of the example removes a node that has had no Pod for a minute. A Pod that ended does not count.
In the runs the two GPU nodes were gone 502 and 480 seconds after the job ended: a minute with no Pod, and then the
time a GPU node takes to drain and terminate. The Pods of the job and their log go with the nodes.

The TrainJob stays in the cluster as `Complete`, as the record of the run.

## Change it

`eksdemo install example-trainjob` takes `--epochs` (3), `--nodes` (2, from 1 to 8, the limit of GPUs of the
NodePool) and `--instance-family` (`g6`). The runs of this page used the defaults. Uninstall the example before
installing it again with other flags.

## What it leaves out

* **The data and the model.** Each Pod downloads the images to its own disk, and the trained model is not saved.
  A real job reads from Amazon S3 or a shared file system and writes checkpoints there.
* **Spot.** The nodes are On-Demand, so that a demo is not interrupted.
* **A queue.** Two jobs at once would each ask for nodes. Kueue, which Kubeflow Trainer works with, is what
  decides who waits.
* A small model on purpose: the point is the two nodes working together, not the accuracy.

## Clean up

```
eksdemo uninstall example-trainjob -c demo
eksdemo uninstall kubeflow-trainer -c demo
eksdemo uninstall karpenter -c demo --delete-dependencies
```

In the runs the three uninstalls took 105 seconds on the node group cluster, and the two of EKS Auto Mode took 82.
Nothing was left in the namespaces `training` and `kubeflow-system`, no NodePool, no webhook configuration, no
cluster role, and no GPU instance in the account. The custom resource definitions stay, as Helm leaves them.

Two things the cluster taught this example, both seen in its first runs:

* The admission webhook of Kubeflow Trainer refuses a TrainJob whose runtime it does not know yet. Created
  together, in one release, the job was refused: `specified trainingRuntime must be created before the TrainJob is
  created`. The example now creates the runtime, waits until the webhook would accept the job, and then creates it.
* An uninstall of Karpenter leaves its custom resource definitions. The example looked for the definition of
  NodePool to know whether Karpenter was there, found it on a cluster where Karpenter had been uninstalled, and
  its Pods waited for nodes that nobody would add. It now looks for a Karpenter that is running.
  `eksdemo install example-llm` had the same check, and has the same fix.
