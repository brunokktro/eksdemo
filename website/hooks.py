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

import markdown
from mkdocs.structure.files import File

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REPO = "https://github.com/brunokktro/eksdemo"
BLOB = f"{REPO}/blob/main/"

# README "## " section -> page of the site. Sections not listed (table of contents, security, license) are left out.
SECTIONS = {
    "Quick start": "quick-start.md",
    "What changed in this fork": "fork.md",
    "Demo recipes": "recipes.md",
    "Why `eksdemo`?": "why.md",
    "Screenshots": "screenshots.md",
    "Install `eksdemo`": "install.md",
    "Application Catalog": "catalog.md",
    "Kubectl-like get commands": "get-commands.md",
    "Tutorials": "tutorials.md",
    "Workshops and learning resources": "resources.md",
    "Support & Feedback": "support.md",
}
ROOT_FILES = {"CHANGELOG.md": "changelog.md", "CONTRIBUTING.md": "contributing.md"}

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

def catalog_html(data, anchors):
    apps, cats = data["apps"], data["categories"]
    chips = [f'<button type="button" class="ek-chip" data-ek-cat="all" aria-pressed="true">All <span>{len(apps)}</span></button>']
    for c in cats:
        n = sum(1 for a in apps if a["category"] == c)
        chips.append(f'<button type="button" class="ek-chip" data-ek-cat="{html.escape(c)}" aria-pressed="false">{html.escape(c)} <span>{n}</span></button>')
    tested = sum(1 for a in apps if a["validated"])
    out = [
        '<div class="ek-catalog" data-ek-catalog>',
        '<div class="ek-toolbar">',
        '<label class="ek-search"><span class="ek-sr">Search the catalog</span>'
        f'<input type="search" data-ek-search placeholder="Search {len(apps)} applications: karpenter, ingress, prometheus ..." autocomplete="off"></label>',
        f'<div class="ek-chips" role="group" aria-label="Category">{"".join(chips)}</div>',
        f'<label class="ek-toggle"><input type="checkbox" data-ek-tested> Only the {tested} tested on a real cluster</label>',
        f'<p class="ek-count" data-ek-count aria-live="polite">{len(apps)} applications</p>',
        '</div>',
        '<div class="ek-grid">',
    ]
    for a in apps:
        text = " ".join([a["id"], a["desc"], a["group_desc"], a["category"]] + [o["name"] for o in a["options"]]).lower()
        meta = []
        if a["chart"]:
            meta.append(f'<li>chart {html.escape(a["chart"])}</li>')
        if a["validated"]:
            meta.append(f'<li class="ek-tested" title="{html.escape(re.sub("`", "", a["validated"]["checked"]))}">'
                        f'<span aria-hidden="true">&#10003;</span> Tested on {a["validated"]["date"]}</li>')
        if a["tutorial"]:
            meta.append(f'<li><a href="../{a["tutorial"][:-3]}/">Tutorial</a></li>')
        options = ""
        if a["options"]:
            rows = "".join(
                f'<dt><code>--{html.escape(o["name"])}</code>{" <code>" + html.escape(o["short"]) + "</code>" if o["short"] else ""}</dt>'
                f'<dd>{html.escape(o["desc"])}</dd>' for o in a["options"])
            n = len(a["options"])
            options = f'<details><summary>{n} option{"s" if n != 1 else ""}</summary><dl>{rows}</dl></details>'
        checked = ""
        if a["validated"]:
            checked = f'<p class="ek-checked"><strong>What was checked:</strong> {inline(a["validated"]["checked"], anchors, "../", "docs")}</p>'
        command = html.escape(a["command"])
        out.append(
            f'<article class="ek-card" id="{a["id"]}" data-ek-cat="{html.escape(a["category"])}" '
            f'data-ek-tested="{1 if a["validated"] else 0}" data-ek-text="{html.escape(text)}">'
            f'<header><h3>{html.escape(a["id"])}</h3><span class="ek-cat">{html.escape(a["category"])}</span></header>'
            f'<p class="ek-desc">{html.escape(a["desc"])}</p>'
            f'<div class="ek-cmd"><code>{command}</code>'
            f'<button type="button" class="ek-copy" data-ek-copy="{command}" aria-label="Copy the command">Copy</button></div>'
            f'<ul class="ek-meta">{"".join(meta)}</ul>{checked}{options}</article>')
    out += ['</div>', '<p class="ek-empty" data-ek-empty hidden>No application matches. Clear the search or pick another category.</p>', '</div>']
    return "\n".join(out)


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
    for title, page in SECTIONS.items():
        need(title in sections, f'README.md has no "## {title}" section')
        body = promote(sections[title])
        if page == "catalog.md":
            marker = "The application catalog includes:"
            need(marker in body, f'the catalog section of README.md lost the line "{marker}"')
            body = body.split(marker)[0].rstrip() + "\n\nSearch by name, pick a category, or keep only what was run on a real cluster. " \
                "The data comes from the `eksdemo` binary: every application, its default chart version and its options.\n\n" \
                + catalog_html(data, anchors)
        if page == "get-commands.md":
            lines = body.splitlines()
            first = next((i for i, l in enumerate(lines) if l.startswith("* `")), None)
            need(first is not None, "the get commands section of README.md lost its list")
            body = "\n".join(lines[:first]).rstrip() + "\n\n" + get_html(data)
        front = {"catalog.md": "---\nhide:\n  - navigation\n  - toc\n---\n\n", "get-commands.md": "---\nhide:\n  - toc\n---\n\n"}.get(page, "")
        out[page] = front + f"# {title}\n\n" + rewrite(body, "root", anchors) + "\n"
    for name, page in ROOT_FILES.items():
        out[page] = rewrite(read(name), "root", anchors)
    return out


def home(sections, anchors, data):
    """Values of the home page template, each one read from the README or from the catalog data."""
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

    recipes = []
    for line in sections["Demo recipes"].splitlines():
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) == 3 and cells[0] != "Demo" and not set(cells[0]) <= set("-: "):
            recipes.append({"name": cells[0], "commands": inline(cells[1], anchors), "run": cells[2]})
    need(recipes, "the demo recipes table of README.md was not found")

    return {
        "release": data["release"],
        "apps": len(data["apps"]),
        "gets": len(data["get"]),  # not "get": in a template `h.get` is the method of the dict
        "tested": sum(1 for a in data["apps"] if a["validated"]),
        "tutorials": len(re.findall(r"^\* \[", sections["Tutorials"], re.M)),
        "setup": setup.splitlines(),
        "terminal": terminal,
        "shots": shots,
        "step_command": command.group(1),
        "steps": [inline(s, anchors) for s in steps],
        "recipes": recipes,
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
