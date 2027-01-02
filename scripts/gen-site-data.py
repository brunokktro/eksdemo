#!/usr/bin/env python3
"""Writes docs/assets/data/catalog.json, the data behind the catalog and reference pages of the website.

Everything comes from the eksdemo binary and from files of this repository, nothing is typed by hand:

  - applications, groups, descriptions, flags and default versions: `eksdemo install ... --help`
  - latest release: the newest git tag
  - get commands: `eksdemo get --help`
  - "validated" marks: the tables of docs/VALIDATED-DEMOS.md
  - tutorial of an application: TUTORIALS below, each file checked to exist

    python3 scripts/gen-site-data.py --bin ./eksdemo

Standard library only. Fails when an application has no category or a validated row names an unknown application,
so that a new application cannot be left out by accident.
"""
import argparse
import json
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = f"{ROOT}/docs/assets/data/catalog.json"

# Top-level `eksdemo install` command -> category shown as a filter on the catalog page.
CATEGORIES = {
    "Autoscaling": ["autoscaling", "karpenter", "goldilocks", "knative-serving"],
    "Networking": ["aws-lb-controller", "ingress", "external-dns", "vpc-lattice-controller", "cilium", "cloud-map-mcs-controller"],
    "Service mesh": ["istio", "linkerd", "consul"],
    "Observability": ["adot-operator", "aws-fluent-bit", "container-insights", "kube-prometheus", "kube-state-metrics",
                      "prometheus-node-exporter", "metrics-server", "kubecost", "opencost"],
    "Security": ["cert-manager", "aws-privateca-issuer", "chaos-mesh", "falco", "falco-event-generator", "kubescape", "policy", "secrets", "vault", "keycloak-amg"],
    "GitOps": ["argo", "flux", "kargo", "gitea"],
    "Platform": ["ack", "crossplane", "kro", "headlamp", "harbor", "rancher", "kubevirt", "kubevirt-cdi"],
    "Storage": ["storage", "velero", "longhorn"],
    "AI and data": ["neuron", "spark-operator", "k8sgpt-operator", "agent-sandbox", "kagent", "kubeflow-trainer"],
    "Examples": ["example"],
}
CATEGORY_OF = {cmd: cat for cat, cmds in CATEGORIES.items() for cmd in cmds}

# Application id (hyphen form) -> tutorial in docs/.
TUTORIALS = {
    "aws-lb-controller": "install-awslb.md",
    "cert-manager": "install-cert-manager.md",
    "storage-ebs-csi": "install-ebs-csi-driver.md",
    "external-dns": "install-edns.md",
    "example-game-2048": "install-game-2048.md",
    "consul": "install-hashicorp-consul.md",
    "ingress-nginx": "install-ingress-nginx.md",
    "karpenter": "install-karpenter.md",
    "kube-prometheus-stack-amp": "install-kube-prometheus.md",
    "kubecost-eks-amp": "install-kubecost.md",
    "vpc-lattice-controller": "install-vpc-lattice-controller.md",
    "example-kro-webapp": "platform-demo-kro-ack.md",
    "example-crossplane-webapp": "platform-demo-crossplane.md",
    "crossplane-core": "platform-demo-crossplane.md",
    "example-opentofu": "opentofu.md",
    "flux-tofu-controller": "opentofu.md",
    "policy-kyverno": "policy-guardrails.md",
    "velero": "backup-restore.md",
    "autoscaling-keda": "autoscaling-keda.md",
    "example-keda-sqs": "autoscaling-keda.md",
    "argo-rollouts": "argo-rollouts.md",
    "example-rollout": "argo-rollouts.md",
    "istio-ambient": "istio-ambient.md",
    "example-ambient": "istio-ambient.md",
    "policy-opa-gatekeeper": "opa-gatekeeper.md",
    "falco": "falco.md",
    "falco-event-generator": "falco.md",
    "kubeflow-trainer": "kubeflow-trainer.md",
    "example-trainjob": "kubeflow-trainer.md",
    "kargo": "kargo.md",
    "example-kargo": "kargo.md",
    "kubevirt": "kubevirt.md",
    "example-kubevirt": "kubevirt.md",
    "kubevirt-cdi": "kubevirt.md",
    "example-kubevirt-windows": "kubevirt.md",
    "cilium": "cilium.md",
    "example-cilium": "cilium.md",
    "example-operators": "operators.md",
    "chaos-mesh": "chaos-mesh.md",
    "example-chaos": "chaos-mesh.md",
    "example-zone-outage": "zone-outage.md",
    "cloud-map-mcs-controller": "multi-cluster-service.md",
    "example-multi-cluster-service": "multi-cluster-service.md",
    "knative-serving": "knative.md",
    "example-knative": "knative.md",
    "kubescape": "kubescape.md",
    "longhorn": "longhorn.md",
    "example-longhorn": "longhorn.md",
    "example-otel": "opentelemetry.md",
    "example-pod-identity": "pod-identity.md",
    "opencost": "opencost.md",
    "kagent": "kagent.md",
    "example-llm": "llm-inference.md",
    "kro": "platform-demo-kro-ack.md",
    "example-kro-event-queue": "platform-demo-kro-ack.md",
    "ack-sqs-controller": "platform-demo-kro-ack.md",
    "ack-eventbridge-controller": "platform-demo-kro-ack.md",
    "gitea": "gitea.md",
    "argo-events": "argo-events.md",
    "example-argo-events": "argo-events.md",
    "aws-privateca-issuer": "aws-private-ca.md",
    "example-windows-iis": "windows-containers.md",
    "example-nitro-sandbox": "nitro-sandbox.md",
    "agent-sandbox": "nitro-sandbox.md",
    "autoscaling-rightsizing": "auto-mode.md",
    "rancher": "install-rancher.md",
    "example-retail-store": "example-apps.md",
    "example-dotnet": "example-apps.md",
    "example-nopcommerce": "example-apps.md",
}

# Flags every application has: left out of the per-application option list.
COMMON_FLAGS = {"cluster", "dry-run", "help", "namespace", "service-account", "set", "use-previous", "chart-version",
                "version"}


def help_text(binary, *args):
    r = subprocess.run([binary, *args, "--help"], capture_output=True, text=True)
    if r.returncode != 0:
        sys.exit(f"{binary} {' '.join(args)} --help failed: {r.stderr.strip()[:300]}")
    return r.stdout


def section(text, title):
    m = re.search(rf"^{re.escape(title)}:\n(.*?)(?=^\S|\Z)", text, re.S | re.M)
    return m.group(1) if m else ""


def subcommands(text):
    out = []
    for line in section(text, "Available Commands").splitlines():
        m = re.match(r"^  (\S+)\s+(.+)$", line)  # the longest name is followed by one space only
        if m:
            out.append((m.group(1), m.group(2).strip()))
    return out


def flags(text):
    out = []
    for line in section(text, "Flags").splitlines():
        m = re.match(r"^\s+(?:(-\w), )?--([\w-]+)(?: (\w+))?\s{2,}(.*)$", line)
        if m:
            short, name, typ, desc = m.groups()
            default = re.search(r'\(default "?([^")]*)"?\)\s*$', desc)
            out.append({"name": name, "short": short or "", "type": typ or "bool", "desc": desc.strip(),
                        "default": default.group(1) if default else ""})
    return out


def walk(binary, path, desc, group_desc=""):
    """Yields one record per installable application under `eksdemo install <path>`."""
    text = help_text(binary, "install", *path)
    subs = subcommands(text)
    if subs:
        for name, sub_desc in subs:
            yield from walk(binary, path + [name], sub_desc, desc if len(path) == 1 else group_desc)
        return
    fl = flags(text)
    by_name = {f["name"]: f for f in fl}
    yield {
        "id": "-".join(path),
        "command": "eksdemo install " + "-".join(path) + " -c <cluster>",
        "group": path[0] if len(path) > 1 else "",
        "group_desc": group_desc,
        "name": path[-1],
        "desc": desc,
        "category": CATEGORY_OF.get(path[0]) or sys.exit(f"no category for `{path[0]}`: add it to CATEGORIES"),
        "chart": by_name.get("chart-version", {}).get("default", ""),
        "version": by_name.get("version", {}).get("default", ""),
        "options": [f for f in fl if f["name"] not in COMMON_FLAGS],
        "tutorial": "",
        "validated": None,
    }


def validated_rows():
    """(application id, date, what was checked) for every `install ...` named in docs/VALIDATED-DEMOS.md."""
    text = open(f"{ROOT}/docs/VALIDATED-DEMOS.md", encoding="utf-8").read()
    out = []
    for head, body in re.findall(r"^## (.+?)\n(.*?)(?=^## |\Z)", text, re.S | re.M):
        if not head.lower().startswith(("validated", "chart versions validated")):
            continue
        # the first table has no date in its heading: it belongs to the run of the environment section
        days = re.findall(r"\d{4}-\d{2}-\d{2}", head) or re.findall(r"Environment of the run of (\d{4}-\d{2}-\d{2})", text)
        day = days[0]
        for line in body.splitlines():
            cells = [c.strip() for c in line.strip().strip("|").split("|")]
            # a table of two columns (what, result) counts too: the sections since v0.29.0 have them
            if len(cells) < 2 or set(cells[0]) <= set("-: ") or cells[0] == "Demo":
                continue
            checked = cells[-1] or "Installed, every workload rolled out, image tag checked, uninstalled"
            for cmd in re.findall(r"`install ([^`]+)`", cells[0]):
                words = []
                for w in cmd.split():
                    if w.startswith("-"):
                        break
                    words.append(w)
                out.append(("-".join(words), day, checked))
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", required=True, help="eksdemo binary built from this commit")
    args = ap.parse_args()

    top = subcommands(help_text(args.bin, "install"))
    apps = []
    for name, desc in top:
        apps.extend(walk(args.bin, [name], desc))
    ids = {a["id"]: a for a in apps}

    unused = sorted(set(CATEGORY_OF) - {n for n, _ in top})
    if unused:
        sys.exit(f"CATEGORIES names commands that do not exist: {unused}")

    for app_id, doc in TUTORIALS.items():
        if app_id not in ids:
            sys.exit(f"TUTORIALS names an unknown application: {app_id}")
        if not os.path.exists(f"{ROOT}/docs/{doc}"):
            sys.exit(f"TUTORIALS points to a missing file: docs/{doc}")
        ids[app_id]["tutorial"] = doc

    for named, day, checked in validated_rows():
        # the document may use the short alias of a grouped application, for example `install cluster-autoscaler`
        match = [ids[named]] if named in ids else [a for a in apps if a["name"] == named]
        if len(match) != 1:
            sys.exit(f"docs/VALIDATED-DEMOS.md: `install {named}` matches {len(match)} applications")
        # the newest run wins. The sections are not in the order of their dates: the newest ones are near the top
        if not match[0]["validated"] or day >= match[0]["validated"]["date"]:
            match[0]["validated"] = {"date": day, "checked": checked}

    release = subprocess.run(["git", "-C", ROOT, "describe", "--tags", "--abbrev=0"], capture_output=True, text=True)
    if release.returncode != 0:
        sys.exit(f"no release tag found: {release.stderr.strip()}")
    data = {
        "release": release.stdout.strip(),
        "categories": [c for c in CATEGORIES if any(a["category"] == c for a in apps)],
        "apps": apps,
        "get": [{"name": n, "desc": d} for n, d in subcommands(help_text(args.bin, "get"))],
    }
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    with open(OUT, "w", encoding="utf-8") as f:
        json.dump(data, f, indent=1, ensure_ascii=False)
        f.write("\n")
    n_val = sum(1 for a in apps if a["validated"])
    print(f"{OUT}: {len(apps)} applications, {n_val} validated, {len(data['get'])} get commands, release {data['release']}")


main()
