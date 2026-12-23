# How to draw an eksdemo architecture

This guide turns the `components` returned by `describe_architecture` into an AWS architecture diagram. Use the
diagram tool you have: a draw.io or AWS diagram MCP server, Mermaid, or Python `diagrams`. The rules are the same
for all of them.

## 1. Draw only what the components say

- Every shape comes from one component. Do not add a service because it is usually there.
- A `helm-release` is one box for the application. Its Pods, Services and ConfigMaps are inside the chart and are
  not listed, so do not invent them.
- A `prerequisite` is something that has to be installed already. Draw it with a dashed border and the word
  "prerequisite".
- When the application is installed, names that exist (a load balancer, a node) may come from the `get` tool.
  Say in the caption which names were read from the cluster.

## 2. Map each component to a shape

| Component | Shape | Where it goes |
|---|---|---|
| `iam-role` | IAM role icon, labelled with the role name | AWS account, outside the VPC |
| `awsServices` of a role | one icon for each AWS service, with an arrow from the role | AWS account, outside the cluster |
| `cloudformation-stack` | no shape of its own: draw the icons of its `resourceTypes` (`AWS::SQS::Queue` is an SQS queue) | AWS account. `AWS::EC2::*` network resources go in the VPC |
| `helm-release` | the logo of the project when it has one, or a generic container box, labelled with the release and the chart version | EKS cluster, inside its namespace |
| `kubernetes-object` | the Kubernetes icon of the kind (Deployment, Service, Ingress, Pod). A custom resource is a plain box with its kind | EKS cluster, inside its namespace. An object with no namespace is cluster-wide |
| `aws-api-call` | the icon of the service that is called, labelled with what is created (`CreateWorkspace` is an Amazon Managed Service for Prometheus workspace) | AWS account |
| `eks-addon` | EKS add-on box, labelled with the add-on name | EKS cluster, `kube-system` |
| `external-installer` | one box for the application, labelled with the installer that creates it. Its `steps` say what `eksdemo` adds around it: draw those (a Secret, a model in Amazon Bedrock) and nothing else | EKS cluster, inside its namespace. The AWS service it calls goes outside the VPC |

An `external-installer` installs through the installer of the project itself, so the dry run does not list what
that installer creates. Say so in the caption, and do not draw Pods or charts from memory.

`serviceAccount` of a role is the link between the two worlds: draw a dashed arrow from the ServiceAccount or the
workload in the cluster to the IAM role, labelled "assumes (IRSA)" or "assumes (Pod Identity)".

## 3. Nest the groups the AWS way

From the outside in, always in this order, and skip a level only when nothing is in it:

```
AWS Cloud
  Region
    VPC
      EKS cluster
        namespace   (one group for each namespace that has components)
          workloads
    services outside the VPC: IAM, SQS, S3, Amazon Managed Service for Prometheus, Amazon Bedrock
```

- Nodes are shown only when the application is about them (Karpenter, a GPU node pool, a Windows node group).
- People and clients are on the left, outside the AWS Cloud group. A demo that is reached with
  `kubectl port-forward` shows the workstation and a dashed line to the Service, not a load balancer.

## 4. Layout

- Flow from left to right: who calls, the entry point, the workload, the AWS services it uses.
- At most 12 to 15 shapes. When there are more, group the Kubernetes objects of one workload into one box.
- Number the steps of the flow in the label of each arrow (1, 2, 3) and repeat the numbers in a legend of one line
  for each step. The legend is what makes the figure readable without the text around it.
- Solid arrows are requests at run time. Dashed arrows are identity and configuration (assumes a role, creates,
  watches). Say so in the legend.
- Never use colour alone to carry a meaning. A second signal goes with it every time: a label, a number, a border
  style or an icon.
- Light background. Labels of at least 11 px at the size the figure will be read.

## 5. Finish

1. Title: the application and the cluster. Subtitle: one sentence with what the reader should take away.
2. Render the image and look at it. Fix clipped labels, text over a border and arrows that cross a shape, then
   render again.
3. Give the figure a caption and an alternative text that says what the diagram shows, not what it is called.
4. Say in the caption that the components come from `eksdemo install <application> --dry-run`.
