#!/usr/bin/env python3
"""Validate the shared document representation and referenced anchors."""
import argparse
import json
import sys
from pathlib import Path

from .document import read_document


def validate(document, rows=(), anchor_key="section"):
    findings = document.findings()
    for row in rows:
        anchor = row.get(anchor_key)
        if anchor is not None and anchor not in document.anchors:
            findings.append(f"{row.get('id', '?')}: unknown AST anchor {anchor}")
    return findings


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("document", type=Path)
    p.add_argument("--registry", action="append", type=Path, default=[])
    p.add_argument("--report", type=Path)
    args = p.parse_args()
    try:
        doc = read_document(args.document)
        rows = []
        for path in args.registry:
            registry = json.loads(path.read_text(encoding="utf-8"))
            if not isinstance(registry, list):
                raise ValueError(f"registry must contain a row array: {path}")
            rows.extend(registry)
        findings = validate(doc, rows)
        report = {"format": doc.format, "entry": doc.entry, "nodes": len(doc.nodes),
                  "anchors": sorted(doc.anchors), "findings": findings}
        if args.report:
            args.report.parent.mkdir(parents=True, exist_ok=True)
            args.report.write_text(json.dumps(report, indent=2) + "\n")
        for item in findings:
            print(item, file=sys.stderr)
        print(f"doccheck: {len(doc.nodes)} nodes, {len(doc.anchors)} anchors, {len(findings)} findings")
        return int(bool(findings))
    except (OSError, ValueError, TypeError, KeyError) as exc:
        print(f"doccheck: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
