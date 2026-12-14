# Scale workers from zero on an SQS queue with KEDA

Show an application that costs nothing while it has no work. [KEDA](https://keda.sh/) reads the length of an
Amazon SQS queue and runs one worker Pod for every few messages, up to a limit, and none at all when the queue
is empty.

* `eksdemo install autoscaling-keda` installs KEDA with an IAM role for its operator. The role can read the
  attributes of a queue and CloudWatch metrics, nothing else.
* `eksdemo install example-keda-sqs` creates the queue `eksdemo-keda-<cluster>` with CloudFormation, a worker
  Deployment with no replica, an IAM role for the workers, and the `ScaledObject` that connects them.
* Each worker takes one message, works on it for 2 seconds, and deletes it.

Everything below was run on 2026-12-14 on a real cluster (us-east-2, Kubernetes 1.35, KEDA chart 2.21.1). The
results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Install](#install)
2. [Send work](#send-work)
3. [What to point out during the demo](#what-to-point-out-during-the-demo)
4. [Clean up](#clean-up)
5. [Good to know](#good-to-know)

## Install

```
eksdemo create cluster demo
eksdemo install autoscaling-keda -c demo
eksdemo install example-keda-sqs -c demo
```

With an empty queue there is no worker:

```
$ kubectl -n keda-sqs get scaledobject,deploy
NAME                          SCALETARGETKIND      SCALETARGETNAME   MIN   MAX   READY   ACTIVE   TRIGGERS
scaledobject.keda.sh/worker   apps/v1.Deployment   worker            0     10    True    False    aws-sqs-queue

NAME                     READY   UP-TO-DATE   AVAILABLE
deployment.apps/worker   0/0     0            0
```

## Send work

In a second terminal, watch the workers:

```
kubectl -n keda-sqs get deploy worker -w
```

Put 60 messages in the queue:

```
Q=$(aws sqs get-queue-url --queue-name eksdemo-keda-demo --query QueueUrl --output text)
for i in $(seq 1 60); do aws sqs send-message --queue-url $Q --message-body "job $i" >/dev/null; done
```

What the run measured, from the moment the 60 messages were in the queue:

| Moment | Workers |
|---|---|
| 19 seconds | 1, the first one: KEDA starts the Deployment from zero |
| 49 seconds | 4 |
| 72 seconds | 8 |
| 96 seconds | 10, the limit |
| 134 seconds | 0: the queue was empty and the cooldown of 30 seconds had passed |

## What to point out during the demo

* **Zero when idle.** The Deployment has no Pod while the queue is empty. Kubernetes alone cannot do that: the
  Horizontal Pod Autoscaler keeps at least one replica.
* **The signal is the work, not the CPU.** The number of workers follows the messages waiting in the queue, 5
  messages for each worker.
* **Two IAM roles.** KEDA reads the length of the queue with the role of its operator. The workers take and
  delete messages with a role of their own. Neither can do what the other does.

## Clean up

```
eksdemo uninstall example-keda-sqs -c demo --delete-dependencies
eksdemo uninstall autoscaling-keda -c demo --delete-dependencies
```

In the run, the queue, both IAM roles and the custom resource definitions of KEDA were gone afterwards.

## Good to know

* `--messages-per-worker`, `--max-replicas` and `--work-seconds` change the behavior: with a longer
  `--work-seconds` the queue empties more slowly and more workers run at once.
* The numbers of messages that SQS reports are approximate, so the count in the console can jump for a few
  seconds. KEDA reads the same numbers every 5 seconds.
* The worker is the AWS CLI image in a loop, so that the example has no image to build.
