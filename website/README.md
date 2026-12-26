# Website

Source of [brunokktro.github.io/eksdemo](https://brunokktro.github.io/eksdemo/), built with
[Material for MkDocs](https://squidfunk.github.io/mkdocs-material/) and served by GitHub Pages from the `gh-pages` branch.

The site has no content of its own. To change a page, change its source:

| Page | Source |
|---|---|
| Demos | the "Demo recipes" tables of [`README.md`](../README.md), one per `###` category: a jump bar with the categories, one card per row with its logos, and the applications of its `eksdemo install` commands become its building blocks |
| Install, quick start, screenshots, why, what changed, resources, support | the section of the same name in [`README.md`](../README.md) |
| Tutorials, validated demos, catalog status | the files in [`docs/`](../docs) |
| Changelog, contributing | [`CHANGELOG.md`](../CHANGELOG.md), [`CONTRIBUTING.md`](../CONTRIBUTING.md) |
| Building blocks, get commands, the numbers of the home page | `docs/assets/data/catalog.json`, written by [`scripts/gen-site-data.py`](../scripts/gen-site-data.py) from the `eksdemo` binary |
| Home page layout and feature texts | [`overrides/home.html`](overrides/home.html) |
| Preview of a link in a chat or a social network | The tags in [`overrides/main.html`](overrides/main.html) and the image `docs/assets/social-card.png`: a picture of the first screen of the home page, 1200 by 630. It shows the release and the number of demos, so take it again after a release |
| MCP section of the home page: the config command, the agents, the questions, the numbers of tools and the session | [`docs/mcp.md`](../docs/mcp.md), read by `mcp_home` in [`hooks.py`](hooks.py). The build stops when the tutorial loses one of them |
| Logos of the demo cards of the home page | the files in [`docs/assets/logos/`](../docs/assets/logos), chosen for each demo by `DEMO_LOGOS` in [`hooks.py`](hooks.py). A demo of the README without an entry there stops the build |

[`hooks.py`](hooks.py) turns the README sections into pages and rewrites the links written for GitHub.
It stops the build when a section or a marker it needs is gone from the README.

Two things a link check cannot see also stop a strict build, on any page:

- a list that is rendered as text
- a link inside a link. A demo card of the home page is one link, so a link in the "What it shows" column of the
  demo table of the README would open inside it, and a browser draws that card as two. Links of a demo go in the
  column of the commands, next to the link of the tutorial

## Build and preview

```bash
python3 -m venv .venv && .venv/bin/pip install -r website/requirements.txt
.venv/bin/mkdocs serve            # http://127.0.0.1:8000/eksdemo/
.venv/bin/mkdocs build --strict   # writes site/, fails on a broken link or anchor
```

## After a change to the catalog

A new application, a new flag, a chart bump or a new row in `docs/VALIDATED-DEMOS.md` changes the catalog page.
Build `eksdemo` from the commit and regenerate the data:

```bash
make build
python3 scripts/gen-site-data.py --bin ./eksdemo
```

The script fails when a new top-level application has no category. Add it to `CATEGORIES` in the script.

## Notes

- Colors never carry meaning alone. A tested application has a check mark and the words "Tested on", a selected filter has a thicker border.
- The pages work without JavaScript. The script only filters, copies and animates.
- Material for MkDocs gets fixes until May 2027. Its successor, Zensical, reads the same `mkdocs.yml`, but version 0.1.6
  does not run `hooks.py`, so the generated pages are missing there. Move when it does.
