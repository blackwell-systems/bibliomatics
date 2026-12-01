#!/usr/bin/env python3
"""Consolidate explicit pipeline reports; never infer a release approval."""
import argparse
from collections import Counter
from html import escape
import json
from pathlib import Path
import sys

REPORTS = {
    "diagnostics": "diagnostics.json", "document": "document-check.json",
    "coverage": "coverage.json", "indexes": "indexes.json",
    "visual_light": "visual-light.json", "visual_dark": "visual-dark.json",
}


def load_reports(directory):
    reports = {}
    for key, name in REPORTS.items():
        p = directory / name
        if p.is_file():
            reports[key] = json.loads(p.read_text(encoding="utf-8"))
    return reports


def summarize(reports):
    stages = []
    def add(key, state, detail):
        stages.append({"stage": key, "status": state, "detail": detail})
    d = reports.get("diagnostics")
    if d is None:
        add("Manuscript and examples", "not-run", "No diagnostic report")
    else:
        blocking = d["blocking"]
        counts = Counter(row["disposition"] for row in d["diagnostics"])
        add("Manuscript and examples", "fail" if blocking else "pass",
            f"{blocking} blocking; {counts['warning']} warnings; {counts['baseline']} baseline")
    d = reports.get("document")
    if d is None:
        add("Document structure", "not-run", "No AST report")
    else:
        add("Document structure", "fail" if d["findings"] else "pass",
            f"{d['nodes']} nodes; {len(d['anchors'])} anchors; {len(d['findings'])} findings")
    d = reports.get("coverage")
    if d is None:
        add("API coverage", "not-run", "No inventory reconciliation")
    else:
        complete = d["states"].get("complete", 0)
        excluded = d["states"].get("excluded", 0)
        total = d["total"]
        if total <= 0 or complete + excluded > total:
            raise ValueError("invalid API coverage counts")
        incomplete = total - complete - excluded
        add("API coverage", "incomplete" if incomplete else "reported-complete",
            f"{complete}/{total} complete; {excluded} excluded; {d['unplanned']} unplanned")
    d = reports.get("indexes")
    if d is None:
        add("Indexes", "not-run", "No index report")
    else:
        add("Indexes", "fail" if d["errors"] else "pass",
            ", ".join(f"{len(d[k])} {k}" for k in ("glossary", "subjects", "packages", "apis")))
    for key, label in (("visual_light", "Light visual baseline"), ("visual_dark", "Dark visual baseline")):
        d = reports.get(key)
        if d is None:
            add(label, "not-run", "No approved-baseline comparison; smoke tests do not count")
        else:
            add(label, "pass" if d["passed"] is True else "fail",
                f"{d['candidate_pages']} candidate pages; {d['reference_pages']} reference pages")
    return {"schema_version": 1, "release_approved": False,
            "stages": stages, "notice": "Report describes supplied artifacts only; does not certify freshness, full release readiness or human review."}


def render_html(report):
    rows = "\n".join("<tr>" + "".join(f"<td>{escape(str(row[k]))}</td>" for k in ("stage", "status", "detail")) + "</tr>"
                     for row in report["stages"])
    return ("<!doctype html><html lang='en'><meta charset='utf-8'>"
            "<title>Technical book quality report</title>"
            "<style>body{font:16px system-ui;max-width:960px;margin:40px auto;padding:0 16px;color:#24313b}"
            "table{border-collapse:collapse;width:100%}th,td{padding:12px;text-align:left;border-bottom:1px solid #bbb}"
            "th{background:#edf1f3}</style><h1>Technical book quality report</h1>"
            f"<p>{escape(report['notice'])}</p><table><thead><tr><th>Stage</th><th>Status</th><th>Detail</th></tr></thead>"
            f"<tbody>{rows}</tbody></table></html>\n")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--build-dir", type=Path, default=Path("build"))
    p.add_argument("--json", type=Path, required=True)
    p.add_argument("--html", type=Path, required=True)
    args = p.parse_args()
    try:
        report = summarize(load_reports(args.build_dir))
        for path, content in ((args.json, json.dumps(report, indent=2) + "\n"),
                              (args.html, render_html(report))):
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")
        return 0
    except (OSError, ValueError, TypeError, KeyError) as exc:
        print(f"quality: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
