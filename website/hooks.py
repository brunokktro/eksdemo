"""MkDocs hooks that build the website from what the repository already has.

The site has no text of its own apart from the home page template. Sources:

  README.md                       one page per "## " section (SECTIONS below)
  CHANGELOG.md, CONTRIBUTING.md   one page each
  docs/*.md                       the tutorials, as they are
  docs/assets/data/catalog.json   catalog cards and the get command table (scripts/gen-site-data.py)

A link written for GitHub keeps working here: `rewrite` maps repository paths and README anchors
to pages of the site. A README section or marker that this file expects and does not find stops
the build, so the site cannot silently lose a page.
"""
import html
import json
import logging
import os
import re
from html.parser import HTMLParser

import markdown
from mkdocs.structure.files import File

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REPO = "https://github.com/brunokktro/eksdemo"
BLOB = f"{REPO}/blob/main/"

# README "## " section -> page of the site. Sections not listed (table of contents, security, license) are left out.
SECTIONS = {
    "Quick start": "quick-start.md",
    "What changed in this fork": "fork.md",
    "Demo recipes": "demos.md",
    "Why `eksdemo`?": "why.md",
    "Screenshots": "screenshots.md",
    "Install `eksdemo`": "install.md",
    "Application Catalog": "catalog.md",  # shown as "Building blocks": the pieces the demos are made of
    "Kubectl-like get commands": "get-commands.md",
    "Tutorials": "tutorials.md",
    "Workshops and learning resources": "resources.md",
    "Support & Feedback": "support.md",
}
ROOT_FILES = {"CHANGELOG.md": "changelog.md", "CONTRIBUTING.md": "contributing.md"}

# Logo shown on a demo card of the home page: file in docs/assets/logos/ and the name read by a screen reader.
# The files are unchanged copies from the projects. Where each one comes from is in docs/assets/logos/README.md.
LOGOS = {
    "ack": ("ack.png", "AWS Controllers for Kubernetes"),
    "agent-sandbox": ("agent-sandbox.svg", "Agent Sandbox"),
    "argo": ("argo.svg", "Argo"),
    "cleanup": ("cleanup.svg", "Clean up"),
    "code-server": ("code-server.svg", "code-server, VS Code in the browser"),
    "crossplane": ("crossplane.svg", "Crossplane"),
    "dotnet": ("dotnet.svg", ".NET"),
    "ec2": ("amazon-ec2.svg", "Amazon EC2"),
    "eks": ("amazon-eks.svg", "Amazon EKS"),
    "eks-anywhere": ("amazon-eks-anywhere.svg", "Amazon EKS on your own infrastructure (icon of Amazon EKS Anywhere)"),
    "elb": ("elastic-load-balancing.svg", "Elastic Load Balancing"),
    "falco": ("falco.svg", "Falco"),
    "flux": ("flux.svg", "Flux"),
    "kubeflow": ("kubeflow.svg", "Kubeflow"),
    "kargo": ("kargo.png", "Kargo"),
    "kubecost": ("kubecost.png", "Kubecost"),
    "kubevirt": ("kubevirt.svg", "KubeVirt"),
    "operator-framework": ("operator-framework.svg", "Operator Framework"),
    "chaos-mesh": ("chaos-mesh.svg", "Chaos Mesh"),
    "knative": ("knative.svg", "Knative"),
    "kubescape": ("kubescape.svg", "Kubescape"),
    "longhorn": ("longhorn.svg", "Longhorn"),
    "opentelemetry": ("opentelemetry.svg", "OpenTelemetry"),
    "grafana": ("grafana.svg", "Grafana"),
    "istio": ("istio.svg", "Istio"),
    "cilium": ("cilium.svg", "Cilium"),
    "kagent": ("kagent.svg", "kagent"),
    "karpenter": ("karpenter.svg", "Karpenter"),
    "kro": ("kro.png", "kro"),
    "keda": ("keda.svg", "KEDA"),
    "kyverno": ("kyverno.svg", "Kyverno"),
    "kubernetes": ("kubernetes.svg", "Kubernetes"),
    "mcp": ("mcp.svg", "Model Context Protocol"),
    "opa": ("opa.svg", "Open Policy Agent"),
    "opencost": ("opencost.svg", "OpenCost"),
    "opentofu": ("opentofu.svg", "OpenTofu"),
    "prometheus": ("prometheus.svg", "Prometheus"),
    "rancher": ("rancher.svg", "Rancher"),
    "velero": ("velero.svg", "Velero"),
    "vllm": ("vllm.png", "vLLM"),
}

# Demo of the README (first column of the "Demo recipes" table) -> its logos, one or two. A demo that is not
# here stops the build, so a new card cannot be left without a logo by accident. An empty list means "none".
DEMO_LOGOS = {
    "Karpenter scaling": ["karpenter"],
    "Sample app without a public URL": ["kubernetes"],
    "Sample app behind a load balancer": ["elb"],
    "Online store with microservices": ["eks"],
    "Modern .NET on Linux, Graviton and Windows": ["dotnet"],
    "A complete .NET store": ["dotnet"],
    "Observability with Prometheus and Grafana": ["prometheus", "grafana"],
    "Cost by namespace with OpenCost": ["opencost"],
    "Cost with Kubecost": ["kubecost"],
    "GitOps": ["argo"],
    "Graviton nodes": ["ec2"],
    "Windows containers": ["eks"],
    # The icon package of AWS has no icon for Hybrid Nodes. This is the closest one: EKS on machines that you run.
    "EKS Hybrid Nodes": ["eks-anywhere"],
    "EKS Auto Mode": ["eks"],
    "In-place Pod resize and rightsizing": ["kubernetes"],
    "Nitro Sandbox for a Pod": ["eks"],
    "Sandboxes for AI agents in a second": ["agent-sandbox"],
    "Rancher": ["rancher"],
    "An AI agent drives eksdemo": ["mcp"],
    "AI agents that operate the cluster": ["kagent"],
    "An open LLM on a GPU node": ["vllm"],
    "Your own API with kro and ACK": ["kro", "ack"],
    "Your own API with Crossplane": ["crossplane"],
    "A queue that receives events, from one object": ["kro", "ack"],
    # docs/assets/logos has no icon of Gitea, of cert-manager or of AWS Private CA. The one of Argo is the other
    # half of the Gitea demo, and the one of EKS says where the certificates are used.
    "GitOps with a Git server in the cluster": ["argo"],
    "An event that creates an object": ["argo"],
    "Metrics with no agent in the cluster": ["prometheus"],
    "Certificates of AWS Private CA and mutual TLS": ["eks"],
    "OpenTofu from Git": ["opentofu", "flux"],
    "Policy guardrails": ["kyverno"],
    "Backup and restore": ["velero"],
    "Scale to zero on a queue": ["keda"],
    "Canary release with Argo Rollouts": ["argo"],
    "A canary that rolls itself back": ["argo", "prometheus"],
    "A service mesh with no sidecar": ["istio"],
    "Network policy and flows with Cilium and Hubble": ["cilium"],
    # docs/assets/logos has no icon of AWS Cloud Map yet. The one of EKS says where the demo runs.
    "A Service across two clusters": ["eks"],
    "Policy guardrails with OPA Gatekeeper": ["opa"],
    "Runtime security with Falco": ["falco"],
    "Distributed training on GPU nodes": ["kubeflow"],
    "Promotion from stage to stage with Kargo": ["kargo"],
    "A virtual machine next to the Pods": ["kubevirt"],
    "Linux and Windows virtual machines next to the Pods": ["kubevirt"],
    "Write your own operator": ["operator-framework"],
    "Break it on purpose with Chaos Mesh": ["chaos-mesh"],
    # docs/assets/logos has no icon of AWS Fault Injection Service yet. The one of EKS says where the demo runs.
    "A zone goes down": ["eks", "chaos-mesh"],
    "Functions that scale to zero": ["knative"],
    "Security posture with Kubescape": ["kubescape"],
    "A volume that survives its node": ["longhorn"],
    "Traces with no code change": ["opentelemetry"],
    "An IAM role for one Pod": ["eks"],
    "Browser IDE for the demo": ["code-server"],
    "Clean up": ["cleanup"],
}

LIST_ITEM = re.compile(r"^([*+-]|\d+\.) +\S")
log = logging.getLogger("mkdocs.hooks.eksdemo")

_state = {}


def read(name):
    with open(os.path.join(ROOT, name), encoding="utf-8") as f:
        return f.read()


def slug(heading):
    """Anchor GitHub gives a heading."""
    text = re.sub(r"[^\w\- ]", "", heading.strip().lower())
    return text.replace(" ", "-")


def split_readme(text):
    """Returns ({section title: body}, {anchor: (page, anchor on that page)}) for the "## " sections of the README."""
    sections, anchors, title, fenced = {}, {}, None, False
    for line in text.splitlines():
        if line.startswith("```"):
            fenced = not fenced
        if not fenced and line.startswith("## "):
            title = line[3:].strip()
            sections[title] = []
            if title in SECTIONS:
                anchors[slug(title)] = (SECTIONS[title], "")
            continue
        if title is None:
            continue
        sections[title].append(line)
        if not fenced and title in SECTIONS and re.match(r"#{3,4} ", line):
            sub = slug(line.lstrip("# "))
            anchors[sub] = (SECTIONS[title], sub)
    return {t: "\n".join(body).strip("\n") for t, body in sections.items()}, anchors


def promote(body):
    """A README section becomes a page: its "###" headings become "##"."""
    out, fenced = [], False
    for line in body.splitlines():
        if line.startswith("```"):
            fenced = not fenced
        out.append(line[1:] if not fenced and re.match(r"#{3,} ", line) else line)
    return "\n".join(out)


def target(url, origin, anchors):
    """Maps a link written for the repository on GitHub to a link of the site. origin: "root" or "docs"."""
    if re.match(r"[a-z]+:", url):
        return url
    path, _, frag = url.replace("?raw=true", "").partition("#")
    if not path:  # anchor of the same document
        if origin == "root" and frag.lower() in anchors:
            page, anchor = anchors[frag.lower()]
            return page + (f"#{anchor}" if anchor else "")
        return "#" + frag.lower()
    tail = f"#{frag}" if frag else ""
    if path.startswith("/docs/"):
        return path[len("/docs/"):] + tail
    if origin == "root":
        if path.startswith("docs/"):
            return path[len("docs/"):] + tail
        return (ROOT_FILES[path] + tail) if path in ROOT_FILES else BLOB + path + tail
    if path.startswith("../"):  # a tutorial pointing at a file outside docs/
        outside = path[3:]
        if outside == "README.md":
            page, anchor = anchors.get(frag.lower(), ("index.md", ""))
            return page + (f"#{anchor}" if anchor else "")
        return BLOB + outside + tail
    return path + tail


def rewrite(text, origin, anchors):
    return re.sub(r"\]\(([^)\s]+)((?:\s+\"[^\"]*\")?)\)",
                  lambda m: f"]({target(m.group(1), origin, anchors)}{m.group(2)})", text)


def inline(text, anchors, prefix="", origin="root"):
    """Markdown of one table cell or list item as HTML, with links that work from a page at `prefix`."""
    text = rewrite(text, origin, anchors)
    text = re.sub(r"\]\((?![a-z]+:)([^)#\s]+)\.md(#[^)\s]*)?\)", lambda m: f"]({prefix}{m.group(1)}/{m.group(2) or ''})", text)
    out = markdown.markdown(text)
    return re.sub(r"^<p>|</p>$", "", out.strip())


def need(condition, message):
    if not condition:
        raise SystemExit(f"website/hooks.py: {message}")


# ---------------------------------------------------------------- generated blocks

def member_html(a, anchors, used_in, grouped):
    """One application: its command, version, marks and options. `grouped` is true inside a group card."""
    text = " ".join([a["id"], a["desc"], a["group_desc"], a["category"]] + [o["name"] for o in a["options"]]).lower()
    meta = []
    if a["chart"]:
        meta.append(f'<li>chart {html.escape(a["chart"])}</li>')
    if a["validated"]:
        meta.append(f'<li class="ek-tested" title="{html.escape(re.sub("`", "", a["validated"]["checked"]))}">'
                    f'<span aria-hidden="true">&#10003;</span> Tested on {a["validated"]["date"]}</li>')
    for demo in used_in.get(a["id"], []):
        meta.append(f'<li class="ek-used"><a href="../demos/#{slug(demo)}">Demo: {html.escape(demo)}</a></li>')
    if a["tutorial"]:
        meta.append(f'<li><a href="../{a["tutorial"][:-3]}/">Tutorial</a></li>')
    details = ""
    if a["validated"]:
        details += f'<p class="ek-checked"><strong>What was checked:</strong> {inline(a["validated"]["checked"], anchors, "../", "docs")}</p>'
    if a["options"]:
        rows = "".join(
            f'<dt><code>--{html.escape(o["name"])}</code>{" <code>" + html.escape(o["short"]) + "</code>" if o["short"] else ""}</dt>'
            f'<dd>{html.escape(o["desc"])}</dd>' for o in a["options"])
        n = len(a["options"])
        details += f'<details><summary>{n} option{"s" if n != 1 else ""}</summary><dl>{rows}</dl></details>'
    command = html.escape(a["command"])
    title = f'<h4>{html.escape(a["name"])}</h4>' if grouped else ""
    desc = f'<p class="ek-desc">{html.escape(a["desc"])}</p>'
    return (
        f'<div class="ek-member" id="{a["id"]}" data-ek-tested="{1 if a["validated"] else 0}" '
        f'data-ek-demo="{1 if a["id"] in used_in else 0}" data-ek-text="{html.escape(text)}">'
        f'{title}{desc}'
        f'<div class="ek-cmd"><code>{command}</code>'
        f'<button type="button" class="ek-copy" data-ek-copy="{command}" aria-label="Copy the command">Copy</button></div>'
        f'<ul class="ek-meta">{"".join(meta)}</ul>{details}</div>')


def catalog_html(data, anchors, used_in):
    """One card per `eksdemo install` command. A command with sub-commands, such as `ack`, is one card that lists
    its applications, so that nine controllers of the same kind do not look like nine products."""
    apps, cats = data["apps"], data["categories"]
    cards = {}  # top-level command -> its applications, in the order of the binary
    for a in apps:
        cards.setdefault(a["group"] or a["id"], []).append(a)

    chips = [f'<button type="button" class="ek-chip" data-ek-cat="all" aria-pressed="true">All <span>{len(apps)}</span></button>']
    for c in cats:
        n = sum(1 for a in apps if a["category"] == c)
        chips.append(f'<button type="button" class="ek-chip" data-ek-cat="{html.escape(c)}" aria-pressed="false">{html.escape(c)} <span>{n}</span></button>')
    tested = sum(1 for a in apps if a["validated"])
    in_demo = sum(1 for a in apps if a["id"] in used_in)
    out = [
        '<div class="ek-catalog" data-ek-catalog>',
        '<div class="ek-toolbar">',
        '<label class="ek-search"><span class="ek-sr">Search the building blocks</span>'
        f'<input type="search" data-ek-search placeholder="Search {len(apps)} applications: karpenter, ingress, prometheus ..." autocomplete="off"></label>',
        f'<div class="ek-chips" role="group" aria-label="Category">{"".join(chips)}</div>',
        '<div class="ek-toggles">'
        f'<label class="ek-toggle"><input type="checkbox" data-ek-demo> Only the {in_demo} used in a demo</label>'
        f'<label class="ek-toggle"><input type="checkbox" data-ek-tested> Only the {tested} tested on a real cluster</label>'
        '</div>',
        f'<p class="ek-count" data-ek-count aria-live="polite">{len(apps)} applications</p>',
        '</div>',
        '<div class="ek-grid">',
    ]
    for name, members in cards.items():
        first = members[0]
        grouped = bool(first["group"])
        count = f'<span class="ek-n">{len(members)} applications</span>' if grouped else ""
        lead = f'<p class="ek-desc">{html.escape(first["group_desc"])}</p>' if grouped else ""
        body = "".join(member_html(a, anchors, used_in, grouped) for a in members)
        out.append(
            f'<article class="ek-card{" ek-card--group" if grouped else ""}" data-ek-cat="{html.escape(first["category"])}">'
            f'<header><h3>{html.escape(name)}</h3>{count}<span class="ek-cat">{html.escape(first["category"])}</span></header>'
            f'{lead}{body}</article>')
    out += ['</div>', '<p class="ek-empty" data-ek-empty hidden>No application matches. Clear the search or pick another category.</p>', '</div>']
    return "\n".join(out)


def demo_rows(sections, anchors, data):
    """The rows of the demo recipes table of the README, with the commands and the applications of each one."""
    ids = {a["id"] for a in data["apps"]}
    rows, category = [], None
    for line in sections["Demo recipes"].splitlines():
        if line.startswith("### "):
            category = line[4:].strip()
            continue
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) != 4 or cells[0] == "Demo" or set(cells[0]) <= set("-: "):
            continue
        commands = [c for c in re.findall(r"`([^`]+)`", cells[2]) if c.startswith(("eksdemo ", "kubectl "))]
        pieces = []
        for c in commands:
            m = re.match(r"eksdemo install ((?:[a-z0-9][a-z0-9-]*)(?: [a-z0-9][a-z0-9-]*)?)", c)
            if m:
                # a grouped application is two words on the command line and one id: `autoscaling rightsizing`
                words = m.group(1).split()
                app = "-".join(words) if "-".join(words) in ids else words[0]
                need(app in ids, f'the demo "{cells[0]}" installs `{m.group(1)}`, which is not an application of the binary')
                pieces.append(app)
        need(category, f'the demo "{cells[0]}" is in a table with no "### <category>" heading above it')
        rows.append({"name": cells[0], "shows": inline(cells[1], anchors), "commands_md": cells[2], "commands": commands,
                     "pieces": pieces, "run": cells[3], "category": category})
    need(rows, "the demo recipes table of README.md was not found, or does not have four columns")
    return rows


def demo_logos(name):
    """The logos of a demo card, as paths inside the site."""
    need(name in DEMO_LOGOS, f'the demo "{name}" has no logo: add it to DEMO_LOGOS in website/hooks.py (an empty list means none)')
    logos = []
    for key in DEMO_LOGOS[name]:
        need(key in LOGOS, f'the demo "{name}" uses the logo "{key}", which is not in LOGOS in website/hooks.py')
        file, alt = LOGOS[key]
        need(os.path.isfile(os.path.join(ROOT, "docs/assets/logos", file)), f"docs/assets/logos/{file} does not exist")
        logos.append({"src": f"assets/logos/{file}", "alt": alt})
    return logos


def demo_groups(rows):
    """The demos by category, in the order of the README: [(category, [row, ...]), ...]."""
    groups = []
    for r in rows:
        if not groups or groups[-1][0] != r["category"]:
            need(r["category"] not in [g[0] for g in groups], f'the category "{r["category"]}" appears twice in the README')
            groups.append((r["category"], []))
        groups[-1][1].append(r)
    return groups


def demos_html(rows, anchors):
    groups = demo_groups(rows)
    # the jump bar: every category with the number of demos in it
    out = ['<nav class="ek-cats" aria-label="Demo categories"><ul>'
           + "".join(f'<li><a href="#{slug(c)}">{html.escape(c)} <span class="ek-count">{len(rs)}</span></a></li>' for c, rs in groups)
           + '</ul></nav>']
    for category, group in groups:
        out.append(f'<h2 class="ek-cat" id="{slug(category)}">{html.escape(category)} '
                   f'<span class="ek-count">{len(group)} demo{"s" if len(group) != 1 else ""}</span></h2>')
        out.append('<div class="ek-demos">')
        out.extend(demo_card(r, anchors) for r in group)
        out.append('</div>')
    return "\n".join(out)


def demo_card(r, anchors):
    copy = html.escape("\n".join(r["commands"]))
    pieces = "".join(f'<li><a href="../catalog/#{p}">{html.escape(p)}</a></li>' for p in r["pieces"])
    logos = "".join(f'<img src="../{l["src"]}" alt="{html.escape(l["alt"])}" title="{html.escape(l["alt"])}" width="46" height="46" loading="lazy">'
                    for l in demo_logos(r["name"]))
    return (f'<article class="ek-demo" id="{slug(r["name"])}">'
            + (f'<span class="ek-logos">{logos}</span>' if logos else "")
            + f'<header><h3>{html.escape(r["name"])}</h3>'
            f'<span class="ek-run"><span aria-hidden="true">&#10003;</span> Run on a real cluster: {html.escape(r["run"])}</span></header>'
            f'<p class="ek-shows">{r["shows"]}</p>'
            f'<p class="ek-cmds">{inline(r["commands_md"], anchors, "../")}</p>'
            f'<div class="ek-demo__foot">'
            f'<button type="button" class="ek-copy" data-ek-copy="{copy}" aria-label="Copy the commands of this demo">Copy the commands</button>'
            + (f'<ul class="ek-meta"><li class="ek-label">Building blocks</li>{pieces}</ul>' if pieces else "")
            + '</div></article>')


def get_html(data):
    rows = "".join(
        f'<tr data-ek-text="{html.escape((g["name"] + " " + g["desc"]).lower())}">'
        f'<td><code>eksdemo get {html.escape(g["name"])}</code></td><td>{html.escape(g["desc"])}</td></tr>' for g in data["get"])
    return "\n".join([
        '<div class="ek-table" data-ek-table>',
        '<label class="ek-search"><span class="ek-sr">Filter the get commands</span>'
        f'<input type="search" data-ek-search placeholder="Filter {len(data["get"])} commands: nodegroup, load balancer, iam ..." autocomplete="off"></label>',
        f'<table><thead><tr><th>Command</th><th>Shows</th></tr></thead><tbody>{rows}</tbody></table>',
        '<p class="ek-empty" data-ek-empty hidden>No command matches.</p>',
        '</div>',
    ])


# ---------------------------------------------------------------- pages

def pages(sections, anchors, data):
    """{page: Markdown} for every generated page."""
    out = {}
    rows = demo_rows(sections, anchors, data)
    used_in = {}
    for r in rows:
        for piece in r["pieces"]:
            used_in.setdefault(piece, []).append(r["name"])
    for title, page in SECTIONS.items():
        need(title in sections, f'README.md has no "## {title}" section')
        body = promote(sections[title])
        if page == "demos.md":
            # the table of the README becomes one card per demo; the text around it stays
            lines = body.splitlines()
            table = [k for k, l in enumerate(lines) if l.startswith("|")]
            need(table, "the demo recipes section of README.md has no table")
            first = table[0]
            while first > 0 and (not lines[first - 1].strip() or lines[first - 1].startswith("#")):
                first -= 1  # the heading of the first category belongs to the cards
            body = "\n".join(lines[:first]) + "\n\n" + demos_html(rows, anchors) + "\n\n" + "\n".join(lines[table[-1] + 1:])
        if page == "catalog.md":
            marker = "The application catalog includes:"
            need(marker in body, f'the catalog section of README.md lost the line "{marker}"')
            body = body.split(marker)[0].rstrip() + "\n\nThese are the pieces the [demos](#demo-recipes) are made of. " \
                "Search by name, pick a category, or keep only what a demo uses or what was run on a real cluster. " \
                "The data comes from the `eksdemo` binary: every application, its default chart version and its options.\n\n" \
                + catalog_html(data, anchors, used_in)
        if page == "get-commands.md":
            lines = body.splitlines()
            first = next((i for i, l in enumerate(lines) if l.startswith("* `")), None)
            need(first is not None, "the get commands section of README.md lost its list")
            body = "\n".join(lines[:first]).rstrip() + "\n\n" + get_html(data)
        no_toc = "---\nhide:\n  - toc\n---\n\n"
        front = {"catalog.md": "---\nhide:\n  - navigation\n  - toc\n---\n\n", "get-commands.md": no_toc, "demos.md": no_toc}.get(page, "")
        heading = {"catalog.md": "Building blocks", "demos.md": "Demos"}.get(page, title)
        out[page] = front + f"# {heading}\n\n" + rewrite(body, "root", anchors) + "\n"
    for name, page in ROOT_FILES.items():
        out[page] = rewrite(read(name), "root", anchors)
    return out


def mcp_home():
    """The MCP section of the home page, read from docs/mcp.md so that it says what the tutorial says."""
    parts = {m.group(1): m.group(2) for m in re.finditer(r"^## (.+?)\n(.*?)(?=^## |\Z)", read("docs/mcp.md"), re.M | re.S)}

    def tools(title):
        return re.findall(r"^\| `([a-z_]+)` \| .+ \|$", parts.get(title, ""), re.M)

    connect = parts.get("Connect an agent", "")
    command = re.search(r"^\$ (eksdemo mcp config)$", connect, re.M)
    agents = [a for a in re.findall(r"^\| ([^|`]+?) \| `", connect, re.M)]
    asks = re.findall(r'^\* "(.+)"$', parts.get("What the agent can do", ""), re.M)
    session = re.search(r"```\n(.*?)```", parts.get("A session with a real agent", ""), re.S)
    read_tools, change_tools = tools("What the agent can do"), tools("Allow changes")
    need(command and agents and asks and session and read_tools and change_tools,
         "docs/mcp.md lost something the home page shows: the config command, the table of agents, the questions "
         "to ask, the tables of tools or the session with a real agent")

    # Tool calls one per line, then the answer: one entry per numbered item, its wrapped lines joined.
    lines = []
    for line in session.group(1).rstrip().splitlines():
        tool = re.match(r"\[tool\] Running: (\S+)$", line)
        if tool:
            lines.append({"tool": tool.group(1), "text": ""})
        elif line.startswith(" ") and lines and lines[-1]["text"]:
            lines[-1]["text"] += " " + line.strip()
        elif line.strip():
            lines.append({"tool": "", "text": line})

    return {"command": command.group(1), "agents": agents, "asks": asks, "session": lines,
            "read_tools": read_tools, "change_tools": change_tools}


def home(sections, anchors, data):
    """Values of the home page template, each one read from the README, the catalog data or docs/mcp.md."""
    quick = re.search(r"```bash\n(.*?)```", sections["Quick start"], re.S)
    need(quick, "the quick start of README.md has no bash block")
    setup, _, demo = quick.group(1).strip().partition("\n\n")
    need(demo, "the quick start block of README.md needs a blank line between the install lines and the demo lines")

    why = sections["Why `eksdemo`?"]
    command = re.search(r"\*\*`(eksdemo install [^`]+)`\*\*", why)
    steps = re.findall(r"^\d+\. (.+)$", why, re.M)
    need(command and steps, "the Why section of README.md lost the example command or its numbered steps")

    table = re.search(r"```\n(» eksdemo get cluster\n.*?)```", sections["Install `eksdemo`"], re.S)
    need(table, "the install section of README.md lost the `eksdemo get cluster` example")

    # Terminal of the home page: the demo lines of the quick start, with the cluster table after the first one.
    out_lines = table.group(1).rstrip().splitlines()
    terminal = []
    for i, line in enumerate(demo.splitlines()):
        cmd, _, comment = line.partition("#")
        terminal.append({"cmd": cmd.rstrip(), "comment": ("# " + comment.strip()) if comment else "", "out": ""})
        if i == 0:
            terminal.append({"cmd": out_lines[0].lstrip("» "), "comment": "", "out": ""})
            terminal.append({"cmd": "", "comment": "", "out": "\n".join(out_lines[1:])})

    shots = [{"title": t.rstrip("."), "caption": inline(c, anchors), "alt": alt, "src": src[len("docs/"):]}
             for t, c, alt, src in re.findall(r"^\*\*(.+?)\*\* (.+?)\n\n!\[(.+?)\]\((docs/images/[^)]+)\)", sections["Screenshots"], re.M)]
    need(shots, "the screenshots section of README.md has no captioned image")

    recipes = [{"name": r["name"], "shows": r["shows"], "commands": inline(r["commands_md"], anchors), "run": r["run"],
                "anchor": slug(r["name"]), "logos": demo_logos(r["name"]), "category": r["category"]}
               for r in demo_rows(sections, anchors, data)]
    groups = [{"name": c, "anchor": slug(c), "recipes": [x for x in recipes if x["category"] == c]}
              for c, _ in demo_groups(recipes)]
    stale = sorted(set(DEMO_LOGOS) - {r["name"] for r in recipes})
    need(not stale, f"DEMO_LOGOS in website/hooks.py names demos that are not in the README: {stale}")

    return {
        "release": data["release"],
        "apps": len(data["apps"]),
        "gets": len(data["get"]),  # not "get": in a template `h.get` is the method of the dict
        "tested": sum(1 for a in data["apps"] if a["validated"]),
        "demos": len(recipes),
        "tutorials": len(re.findall(r"^\* \[", sections["Tutorials"], re.M)),
        "setup": setup.splitlines(),
        "terminal": terminal,
        "shots": shots,
        "step_command": command.group(1),
        "steps": [inline(s, anchors) for s in steps],
        "recipes": recipes,
        "recipe_groups": groups,
        "mcp": mcp_home(),
    }


# ---------------------------------------------------------------- MkDocs events

def on_config(config):
    sections, anchors = split_readme(read("README.md"))
    data = json.loads(read("docs/assets/data/catalog.json"))
    _state.update(anchors=anchors, pages=pages(sections, anchors, data))
    config.extra["home"] = home(sections, anchors, data)
    return config


def on_files(files, config):
    for page, content in _state["pages"].items():
        need(files.get_file_from_path(page) is None, f"docs/{page} exists and would hide the generated page")
        files.append(File.generated(config, page, content=content))
    return files


def repeated_heading_anchors(text):
    """GitHub names the second heading with the same text "name-1", Python-Markdown names it "name_1"."""
    slugs, fenced = [], False
    for line in text.splitlines():
        if line.startswith("```"):
            fenced = not fenced
        if not fenced and re.match(r"#{1,6} ", line):
            slugs.append(slug(line.lstrip("# ")))

    def fix(m):
        name, n = m.group(1), int(m.group(2))
        github = f"{name}-{n}"
        return f"](#{name}_{n})" if github not in slugs and slugs.count(name) > n else m.group(0)

    return re.sub(r"\]\(#([^)\s]+)-(\d+)\)", fix, text)


def github_markdown(text):
    """Three things GitHub renders and Python-Markdown does not:

    - a list on the line right after a paragraph: without a blank line the items are printed as text
    - a code block with a paragraph on the line right before or after it: the block ends up inside the paragraph
    - a closing fence indented differently from its opening fence: the block does not close, and from there on
      the page shows text as code and code as text
    """
    out, fence, prev, closed = [], None, "", False  # fence: indentation of the open code fence, None outside a block
    for line in text.splitlines():
        after_paragraph = bool(prev.strip()) and not LIST_ITEM.match(prev) and not prev.startswith((" ", "\t", "#", "|", ">"))
        mark = re.match(r"^(\s*)`{3,}", line)
        if closed and line.strip():  # text or another block right after a closing fence
            out.append("")
        closed = False
        if mark and fence is None:
            fence = mark.group(1)
            if not fence and after_paragraph:
                out.append("")
        elif mark:
            line = fence + line.lstrip()
            closed = not fence  # top-level blocks only: inside a list item the indentation keeps them apart
            fence = None
        elif fence is None and LIST_ITEM.match(line) and after_paragraph:
            out.append("")
        out.append(line)
        prev = line
    return "\n".join(out) + "\n"


def on_page_markdown(text, page, config, files):
    if page.file.src_uri not in _state["pages"]:  # the generated pages are already rewritten
        text = repeated_heading_anchors(rewrite(text, "docs", _state["anchors"]))
    return github_markdown(text)


def on_page_content(html_text, page, config, files):
    """Stops a strict build when a page still shows list markers as text, which a link check cannot see."""
    prose = re.sub(r"<pre\b.*?</pre>", "", html_text, flags=re.S)  # a code block may hold lines that look like a list
    for paragraph in re.findall(r"<p>(.*?)</p>", prose, re.S):
        plain = html.unescape(re.sub(r"<[^>]+>", "", paragraph))
        if re.search(r"(^|\n)\s*([*+-]|\d+\.) +\S", plain):
            log.warning("%s: a list is rendered as text: %r", page.file.src_uri, plain.strip()[:80])
    return html_text


class LinkInLink(HTMLParser):
    """Finds every link that is opened inside another link."""

    def __init__(self):
        super().__init__()
        self.open, self.found = [], []  # the links that are open, and (inner, outer) of each one found

    def handle_starttag(self, tag, attrs):
        if tag == "a":
            href = dict(attrs).get("href") or ""
            if self.open:
                self.found.append((href, self.open[-1]))
            self.open.append(href)

    def handle_endtag(self, tag):
        if tag == "a" and self.open:
            self.open.pop()


def on_post_page(output, page, config):
    """Stops a strict build when a page has a link inside a link. HTML has none: a browser ends the outer link
    where the inner one starts, so a card that is a link, as a demo card of the home page is, is drawn as two
    cards with its text between them. Seen on 2026-12-26, with a link in the "What it shows" column of a demo."""
    finder = LinkInLink()
    finder.feed(output)
    for inner, outer in finder.found:
        log.warning('%s: the link to "%s" is inside the link to "%s", and a browser breaks the outer one in two '
                    "there. Take the inner link out of the text that the page wraps in a link. For a demo card of the "
                    'home page: move it from the "What it shows" column of the demo table of README.md to the '
                    "column of the commands, next to the link of the tutorial",
                    page.file.src_uri, inner, outer)
    return output
