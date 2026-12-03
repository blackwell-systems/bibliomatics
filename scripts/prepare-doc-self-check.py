#!/usr/bin/env python3
"""Project the maintained CLI overview into an AsciiDoc verification fixture.

The inventory comes from the actual binary's catalog. The draft plan comes
independently from the authored Markdown command table. This is not a
general Markdown parser and it does not record editorial approvals.
"""
import argparse
import json
import pathlib
import re


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("catalog", type=pathlib.Path)
    parser.add_argument("reference", type=pathlib.Path)
    parser.add_argument("destination", type=pathlib.Path)
    args = parser.parse_args()
    catalog = json.loads(args.catalog.read_text(encoding="utf-8"))
    if catalog["schema_version"] != 1:
        raise SystemExit("Unsupported command catalog")
    commands = catalog["commands"]
    names = [d["name"] for d in commands]
    if not names or len(names) != len(set(names)) or not all(re.fullmatch(r"[a-z][a-z-]*", n) for n in names):
        raise SystemExit("Invalid command names")
    scope = {"language": "cli", "library": "bibliomatics", "version": "catalog-v1", "target": "portable"}
    symbols = [{"id": d["name"], "kind": "command", "name": d["name"],
                "signature": json.dumps(d, sort_keys=True, ensure_ascii=True, separators=(",", ":"))}
               for d in commands]
    text = args.reference.read_text(encoding="utf-8")
    sections = text.split("\n## Command overview\n")
    if len(sections) != 2:
        raise SystemExit("Expected one maintained command overview")
    table = sections[1].split("\n## ", 1)[0]
    rows = []
    seen = set()
    # The authored table has exactly three columns, with a code-formatted name.
    row_pattern = re.compile(r"^\| @([a-z][a-z-]*)@ \| ([^|]+) \| ([^|]+) \|$".replace("@", chr(96)))
    doc = ["= Bibliomatics command overview", "", "Draft coverage of the maintained CLI reference.", ""]
    for line in table.splitlines():
        if not line.startswith("|"):
            continue
        if line in ("| Command | Required inputs | Output |", "| --- | --- | --- |"):
            continue
        m = row_pattern.fullmatch(line)
        if not m:
            raise SystemExit("Unrecognized command overview row: " + line)
        name, required, output = (v.strip() for v in m.groups())
        if name in seen or not required or not output:
            raise SystemExit("Duplicate or empty command overview row: " + name)
        seen.add(name)
        anchor = "command-" + name
        rows.append({"id": name, "status": "drafted", "section": anchor})
        doc.extend(["[#" + anchor + "]", "== " + name, "",
                    "Required inputs: " + required, "", "Output: " + output, ""])
    if not rows:
        raise SystemExit("Empty command overview")
    dest = args.destination
    dest.mkdir(parents=True, exist_ok=False)
    (dest / "book.adoc").write_text("\n".join(doc) + "\n", encoding="utf-8")
    write_json(dest / "inventory.json", {"schema_version": 1, "scope": scope, "provider": "native-cli-catalog", "symbols": symbols})
    write_json(dest / "plan.json", {"schema_version": 1, "scope": scope, "rows": rows})


if __name__ == "__main__":
    main()
