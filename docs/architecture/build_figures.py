#!/usr/bin/env python3
"""Generate the README architecture figures as draw.io XML (Blog Figure profile).

    python3 docs/architecture/build_figures.py          # writes the .drawio sources
    drawio -x -f png --width 1400 -o docs/images/<name>.png docs/architecture/<name>.drawio

The .drawio files are the editable source; regenerate the PNGs after any change.
"""
import re
from pathlib import Path
from xml.sax.saxutils import escape

OUT = Path(__file__).parent

ICON = ("sketch=0;outlineConnect=0;fontColor=#16191F;fillColor={fill};strokeColor=#ffffff;dashed=0;"
        "verticalLabelPosition=bottom;verticalAlign=top;align=center;html=1;fontSize=11;fontStyle=0;"
        "aspect=fixed;shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.{icon};fontFamily=Helvetica;")
GROUP = ("outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontSize=12;fontStyle={bold};"
         "shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.{gr};strokeColor={stroke};fillColor=none;"
         "verticalAlign=top;align=left;spacingLeft=30;fontColor={stroke};dashed={dashed};container=0;fontFamily=Helvetica;")
BOX = ("rounded=1;whiteSpace=wrap;html=1;arcSize=8;fillColor={fill};strokeColor={stroke};fontColor=#232F3E;"
       "fontSize=11;align=left;verticalAlign=top;spacingLeft=10;spacingTop=6;fontFamily=Helvetica;dashed={dashed};")
TEXT = "text;html=1;align={align};verticalAlign=middle;whiteSpace=wrap;fontFamily=Helvetica;fontSize={size};fontColor={color};fontStyle={bold};"
EDGE = ("edgeStyle={style};html=1;endArrow=block;endFill=1;strokeWidth=2;strokeColor={color};dashed={dashed};"
        "fontSize=10;fontColor=#232F3E;labelBackgroundColor=#FFFFFF;fontFamily=Helvetica;")


def num(n):
    return ('<span style="display:inline-block;box-sizing:border-box;width:19px;height:19px;border-radius:50%;'
            'text-align:center;line-height:19px;font-size:11px;font-weight:bold;vertical-align:middle;'
            f'background:#FF9900;color:#232F3E;">{n}</span>&nbsp;')


class Fig:
    def __init__(self, name, w, h):
        self.name, self.w, self.h, self.cells, self.i = name, w, h, [], 2

    def _id(self):
        self.i += 1
        return f"c{self.i}"

    def v(self, value, style, x, y, w, h):
        cid = self._id()
        self.cells.append(f'<mxCell id="{cid}" value="{escape(value, {chr(34): "&quot;"})}" style="{style}" vertex="1" parent="1">'
                          f'<mxGeometry x="{x}" y="{y}" width="{w}" height="{h}" as="geometry"/></mxCell>')
        return cid

    def e(self, src, dst, label="", color="#232F3E", dashed=0, style="none", pts=None, ex=None, en=None):
        cid = self._id()
        st = EDGE.format(style=style, color=color, dashed=dashed)
        if ex:
            st += f"exitX={ex[0]};exitY={ex[1]};exitDx=0;exitDy=0;"
        if en:
            st += f"entryX={en[0]};entryY={en[1]};entryDx=0;entryDy=0;"
        arr = "".join(f'<mxPoint x="{x}" y="{y}"/>' for x, y in (pts or []))
        geo = f'<mxGeometry relative="1" as="geometry">{"<Array as=" + chr(34) + "points" + chr(34) + ">" + arr + "</Array>" if arr else ""}</mxGeometry>'
        self.cells.append(f'<mxCell id="{cid}" value="{escape(label, {chr(34): "&quot;"})}" style="{st}" edge="1" parent="1" '
                          f'source="{src}" target="{dst}">{geo}</mxCell>')
        return cid

    def save(self):
        xml = (f'<mxfile host="build_figures.py"><diagram name="{self.name}" id="{self.name}">'
               f'<mxGraphModel dx="{self.w}" dy="{self.h}" grid="0" gridSize="10" guides="1" tooltips="1" connect="1" '
               f'arrows="1" fold="1" page="1" pageScale="1" pageWidth="{self.w}" pageHeight="{self.h}" background="#FFFFFF" math="0" shadow="0">'
               '<root><mxCell id="0"/><mxCell id="1" parent="0"/>' + "".join(self.cells) +
               '</root></mxGraphModel></diagram></mxfile>')
        (OUT / f"{self.name}.drawio").write_text(xml)


# Styles of the "how it works" figure: an AWS Cloud group with the dark corner, a dotted Region, one box for the
# cluster, numbered badges and a legend with the line types.
LOGOS = OUT.parent / "assets" / "logos"
CLOUD = ("outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontSize=12;fontStyle=0;shape=mxgraph.aws4.group;"
         "grIcon=mxgraph.aws4.group_aws_cloud;strokeColor=#232F3E;fillColor=#232F3E08;verticalAlign=top;align=left;"
         "spacingLeft=30;fontColor=#232F3E;fontFamily=Helvetica;")
REGION = ("outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontSize=13;fontStyle=1;shape=mxgraph.aws4.group;"
          "grIcon=mxgraph.aws4.group_region;strokeColor=#00A4A6;fillColor=#0C7B7D0D;verticalAlign=top;align=left;"
          "spacingLeft=30;fontColor=#00A4A6;dashed=1;fontFamily=Helvetica;")
PANEL = ("rounded=1;whiteSpace=wrap;html=1;verticalAlign=top;align=left;spacingLeft=10;spacingTop=4;fontSize=12;"
         "fontStyle=1;arcSize=4;fillColor={fill};strokeColor={stroke};strokeWidth={width};fontColor={color};"
         "dashed={dashed};fontFamily=Helvetica;")
CHIP = ("rounded=1;whiteSpace=wrap;html=1;arcSize=10;fillColor=#FFFFFF;strokeColor=#232F3E;fontColor=#232F3E;"
        "fontSize=11;align=left;verticalAlign=middle;spacingLeft=10;fontFamily=Helvetica;")
NOTE = "text;html=1;strokeColor=none;fillColor=none;whiteSpace=wrap;fontFamily=Helvetica;align={align};fontSize={size};fontColor={color};fontStyle={bold};"
IMAGE = ("shape=image;html=1;sketch=0;dashed=0;verticalLabelPosition=bottom;verticalAlign=top;align=center;"
         "imageAspect=1;aspect=fixed;fontSize=11;fontStyle=0;fontColor=#232F3E;fontFamily=Helvetica;image={uri};")
RIGHT = "labelPosition=right;verticalLabelPosition=middle;align=left;verticalAlign=middle;spacingLeft=8;"
SHAPE = ("sketch=0;outlineConnect=0;fontColor=#232F3E;gradientColor=none;strokeColor=none;dashed=0;"
         "verticalLabelPosition=bottom;verticalAlign=top;align=center;html=1;fontSize=11;fontStyle=0;aspect=fixed;"
         "fillColor={fill};shape=mxgraph.{shape};fontFamily=Helvetica;")
K8S = ("aspect=fixed;sketch=0;html=1;dashed=0;verticalLabelPosition=bottom;verticalAlign=top;fillColor=#326CE5;"
       "strokeColor=#ffffff;shape=mxgraph.kubernetes.icon2;prIcon={icon};fontFamily=Helvetica;fontSize=11;fontColor=#232F3E;")
FLOW = "edgeStyle=orthogonalEdgeStyle;rounded=1;html=1;endArrow=block;strokeColor={color};strokeWidth={width};dashed={dashed};"


def logo(name):
    """A logo of docs/assets/logos as a data URI, in the form draw.io accepts inside a style (no ";base64")."""
    import base64
    data = (LOGOS / name).read_bytes()
    kind = "image/svg+xml" if name.endswith(".svg") else "image/png"
    return IMAGE.format(uri=f"data:{kind},{base64.b64encode(data).decode()}")


def figure_how_it_works():
    f = Fig("eksdemo-how-it-works", 1205, 905)
    dark, grey, blue = "#232F3E", "#5F6B7A", "#147EBA"

    def link(src, dst, color=dark, width=1.5, dashed=0, ex=None, en=None, pts=None):
        cid = f.e(src, dst, ex=ex, en=en, pts=pts)
        style = FLOW.format(color=color, width=width, dashed=dashed)
        if ex:
            style += f"exitX={ex[0]};exitY={ex[1]};exitDx=0;exitDy=0;"
        if en:
            style += f"entryX={en[0]};entryY={en[1]};entryDx=0;entryDy=0;"
        f.cells[-1] = re.sub(r'style="[^"]*"', f'style="{style}"', f.cells[-1], count=1)
        return cid

    f.v("How eksdemo builds a demo", NOTE.format(align="left", size=18, color=dark, bold=1), 20, 12, 700, 26)
    f.v("One command for each step. The CLI drives eksctl, a Helm library of its own and the AWS SDK, and "
        "<i>--dry-run</i> prints every step before anything is created.",
        NOTE.format(align="left", size=12, color=grey, bold=0), 20, 40, 1160, 20)

    # who runs it
    you = f.v("You", SHAPE.format(fill=dark, shape="aws4.user") + RIGHT, 40, 92, 40, 40)
    agent = f.v("or an AI agent<br>(<i>eksdemo mcp</i>)", logo("mcp.svg") + RIGHT, 132, 94, 36, 36)

    # the CLI
    cli = f.v("eksdemo CLI &middot; laptop or CloudShell",
              PANEL.format(fill="#F4F5F7", stroke=dark, width=1.5, color=dark, dashed=0), 20, 175, 240, 385)
    eksctl = f.v(num(1) + "<b>eksctl</b><br>the cluster and its node groups", CHIP, 35, 210, 210, 62)
    helm = f.v(num(2) + "<b>Helm</b>, built into the CLI<br>the applications of the catalog", CHIP, 35, 295, 210, 62)
    sdk = f.v(num(3) + "<b>AWS SDK for Go</b><br>what an application needs in AWS", CHIP, 35, 380, 210, 62)
    f.v(num(5) + "<b>get</b> and <b>delete</b><br>read what exists, remove it all", CHIP, 35, 465, 210, 62)
    link(you, cli, ex=(0.5, 1), en=(0.1667, 0))
    link(agent, cli, ex=(0.5, 1), en=(0.5417, 0))

    # AWS
    f.v("AWS Cloud", CLOUD, 290, 80, 895, 585)
    f.v("Region &middot; one account, one VPC made by eksctl", REGION, 305, 110, 865, 542)
    cfn = f.v("CloudFormation<br>stacks", ICON.format(fill="#E7157B", icon="cloudformation"), 336, 217, 48, 48)
    f.v("Amazon EKS cluster &middot; managed node groups or EKS Auto Mode",
        PANEL.format(fill="#F4F5F7", stroke=dark, width=1.5, color=dark, dashed=0), 430, 175, 725, 385)
    eks = f.v("control plane", ICON.format(fill="#ED7100", icon="eks"), 452, 217, 48, 48)
    for x, label in ((560, "Linux x86"), (650, "Graviton"), (740, "Windows")):
        f.v(label, ICON.format(fill="#ED7100", icon="ec2"), x, 217, 48, 48)
    f.v("One node group for each kind of node.<br>On Auto Mode there is none: a node appears<br>when a Pod needs it.",
        NOTE.format(align="left", size=10, color=grey, bold=0), 815, 215, 330, 46)

    blocks = f.v("Building blocks &middot; each one is an <i>eksdemo install</i>",
                 PANEL.format(fill="#F2FCF3", stroke="#1D8102", width=2, color="#1D8102", dashed=0), 445, 296, 695, 120)
    block_logos = (("karpenter.svg", "Karpenter"), ("elastic-load-balancing.svg", "AWS LB<br>Controller"), ("argo.svg", "Argo CD"),
                   ("prometheus.svg", "Prometheus"), ("grafana.svg", "Grafana"), ("kro.png", "kro"), ("ack.png", "ACK"),
                   ("rancher.svg", "Rancher"))
    for i, (file, label) in enumerate(block_logos):
        f.v(label, logo(file), 470 + i * 82, 330, 38, 38)

    f.v("Demo applications",
        PANEL.format(fill="#FFFFFF", stroke=dark, width=1, color=dark, dashed=0), 445, 432, 330, 112)
    f.v("Retail store<br>10 Pods", K8S.format(icon="pod"), 480, 464, 38, 38)
    f.v("ASP.NET Core<br>nopCommerce", logo("dotnet.svg"), 590, 464, 38, 38)
    f.v("2048 game<br>inflate", K8S.format(icon="deploy"), 700, 464, 38, 38)

    runtime = f.v(num(4) + "Created by the controllers",
                  PANEL.format(fill="#FFFFFF", stroke="#879196", width=1, color=dark, dashed=1) + "fontSize=11;", 800, 432, 340, 112)
    f.v("Load<br>balancer", SHAPE.format(fill="#8C4FFF", shape="aws4.network_load_balancer"), 840, 466, 36, 36)
    f.v("Nodes", ICON.format(fill="#ED7100", icon="ec2"), 950, 466, 36, 36)
    f.v("S3 bucket", ICON.format(fill="#7AA116", icon="s3"), 1060, 466, 36, 36)

    f.v(num(3) + "<b>What an application needs in AWS, created before it is installed</b>",
        NOTE.format(align="left", size=11, color=dark, bold=0), 445, 566, 600, 22)
    iam = f.v("IAM roles<br>Pod Identity or IRSA", ICON.format(fill="#DD344C", icon="identity_and_access_management") + RIGHT, 452, 596, 40, 40)
    f.v("SQS queue<br>for Karpenter", ICON.format(fill="#E7157B", icon="sqs") + RIGHT, 640, 596, 40, 40)
    f.v("ACM certificate<br>for a host name", ICON.format(fill="#DD344C", icon="certificate_manager_3") + RIGHT, 810, 596, 40, 40)
    f.v("Route 53<br>records", ICON.format(fill="#8C4FFF", icon="route_53") + RIGHT, 990, 596, 40, 40)

    link(eksctl, cfn, ex=(1, 0.5), en=(0, 0.5))
    link(cfn, eks, ex=(1, 0.5), en=(0, 0.5))
    link(helm, blocks, color=blue, width=3, ex=(1, 0.5), en=(0, 0.25))
    link(sdk, iam, ex=(1, 0.5), en=(0, 0.5), pts=[(275, 411), (275, 616)])
    link(blocks, runtime, color=grey, dashed=1, ex=(0.755, 1), en=(0.5, 0))

    # legend
    f.v("", "rounded=1;whiteSpace=wrap;html=1;fillColor=#FFFFFF;strokeColor=#00A1C9;strokeWidth=1.5;", 20, 685, 1165, 205)
    f.v("How it works", NOTE.format(align="left", size=12, color="#008296", bold=1), 36, 693, 300, 20)
    lines = (
        "<b>The cluster:</b> eksctl gets a ClusterConfig written by eksdemo, and CloudFormation builds the VPC, the control plane and the node groups.",
        "<b>The building blocks:</b> each <i>eksdemo install</i> is a Helm release, with values written for EKS. Helm is part of the CLI, there is nothing else to install.",
        "<b>AWS first:</b> the IAM role, the queue or the certificate that an application needs is created before the application, with eksctl or the AWS SDK.",
        "<b>The controllers do the rest:</b> Karpenter adds nodes, the load balancer controller creates load balancers, ACK creates AWS resources from Kubernetes objects.",
        "<b>Present and clean up:</b> the <i>get</i> commands read AWS and the cluster in the style of kubectl, and <i>delete cluster</i> leaves nothing in the account.",
    )
    for i, text in enumerate(lines):
        f.v(num(i + 1) + text, NOTE.format(align="left", size=11, color=dark, bold=0), 36, 717 + i * 25, 1140, 22)
    for x, label, color, width, dashed in ((40, "provisioning (solid)", dark, 1.5, 0), (300, "Helm install (thick)", blue, 3, 0),
                                           (560, "created while the cluster runs (dashed)", grey, 1.5, 1)):
        a = f.v("", "strokeColor=none;fillColor=none;", x, 866, 1, 1)
        b = f.v("", "strokeColor=none;fillColor=none;", x + 50, 866, 1, 1)
        link(a, b, color=color, width=width, dashed=dashed)
        f.v(label, NOTE.format(align="left", size=10, color=dark, bold=0), x + 60, 856, 230, 20)
    f.save()


def figure_lifecycle():
    f = Fig("eksdemo-demo-lifecycle", 1160, 470)
    f.v("Ephemeral demos instead of long-lived lab accounts", TEXT.format(align="left", size=18, color="#232F3E", bold=1), 20, 10, 900, 30)
    f.v("Build the demo right before the session, tear it down right after. The account keeps nothing that bills by the hour.",
        TEXT.format(align="left", size=12, color="#545B64", bold=0), 20, 40, 1100, 22)
    steps = [
        ("1", "Create", "eksdemo create cluster demo<br>slowest step, run it before the session", "#FFFFFF"),
        ("2", "Install", "eksdemo install karpenter -c demo<br>one command per app", "#FFFFFF"),
        ("3", "Present", "eksdemo get nodes / pods / alb<br>live, no console tabs", "#FFF8EF"),
        ("4", "Delete", "eksdemo delete cluster demo<br>stacks, roles, LBs removed", "#FFFFFF"),
    ]
    ids = []
    for k, (n, title, body, fill) in enumerate(steps):
        x = 30 + k * 280
        ids.append(f.v(num(n) + f"<b>{title}</b><br>{body}", BOX.format(fill=fill, stroke="#FF9900", dashed=0), x, 90, 240, 90))
    for a, b in zip(ids, ids[1:]):
        f.e(a, b, ex=(1, 0.5), en=(0, 0.5))
    f.v("Long-lived lab account (avoid)", BOX.format(fill="#F2F3F3", stroke="#545B64", dashed=1), 30, 220, 520, 150)
    f.v("&#10007;&nbsp; Clusters, NAT gateways and load balancers bill 24x7<br>"
        "&#10007;&nbsp; Add-ons and AMIs drift out of date, findings pile up<br>"
        "&#10007;&nbsp; Security scanners keep flagging stale images and hosts<br>"
        "&#10007;&nbsp; Nobody remembers which demo owns which resource",
        TEXT.format(align="left", size=11, color="#232F3E", bold=0), 50, 255, 490, 100)
    f.v("Ephemeral demo with eksdemo (prefer)", BOX.format(fill="#FFFFFF", stroke="#FF9900", dashed=0), 590, 220, 540, 150)
    f.v("&#10003;&nbsp; Cost only while the session runs<br>"
        "&#10003;&nbsp; Always the current EKS version, AMI and add-ons<br>"
        "&#10003;&nbsp; No resource lives long enough to collect findings<br>"
        "&#10003;&nbsp; The command history is the runbook: repeatable by anyone",
        TEXT.format(align="left", size=11, color="#232F3E", bold=0), 610, 255, 510, 100)
    f.v("Cross mark: drawback. Check mark: benefit. Dashed border: the pattern to move away from.",
        TEXT.format(align="left", size=11, color="#545B64", bold=0), 30, 390, 1100, 22)
    f.save()


def figure_kro_ack():
    f = Fig("eksdemo-kro-ack", 1160, 600)
    f.v("Platform demo: one API in front of Kubernetes and AWS resources", TEXT.format(align="left", size=18, color="#232F3E", bold=1), 20, 10, 900, 30)
    f.v("The platform team writes one definition. Developers ask for a WebApp and never touch what is behind it.",
        TEXT.format(align="left", size=12, color="#545B64", bold=0), 20, 40, 1100, 22)

    f.v("People", BOX.format(fill="#F2F3F3", stroke="#545B64", dashed=0), 20, 80, 250, 360)
    plat = f.v(num(1) + "<b>Platform team</b><br>ResourceGraphDefinition<br>(eksdemo install example-kro-webapp)",
               BOX.format(fill="#FFFFFF", stroke="#232F3E", dashed=0), 40, 120, 210, 80)
    dev = f.v(num(2) + "<b>Developer</b><br>kind: WebApp<br>replicas, image, bucket.enabled",
              BOX.format(fill="#FFFFFF", stroke="#FF9900", dashed=0), 40, 300, 210, 80)

    f.v("AWS account", GROUP.format(gr="group_account", stroke="#E7157B", dashed=0, bold=1), 310, 80, 830, 360)
    f.v("Amazon EKS cluster", GROUP.format(gr="group_eks_cluster", stroke="#ED7100", dashed=0, bold=0), 330, 115, 590, 305)
    kro = f.v(num(3) + "<b>kro</b><br>registers the WebApp kind and<br>creates resources in dependency order",
              BOX.format(fill="#FFF8EF", stroke="#FF9900", dashed=0), 350, 215, 220, 80)
    dep = f.v("<b>Deployment</b><br>the web pods", BOX.format(fill="#FFFFFF", stroke="#232F3E", dashed=0), 620, 150, 130, 50)
    svc = f.v("<b>Service</b><br>ClusterIP", BOX.format(fill="#FFFFFF", stroke="#232F3E", dashed=0), 620, 230, 130, 50)
    bkt = f.v("<b>Bucket</b> (ACK)<br>only when requested", BOX.format(fill="#FFFFFF", stroke="#232F3E", dashed=1), 620, 320, 130, 55)
    ack = f.v(num(4) + "<b>ACK S3</b><br>controller", BOX.format(fill="#FFF8EF", stroke="#FF9900", dashed=0), 790, 320, 110, 55)
    s3 = f.v("Amazon S3<br>bucket", ICON.format(fill="#7AA116", icon="s3"), 1010, 312, 70, 70)
    iam = f.v("IAM role of<br>the controller", ICON.format(fill="#DD344C", icon="identity_and_access_management"), 1010, 150, 70, 70)

    f.e(plat, kro, ex=(1, 0.5), en=(0.25, 0), style="orthogonalEdgeStyle")
    f.e(dev, kro, ex=(1, 0.5), en=(0.25, 1), style="orthogonalEdgeStyle", color="#147EBA")
    f.e(kro, dep, ex=(1, 0.25), en=(0, 0.5))
    f.e(kro, svc, ex=(1, 0.5), en=(0, 0.5))
    f.e(kro, bkt, ex=(1, 0.75), en=(0, 0.5), dashed=1)
    f.e(bkt, ack, ex=(1, 0.5), en=(0, 0.5), dashed=1)
    f.e(ack, s3, ex=(1, 0.5), en=(0, 0.5), dashed=1)
    f.e(ack, iam, ex=(0.5, 0), en=(0, 0.5), style="orthogonalEdgeStyle", color="#545B64")

    f.v("<b>How it works</b><br>"
        + num(1) + "The platform team installs one ResourceGraphDefinition. It is the contract and the implementation.<br>"
        + num(2) + "A developer applies a WebApp with the few fields the contract exposes.<br>"
        + num(3) + "kro creates the Deployment and the Service, and the Bucket only when bucket.enabled is true.<br>"
        + num(4) + "The ACK S3 controller turns the Bucket object into a real Amazon S3 bucket, using its IAM role.<br>"
        + "Solid dark arrow: always created. Blue arrow: the developer request. Dashed arrow and border: only when a bucket is requested. Gray arrow: uses.",
        BOX.format(fill="#FFFFFF", stroke="#FF9900", dashed=0), 20, 455, 1120, 135)
    f.save()


# The three figures below were drawn from the components that the MCP tool `describe_architecture` returns for each
# application, following the guide the tool returns with them (pkg/mcpserver/architecture_guide.md): only what the
# components say, groups nested the AWS way, numbered steps and a legend, never colour alone.
DARK, GREY, BLUE = "#232F3E", "#545B64", "#147EBA"
ACCOUNT = GROUP.format(gr="group_aws_cloud", stroke=DARK, dashed=0, bold=0)
CLUSTER = GROUP.format(gr="group_eks_cluster", stroke="#ED7100", dashed=0, bold=0)
NAMESPACE = BOX.format(fill="#F4F8FF", stroke="#326CE5", dashed=1)
WHITE = BOX.format(fill="#FFFFFF", stroke=DARK, dashed=0)


def _head(f, title, subtitle):
    f.v(title, TEXT.format(align="left", size=18, color=DARK, bold=1), 20, 10, 1100, 30)
    f.v(subtitle, TEXT.format(align="left", size=12, color=GREY, bold=0), 20, 40, 1120, 22)


def _legend(f, y, lines, last):
    text = "<b>How it works</b><br>" + "".join(num(i + 1) + line + "<br>" for i, line in enumerate(lines)) + last
    f.v(text, BOX.format(fill="#FFFFFF", stroke="#FF9900", dashed=0), 20, y, 1120, 46 + 22 * len(lines))


def figure_opencost():
    f = Fig("eksdemo-opencost", 1160, 470)
    _head(f, "OpenCost: cost by namespace, with nothing else installed",
          "One Helm release. The same Pod has the UI, the API and an MCP server, and none of them is exposed.")

    you = f.v("You<br>a browser or <i>curl</i>", SHAPE.format(fill=DARK, shape="aws4.user"), 60, 120, 44, 44)
    agent = f.v("An AI agent", logo("mcp.svg"), 62, 250, 40, 40)

    f.v("AWS Cloud", ACCOUNT, 240, 80, 900, 270)
    f.v("Amazon EKS cluster", CLUSTER, 260, 112, 860, 222)
    f.v("namespace <b>opencost</b>", NAMESPACE, 280, 148, 470, 170)
    release = f.v("<b>opencost</b><br>Helm release, chart 2.5.37", logo("opencost.svg"), 622, 190, 56, 56)
    ui = f.v(num(1) + "<b>UI</b>, port 9090", WHITE, 300, 180, 230, 34)
    api = f.v(num(1) + "<b>API</b>, port 9003", WHITE, 300, 222, 230, 34)
    mcp = f.v(num(2) + "<b>MCP server</b>, port 8081", WHITE, 300, 264, 230, 34)
    prom = f.v(num(3) + "<b>Prometheus</b> of the cluster<br>prerequisite, only with<br><i>--prometheus-url</i>",
               BOX.format(fill="#FFFFFF", stroke=GREY, dashed=1), 880, 190, 220, 76)

    f.e(you, ui, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=BLUE, style="orthogonalEdgeStyle")
    f.e(you, api, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=BLUE, style="orthogonalEdgeStyle")
    f.e(agent, mcp, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=BLUE, style="orthogonalEdgeStyle")
    f.e(release, prom, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=GREY)

    _legend(f, 365, (
        "You open the UI or call the API through <i>kubectl port-forward</i>. The Service is a ClusterIP.",
        "An agent that speaks the Model Context Protocol asks the MCP server of OpenCost what a namespace costs.",
        "By default OpenCost collects the usage itself. With <i>--prometheus-url</i> it reads a Prometheus that the cluster already has.",
    ), "Blue dashed arrow: through kubectl port-forward. Grey dashed arrow and border: optional. "
       "Components from <i>eksdemo install opencost --dry-run</i>.")
    f.save()


def figure_kagent():
    f = Fig("eksdemo-kagent", 1160, 530)
    _head(f, "kagent: agents that operate the cluster, with a model of Amazon Bedrock",
          "The installer of kagent does the install. eksdemo adds the AWS part: a short-term Bedrock API key in a Secret.")

    you = f.v("You<br><i>eksdemo install kagent</i>", SHAPE.format(fill=DARK, shape="aws4.user"), 70, 150, 44, 44)

    f.v("AWS Cloud", ACCOUNT, 240, 80, 900, 310)
    f.v("Amazon EKS cluster", CLUSTER, 260, 112, 600, 262)
    f.v("namespace <b>kagent</b>", NAMESPACE, 280, 148, 560, 150)
    secret = f.v(num(1) + "Secret<br><b>kagent-bedrock</b>", K8S.format(icon="secret"), 330, 186, 44, 44)
    kagent = f.v(num(2) + "<b>kagent 1.1.0</b><br>installed by the <i>kagent</i> CLI:<br>controller, agents, tools, UI, database",
                 BOX.format(fill="#FFF8EF", stroke="#FF9900", dashed=0), 500, 180, 320, 76)
    f.v("", logo("kagent.svg"), 780, 186, 30, 30)
    api = f.v(num(3) + "<b>Kubernetes API</b><br>what the agents read, and change with your approval", WHITE, 380, 312, 440, 52)
    bedrock = f.v("Amazon Bedrock<br>Claude Haiku 4.5", ICON.format(fill="#01A88D", icon="bedrock"), 970, 180, 64, 64)

    f.e(you, secret, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=GREY, style="orthogonalEdgeStyle")
    f.e(secret, kagent, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=GREY)
    f.e(kagent, api, ex=(0.5, 1), en=(0.66, 0))
    f.e(kagent, bedrock, label=num(4), ex=(1, 0.5), en=(0, 0.5))

    _legend(f, 405, (
        "eksdemo makes a Bedrock API key from your credentials, 12 hours at most, and stores it in a Secret. Nothing is created in IAM.",
        "eksdemo runs <i>kagent install --provider Bedrock</i> with values that point the agents to the Secret and to the Region.",
        "An agent answers a question by calling tools that read the cluster. A tool that changes it waits for your approval.",
        "The prompts and the answers go to Amazon Bedrock in the Region of the cluster, with the key of the Secret as a bearer token.",
    ), "Solid arrow: a request at run time. Grey dashed arrow: created or read at install. "
       "Components from <i>eksdemo install kagent --dry-run</i>: the installer of kagent creates what is inside its box.")
    f.save()


def figure_llm():
    f = Fig("eksdemo-llm-inference", 1160, 560)
    _head(f, "An open LLM from Hugging Face on a GPU node that scales from zero",
          "Three Kubernetes objects. The node appears because a Pod asks for a GPU, and goes away with it.")

    you = f.v("You<br><i>curl</i> or any client of<br>the OpenAI API", SHAPE.format(fill=DARK, shape="aws4.user"), 70, 196, 44, 44)

    f.v("AWS Cloud", ACCOUNT, 240, 80, 650, 340)
    f.v("Amazon EKS cluster", CLUSTER, 260, 112, 610, 292)
    f.v("namespace <b>llm</b>", NAMESPACE, 280, 148, 330, 150)
    svc = f.v(num(1) + "Service <b>vllm</b><br>ClusterIP, port 8000", K8S.format(icon="svc"), 318, 190, 44, 44)
    dep = f.v(num(2) + "Deployment <b>vllm</b><br>nvidia.com/gpu: 1", K8S.format(icon="deploy"), 500, 190, 44, 44)
    pool = f.v(num(3) + "NodePool <b>llm-gpu</b><br>taint for GPUs, 8 GPUs at most,<br>On-Demand", WHITE, 645, 122, 210, 62)
    node = f.v(num(3) + "GPU node<br>g6e.xlarge, 1 NVIDIA L40S", ICON.format(fill="#ED7100", icon="ec2"), 727, 236, 46, 46)
    hub = f.v(num(4) + "<b>Hugging Face</b><br>DeepSeek, GLM or Kimi<br>downloaded when the Pod starts",
              BOX.format(fill="#FFFFFF", stroke=GREY, dashed=0), 930, 180, 210, 70)

    f.e(you, svc, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=BLUE)
    f.e(svc, dep, ex=(1, 0.5), en=(0, 0.5))
    f.e(pool, node, ex=(0.5, 1), en=(0.5, 0), dashed=1, color=GREY)
    f.e(dep, node, ex=(1, 0.5), en=(0, 0.5), dashed=1, color=GREY, style="orthogonalEdgeStyle")
    f.e(dep, hub, ex=(0.5, 0), en=(0, 0.5), style="orthogonalEdgeStyle", pts=[(522, 97), (908, 97), (908, 215)])

    _legend(f, 435, (
        "You reach the API through <i>kubectl port-forward</i>. It has no authentication, so no flag makes it public.",
        "vLLM serves the model with the API of OpenAI.",
        "The Pod asks for a GPU. The NodePool adds a node that has one: on EKS Auto Mode with its own Karpenter, on node groups with the Karpenter you installed.",
        "The model comes from Hugging Face at each start. After the uninstall the node is gone in 6 to 8 minutes.",
    ), "Solid arrow: a request at run time. Blue dashed arrow: through kubectl port-forward. Grey dashed arrow: adds or runs on. "
       "Components from <i>eksdemo install example-llm --dry-run</i>.")
    f.save()


if __name__ == "__main__":
    figure_how_it_works()
    figure_lifecycle()
    figure_kro_ack()
    figure_opencost()
    figure_kagent()
    figure_llm()
    print("wrote", sorted(p.name for p in OUT.glob("*.drawio")))
