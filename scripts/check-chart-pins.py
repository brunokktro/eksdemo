#!/usr/bin/env python3
"""Report which Helm chart versions pinned in the application catalog are behind upstream.

Reads every `LatestChart:` pin under pkg/application, resolves the chart repository
(HTTP index.yaml only; OCI registries are listed as "oci, skipped") and prints the newest
published version. Read-only, standard library only.

    python3 scripts/check-chart-pins.py            # table
    python3 scripts/check-chart-pins.py --behind   # only charts that are behind
    python3 scripts/check-chart-pins.py --json     # machine readable
"""
import glob
import json
import os
import re
import sys
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor

ROOT = __file__.rsplit("/scripts/", 1)[0]


def pins():
    out = []
    for path in sorted(glob.glob(f"{ROOT}/pkg/application/**/*.go", recursive=True)):
        if path.endswith("_test.go"):
            continue  # a test may build its own pin, which is not a chart of the catalog
        src = open(path).read()
        for m in re.finditer(r'LatestChart:\s*"([^"]*)"', src):
            # The pin sits in DefaultVersion, BEFORE the Installer block that names the
            # chart and repository, so look forward first and only then backward.
            ahead = src[m.end(): m.end() + 5000]
            behind = src[max(0, m.start() - 1500): m.start()]
            find = lambda key: (re.findall(rf'{key}:\s*"([^"]*)"', ahead) or re.findall(rf'{key}:\s*"([^"]*)"', behind) or [""])[0 if re.findall(rf'{key}:\s*"([^"]*)"', ahead) else -1]
            repo, chart = find("RepositoryURL"), find("ChartName")
            if not repo or not chart:  # installer declared in a sibling file of the same package
                sib = "\n".join(open(f).read() for f in sorted(glob.glob(os.path.dirname(path) + "/*.go")) if f != path)
                repo = repo or (re.findall(r'RepositoryURL:\s*"([^"]*)"', sib) or [""])[0]
                chart = chart or (re.findall(r'ChartName:\s*"([^"]*)"', sib) or [""])[0]
            app = path.split("pkg/application/")[1].rsplit("/", 1)[0]
            out.append({"app": app, "chart": chart, "repo": repo, "pinned": m.group(1), "file": path.replace(ROOT + "/", "")})
    return out


_index_cache = {}


def newest(repo, chart):
    if repo.startswith("oci://"):
        return None, "oci, skipped"
    if not repo or not chart:
        return None, "repo/chart not in pin window"
    url = repo.rstrip("/") + "/index.yaml"
    try:
        if url not in _index_cache:
            req = urllib.request.Request(url, headers={"User-Agent": "eksdemo-pin-check/1.0"})
            with urllib.request.urlopen(req, timeout=25) as r:
                _index_cache[url] = r.read().decode("utf-8", "replace")
        text = _index_cache[url]
    except urllib.error.HTTPError as e:  # the repository answered: 404 or 403 usually means it moved
        return None, f"fetch failed: HTTP {e.code}"
    except Exception as e:  # no answer at all: report, never crash the run
        return None, f"fetch failed: {type(e).__name__}"
    m = re.search(rf"^  {re.escape(chart)}:\s*\n(.*?)(?=^  [A-Za-z0-9_.\-]+:\s*$|\Z)", text, re.S | re.M)
    if not m:
        return None, "chart not in index"
    stable = [v for v in re.findall(r"^    version:\s*['\"]?([^\s'\"]+)", m.group(1), re.M) if "-" not in v]
    if not stable:
        return None, "no stable version found"
    return max(stable, key=vkey), ""


def vkey(v):
    return [int(x) if x.isdigit() else x for x in re.split(r"[.\-+]", v.lstrip("v"))]


def main():
    rows = pins()
    with ThreadPoolExecutor(8) as ex:
        res = list(ex.map(lambda r: newest(r["repo"], r["chart"]), rows))
    for r, (latest, note) in zip(rows, res):
        r["upstream"], r["note"] = latest, note
        try:
            r["behind"] = bool(latest) and vkey(latest) > vkey(r["pinned"]) and "-" not in latest
        except TypeError:
            r["behind"] = False
    if "--json" in sys.argv:
        print(json.dumps(rows, indent=1))
        return
    shown = [r for r in rows if r["behind"]] if "--behind" in sys.argv else rows
    for r in shown:
        flag = "BEHIND" if r["behind"] else ("      " if r["upstream"] else "  ?   ")
        print(f"{flag} {r['app']:42} {r['chart']:34} pinned={r['pinned']:12} upstream={r['upstream'] or '-':12} {r['note']}")
    behind = sum(r["behind"] for r in rows)
    print(f"\n{len(rows)} pins, {behind} behind, {sum(1 for r in rows if not r['upstream'])} not resolvable")


if __name__ == "__main__":
    main()
