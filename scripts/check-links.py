#!/usr/bin/env python3
"""Check the links in README.md and docs/*.md.

    python3 scripts/check-links.py            # exit code 1 when a link is broken

External links are requested (HEAD, then GET when the server refuses HEAD). Relative links must point to a
file that exists in the repository, and "#anchor" links to a heading of the same file.
Links to localhost and example hostnames are ignored.
"""
import concurrent.futures
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LINK = re.compile(r"\[[^\]]*\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)|<(https?://[^>\s]+)>")
IGNORE = re.compile(r"^https?://(localhost|127\.0\.0\.1|[^/]*example\.com|[^/]*\.elb\.amazonaws\.com)")
UA = {"User-Agent": "Mozilla/5.0 (eksdemo link check)"}


def anchors(text):
    """Heading anchors the way GitHub builds them: lowercase, and -1, -2 ... for a repeated heading."""
    out, seen = set(), {}
    for line in re.sub(r"```.*?```", "", text, flags=re.S).splitlines():
        m = re.match(r"^#{1,6}\s+(.*)$", line)
        if m:
            slug = re.sub(r"[^\w\- ]", "", m.group(1).strip().lower().replace("`", "")).replace(" ", "-")
            n = seen.get(slug, 0)
            seen[slug] = n + 1
            out.add(slug if n == 0 else f"{slug}-{n}")
    return out


def fetch(url):
    for method in ("HEAD", "GET"):
        try:
            req = urllib.request.Request(url, headers=UA, method=method)
            with urllib.request.urlopen(req, timeout=25) as r:
                return r.status
        except urllib.error.HTTPError as e:
            if method == "GET" or e.code not in (403, 404, 405, 501):
                return e.code
        except Exception as e:  # DNS failure, timeout, TLS error
            if method == "GET":
                return type(e).__name__
    return "unreachable"


def main():
    files = [ROOT / "README.md"] + sorted((ROOT / "docs").glob("*.md"))
    external, problems, unchecked = {}, [], []
    for f in files:
        text = f.read_text()
        fenced = re.sub(r"```.*?```", "", text, flags=re.S)  # links inside code blocks are examples
        for m in LINK.finditer(fenced):
            url = m.group(1) or m.group(2)
            if url.startswith(("http://", "https://")):
                if not IGNORE.match(url):
                    external.setdefault(url.split("#")[0], []).append(f.relative_to(ROOT))
            elif url.startswith("#"):
                if url[1:].lower() not in anchors(text):
                    problems.append((f.relative_to(ROOT), url, "no such heading"))
            elif not url.startswith("mailto:"):
                target = (ROOT / url.lstrip("/")) if url.startswith("/") else (f.parent / url)
                if not Path(re.split(r"[#?]", str(target))[0]).exists():
                    problems.append((f.relative_to(ROOT), url, "file not found"))
    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        for url, status in zip(external, pool.map(fetch, external)):
            if status in (429, 503):
                unchecked.append((external[url][0], url, status))
            elif status != 200:
                problems.append((external[url][0], url, status))
    print(f"{len(files)} files, {len(external)} external links")
    for where, url, why in sorted(problems, key=lambda p: (str(p[0]), p[1])):
        print(f"BROKEN {where}: {url} ({why})")
    for where, url, why in sorted(unchecked, key=lambda p: (str(p[0]), p[1])):
        print(f"NOT CHECKED {where}: {url} (the server answered {why}, try again later)")
    print(f"{len(problems)} broken link(s), {len(unchecked)} not checked")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
