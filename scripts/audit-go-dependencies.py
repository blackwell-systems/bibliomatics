#!/usr/bin/env python3
"""Report actual direct and transitive Go package dependencies; no third-party Python dependencies."""
import json
import os
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
PREFIX = "github.com/blackwell-systems/bibliomatics"
MODULES = (".", "mcp", "storage/sqlite", "storage/postgres", "storage/aws")


def inventory(module):
    env = dict(os.environ, GOWORK="off")
    raw = subprocess.check_output(
        ["go", "list", "-mod=readonly", "-json", "./..."],
        cwd=ROOT / module, env=env, text=True,
    )
    decoder = json.JSONDecoder()
    packages = []
    pos = 0
    while raw[pos:].strip():
        while raw[pos].isspace():
            pos += 1
        pkg, pos = decoder.raw_decode(raw, pos)
        packages.append(pkg)
    return [
        {
            "package": p["ImportPath"],
            "direct_internal": sorted(i for i in p.get("Imports", []) if i.startswith(PREFIX + "/")),
            "transitive_internal": sorted(i for i in p.get("Deps", []) if i.startswith(PREFIX + "/")),
            "direct_external": sorted(i for i in p.get("Imports", []) if not i.startswith(PREFIX + "/") and "." in i.split("/")[0]),
        }
        for p in sorted(packages, key=lambda p: p["ImportPath"])
    ]


def main():
    modules = sys.argv[1:] or ["."]
    if any(m not in MODULES for m in modules):
        raise SystemExit("Choose modules: " + ", ".join(MODULES))
    result = {m: inventory(m) for m in modules}
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
