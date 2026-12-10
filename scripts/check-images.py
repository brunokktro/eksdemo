#!/usr/bin/env python3
"""Check that the container images hard-coded in the catalog manifests still exist.

    python3 scripts/check-images.py            # table, exit code 1 when an image is missing

Reads the registries anonymously (Amazon ECR Public, Docker Hub, Microsoft Container Registry) and asks for
the manifest of each image. When the tag comes from a flag, only the repository is checked, or the image is
listed as skipped when the whole reference is a template. Helm charts bring their own images and are covered by scripts/check-chart-pins.py instead.

An image that disappears breaks the app with ImagePullBackOff and no other warning. That happened to the
2048 sample image, so run this before a release and before an important demo.
"""
import json
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ACCEPT = ", ".join([
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
    "application/vnd.docker.distribution.manifest.v2+json",
    "application/vnd.oci.image.manifest.v1+json",
])
IMAGE_LINE = re.compile(r"^\s*-?\s*image:\s*(\S.*?)\s*$")
DEFAULT = re.compile(r'\{\{\s*or\s+\.\w+\s+"([^"]+)"\s*\}\}')


def get(url, headers=None):
    for attempt in range(4):
        try:
            return urllib.request.urlopen(urllib.request.Request(url, headers=headers or {}), timeout=30)
        except urllib.error.HTTPError as e:
            if e.code != 429 or attempt == 3:
                raise
            time.sleep(5 * (attempt + 1))  # registry rate limit


def token(url):
    return json.load(get(url))["token"]


def exists(image):
    """Return (True, architectures) or (False, reason)."""
    name, _, tag = image.partition(":")
    explicit_tag, tag = bool(tag), tag or "latest"
    if name.startswith("public.ecr.aws/"):
        repo, base, tok = name[len("public.ecr.aws/"):], "https://public.ecr.aws", token("https://public.ecr.aws/token/")
    elif name.startswith("mcr.microsoft.com/"):
        repo, base, tok = name[len("mcr.microsoft.com/"):], "https://mcr.microsoft.com", None
    elif "." in name.split("/")[0]:
        return False, "registry not supported by this script"
    else:
        repo = name if "/" in name else f"library/{name}"
        base = "https://registry-1.docker.io"
        tok = token(f"https://auth.docker.io/token?service=registry.docker.io&scope=repository:{repo}:pull")
    headers = {"Accept": ACCEPT}
    if tok:
        headers["Authorization"] = f"Bearer {tok}"
    try:
        if not explicit_tag:
            # A Helm values line gives the repository only and the tag elsewhere: check the repository.
            tags = json.load(get(f"{base}/v2/{repo}/tags/list?n=5", headers)).get("tags") or []
            return bool(tags), "repository exists, tag set elsewhere" if tags else "repository has no tags"
        doc = json.load(get(f"{base}/v2/{repo}/manifests/{tag}", headers))
    except urllib.error.HTTPError as e:
        try:
            get(f"{base}/v2/{repo}/tags/list?n=1", headers)
            return False, f"tag {tag!r} not found, the repository exists"
        except urllib.error.HTTPError:
            return False, f"repository not found (HTTP {e.code})"
    archs = sorted({m["platform"]["architecture"] for m in doc.get("manifests", [])
                    if m.get("platform", {}).get("os") in ("linux", "windows")
                    and m["platform"]["architecture"] != "unknown"})
    return True, ", ".join(archs) or "single architecture"


def images():
    found = {}
    for path in sorted(ROOT.glob("pkg/**/*.go")):
        if path.name.endswith("_test.go"):
            continue
        for line in path.read_text().splitlines():
            m = IMAGE_LINE.match(line)
            if not m:
                continue
            # A tag written as {{ or .Version "x" }} really comes from the app default version: check the repository only.
            ref = re.sub(r":?" + DEFAULT.pattern, "", m.group(1)).strip('"\'')
            if "${" in ref or ref.startswith("string"):
                continue  # kro schema fields, not images
            found.setdefault(ref, str(path.relative_to(ROOT)))
    return found


def main():
    missing = 0
    print(f"{'Status':8} {'Image':72} Where")
    for ref, where in sorted(images().items()):
        if "{{" in ref:
            print(f"{'skipped':8} {ref[:72]:72} {where} (tag set by a flag)")
            continue
        ok, detail = exists(ref)
        missing += 0 if ok else 1
        print(f"{'ok' if ok else 'MISSING':8} {ref[:72]:72} {where} ({detail})")
    print(f"\n{missing} missing image(s)")
    return 1 if missing else 0


if __name__ == "__main__":
    sys.exit(main())
