# VS Code IDE for EKS demos

A VS Code in the browser, ready for a demo: dark theme, no welcome page or pop-ups, the AI chat panel turned off,
and `kubectl`, `eksctl`, `helm`, `k9s`, `eks-node-viewer` and `eksdemo` already installed. The terminal opens on a
banner that shows the cluster in use.

![The IDE with a terminal that opens on the EKS Demos banner, the cluster name and the tools, followed by kubectl get nodes and eksdemo get cluster.](images/ide-welcome.png) It runs on its own EC2 instance, so it keeps working while you
break and repair the cluster you are demonstrating.

```
eksdemo create vscode demo-ide --cluster demo
eksdemo connect vscode demo-ide
```

## How it works

* **One CloudFormation stack.** `eksdemo create vscode NAME` creates the stack `eksdemo-vscode-NAME` from
  [`pkg/resource/vscode/vscode-server.yaml`](../pkg/resource/vscode/vscode-server.yaml): an EC2 instance, its IAM
  role, a security group and a generated password in AWS Secrets Manager.
* **No AMI to maintain.** The instance starts from the latest Amazon Linux 2023 AMI and installs everything at first
  boot (UserData). Tool versions are pinned in the template and every download is checked against its SHA-256.
  The stack only reports `CREATE_COMPLETE` after the IDE answers its health check, so a failed install fails the
  stack with the failing step as the reason.
* **No inbound access.** The security group has no inbound rule and VS Code listens on the loopback interface only.
  `eksdemo connect vscode NAME` opens an AWS Systems Manager port forwarding session and prints a URL that
  signs you in.
* **No login page.** The URL carries the password as `?tkn=...`. The IDE answers with the session cookie and a
  redirect that takes the password out of the address bar. A wrong or missing token gets the login page.
* **Stops when idle.** After 2 hours without a browser connected the instance stops itself. The disk is kept, and
  `eksdemo connect vscode NAME` starts it again. Change it with `--idle-timeout`, or disable it with `--idle-timeout 0`.

## What you need

* The [Session Manager plugin](https://docs.aws.amazon.com/systems-manager/latest/userguide/session-manager-working-with-install-plugin.html)
  is **not** required for `eksdemo connect vscode`, the port forwarding client is built in.
* A subnet with outbound internet access. Without `--subnet-id`, `eksdemo` picks a public subnet of the cluster VPC
  when you use `--cluster`, or of the default VPC when you do not.
* With `--cluster`: a cluster whose authentication mode includes the EKS API (`API` or `API_AND_CONFIG_MAP`), which
  is the default for clusters created by `eksdemo create cluster`.

## Steps

1. Create the IDE. It takes about 13 minutes, 7 of them building `eksdemo` from source on the instance.

```
eksdemo create vscode demo-ide --cluster demo
```

With `--cluster`, the IDE role gets cluster admin through an EKS access entry and the kubeconfig is ready, so
`kubectl get nodes` works in the first terminal you open. Without it you get the same IDE with no cluster access.

2. Connect. Keep this command running while you use the IDE.

```
eksdemo connect vscode demo-ide
```

Open the URL it prints, which looks like `http://localhost:8080/?folder=/home/ec2-user/demo&tkn=...`. It opens
the IDE directly, with no login page. Use `--local-port` if 8080 is taken on your machine.

The URL contains the password, so it stays in the terminal and in the browser history. It only works while the
tunnel is open, and opening the tunnel needs AWS credentials allowed to start a Systems Manager session on the
instance. Avoid running `eksdemo connect vscode` on a shared screen.

3. Delete it when the demo ends, before you delete the cluster. An IDE created with `--cluster` lives in the
   cluster VPC, and the VPC cannot be deleted while the IDE is there.

```
eksdemo delete vscode demo-ide
eksdemo delete cluster demo
```

## AWS permissions inside the IDE

By default the instance role only allows Systems Manager access and, with `--cluster`, Kubernetes access to that
cluster. The AWS CLI and `eksdemo` commands that call AWS APIs need more. `eksdemo` creates clusters, IAM roles and
load balancers, so in a disposable demo account the practical choice is:

```
eksdemo create vscode demo-ide --cluster demo --policy-arn arn:aws:iam::aws:policy/AdministratorAccess
```

To only look at things, a read-only policy is enough. With it the `eksdemo get` commands and `eks-node-viewer`
work in the IDE terminal, and nothing can be created or deleted from there:

```
eksdemo create vscode demo-ide --cluster demo --policy-arn arn:aws:iam::aws:policy/ReadOnlyAccess
```

Anyone who can start a Systems Manager session on the instance can use that role. Use it in demo accounts, not in
accounts with production workloads.

## Options

| Flag | Default | Meaning |
|---|---|---|
| `--cluster`, `-c` | none | Cluster the IDE gets admin access and a kubeconfig for |
| `--instance-type`, `-i` | `t3.large` | x86_64 instance type with at least 8 GiB of memory |
| `--volume-size` | `40` | Root volume size in GiB |
| `--subnet-id` | picked for you | Subnet with outbound internet access |
| `--idle-timeout` | `2h` | Stop the instance after this long without a browser connected, `0` disables it |
| `--policy-arn` | none | Managed policy attached to the instance role |
| `--eksdemo-ref` | `main` | Branch or tag of `eksdemo` built inside the IDE |
| `--dry-run` | | Print the stack name and parameters without creating anything |

## Use the template without eksdemo

The template has no `eksdemo` placeholders. Deploy it with the AWS CLI or the console:

```
aws cloudformation deploy --stack-name eksdemo-vscode-demo-ide \
  --template-file pkg/resource/vscode/vscode-server.yaml --capabilities CAPABILITY_IAM \
  --parameter-overrides VpcId=vpc-... SubnetId=subnet-... ClusterName=demo
```

The stack outputs `OpenTunnel` and `GetPassword` are the two commands to connect with the AWS CLI. Then browse to
`http://localhost:8080/?tkn=PASSWORD`, or to `http://localhost:8080` and type the password. This path does need the
Session Manager plugin.

## Troubleshooting

* **The stack fails with "bootstrap failed at line ...".** The reason names the command that failed. The full log is
  `/var/log/eksdemo-vscode.log` on the instance, but a failed stack rolls back and removes the instance. To keep it
  for inspection, deploy the template yourself with `aws cloudformation create-stack --disable-rollback`.
* **The stack fails with "WaitCondition timed out".** The instance never reported back, usually because it could
  not reach the internet. Use a subnet with a NAT gateway or one that assigns public IP addresses.
* **`kubectl` answers "Unauthorized" or cannot reach the server.** Check that the IDE was created with `--cluster`
  and that the cluster API endpoint is reachable from the IDE subnet. A private-only endpoint needs the IDE in the
  cluster VPC and the cluster security group allowing HTTPS from the IDE security group.
* **Updating the tools.** Delete and create the IDE again. The pinned versions live in the `Parameters` section of
  the template, each next to its SHA-256.
* **`delete vscode` returned and the stack stays in `DELETE_IN_PROGRESS`.** Seen once in three deletes on
  2026-12-23, and not reproduced: the instance ended `stopped` and not `terminated`, and CloudFormation went on
  waiting for it. Terminate the instance and the stack finishes in under a minute:
  `aws ec2 terminate-instances --instance-ids <instance id>`. The id is in the resources of the stack
  `eksdemo-vscode-<name>`.
