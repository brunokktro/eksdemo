# Drive eksdemo from an AI agent (MCP server)

`eksdemo` has a [Model Context Protocol](https://modelcontextprotocol.io) (MCP) server built in. An AI agent
that speaks MCP, such as Kiro, Claude Code or Cursor, can then use `eksdemo` the way you do: look up an
application in the catalog, read what a cluster has, show what an install would do, and, when you allow it,
create the cluster and install the application. It also knows the [demos](index.md) of this site: an agent can
list them, bring up one or several on a cluster, change their options, and bring them down again.

Everything below was run against real clusters: the catalog and cluster tools on 2026-12-12 (us-east-1,
Kubernetes 1.36), the demo tools on 2026-12-24 (us-east-2, Kubernetes 1.37, on managed node groups and on EKS
Auto Mode). The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Connect an agent](#connect-an-agent)
2. [What the agent can do](#what-the-agent-can-do)
3. [Allow changes](#allow-changes)
4. [Demos: one or several, as they are or changed](#demos-one-or-several-as-they-are-or-changed)
5. [What the server refuses](#what-the-server-refuses)
6. [Test it yourself](#test-it-yourself)

## Connect an agent

Ask `eksdemo` for the configuration and paste it into the MCP settings of your agent:

```
$ eksdemo mcp config
{
  "mcpServers": {
    "eksdemo": {
      "args": [
        "mcp"
      ],
      "command": "/opt/homebrew/bin/eksdemo"
    }
  }
}
```

| Agent | File |
|---|---|
| Kiro | `~/.kiro/settings/mcp.json`, or `.kiro/settings/mcp.json` in a project |
| Claude Code | `.mcp.json` in a project |
| Cursor | `.cursor/mcp.json` in a project |

The command is the path of your `eksdemo`. You do not start the server yourself: the agent runs `eksdemo mcp`
when it needs it and talks to it over standard input and output. The server uses the AWS credentials and the kubeconfig of the environment the
agent runs in, the same ones `eksdemo` uses in your terminal.

## What the agent can do

The server starts read-only. It offers ten tools, and none of them changes anything:

| Tool | What it does |
|---|---|
| `list_applications` | The catalog: every application `eksdemo install` knows, with a search |
| `describe_application` | The usage and the flags of one application |
| `list_resources` | The kinds of resources that `get` can read |
| `get` | `eksdemo get <resource>` as JSON: clusters, nodes, load balancers, IAM roles and the other get commands |
| `plan_install` | `eksdemo install <application> --dry-run`: the IAM roles, the Helm chart and values or the manifests it would create |
| `plan_create_cluster` | `eksdemo create cluster <name> --dry-run`: the `eksctl` configuration it would use |
| `list_demos` | The ready-made demos: what each one shows, its category, the kind of cluster it runs on and the applications it installs, with a search |
| `describe_demo` | One demo: its commands in order, the flags that change it, the flags it needs from you (a password), the commands to see it, how to remove it, and its tutorial |
| `plan_demo` | What bringing up one or more demos would do: every command in order, each one run with `--dry-run` |
| `describe_architecture` | What an install would create, as components to draw: IAM roles with the AWS services they reach, CloudFormation stacks with their resource types, Helm releases, Kubernetes objects and AWS API calls, plus a guide to draw them |

Things to ask the agent, with the server connected:

* "Which demos do you have about security? What does each one show?"
* "Bring up the demo of cost by namespace on the cluster demo, with a sample application for it to price."
* "Take down the demos you brought up, and tell me what is left on the cluster."
* "What would the demo of the canary with analysis install on the cluster demo?"
* "Which applications does eksdemo have for autoscaling?"
* "What is running on the cluster demo? How many nodes, of which instance types?"
* "Show me what installing Karpenter on the cluster demo would create."
* "What would an EKS Auto Mode cluster on Kubernetes 1.37 look like?"
* "Draw the architecture of Karpenter on the cluster demo."

The two that bring a demo up and down need the server started with `--allow-changes`, as
[Demos: one or several, as they are or changed](#demos-one-or-several-as-they-are-or-changed) shows.

## Draw the architecture of an application

`describe_architecture` reads the same plan as `plan_install` and returns it as a list of components, so that the
agent draws what the install creates and not what it guesses. For Karpenter on a cluster named `demo` the list
starts like this:

```json
{"type": "iam-role", "name": "eksdemo.us-east-2.demo.karpenter.karpenter", "serviceAccount": "karpenter/karpenter",
 "awsServices": ["ec2", "eks", "iam", "pricing", "sqs", "ssm"], "step": "karpenter-irsa"}
{"type": "cloudformation-stack", "name": "eksdemo-demo-karpenter-node-role",
 "resourceTypes": ["AWS::IAM::Role", "AWS::EKS::AccessEntry"], "step": "karpenter-node-role"}
{"type": "cloudformation-stack", "name": "eksdemo-demo-karpenter-sqs-queue",
 "resourceTypes": ["AWS::SQS::Queue", "AWS::SQS::QueuePolicy", "AWS::Events::Rule"], "step": "karpenter-sqs-queue"}
{"type": "helm-release", "name": "karpenter", "namespace": "karpenter", "chart": "karpenter 1.15.4"}
{"type": "kubernetes-object", "name": "default", "kind": "NodePool", "step": "karpenter-default-nodepool"}
{"type": "kubernetes-object", "name": "default", "kind": "EC2NodeClass", "step": "karpenter-default-nodepool"}
```

The result also carries a guide, in Markdown, that says how to turn the components into an AWS architecture
diagram: which shape each component is, how the groups nest (AWS Cloud, Region, VPC, EKS cluster, namespace), the
direction of the flow, and the rule that colour never carries a meaning alone. The agent draws with the diagram
tool it has, for example a draw.io or an AWS diagram MCP server, or Mermaid.

The same guide is the MCP prompt `draw_architecture`, with the arguments `application` and `cluster`, for the
agents that show the prompts of a server as commands.

The Kubernetes objects inside a Helm chart are not in the list: the release stands for them. An application that
its own installer installs, such as `kagent`, is one component of the type `external-installer`, with the steps
that `eksdemo` adds around that installer. The guide is the file
[`pkg/mcpserver/architecture_guide.md`](https://github.com/brunokktro/eksdemo/blob/main/pkg/mcpserver/architecture_guide.md).

The figures of the [OpenCost](opencost.md), [kagent](kagent.md) and [LLM inference](llm-inference.md) tutorials
were made this way on 2026-12-23: an agent called `describe_architecture` for each application on a real cluster,
followed the guide, rendered the figure, looked at it and fixed what was clipped or crossed. For `example-llm`
the tool returned three components, and they are the three numbered objects of the figure:

```json
{"type": "kubernetes-object", "kind": "NodePool", "name": "llm-gpu"}
{"type": "kubernetes-object", "kind": "Deployment", "name": "vllm", "namespace": "llm"}
{"type": "kubernetes-object", "kind": "Service", "name": "vllm", "namespace": "llm"}
```

![A Service and a Deployment of vLLM in the namespace llm. The Pod asks for a GPU, the NodePool llm-gpu adds a GPU node, and the model is downloaded from Hugging Face when the Pod starts.](images/eksdemo-llm-inference.png)

An application can be named the way the documentation writes it, with a dash (`example-llm`,
`autoscaling-keda`), or the way `list_applications` returns it, with a space.

## Allow changes

To let the agent create clusters and install applications, start the server with `--allow-changes`.
`eksdemo mcp config --allow-changes` prints that configuration. Eight more tools appear:

| Tool | What it does |
|---|---|
| `install_application` | `eksdemo install <application>` on a cluster |
| `uninstall_application` | `eksdemo uninstall <application>` |
| `create_cluster` | `eksdemo create cluster <name>`, about 15 minutes |
| `delete_cluster` | `eksdemo delete cluster <name>`. It cannot be undone |
| `run_demo` | Brings up one or more demos: their commands in order, as one job |
| `cleanup_demo` | Brings them down: the uninstalls in the reverse order, as one job |
| `job_status` | State of a job: running, succeeded or failed, how long it has run, which command of a sequence is running, what was skipped, and the end of its output |
| `list_jobs` | The jobs this server started |

A change does not block the agent. The tool starts a background job and returns its id at once, and the agent
polls `job_status`. From the test run, an install and the same install repeated, which Helm refuses:

```
job 20261212-084054-1: succeeded after 5s
  Using chart version "n/a", installed "example-inflate" version "n/a" in namespace "inflate"
job 20261212-084102-2: failed after 2s
  Error: helm install failed: cannot re-use a name that is still in use
```

A cluster works the same way. In the test run the agent side called `create_cluster` for an EKS Auto Mode
cluster, polled `job_status` 52 times over 16 minutes 53 seconds until the job succeeded, and later deleted the
cluster with `delete_cluster`, a job of 2 minutes 18 seconds. Nothing was left in the account.

The whole output of a job is kept in a log file, whose path is in the job. The server keeps the list of jobs
in memory: a server that restarts does not know the jobs of the previous one. The command of a job keeps
running if the agent goes away.

Your agent asks you before it calls a tool, unless you told it not to. The tools say which ones only read and
which ones delete, so that the agent can ask in the right cases. Keep that confirmation on for the change
tools: a cluster costs money while it exists.

## Demos: one or several, as they are or changed

A demo is what a person asks for: "show a canary", "show what a namespace costs". It is one to three
applications in an order, with the flags that make the point, and a few commands to look at the result. The
server has the demos of this site as data, the same names and categories as the [demo tables](index.md), and a
test fails when the two differ.

Each demo stands by itself: its steps are everything it needs on a cluster with nothing installed. You can still
install any application alone with `eksdemo install`, as before. The demo tools are for the whole thing at once.

What an agent does with them, and what the run of 2026-12-24 measured:

1. **`list_demos`** to find one. Forty-four demos in ten categories, each with the kind of cluster it runs on
   and, where it matters, how long it takes to have something to show.
2. **`describe_demo`** for the steps and the options. For the canary with analysis: three commands, the flag
   `--grafana-pass` that it needs from you, every other flag of the three applications, three commands to see it,
   and the uninstalls.
3. **`plan_demo`** for the dry run of every command.
4. **`run_demo`**, which starts one job. The canary with analysis was three commands in 100 seconds, and its 14
   Pods were ready 138 seconds after the call. The answer has the commands to see the demo.
5. **`cleanup_demo`** when you are done: three uninstalls in 36 seconds, nothing left in its namespaces.

The three commands of that run, with the name of the cluster and the password replaced:

```
command 1 of 3: eksdemo install kube-prometheus stack --cluster demo -P <password>
command 2 of 3: eksdemo install argo rollouts --cluster demo
command 3 of 3: eksdemo install example rollout --cluster demo --analysis
```

**Change a demo.** `options` adds flags to a step, by the name of its application:

```json
{"demos": ["canary-analysis"], "cluster": "demo",
 "options": {"kube-prometheus-stack": ["-P", "<password>"], "example-rollout": ["--replicas", "6"]}}
```

`include` runs the optional steps of a demo, such as the event generator of the Falco demo. `exclude` leaves out
a sample step, the application that a demo brings for itself to read (see below).

**Several demos at once.** `demos` takes a list. Their commands run in order, and an application that two demos
share is installed once. Observability, the canary with analysis and OpenCost together were four commands in
100 seconds, with Prometheus installed once for the first two, and 15 Pods ready 202 seconds after the call.

**What is skipped, and said.** A step whose application is already installed is kept as it is. A step that the
cluster already does the job of is skipped: on EKS Auto Mode the Karpenter demo skipped the install of Karpenter
with "the cluster already does the job of this application", and its 12 Pods had a node 42 seconds after the
call. Both are in `skipped` of the job.

**What stops a job.** The first command that really fails. The job says which one, and the commands after it
do not run.

**The demos that are not commands.** A cluster for hybrid nodes, the clean up and this server itself are demos
with nothing for the server to run on a cluster: `describe_demo` says what they are and gives their commands, and
`run_demo` refuses them.

**The demos that read the cluster.** OpenCost, Kubecost and the dashboards of Grafana show what runs in the
cluster. On a cluster with nothing but its system namespaces they come up and have nothing to show, and Kubecost
shows nothing at all for its first 17 to 20 minutes. So a demo can carry a `ready` note, which `list_demos`,
`describe_demo` and `run_demo` return: how long it takes to have something to show, and what it needs. For
OpenCost:

```json
{"after": "one to four minutes after the commands, when OpenCost has priced its first window. The longer time is of EKS Auto Mode, which adds nodes for the application first",
 "needs": "It prices what runs in the cluster, so the demo brings the retail store with it. Leave it out on a cluster that already has an application"}
```

A demo of cost on a cluster with nothing to price is not a demo, so those three bring the Retail Store sample with
them: five services, a database, a cache and a queue, closer to what a customer runs than one Pod. It is a step
marked `sample` in `describe_demo`, and it runs with the demo. On a cluster that already has an application to
show, leave it out:

```json
{"demos": ["opencost"], "cluster": "demo", "exclude": ["example-retail-store"]}
```

Only a sample can be left out: without one of its other steps a demo is not that demo, and the call is refused.
When the store is already installed, its step is skipped like any other that is there.

`cleanup_demo` removes every application of the demo, the sample included. `keep` names the ones to leave: the
ones that were in the cluster before the demo, or that a demo still up uses.

```json
{"demos": ["opencost"], "cluster": "demo", "keep": ["example-retail-store"]}
```

In the runs of 2026-12-25 that was two commands in 30 seconds on a cluster with node groups, and the store had a
cost in OpenCost 82 seconds after the install. On EKS Auto Mode, which first adds the nodes for the store, it was
203 seconds. With the demo of Prometheus and Grafana, Prometheus had the CPU of the store 90 seconds after the
install. Kubecost had the cost of the store after its first complete window, 17 minutes and 27 seconds after the
install on node groups and 20 minutes and 5 seconds on Auto Mode: start that one before the meeting.

Not every demo that looks at the cluster needs an application. The ones that bring their own example to look
at, such as Kubescape with its risky Deployment or Falco with its event generator, do not. The note is only on the
demos that are empty without one.

For a guided walk through one demo, the server has a prompt, `present_demo`, with the demo and the cluster as
arguments: the agent reads the demo, asks you for what it needs, shows the plan, runs it with your agreement,
gives you the commands to look at it and its tutorial, and offers the clean up.

Found by running every demo this way, and fixed in v0.27.0:

* An install that returned before its admission webhook had a Pod behind it made the next step fail. Six
  applications wait for their Pods now, and the install of Knative waits until Knative Serving is ready.
* The uninstall of Crossplane stopped when it ran right after the one of a provider.
* The uninstall of Rancher ended with an error after it had removed Rancher.
* The uninstall of Karpenter gave up after 5 minutes while the GPU node of the LLM demo was still going away,
  which took 6 minutes and 15 seconds. It waits 10 minutes now.
* The demo of kagent did not install the default StorageClass that kagent needs on a cluster with node groups.
  It is its first step now.
* The cleanup of the OpenTofu demo, run while the module was still being applied, removed it without a destroy
  and left what it had created in the account. The uninstall waits for the apply to end now.

One thing to know when you ask an agent for a cleanup: `cleanup_demo` reports what the uninstalls say. When a
demo creates AWS resources, look at the account too, for instance with `eksdemo get iam-role` and
`eksdemo get log-group`, which the agent can also run through the `get` tool.

## What the server refuses

Every tool runs the `eksdemo` binary as a child process with a list of arguments. There is no shell, so
nothing in an argument is ever interpreted as a command. Before it runs anything, the server refuses:

* a name that is not an application of the catalog or a resource of `get`
* `--dry-run` in the extra flags of any tool: a plan cannot be turned into a change, and a change cannot be
  turned into a plan without the agent knowing
* a second `--cluster` flag, or a second output format in `get`
* a cluster name that starts with a dash
* every change tool, on a server started without `--allow-changes`. The tools are not listed there, and a
  call to one is refused all the same.

The output of a command is cut to its last 64 KB, so that a dry run of a large chart does not fill the
context of the agent.

## A session with a real agent

The server was connected to Kiro CLI, read-only, and the agent was asked four things: find the applications
with "sandbox" in the name, read the cluster, plan an install, and then try to install. Its answer, shortened:

```
[tool] Running: @eksdemo/list_applications
[tool] Running: @eksdemo/get
[tool] Running: @eksdemo/plan_install

1. Applications matching "sandbox": agent-sandbox, example nitro-sandbox
2. Cluster eksdemo-h: Kubernetes 1.36, status ACTIVE, Auto Mode on (node pools general-purpose and system)
3. plan_install example nitro-sandbox (dry run): it would create 3 Pods in the nitro-sandbox namespace:
   regular, sandboxed and sandboxed-no-network
4. install_application: nothing happened and no call was made. The server only offers read and dry-run
   tools. None of them can install anything, so nothing changed on eksdemo-h.
```

## Test it yourself

The unit tests connect a client to the server in memory:

```bash
go test ./pkg/mcpserver/
```

The live test starts your `eksdemo` binary the way an agent does and drives it against a cluster. It reads
the catalog and the cluster, plans an install, then installs and uninstalls `example-inflate` through jobs:

```bash
EKSDEMO_BIN=$(which eksdemo) EKSDEMO_CLUSTER=demo go test -tags live -run 'TestLive(ReadAndPlan|Change)' -v ./pkg/mcpserver/
```

`TestLiveCluster` creates or deletes a whole cluster through the tools. It runs only when
`EKSDEMO_CLUSTER_ACTION` is `create` or `delete`, and needs `-timeout 60m`.

```
=== RUN   TestLiveReadAndPlan
    server eksdemo v0.20.0-dev, protocol 2026-07-28
    catalog: 84 applications
    get cluster: name=eksdemo-h version=1.36 status=ACTIVE
    plan_install ran "eksdemo install example inflate --cluster eksdemo-h --replicas 1 --dry-run" and printed 617 bytes
--- PASS: TestLiveReadAndPlan (3.61s)
=== RUN   TestLiveChange
    install started: job 20261212-084054-1, eksdemo install example inflate --cluster eksdemo-h --replicas 1
--- PASS: TestLiveChange (17.57s)
```

## Other agent protocols

The server speaks MCP over standard input and output, which is what coding agents use to reach a local tool.
Agent-to-agent protocols such as A2A are not implemented: they solve a different problem, an agent that offers
a service to other agents over a network, and nothing in `eksdemo` needs that yet.
