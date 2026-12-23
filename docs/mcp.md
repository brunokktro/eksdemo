# Drive eksdemo from an AI agent (MCP server)

`eksdemo` has a [Model Context Protocol](https://modelcontextprotocol.io) (MCP) server built in. An AI agent
that speaks MCP, such as Kiro, Claude Code or Cursor, can then use `eksdemo` the way you do: look up an
application in the catalog, read what a cluster has, show what an install would do, and, when you allow it,
create the cluster and install the application.

Everything below was run on 2026-12-12 against a real cluster (us-east-1, Kubernetes 1.36). The results are
in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

1. [Connect an agent](#connect-an-agent)
2. [What the agent can do](#what-the-agent-can-do)
3. [Allow changes](#allow-changes)
4. [What the server refuses](#what-the-server-refuses)
5. [Test it yourself](#test-it-yourself)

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

The server starts read-only. It offers seven tools, and none of them changes anything:

| Tool | What it does |
|---|---|
| `list_applications` | The catalog: every application `eksdemo install` knows, with a search |
| `describe_application` | The usage and the flags of one application |
| `list_resources` | The kinds of resources that `get` can read |
| `get` | `eksdemo get <resource>` as JSON: clusters, nodes, load balancers, IAM roles and the other get commands |
| `plan_install` | `eksdemo install <application> --dry-run`: the IAM roles, the Helm chart and values or the manifests it would create |
| `plan_create_cluster` | `eksdemo create cluster <name> --dry-run`: the `eksctl` configuration it would use |
| `describe_architecture` | What an install would create, as components to draw: IAM roles with the AWS services they reach, CloudFormation stacks with their resource types, Helm releases, Kubernetes objects and AWS API calls, plus a guide to draw them |

Things to ask the agent, with the server connected:

* "Which applications does eksdemo have for autoscaling?"
* "What is running on the cluster demo? How many nodes, of which instance types?"
* "Show me what installing Karpenter on the cluster demo would create."
* "What would an EKS Auto Mode cluster on Kubernetes 1.37 look like?"
* "Draw the architecture of Karpenter on the cluster demo."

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
`eksdemo mcp config --allow-changes` prints that configuration. Six more tools appear:

| Tool | What it does |
|---|---|
| `install_application` | `eksdemo install <application>` on a cluster |
| `uninstall_application` | `eksdemo uninstall <application>` |
| `create_cluster` | `eksdemo create cluster <name>`, about 15 minutes |
| `delete_cluster` | `eksdemo delete cluster <name>`. It cannot be undone |
| `job_status` | State of a job: running, succeeded or failed, how long it has run and the end of its output |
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
