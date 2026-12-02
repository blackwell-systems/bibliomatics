#!/usr/bin/env python3
"""Local-only structural audit of a prepared, disposable book checkout."""
import argparse
from collections import Counter
import json
import os
from pathlib import Path
import subprocess
import sys

from technical_book_toolkit.document import Document


def parser_command(root, toolkit, image, entry, attributes):
    return [
        "docker", "run", "--rm", "--pull=never", "--network=none",
        "--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev",
        "--cap-drop=ALL", "--security-opt=no-new-privileges",
        "--user", f"{os.getuid()}:{os.getgid()}", "--env", "HOME=/tmp",
        "--mount", f"type=bind,source={root},target=/book,readonly",
        "--mount", f"type=bind,source={toolkit / 'asciidoc_ast.rb'},target=/extractor.rb,readonly",
        "--entrypoint", "ruby", image, "/extractor.rb", "/book", entry,
        *[part for attr in attributes for part in ("--attribute", attr)],
    ]


def audit(root, toolkit, image, entry, attributes):
    root = root.resolve(strict=True)
    target = (root / entry).resolve(strict=True)
    if not target.is_file() or not target.is_relative_to(root):
        raise ValueError("entry must be a file within the prepared checkout")
    if "," in str(root) or "," in str(toolkit):
        raise ValueError("mount paths must not contain commas")
    relative = target.relative_to(root).as_posix()
    result = subprocess.run(parser_command(root, toolkit, image, relative, attributes),
                            check=True, capture_output=True, text=True)
    doc = Document.load(json.loads(result.stdout))
    findings = doc.findings()
    return {
        "entry": relative, "attributes": attributes, "image": image,
        "nodes_by_kind": dict(sorted(Counter(n.kind for n in doc.nodes).items())),
        "anchor_count": len(doc.anchors),
        "diagnostics_by_severity": dict(sorted(Counter(d["severity"] for d in doc.diagnostics).items())),
        "findings": findings,
        "scope": "structural extraction only; not render, scanner parity, or migration certification",
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path, help="prepared disposable checkout")
    parser.add_argument("entry", help="root-relative manuscript entry")
    parser.add_argument("--image", required=True, help="locally available trusted parser image")
    parser.add_argument("--attribute", "-a", action="append", default=[])
    args = parser.parse_args()
    try:
        report = audit(args.root, Path(__file__).resolve().parent,
                       args.image, args.entry, args.attribute)
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        print(f"audit failed: {error}", file=sys.stderr)
        if isinstance(error, subprocess.CalledProcessError) and error.stderr:
            print(error.stderr, file=sys.stderr)
        return 2
    print(json.dumps(report, indent=2))
    return 1 if report["findings"] else 0


if __name__ == "__main__":
    sys.exit(main())
