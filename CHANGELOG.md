# Changelog

All notable changes to this fork are listed here. Versions continue the upstream numbering:
the last upstream release is v0.18.2.

## v0.32.0

Released on 2027-01-02. The thirteen issues that were open: the command line (a cluster chosen without `-c`,
colors in `--dry-run`, the /28 blocks of a subnet), load balancers inside the VPC, Vault over TLS, EKS Pod
Identity and EKS add-ons as ways to install, the managed collector of Amazon Managed Service for Prometheus,
and five new things to install. What was run, and what was not, is in
[docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `-c` is optional. Without it a command uses the only cluster of the Region or, with more than one, the cluster
  of the current kubeconfig context, and says which one on the standard error. A `delete` or an `uninstall`
  goes ahead without `-c` only when the Region has one cluster ([page](docs/command-line.md#the-cluster-of-a-command)).
- The YAML of `--dry-run` has colors on a terminal, and none in a pipe or a file. `--no-color`, `NO_COLOR` and
  `TERM=dumb` turn them off ([page](docs/command-line.md#colors-in-a-dry-run)).
- `eksdemo get subnet --show-prefix-count` counts the /28 blocks of each subnet that are free and the ones
  assigned as prefixes, for clusters with prefix delegation. Checked against Amazon EC2 on a subnet with 57 free
  addresses and no free block ([page](docs/command-line.md#the-28-blocks-of-a-subnet)).
- `--internal` on every application with `--ingress-host`, `--nlb` and `--public`: the load balancer has
  private addresses only ([tutorial](docs/install-game-2048.md#an-internal-load-balancer)). Argo CD now has the
  annotations of the load balancer on its Service, which it lacked.
- `eksdemo install vault --tls`: Vault answers over TLS only, with an authority and a certificate that the
  install makes, also with `--replicas 3` ([README](pkg/application/vault/README.md#vault-over-tls)).
- `--pod-identity` on `aws-lb-controller`, `external-dns`, `storage ebs-csi` and `karpenter`: the IAM role of
  the application comes from an EKS Pod Identity association, with no OIDC provider and no annotation on the
  service account ([tutorial](docs/pod-identity.md#an-application-of-the-catalog-with-eks-pod-identity)).
- `--addon` and `--addon-config` on the eight applications that EKS has as a managed add-on: the install
  creates the add-on, with the same IAM role, in the place of the chart
  ([tutorial](docs/install-ebs-csi-driver.md#as-an-eks-add-on)).
- `eksdemo create`, `get` and `delete amp-scraper`: the managed collector of Amazon Managed Service for
  Prometheus, which reads the metrics of a cluster with nothing installed in it. `delete cluster` deletes the
  collectors of the cluster first ([tutorial](docs/amp-scraper.md)).
- `eksdemo install gitea`: a Git server in the cluster, in one Pod, for a GitOps demo with no account on a Git
  host ([tutorial](docs/gitea.md)).
- `eksdemo install argo events` and `example-argo-events`: an HTTP request that creates an object in the
  cluster ([tutorial](docs/argo-events.md)).
- `eksdemo install aws-privateca-issuer`, with `--ca-arn` or `--create-ca`: certificates of AWS Private CA
  through cert-manager, shown with mutual TLS between two Pods ([tutorial](docs/aws-private-ca.md)).
- `eksdemo install ack sqs-controller`, `ack eventbridge-controller` and `example-kro-event-queue`: one object
  that becomes an SQS queue, an EventBridge rule and the policy between them
  ([tutorial](docs/platform-demo-kro-ack.md#a-second-api-a-queue-that-receives-events)).
- `eksdemo install example-nitro-sandbox --confidential`: a Pod in a confidential sandbox, with the policy that
  mode asks for ([tutorial](docs/nitro-sandbox.md#a-confidential-sandbox)).

- Five demos more in the list of the README, which the MCP server brings up and down: `gitea`, `argo-events`,
  `kro-event-queue`, `managed-collector` and `private-ca-mtls`. Each was run on a cluster with a managed node
  group and on one with EKS Auto Mode.

### Changed

- The uninstall of Vault deletes its volume claims.
- A second install of an application that is there says so, and what to do. It ended with the sentence of Helm,
  `cannot re-use a name that is still in use`.
- The site marks an application as validated from the tables of two columns too, and with the date of its
  newest run: seven applications had no mark, and nineteen had the date of an older run.

### Fixed

- An install in the seconds after an uninstall of the same application could end with no Ingress and no error:
  Helm adopted the Ingress that the uninstall was still deleting. An install now waits for what an uninstall is
  still deleting ([page](docs/command-line.md#an-install-right-after-an-uninstall)).
- The help of `--warm-pool` of `example-nitro-sandbox` showed part of its description as the type of the value.
  A test now refuses a backquote in the description of any flag.
- The architecture that the MCP server describes for an install did not have an object that a Helm release adds
  next to its chart.

## v0.31.1

Released on 2027-01-02. A cluster can be created with a regional NAT gateway, so that no zone is the way out of
the others, and the CloudFormation template of the Kubecost tutorial is valid in the tag. See
[docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `eksdemo create cluster --regional-nat` creates the VPC of the cluster with one regional NAT gateway and no
  zonal one. `eksctl` has no regional mode, so the create is three steps: `eksctl` creates the VPC and the
  control plane with no NAT gateway and no node group, `eksdemo` creates a CloudFormation stack with the gateway
  and the default route of each private route table, and `eksctl` creates the node group. With `--auto-mode`
  there is no third step. In the runs the stack took 124 and 109 seconds, a Pod in each of three zones and one
  on Fargate reached the internet, and with one zone off the network for four minutes one node of three was
  `NotReady` and the last call failed 65 seconds in ([tutorial](docs/create-cluster.md#a-regional-nat-gateway)).
  The default is still the one zonal gateway: a regional one is billed for each zone it is active in.
- `--regional-nat` is refused with `--private`, which has no NAT gateway, and with `--ipv6`, which it was never
  run with.

### Changed

- `eksdemo delete cluster` waits until the stack of the regional NAT gateway is gone before `eksctl` deletes the
  VPC.
- The tutorial of the zone outage starts the regional case from the flag, with the run on a cluster created
  with it next to the two runs of v0.31.0. The AWS CLI way stays, for a cluster that exists.

### Fixed

- `examples/kubecost/cur-athena-access.yaml` is valid YAML in the tag. In the tag v0.31.0 a description had a
  colon and a space and CloudFormation refused the file. It was fixed on `main` on the day of that release,
  deployed again from the file, and a test reads the template.

## v0.31.0

Released on 2027-01-01. A Service answers across two clusters, Kubecost reads the bill of the account, and the
zone outage has an answer for the zone of the NAT gateway. The multi-cluster demo is three commands: a VPC peering
between two clusters, the AWS Cloud Map MCS Controller, and an example whose client shows which cluster answered.
The site has 48 demos in ten categories. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- A Service across two clusters: `eksdemo install cloud-map-mcs-controller` installs the AWS Cloud Map MCS
  Controller v0.4.0, the implementation of the Multi-Cluster Services API of Kubernetes on AWS Cloud Map, with an
  IAM role for the nine calls it makes, and `eksdemo install example-multi-cluster-service` exports a Service and
  runs a client that prints which cluster answered. In the runs a client in each of two clusters had answers of
  both, and when one cluster lost every Pod of the Service, 2 calls failed and the other cluster answered from
  then on ([tutorial](docs/multi-cluster-service.md)).
- `eksdemo create vpc-peering <other cluster> -c <cluster>` peers the VPCs of two clusters, with a route in every
  route table of both and the security group rules for the Pods of one to reach the Pods of the other.
  `eksdemo get vpc-peering` lists the peerings of a cluster and `eksdemo delete vpc-peering` removes one. Two
  clusters with the same address range are refused, with the flag that gives the second one another.
- The CoreDNS of the cluster resolves `clusterset.local` with the `coredns` add-on as EKS manages it: a second
  CoreDNS with the multicluster plugin answers for that zone, and the add-on gets one server block, through its
  configuration values, that forwards to it. The uninstall takes the block out and leaves the add-on as it was.
- `eksdemo install kubecost eks` and `kubecost vendor` read the bill of the account: `--cur-athena-database`,
  `--cur-athena-table` and `--cur-athena-bucket` say where the Cost and Usage Report is, `--cur-role-arn` which
  role of the account that has it to assume, and `--spot-data-bucket` where the Spot data feed is. The install
  creates one IAM role for each part of Kubecost that reads, only when its flags are given. In the run the cloud
  cost part had 92 days of the bill of an organization 3 minutes and 26 seconds after it started
  ([tutorial](docs/install-kubecost.md#the-bill-of-the-account-in-kubecost)).
- [examples/kubecost/cur-athena-access.yaml](examples/kubecost/cur-athena-access.yaml), a CloudFormation template
  for the account that has the report: the Glue database and crawler, the bucket for the query results, and the
  role that Kubecost assumes.
- The tutorial of the zone outage has the same outage with a regional NAT gateway, measured next to the one
  gateway that `eksctl` creates: with the zone of that gateway down, all three nodes were `NotReady` and the
  zones that stayed up lost calls for four minutes. With a regional gateway one node was, and the last call
  failed 63 seconds in ([tutorial](docs/zone-outage.md#the-same-outage-with-a-regional-nat-gateway)).
- The tutorial of the zone outage has what EKS Auto Mode gets in the place of `half-the-nodes`: half of the
  NodeClaims deleted at once, with what the probes counted.

### Changed

- `eksdemo install example-zone-outage` chooses the zone from the routes of the VPC and not from the NAT gateways
  that exist: the zone to leave out is the one of a gateway that other zones go out through. A VPC whose routes go
  to a regional NAT gateway has no such zone, and the install has no note about one.
- The message of `example-zone-outage` on EKS Auto Mode says why `half-the-nodes` is not created, which three runs
  settled: Amazon EC2 lets no one but EKS terminate the instances of Auto Mode, AWS Fault Injection Service and
  the administrator of the account included.
- `eksdemo delete cluster` deletes a VPC peering that another cluster has with the cluster, not only the ones
  created from it.
- A Helm installer with a post-render kustomization that renders to nothing installs the chart as it is.
- The AWS SDK for Go has the client of AWS Cloud Map.

### Fixed

- Kubecost 3.3.2 with a Spot data feed stayed with public Spot prices: the chart writes the place of the feed to
  the ConfigMap of the agent as `spotDataBucket`, and the agent reads `awsSpotDataBucket`, so it logged
  `no such field: SpotDataBucket`. The install patches the ConfigMap as the chart is rendered. Found by the first
  run with the flags.
- After the release: `examples/kubecost/cur-athena-access.yaml` as it is in the tag v0.31.0 is not valid YAML,
  and CloudFormation refuses it. A description got a colon and a space after the stack of the run had been
  created, and the file was not deployed again before it was published. Fixed on `main` the same day, where the
  tutorial links to, deployed again from that file, and a test now reads the template. The tag v0.31.1 has the
  fixed file.

## v0.30.0

Released on 2026-12-31. Three demos go further. Chaos is an outage now: AWS Fault Injection Service takes a zone of
the cluster off the network, or terminates half of its nodes, while probes in every zone count what the users of
two applications see. Traces with no code change cross four languages. And the Kubecost that writes to Amazon
Managed Service for Prometheus can price network traffic. The site has 47 demos in ten categories. See
[docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- A zone goes down: `eksdemo install example-zone-outage` creates an application spread over the zones, one with
  every Pod in one zone, a probe in each zone that counts the calls that were answered and the ones that were not,
  and two experiment templates of AWS Fault Injection Service with the role that the service acts with.
  `zone-outage` takes the subnets of one zone off the network for ten minutes. `half-the-nodes` terminates half of
  the instances that are nodes of the cluster. In the runs the application that is spread lost under 1% of its
  calls, all in the first 67 seconds, and the other one answered nothing for about six minutes
  ([tutorial](docs/zone-outage.md)).
- `eksdemo create fis-experiment <name>` starts an experiment that an application created for the cluster,
  `eksdemo get fis-experiment` lists the experiments of the cluster with their state, and
  `eksdemo delete fis-experiment <id>` stops one, which puts back what it changed. One experiment runs at a time
  on a cluster, and a stop only reaches an experiment of that cluster.
- `eksdemo install example-zone-outage --chaos-mesh` adds the same zone fault for Chaos Mesh, on the Pods and
  not on the subnets, created paused. The nodes stay `Ready` through it, so Kubernetes moves nothing.
- The install picks the zone: one with nodes, and not the one with the NAT gateway that the other zones go out
  through, which it names. `--zone`, `--duration` and `--percent` change the experiments.
- The uninstall of `example-zone-outage` stops an experiment that is running and waits until the network of the
  zone is back, before it deletes the role that the experiment acts with.
- `eksdemo install kubecost eks-amp --network-costs` runs the network cost agent of Kubecost on every node, with
  the address ranges of the AWS services, so that the traffic of each workload has a cost. It is off by default,
  since the agent is a privileged Pod on the network of the host, and it is refused together with
  `--no-prometheus`, which leaves nobody to read what the agent counts.

### Changed

- `eksdemo install example-otel` has four services in four languages, in a chain: a frontend in Node.js, a
  catalog in Java, a pricing service in Python and a stock service in .NET, which is the ASP.NET Core sample image
  of Microsoft as it is published. One request is one trace of seven spans across the four. It had two services,
  both in Node.js ([tutorial](docs/opentelemetry.md)).
- `eksdemo install adot-operator` installs the Java agent 2.33.0 of the AWS Distro for OpenTelemetry, and the .NET
  agent image 1.20.0 of the OpenTelemetry project. See "Fixed".
- A pull request has a description of what it needs, by kind of change, in [CONTRIBUTING.md](CONTRIBUTING.md), with
  a template for it, two forms for issues, and `make check`, the checks that run before every publication.
- The checks before a publication include golangci-lint on the lines that changed.
- The wait for the Containerized Data Importer says the last answer of the API server when it gives up.
- The error of `example-cilium` on a cluster with no Cilium starts with the cluster: `cluster "x" has no Cilium, ...`.
- The AWS SDK for Go is at v1.51.5, for the client of AWS Fault Injection Service.

### Fixed

- Java and .NET services got no traces from the agents that `adot-operator` installed. The Java agent 1.33.0 sent
  with gRPC to the HTTP port that an `Instrumentation` names, and made no span for the HTTP server of the JDK. The
  .NET agent image 1.16.0 does not have the directory that the operator 0.158.0 points the runtime at. In both
  cases the application ran and answered, with no trace. Found by the first run of the four services.
- The site showed a link inside a link on the card of Kubecost, and the build now stops on one.

## v0.29.0

Released on 2026-12-26. Two demos more, and three things that a demo should not need a person for. Cilium shows
network policy by identity, by HTTP request and by DNS name, with the flows in Hubble. KubeVirt runs Windows Server
next to a Linux machine, from the evaluation image of Microsoft. The two example operators run from a public image,
so an agent can bring them up. A demo that reads the cluster brings an application with it. And one table says
which demo runs on EKS with node groups, on EKS Auto Mode or on both, from a run on a real cluster of each kind.
The site has 46 demos in ten categories. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- Network policy and flows: `eksdemo install cilium --hubble` adds Hubble Relay and the Hubble UI, and
  `eksdemo install example-cilium` creates three services under two `CiliumNetworkPolicy` objects. Only the
  frontend calls the backend, and only with two HTTP requests, and the frontend reaches one DNS name on the
  internet. `--allow-name` changes the name and `--no-policy` installs the services alone. Cilium runs next to the
  Amazon VPC CNI, so nothing that runs in the cluster changes ([tutorial](docs/cilium.md)).
- The install of Cilium says which Pods started before it, by namespace, since no policy applies to them until
  they restart.
- A Windows virtual machine: `eksdemo install kubevirt-cdi` (the Containerized Data Importer, v1.67.0) and
  `eksdemo install example-kubevirt-windows`, Windows Server 2025 from the evaluation image of Microsoft, or 2022
  with `--use-previous`. The machine sets itself up from an answer file, answers with IIS behind a Service and
  takes Remote Desktop through `kubectl port-forward`. The password of the Administrator is a required flag
  ([tutorial](docs/kubevirt.md#a-windows-virtual-machine)).
- `eksdemo install example-operators`: the two example operators from the image
  `ghcr.io/brunokktro/eksdemo-labs-operator`, for x86_64 and Arm nodes, with one object of each kind. A workflow
  builds the image from `examples/operators` and tags it with the content of its `VERSION` file. The demo has a
  step now, so `run_demo` brings it up ([tutorial](docs/operators.md)).
- Which cluster for which demo: [docs/compatibility.md](docs/compatibility.md), a table of every demo on EKS with
  node groups and on EKS Auto Mode. It is written from the registry of the demos, where each demo has `checked`,
  the kinds of cluster it was run on. A test fails when a demo is meant for a kind of cluster and has no run on it.
- `eksdemo mcp`: `list_demos` returns where each demo was run and its note about the other kind of cluster.
  `run_demo` and `plan_demo` take `exclude`, and `cleanup_demo` takes `keep`.
- `eksdemo delete cluster --keep-volumes`.

### Changed

- The demos of OpenCost, Kubecost and of Prometheus and Grafana bring the Retail Store sample with them. It was an
  optional step that the caller had to ask for. It is a `sample` step now: it runs with the demo, and `exclude`
  leaves it out on a cluster that already has an application.
- The demo of Karpenter is for both kinds of cluster. On EKS Auto Mode its install is skipped and the Pods bring
  the node, as the runs since v0.27.0 showed.
- The pages of OpenCost and of Kubecost say what each one brings and how long each one takes, and leave the choice
  to the reader.

### Fixed

- `delete cluster` left the EBS volumes of the claims that were alive. Nothing deletes a claim when a cluster is
  deleted, so the volumes were detached and stayed in the account as `available`, with no tag of the cluster to
  find them by. Reproduced with v0.28.0: a 2 GiB volume stayed, and the check of the account did not see it. The
  delete now reads the volumes of the claims before the cluster goes and deletes them after it, and says which.
  A volume with the reclaim policy `Retain` stays.
- `create nodegroup` on a cluster created with `--auto-mode` created the node group, whose node joined and never
  got ready, and waited until the stack timed out. It stops in a few seconds now, with what to do there.
- `uninstall cilium` left the 13 CRDs of Cilium and returned while its Pods were still stopping. A
  `CiliumNetworkPolicy` that stays is accepted by the API server and enforced by nothing. The uninstall deletes
  the CRDs and waits for the Pods.
- A virtual machine created right after the install of the importer was refused, because KubeVirt restarts its API
  when the importer comes or goes. The install of the importer and the two examples wait until KubeVirt accepts a
  machine.

### Found by the runs, and not changed

- The Gateway API of Cilium does not work next to the VPC CNI: a `Gateway` answered only when the backend was on
  the node of the caller. So `eksdemo` does not turn it on. The gateway, the mesh and Cluster Mesh of Cilium need
  Cilium as the only CNI of the cluster.
- Cilium installs on EKS Auto Mode, and the rules by identity and by HTTP request hold there. The rule by DNS name
  does not, since Auto Mode answers DNS from the node. The example stops there.
- The time of the download of the Windows image went from 4 to 19 minutes in nine runs, six of Windows Server
  2025 and three of 2022.

## v0.28.0

Released on 2026-12-25. Four demos more, and an uninstall of Rancher that leaves nothing. Kargo promotes a version
from stage to stage, KubeVirt runs a virtual machine next to the Pods on a node group with nested virtualization,
Kubeflow Trainer trains a model on two GPU nodes that come and go with the job, and two small operators show what
an operator is for. The demos that read the cluster can bring an application to read, and say how long they take
to have something to show. Each one was run on Kubernetes 1.37, by hand and through the MCP server. The site has
44 demos in ten categories. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- Promotion from stage to stage: `eksdemo install kargo` (1.12.10), with its API and UI as a `ClusterIP` Service,
  and `eksdemo install example-kargo`, a project with a Warehouse, three Stages and three Argo CD Applications.
  dev is promoted by itself, staging and production by a person, and a version that was not in staging is
  refused in production. The promotion changes the Application in the cluster, so the example needs no Git
  credential ([tutorial](docs/kargo.md)).
- A virtual machine next to the Pods: `eksdemo install kubevirt` (v1.10.0) and `eksdemo install example-kubevirt`,
  a small Linux that answers HTTP behind a Service. `--emulation` is for nodes with no hardware virtualization.
  The install says how many nodes can run a virtual machine, and stops on EKS Auto Mode, where the agent of
  KubeVirt does not start ([tutorial](docs/kubevirt.md)).
- `eksdemo create nodegroup --nested-virtualization`: a managed node group whose nodes can run virtual machines,
  on the instance types that EC2 lists for it (the 7th and 8th generation Intel families, such as C8i and M8i). The CPU option exists in a launch
  template only, so the command creates one in a CloudFormation stack of its own, which `delete nodegroup` and
  `delete cluster` remove. An instance type that cannot is refused before anything is created.
- Distributed training on GPU nodes: `eksdemo install kubeflow-trainer` (2.4.0) and
  `eksdemo install example-trainjob`, a PyTorch model trained by two Pods on two GPU nodes that Karpenter or EKS
  Auto Mode adds for the job and removes after it ([tutorial](docs/kubeflow-trainer.md)).
- Write your own operator: `examples/operators`, two operators built with the Operator SDK and run from the
  source. `ChallengeScenario` breaks an application on purpose, step by step, and marks a step solved when the
  application works again. `EphemeralWorkspace` creates a namespace with a quota, a PostgreSQL and an Ingress, and
  deletes it after a TTL or at the end of the working day ([tutorial](docs/operators.md)).
- `eksdemo mcp`: a demo that has nothing to show the moment its Pods are ready says so. `list_demos`,
  `describe_demo` and `run_demo` return a `ready` note, how long the demo takes and what it needs in the cluster,
  and the prompt `present_demo` tells the agent to say it. The demos of OpenCost, Kubecost and of Prometheus and
  Grafana have an optional step, `example-retail-store`, for a cluster with nothing but its system namespaces
  ([tutorial](docs/mcp.md#demos-one-or-several-as-they-are-or-changed)).
- The home page of the site, its list of things to ask an agent, and the demo recipes of the README say that the
  agent brings the demos up and down, which the MCP page already did.

### Changed

- `eksdemo uninstall rancher` removes what the chart of Rancher leaves. It runs the cleanup job that Rancher
  publishes, then deletes the namespaces and the cluster roles that the job leaves. On a new cluster the uninstall
  of v0.27.0 left 16 namespaces, 97 custom resource definitions, two Helm releases, two webhook configurations and
  27 cluster roles, and a second install over them did not get ready. Now nothing is left, and the uninstall takes
  about 8 minutes more ([tutorial](docs/install-rancher.md#uninstall)).
- `eksdemo install kubecost-eks` and `kubecost-vendor` stop, with the command to run, on a cluster with no default
  StorageClass. They installed, and four volumes stayed `Pending`. The demo of Kubecost starts with
  `eksdemo install storage-ebs-csi`.
- `eksdemo uninstall cert-manager` deletes the two Secrets that cert-manager writes for itself, which stayed in
  the namespace, and the ClusterIssuer that the install creates, which stayed with the custom resource definitions
  and made the next install warn that it already existed.
- `eksdemo uninstall storage-ebs-csi` waits, up to 3 minutes, until the driver has deleted the volumes whose
  claim was deleted, and stops if it has not. The driver is what deletes an EBS volume, some seconds after its
  claim: uninstalled right after an application, as the cleanup of a demo does, it left two volumes of Kubecost
  in the account, with nothing in the cluster that pointed at them.
- `eksdemo install example-llm` asks for a Karpenter that is running. It looked for the custom resource
  definitions of Karpenter, which an uninstall of Karpenter leaves: on such a cluster the example installed and
  its Pod waited for a node that nobody would add.

## v0.27.0

Released on 2026-12-25. The MCP server runs the demos, and five demos more. An AI agent lists the demos of this
repository, brings one or several up on a cluster with the options you give, and brings them down. Every demo
was run that way on Kubernetes 1.37, which found six defects in the installs and uninstalls that were already
in the catalog, fixed here. The site has 40 demos in ten categories. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `eksdemo mcp`: the tools `list_demos`, `describe_demo` and `plan_demo`, which only read, and `run_demo` and
  `cleanup_demo`, with `--allow-changes`. A demo is one to three applications in order, with its flags. Several
  demos run as one job, an application they share is installed once, a step that is already installed or that
  the cluster does by itself is skipped and said, and a flag that only you can give, such as a password, is asked
  for. The prompt `present_demo` walks an agent through one demo. The demos are data in the binary, the same
  names and order as the README, and a test fails when the two differ
  ([tutorial](docs/mcp.md#demos-one-or-several-as-they-are-or-changed)).
- Traces with no code change: `eksdemo install example-otel`, two services with no tracing code, an
  `Instrumentation` of the OpenTelemetry Operator, a collector and Jaeger ([tutorial](docs/opentelemetry.md)).
- Break it on purpose: `eksdemo install chaos-mesh` (2.8.10) and `eksdemo install example-chaos`, a Pod killed
  on a schedule while a probe counts the requests that were not answered ([tutorial](docs/chaos-mesh.md)).
- Security posture: `eksdemo install kubescape` (1.43.0), the configuration scan only, with a risky Deployment
  and its hardened version in `examples/kubescape` ([tutorial](docs/kubescape.md)).
- Functions that scale to zero: `eksdemo install knative-serving` (operator 1.24.2, Kourier as a `ClusterIP`
  Service) and `eksdemo install example-knative` ([tutorial](docs/knative.md)).
- A volume that survives its node: `eksdemo install longhorn` (1.13.1), which also installs the iSCSI initiator
  on Amazon Linux 2023 nodes, and `eksdemo install example-longhorn`. For clusters with node groups: on EKS Auto
  Mode the install stops and says why ([tutorial](docs/longhorn.md)).
- A tenth category in the README and on the site, Storage and data, with Backup and restore and Longhorn.

### Changed

- `eksdemo install` of `aws-lb-controller`, `cert-manager`, `ingress-nginx`, `keda`, `adot-operator` and
  `chaos-mesh` returns when their Pods are ready. It returned before the admission webhook had a Pod behind it,
  and an install right after it failed with `no endpoints available for service`.
- `eksdemo uninstall karpenter` and the Karpenter cleanup of `eksdemo delete cluster` wait up to 10 minutes for
  the nodes of Karpenter to go, not 5. A GPU node took 6 minutes and 15 seconds.
- `eksdemo uninstall rancher` ends without an error when the release is deleted and only the job that the chart
  runs afterwards failed, which is known for Rancher 2.16.0. It says so.
- The demo of kagent starts with `eksdemo install storage-ebs-csi`: kagent needs a default StorageClass, which a
  cluster with node groups does not have.

### Fixed

- `eksdemo uninstall example-opentofu`, run while tofu-controller was still applying the module, removed the
  request without a destroy, and what the apply had created stayed in the account: a Lambda function, an API, a
  DynamoDB table, a role and a log group. The uninstall waits for the apply to end and then for the destroy.
- `eksdemo uninstall crossplane core` stopped with `the server could not find the requested resource` when it
  ran right after the uninstall of a provider, whose definitions were still going away.

## v0.26.0

Released on 2026-12-24. Four demos more, for delivery, service mesh and security, and a ninth category on the
site, Networking and service mesh. Each one was run on Kubernetes 1.37, on managed node groups and on EKS Auto
Mode, and has a row in the Well-Architected review. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `eksdemo install istio ambient` (Istio 1.32.2): the four charts of ambient mode as one application, installed
  in the order Istio documents and removed in reverse. `eksdemo install example-ambient` is a sample to put in
  the mesh: a client, a frontend and a backend, each with a service account
  ([tutorial](docs/istio-ambient.md)).
- `eksdemo install example-rollout --analysis`: the canary asks Prometheus for the success rate of the new
  version. A good version is promoted and a bad one is rolled back with nobody watching. `--prometheus` is the
  address it reads ([tutorial](docs/argo-rollouts.md#let-the-metric-decide)).
- `eksdemo install falco --ui`: Falcosidekick and its web UI, to see the alerts in a browser
  ([tutorial](docs/falco.md)).
- Policy guardrails with OPA Gatekeeper: a tutorial for `eksdemo install policy opa-gatekeeper` with two
  templates of the Gatekeeper Library and two constraints of this repository, one of them in dry run, and the
  same guardrail as a `ValidatingAdmissionPolicy`, with a table of the three ways
  ([tutorial](docs/opa-gatekeeper.md)).

### Changed

- `eksdemo install example-rollout` installs podinfo 7.0.0, and its tutorial releases 7.1.0. It was 6.16.0 and
  6.17.0.
- The README and the site have 35 demos in nine categories. Every new demo has a card on the home page with the
  logo of its project.

### Fixed

- `eksdemo uninstall istio istiod` left, in the namespace of Istio, the Secret with the key of the certificate
  authority of `istiod` and three ConfigMaps of its leader elections. None of them is in a chart. They are
  deleted now, and the same cleanup runs for `eksdemo uninstall istio ambient`.

## Documentation after v0.25.2

2026-12-24. No change to the binary.

- The demos are in eight categories, in the README and on the site: Start here, Compute and scaling,
  Applications, Delivery and GitOps, Platform engineering, Observability and cost, Security and resilience, and AI
  on the cluster. The Demos page has a bar that jumps to each one, and each card has the logos of its demo.
- Three demos have the tool in the title: Observability with Prometheus and Grafana, Cost by namespace with
  OpenCost, and Canary release with Argo Rollouts. Kubecost has a demo of its own, Cost with Kubecost.
- The tutorials of [Prometheus and Grafana](docs/install-kube-prometheus.md) and of
  [Kubecost](docs/install-kubecost.md) start with the short way: two commands and `kubectl port-forward`.
- Resource optimization of EKS Auto Mode was read on Kubernetes 1.37: the same recommendation as on 1.36, and the
  Pods resized in place 51 seconds after the policy was switched to `Apply`
  ([docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md)).

## v0.25.2

Released on 2026-12-23. A machine joins a hybrid cluster with `nodeadm init` as is.

### Fixed

- `create cluster --hybrid-node-cidrs`: the role of the hybrid nodes gets `eks:ListAccessEntries` on the cluster,
  in the inline policy `eksdemo-list-access-entries`. eksctl creates the role with `eks:DescribeCluster` only, and
  `nodeadm init` stopped at `cluster-access-validation` unless it was told to skip that check. `delete cluster`
  removes the policy before the role is deleted.

### Changed

- [docs/hybrid-nodes.md](docs/hybrid-nodes.md): what DNS from a Pod on a hybrid node needs when CoreDNS runs on
  the nodes in AWS, with the two rules that a run needed.

## v0.25.1

Released on 2026-12-23. What the validation of v0.25.0 had left out was run on Kubernetes 1.37: a machine that
joins the hybrid cluster, kagent on EKS Auto Mode and with a key that expires, OpenCost behind an Ingress, a
`delete cluster` with the log collectors installed, and the newest chart of the AWS provider of the Secrets
Store CSI Driver. It found three defects, fixed here. See
[docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Fixed

- `install secrets store-csi-driver`: the driver now asks Kubernetes for the tokens of the Pod (`tokenRequests`
  with the audiences `sts.amazonaws.com` and `pods.eks.amazonaws.com`). Without them the AWS provider 3.2.0
  could not mount a secret: the Pods of `example-ascp` stayed in `ContainerCreating` with
  "serviceAccount.tokens not provided - ensure tokenRequests is configured in CSIDriver spec".
- `install kagent` stops on a cluster that runs EKS Auto Mode and says why. The agents of kagent 1.1.0 run in
  gVisor sandboxes, which do not start on the nodes of Auto Mode: the install ended without an error and the
  agents never got ready.
- `get nodes` printed the nodes of EKS Auto Mode and the hybrid nodes, whose names have no domain, with a `.*`
  at the end and a footnote that gave the name of a node as the domain.

### Changed

- `secrets store-csi-driver-provider-aws`: chart 4.0.0 (4.0.0), run with `example-ascp`.
- `autoscaling vpa`: chart 5.2.3 (1.7.1), run with a recommendation for a Deployment.
- [docs/hybrid-nodes.md](docs/hybrid-nodes.md): the role of the hybrid nodes has no `eks:ListAccessEntries`, so
  `nodeadm init` needs `--skip cluster-access-validation`. The tutorial says it, with what a run measured.
- [docs/kagent.md](docs/kagent.md): the cluster needs node groups, and how to renew the key.
- [docs/opencost.md](docs/opencost.md): what a run with `--ingress-host` measured, and how to remove its records.

## v0.25.0

Released on 2026-12-23. Three demos more, for cost and for AI on the cluster, the MCP server describes the
architecture of an install so that an agent can draw it, and every demo of the README was run again on
Kubernetes 1.37 and read against the AWS Well-Architected Framework. See
[docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md) and [docs/well-architected.md](docs/well-architected.md).

### Added

- `eksdemo install opencost` (chart 2.5.37, OpenCost 1.122.0): cost by namespace and workload, with no
  Prometheus, no volume and no IAM role. `--prometheus-url` reads a Prometheus that the cluster already has.
  The Pod also has the MCP server of OpenCost ([tutorial](docs/opencost.md)).
- `eksdemo install kagent` (kagent 1.1.0): AI agents that operate the cluster, with a model of Amazon Bedrock.
  It runs the installer of kagent and adds a short-term Bedrock API key, made from your credentials and kept in
  a Secret ([tutorial](docs/kagent.md)).
- `eksdemo install example-llm` (vLLM v0.35.0): an open model from Hugging Face, with presets for DeepSeek, GLM
  and Kimi, on a GPU node that the cluster adds for it and removes with it. `--gpus` and `--max-model-len` are
  for a model that needs more than one GPU. On EKS Auto Mode and, with Karpenter, on node groups
  ([tutorial](docs/llm-inference.md)).
- MCP server: the tool `describe_architecture` and the prompt `draw_architecture`. They return what an install
  would create as components to draw, with a guide to turn them into an AWS architecture diagram
  ([tutorial](docs/mcp.md#draw-the-architecture-of-an-application)).
- [docs/well-architected.md](docs/well-architected.md): each demo against the AWS Well-Architected Framework,
  with the id of each best practice, what the demo follows, where it deviates on purpose and what to change
  before you keep it running.

### Changed

- 21 chart pins moved to the upstream version, each one installed on a real cluster: Argo CD 10.20.13 (v3.6.7),
  Argo Rollouts 2.44.2, Argo Workflows 2.0.23 (v4.1.8), KEDA 2.21.2, AWS Load Balancer Controller 3.8.0, Fluent
  Bit 0.59.1, cert-manager 1.22.0, Cilium 1.20.6, podinfo 7.1.0, Goldilocks 11.3.3, Headlamp 0.47.0, Contour
  0.10.0 (1.34.0), Istio 1.32.2 (base and istiod), kube-prometheus-stack 96.9.4 (with and without Amazon
  Managed Prometheus), Linkerd 2026.12.4 (CRDs and control plane), Prometheus Node Exporter 6.0.1 (1.13.1), EFS
  CSI driver 5.0.1 (4.0.1) and Velero 12.2.6.
- `agent-sandbox` v1.0.15.
- `create vscode`: `kubectl` v1.37.4 in the IDE. It was v1.35.12, two minor versions behind the default cluster.
- `storage-ebs-csi`: the default StorageClass `gp3` creates encrypted volumes, like the node volumes and the
  default class of EKS Auto Mode. A cluster that already has the class keeps the old one: the parameters of a
  StorageClass cannot be changed in place.
- MCP server: an application can be named with a dash, the way the documentation writes it (`example-llm`,
  `autoscaling-keda`). It used to answer "unknown application".

### Fixed

- `uninstall kube-prometheus-stack` and `uninstall kube-prometheus-stack-amp` could leave the Prometheus and the
  Alertmanager in `Terminating`, with their Pods running: the operator was gone before it removed its finalizer.
  The uninstall releases them, and also removes the Secret `prometheus-admission`.
- `install storage-ebs-csi` on a cluster that already had it took the default from its own StorageClass `gp3`
  and then stopped, which left the cluster with no default StorageClass. It leaves its own class alone.
- `uninstall istio istiod` left the ConfigMap `istio-ca-crl` in every namespace of the cluster.
- `delete cluster` left the log groups that `aws-fluent-bit` and CloudWatch Container Insights create for the
  cluster. It deletes them with the log group of the control plane, and `--keep-logs` keeps them all.

## v0.24.0

Released on 2026-12-16. The five charts that needed code are bumped, 13 tutorials were run again from the first
command to the last with their real outputs, and Karpenter no longer writes to the `aws-auth` ConfigMap. Each
change was run on a real cluster, see [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `eksdemo install falco-event-generator` (chart 0.4.0): suspicious actions on purpose, in a loop, for Falco to
  detect, with `--replicas`. The chart of Falco no longer carries it.
- `eksdemo install k8sgpt-operator --bedrock-model <id>`: also creates a `K8sGPT` object that analyzes the
  cluster with that Amazon Bedrock model, with the IAM role in the object.
- A step that runs after an uninstall, for what Helm leaves in the cluster.

### Changed

- Argo CD chart 10.20.12 and Argo Workflows chart 2.0.22. The application versions stay at v3.6.6 and v4.1.7.
  Argo Workflows now creates the service account `argo-workflow` and runs workflows in the namespace it manages
  ([issue 1](https://github.com/brunokktro/eksdemo/issues/1)).
- Falco chart 9.2.2 (0.45.2). The flags `--event-generator` and `--replicas` of `falco` are removed, see
  `falco-event-generator`.
- K8sGPT operator chart 0.2.29. The IAM role trusts the service account `k8sgpt-<namespace>` that the operator
  creates.
- Harbor chart 1.20.0 (2.16.0). Notary and ChartMuseum are gone from Harbor, and so are `--notary` and
  `--notary-host`.
- ADOT operator chart 0.122.1 (0.158.0), with the images of the EKS add-on v0.158.0-eksbuild.2. The chart
  generates the webhook certificates, so it does not need cert-manager.
- `kubecost-vendor` and `kubecost-eks` install Kubecost 3.3.2 from the `kubecost` chart. Kubecost 3 has no
  Prometheus, so `kubecost-eks` loses `--node-exporter`. `kubecost-eks-amp` stays on `cost-analyzer` 2.8.4: chart
  2.9 did not install, and 3 has no Prometheus to write to Amazon Managed Prometheus.
- Karpenter: the access of the node role to the cluster is an EKS access entry (`EC2_LINUX`) in the stack of the
  role, not an entry in `aws-auth`. The install is refused, before anything is created, on a cluster that only
  reads that ConfigMap.
- The tutorials of [issue 36](https://github.com/brunokktro/eksdemo/issues/36): create a cluster, ACM
  certificate, AWS Load Balancer Controller, ExternalDNS, Game 2048, Ingress NGINX, cert-manager, EBS CSI Driver,
  Karpenter, Kube Prometheus Stack, Kubecost, VPC Lattice and Consul. Every output is the one of the run of
  2026-12-16. Ingress NGINX says that its project is retired and what to use instead, and the application stays
  in the catalog. The VPC Lattice tutorial uses the example files of the version of the controller and has a Clean
  Up section. The Consul tutorial warns about the Gateway API CRDs.

### Fixed

- `create acm-certificate` returned at `PENDING_VALIDATION`. It waits for `ISSUED`.
- `get iam-policy -o yaml` printed the first managed policy in front of the second one.
- Uninstalls that left objects behind: Argo CD (the Redis Secret and the objects of a hook Job), ADOT (a Secret
  and a service account), Kubecost 3 (four EBS volumes, two of 32 GiB) and Consul (the ACL token and the volumes of
  the servers, which made a second install in the same namespace never finish).
- K8sGPT operator 0.2.29 panics on a `K8sGPT` object that has `extraOptions` and no `backstage` block. The object
  that `eksdemo` creates sets it.

## v0.23.0

Released on 2026-12-14. Seven demos more, the Bitnami applications on official images, and fixes for what some
uninstalls left behind. Each demo was run on a real cluster, with Kubernetes 1.35 and 1.37. The default version
is now 1.37. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `eksdemo install example-keda-sqs`: workers that KEDA runs from zero on the length of an SQS queue, and stops
  when the queue is empty. Tutorial: [docs/autoscaling-keda.md](docs/autoscaling-keda.md).
- `eksdemo install argo-rollouts` (chart 2.44.1, v1.11.0) and `eksdemo install example-rollout`: a canary release
  that moves 25%, then 50%, then all of the Pods to the new version, with a pause at each step. Tutorial:
  [docs/argo-rollouts.md](docs/argo-rollouts.md) ([issue 12](https://github.com/brunokktro/eksdemo/issues/12)).
- `eksdemo install example-pod-identity`: two Pods with the same image, one with an IAM role through EKS Pod
  Identity and one without. Creates the `eks-pod-identity-agent` add-on when it is missing. Tutorial:
  [docs/pod-identity.md](docs/pod-identity.md).
- `eksdemo install example-crossplane-webapp`: a `WebApp` API built with Crossplane 2. One object becomes a
  Deployment, a Service and, when asked for, an S3 bucket, all in its namespace and with no claim.
  `--api-style v1` builds the same API the Crossplane 1 way, with a claim in front of cluster-scoped resources.
  Tutorial: [docs/platform-demo-crossplane.md](docs/platform-demo-crossplane.md).
- `eksdemo install flux-tofu-controller`: tofu-controller 0.17.0, which plans and applies OpenTofu modules that
  Flux fetches from Git, with an IAM role for its runner Pods.
- `eksdemo install example-opentofu`: a serverless application, an API Gateway HTTP API, a Lambda function and a
  DynamoDB table, from the OpenTofu module in `examples/opentofu/serverless`. Each call to the API saves an item
  and answers with it. `--manual-approval` makes the plan wait for an approval, and `--git-url`, `--git-branch`
  and `--module-path` point it to a module of your own. Tutorial: [docs/opentofu.md](docs/opentofu.md).
- Two demos made of applications that were already in the catalog: a policy guardrail with Kyverno
  ([docs/policy-guardrails.md](docs/policy-guardrails.md), with the policy in `examples/kyverno`) and a backup
  and restore with Velero ([docs/backup-restore.md](docs/backup-restore.md)).
- `eksdemo create cluster --public-access-cidrs`: the public endpoint of the API server only answers the
  addresses you list, and the private endpoint is turned on so that the nodes can join
  ([issue 44](https://github.com/brunokktro/eksdemo/issues/44)).

### Changed

- The default Kubernetes version of `create cluster` is 1.37. The core demos were run on it before the change.
- `example-wordpress` and `example-ghost` are plain manifests on Docker Official Images from
  `public.ecr.aws/docker/library`: WordPress 7.2.0 with MariaDB 11.8.10, and Ghost 6.83.0 with MySQL 8.4.13.
  Both create their administrator by themselves. `ingress-contour` installs the chart of the Contour project,
  0.9.0 with Contour v1.33.8. `keycloak-amg` stays on the frozen `docker.io/bitnamilegacy` images, with the
  reason in [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md) ([issue 42](https://github.com/brunokktro/eksdemo/issues/42)).
- A Windows node group gets the taint `os=windows:NoSchedule` and the label
  `node.kubernetes.io/exclude-from-external-load-balancers=true`, so that Linux Pods and load balancers stay off
  it. `example-windows-iis` and `example-dotnet --os windows` tolerate the taint. `--no-taints` turns it off
  ([issue 39](https://github.com/brunokktro/eksdemo/issues/39)).
- `autoscaling-keda` creates an IAM role for the KEDA operator, which can read the attributes of a queue and
  CloudWatch metrics.
- `crossplane-core` installs the AWS provider family 2.10.0, and the `crossplane-ec2-provider`,
  `crossplane-iam-provider` and `crossplane-s3-provider` applications install version 2.10.0 of their provider,
  all from `xpkg.crossplane.io/crossplane-contrib`. These versions have the namespaced managed resources of
  Crossplane 2. `crossplane-core` also creates a `ClusterProviderConfig` named `default` for them.
- A node group created by `eksdemo` has an encrypted volume. It was not encrypted before, which a security
  scanner reports.

### Fixed

Leftovers after an uninstall ([issue 43](https://github.com/brunokktro/eksdemo/issues/43)):

- `eksdemo uninstall cilium` left `/etc/cni/net.d/05-cilium.conflist` on every node, and new Pods stayed in
  `ContainerCreating`. A short-lived DaemonSet removes the file.
- `eksdemo uninstall crossplane-core` left the provider family running, with its custom resource definitions.
  The uninstall deletes the providers and their configurations first, and stops while a managed resource still
  exists, because what it created would stay in the AWS account.
- `eksdemo uninstall velero --delete-dependencies` kept the bucket in all cases. It deletes the bucket when it is
  empty, and keeps it with the command that deletes it when it has backups.
- `eksdemo uninstall flux-tofu-controller` left the Secret of the runner certificate, `uninstall ingress-contour`
  the two certificate Secrets of certgen, and `uninstall argo-rollouts` its custom resource definitions.
- `eksdemo uninstall example-opentofu` of a module that was never applied waited 10 minutes and failed. It now
  removes the request without a destroy.
- `example-ghost` restarted in a loop when Ghost refused the password. The setup Job now says why.
- `eksdemo uninstall policy kyverno` left two webhook configurations of the Kyverno cleanup controller in the
  cluster, one of them called for every create and update. The uninstall deletes them.

## v0.22.0

Released on 2026-12-13. Real applications for a demo, 27 charts on their current version, and fixes for the
uninstall of Karpenter and the install of Flux. The three new commands were run on a cluster with managed node groups (Kubernetes
1.35, with x86, Graviton and Windows Server nodes) and on an EKS Auto Mode cluster (Kubernetes 1.36). See
[docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md) and the tutorial [docs/example-apps.md](docs/example-apps.md).

### Added

- `eksdemo install example-retail-store`: the Retail Store Sample App, release 1.6.3. A storefront, 5 services
  and their databases, 10 Pods. Private by default, with `--public`, `--nlb` and `-I` like the other examples.
- `eksdemo install example-dotnet`: the ASP.NET Core sample of Microsoft. `--arch amd64` or `arm64` chooses x86
  or Graviton nodes, `--os windows` with `--windows-version 2022` or `2025` chooses Windows nodes.
- `eksdemo install example-nopcommerce -P <admin-password>`: nopCommerce 5.00.2 with a PostgreSQL database and
  sample products. The Pod fills the installation form of nopCommerce by itself and is ready only when the store
  is installed.

### Changed

- Fourteen applications moved to the current version of their chart, each one with an install test on Kubernetes
  1.35: `policy opa-gatekeeper` 3.24.0, `policy kyverno` 3.10.0, `secrets store-csi-driver` 1.6.2,
  `secrets store-csi-driver-provider-aws` 3.2.0, `storage ebs-csi` 2.70.0, `storage efs-csi` 5.0.0,
  `storage fsx-lustre-csi` 1.20.0, `autoscaling vpa` 5.2.1, `goldilocks` 11.3.2, `example-podinfo` 7.0.0,
  `argo workflows` 2.0.21, `velero` 12.2.5 (AWS plugin v1.14.5), `kube-prometheus stack` 96.2.1 and `vault` 0.35.0.
  `--use-previous` installs the version each one had before.
- Thirteen more, tested the same way on a second cluster: `aws-fluent-bit` 0.59.0 (image 3.5.12),
  `container-insights-adot-collector` 0.22.0, `consul` 2.1.1, `crossplane-core` 2.5.0, `spark-operator` 2.6.1 (it
  ran the SparkPi example), `storage-openebs` 3.10.0, `linkerd-crds` and `linkerd-control-plane` 2026.12.3,
  `flux-controllers` 2.20.0 (Flux v2.10.0), `flux-sync` 1.16.0 (it applied a public repository),
  `ingress-emissary` 8.12.2, `kube-prometheus-stack-amp` 96.2.1 and `cilium` 1.20.5. Cilium chained to the VPC CNI
  now gets `routingMode: native` and `cni.exclusive: false`, which replaces the `tunnel` value that the chart
  removed, so `--use-previous` no longer fits Cilium 1.12. The charts still behind are in
  [docs/CATALOG-STATUS.md](docs/CATALOG-STATUS.md), and the reason for each one is in
  [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).
- Website: each demo card of the home page shows the logo of its project or AWS service, the figure of how
  `eksdemo` builds a demo was redrawn, and the screenshots show the retail store instead of the 2048 game.
- Website: the home page has a section about the MCP server, right after the numbers, with the command that
  connects an agent, the tools the server offers and a session with a real agent, all read from
  [docs/mcp.md](docs/mcp.md). The first screen links to it, and the tutorial moved to "Get started" in the menu.
- [docs/auto-mode.md](docs/auto-mode.md) has the recommendation of resource optimization and the resize it causes,
  measured after 12 hours.

### Fixed

- A chart from `public.ecr.aws` (Karpenter, the ACK controllers, the VPC Lattice controller) failed to install with
  `403 ... Your authorization token has expired` when the workstation had an old Docker login for
  `public.ecr.aws`. `eksdemo` already logged out and tried again in that case, but it no longer recognized the
  error message after the move to the Helm 3.22 library.

### Known issue

- `example-wordpress`, `example-ghost`, `ingress-contour` and `keycloak-amg` use Bitnami charts whose images are
  no longer under `docker.io/bitnami`, so their Pods cannot pull the image
  ([issue 42](https://github.com/brunokktro/eksdemo/issues/42)).
- On a cluster with Windows nodes, a Linux Pod that does not select Linux nodes can be scheduled on a Windows
  node, and the Classic Load Balancer of `--public` loses the requests that go through the Windows nodes
  ([issue 39](https://github.com/brunokktro/eksdemo/issues/39)). The three new examples select Linux nodes.
  `docs/windows-containers.md` says how to avoid both.
- `eksdemo install flux-controllers` stopped with `version is locked and cannot be changed`, with or without the
  version flag, so Flux could not be installed. `eksdemo install flux-sync` had a tab character in its values.
- `eksdemo install ingress-emissary` installed the chart before the Deployment that serves the Emissary CRDs was
  available, and failed with `no endpoints available for service "emissary-apiext"`. It waits for it now.
- `eksdemo uninstall karpenter` left the NodePool and the EC2NodeClass in the cluster. With `--delete-dependencies`
  the node role stayed in IAM, held by the instance profile of the EC2NodeClass, and a later `eksdemo delete cluster`
  stopped after 5 minutes, waiting for a controller that was gone. The uninstall now deletes both objects first and
  waits for Karpenter to terminate its nodes: on a cluster with a node of Karpenter running it returned in 66 seconds
  and left nothing. `delete cluster` on a cluster where the Karpenter controller no longer runs removes the
  finalizers and the instance profile itself, or stops at once when a node of Karpenter still exists
  ([issue 40](https://github.com/brunokktro/eksdemo/issues/40)).

## v0.21.0

Released on 2026-12-12. EKS Auto Mode, a server for AI agents, Rancher and Nitro Sandbox demos. The new
commands were run on real clusters with Kubernetes 1.36. See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Added

- `eksdemo create cluster <name> --auto-mode` creates an EKS Auto Mode cluster: no managed node group, and the
  IngressClass `alb` and the default StorageClass `gp3` that the applications of the catalog expect, served by
  Auto Mode. The node group flags are refused together with it. `--dry-run` prints everything. Tutorial:
  [docs/auto-mode.md](docs/auto-mode.md).
- On an Auto Mode cluster, `eksdemo install karpenter`, `aws-lb-controller` and `storage ebs-csi` stop before they
  create anything and say what to use instead, because Auto Mode does their job.
- `eksdemo install autoscaling rightsizing` creates the policy of resource optimization for EKS Auto Mode
  (preview): `--mode Recommend` or `Apply`, `--target-namespace` for one namespace.
- `eksdemo install example-game-2048 --runtime-class <name>`, for example `isolated-sandbox`, to run the Pods in
  Nitro Sandboxes on an Auto Mode cluster.
- `eksdemo delete cluster --keep-logs`.
- `eksdemo mcp`: a Model Context Protocol server in the CLI, so that an AI agent can use eksdemo. It reads the
  catalog and the cluster and plans installs and clusters with `--dry-run`. With `--allow-changes` it also
  creates, installs, uninstalls and deletes, as background jobs. `eksdemo mcp config` prints the configuration
  for the agent. Tutorial: [docs/mcp.md](docs/mcp.md).
- `eksdemo install rancher`: Rancher 2.16.0. Without `--hostname` it uses the DNS name of the load balancer of
  the ingress controller, so a demo needs no domain name. Tutorial: [docs/install-rancher.md](docs/install-rancher.md).
- `eksdemo install example-nitro-sandbox`: a regular Pod next to a Pod in a Nitro Sandbox and one in a Nitro
  Sandbox without network, each printing what it sees of its machine. `--cpu` and `--memory` size the sandbox,
  `--warm-pool N` keeps N sandboxes booted for a claim to adopt in about a second.
- `eksdemo install agent-sandbox`: the Kubernetes SIG agent-sandbox controller, v1.0.14.
- Tutorials: [EKS Auto Mode](docs/auto-mode.md), [Nitro Sandboxes](docs/nitro-sandbox.md),
  [Rancher](docs/install-rancher.md) and [AI agents](docs/mcp.md).

### Fixed

- `eksdemo delete cluster <name>` removed the Karpenter NodePools, and the nodes, of the cluster the current
  `kubectl` context pointed to, which could be another cluster. It now uses the context of the cluster it deletes.
- `eksdemo delete cluster` left the CloudWatch log group of the control plane, `/aws/eks/<cluster>/cluster`. It
  now waits for the control plane to be gone and deletes the log group, which takes about 4 minutes more.
- `eksdemo install external-dns` printed a deprecation warning of the chart: the provider is now set in the form
  the chart asks for.

### Changed

- The AWS SDK module for EKS is 1.107.1 (was 1.41.0), which knows EKS Auto Mode.

- The Go module path is `github.com/brunokktro/eksdemo`. Code that imports a package of this repository, and a
  build that stamps the version with `-ldflags -X`, has to use the new path. `make build` already does.

- The website opens with the demos: what each one shows, its commands and the building blocks it uses. The
  application catalog is now "Building blocks", with one card per `eksdemo install` command, so that a command
  with sub-commands such as `ack` is one entry. The demo table of the README has a "What it shows" column.

## v0.20.0

Released on 2026-12-12. Newer charts and libraries, a website, `delete network-interface` and a fix of `delete cluster`.
Every chart below was installed, checked and uninstalled on a Kubernetes 1.35 cluster.
See [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md).

### Changed

- Newer charts and application versions: `aws-lb-controller` 3.7.1 (v3.7.1), `storage ebs-csi` 2.69.0 (v1.69.0),
  `metrics-server` 3.14.0 (v0.9.0), `cert-manager` 1.21.3, `external-dns` 1.24.0 (v0.24.0), `ingress nginx` 4.15.1
  (v1.15.1), `autoscaling keda` 2.21.1, `cluster-autoscaler` chart 9.61.0, `kube-state-metrics` 9.2.0 (v2.21.0) and
  `prometheus-node-exporter` 6.0.0 (v1.13.1). `--use-previous` installs the version that was the default until now.
- The IAM policy of the AWS Load Balancer Controller is the one published with v3.7.1.
- `argo-cd` installs chart 10.20.9 (Argo CD v3.6.6), `headlamp` chart 0.46.0 (v0.46.0) and `istio base` and
  `istio istiod` chart 1.32.1. `--use-previous` installs the version that was the default until now.
- Libraries: Helm 3.22.2, the Kubernetes client libraries 0.37.1, `golang.org/x/oauth2` 0.38.0 and
  `google.golang.org/grpc` 1.86.0. `docker/cli`, `containerd` and `spdystream` are no longer part of the binary.
  Building from source now needs Go 1.26.
- The quick start of the README installs the release with Homebrew instead of building from source.
- The release configuration writes the Homebrew formula to the tap of this fork, with `eksctl` from Homebrew as the
  dependency. It no longer opens a pull request against another tap.

### Added

- A website at [brunokktro.github.io/eksdemo](https://brunokktro.github.io/eksdemo/): a searchable catalog of every
  application with its options and what was tested, the tutorials, the demo recipes and the get commands.
  It is built from the README, `docs/` and the `eksdemo` binary, see [website/README.md](website/README.md).
- `eksdemo delete network-interface <id>` deletes a detached network interface. It refuses one that is in use and
  names what uses it.
- An install stops with a clear message when the cluster already runs the application as an EKS managed add-on.
  This covers `metrics-server`, which `eksctl` now installs as an add-on, the EBS, EFS and FSx CSI drivers,
  `cert-manager`, `external-dns`, `kube-state-metrics` and `prometheus-node-exporter`.

### Removed

- `core-dump-handler`. Its project and its chart repository are gone, so the install could not download the chart,
  and no other project publishes it. An existing install is removed with `helm uninstall core-dump-handler -n
  core-dump-handler`, its IAM role with `eksdemo delete irsa` and its bucket in the Amazon S3 console.

### Fixed

- `install external-dns` sets `policy: upsert-only`. Chart 1.24.0 has no default for it and rejects the install.
- `delete cluster` deletes the network interfaces that the VPC CNI left detached. One of them was enough to make
  the cluster stack end in `DELETE_FAILED` on a subnet.
- `install headlamp`, `install istio base` and `install istio istiod` download their charts again: the three
  chart repositories had moved.
- The Homebrew instructions of the README include the `brew trust` step that Homebrew 7 requires, and the steps to
  move from the upstream formula, which also need `eksctl` to be installed again. Each path was run in a clean
  container: no `eksctl`, `eksctl` from Homebrew, from `aws/tap`, from `weaveworks/tap`, and the upstream `eksdemo`.

## v0.19.0

First release of this fork. It is based on upstream `main` at commit `03b546b` and adds the changes below.
Every recipe in [docs/VALIDATED-DEMOS.md](docs/VALIDATED-DEMOS.md) was run on a real Kubernetes 1.35 cluster.

### Changed defaults

- The default Kubernetes version is 1.35. `--version` accepts 1.32 to 1.37.
- The default node operating system is Amazon Linux 2023. Amazon Linux 2 is accepted on 1.32 only, and a later
  version fails with a message that tells you to use `--os AmazonLinux2023`.
- `--os` accepts Ubuntu 24.04 and Ubuntu 22.04. Ubuntu 20.04 and 18.04 are removed.
- Applications are no longer exposed to the internet by default. The Service type is `ClusterIP` and you reach the
  application with `kubectl port-forward`. Use `--public`, `--nlb` or `--ingress-host` to expose one on purpose.

### Added

- `eksdemo create vscode`, `connect vscode` and `delete vscode`: VS Code in the browser on an EC2 instance, with
  the Kubernetes tools installed, no inbound access and automatic stop when idle. The sign-in link carries the
  password, so the IDE opens without a login page. See [docs/vscode-ide.md](docs/vscode-ide.md).
- Windows Server 2022 and 2025 node groups and the `example-windows-iis` application.
  See [docs/windows-containers.md](docs/windows-containers.md).
- EKS Hybrid Nodes flags on `create cluster`: `--hybrid-node-cidrs`, `--hybrid-pod-cidrs` and `--hybrid-gateway`.
  See [docs/hybrid-nodes.md](docs/hybrid-nodes.md).
- `kro` and `example-kro-webapp`: an API of your own that composes Kubernetes and ACK resources.
  See [docs/platform-demo-kro-ack.md](docs/platform-demo-kro-ack.md).
- `scripts/check-chart-pins.py`, `scripts/check-images.py` and `scripts/check-links.py` report charts behind
  upstream, images that are no longer published and broken links.
- Release binaries for macOS, Linux and Windows, and a Homebrew formula in the
  [brunokktro/tap](https://github.com/brunokktro/homebrew-tap) tap.

### Fixed

- Karpenter installs on Kubernetes 1.33 and later: version 1.15.4, an Amazon Linux 2023 node class and the
  controller permissions from the current Karpenter documentation.
- `delete cluster` terminates the nodes that Karpenter created before it deletes the cluster.
- `example-game-2048` runs again. The original image is no longer published, so the application now serves the
  open source game from the official NGINX image, also on Graviton.
- Creating a Windows node group enables Windows IP address management in the VPC CNI add-on and waits for that
  update to finish.
- A build without version flags reports the version `dev`. An empty version produced an invalid AWS tag value.
- Format strings that `go vet` rejects.

### Build

- `github.com/twinj/uuid`, whose repository is gone, is kept in `third_party/`. The build no longer depends on a
  module proxy that still caches it.

### Known gaps

- Most Helm charts in the catalog are pinned to 2023 and 2024 versions.
  [docs/CATALOG-STATUS.md](docs/CATALOG-STATUS.md) lists each one.
- `go install github.com/brunokktro/eksdemo@v0.19.0` does not work: the module path is still
  `github.com/awslabs/eksdemo` and `go.mod` has a `replace` directive. Use a release binary, Homebrew or
  `make build`.
