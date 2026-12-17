"""Offline stand-ins for ruby, asciidoctor, docker and bibliomatics.

Used only by test_parsing.py to exercise the harness orchestration without
installing or running the real tools. Outputs are synthetic and carry no
measurement meaning. Invoke as: fake_tools.py TOOL ARGS...
"""
import hashlib
import json
import os
from pathlib import Path
import sys

import corpus

STATE = Path(os.environ.get("NP0_FAKE_STATE", "."))
# Comma-separated failures to inject: "plain" (unhooked extractor), "check"
# (manuscript unavailable), "noreuse" (snapshot reuse runs parse instead).
FAIL = set(os.environ.get("NP0_FAKE_FAIL", "").split(","))


def sources(root):
    root = Path(root)
    return {str(p.relative_to(root)): p.read_text() for p in sorted(root.rglob("*"))
            if p.is_file() and p.suffix in (".adoc", ".py")}


def snapshot(root, entry):
    effective = corpus.without_definitions(corpus.flatten(sources(root), entry))
    nodes = [{"kind": "document", "id": None, "title": None, "path": entry, "line": 1, "parent": None,
              "attributes": {}}]
    for i, line in enumerate(corpus.logical_lines(effective)):
        if line.strip():
            nodes.append({"kind": "paragraph", "id": None, "title": None, "path": entry, "line": i + 1,
                          "parent": 0, "attributes": {"prose_source": line}})
    includes = sorted(k for k in sources(root) if k != entry)
    return json.dumps({"schema_version": 1, "format": "asciidoc", "entry": entry, "nodes": nodes,
                       "diagnostics": [], "parser": {"name": "asciidoctor", "version": "2.0.23"},
                       "includes": includes, "missing_optional_includes": [], "anchors": [],
                       "include_events": [{"path": p} for p in includes], "unowned_inline": {},
                       "inline": []}, indent=2) + "\n"


def html(root, entry):
    return "<html>" + corpus.without_definitions(corpus.flatten(sources(root), entry)) + "</html>\n"


def profile():
    marks = {"hook": 0.0, "loaded": 0.1, "load_file_start": 0.11, "load_file_end": 0.2,
             "find_by_start": 0.21, "find_by_end": 0.22, "convert_start": 0.25, "convert_end": 0.3,
             "generate_start": 0.31, "generate_end": 0.32, "exit": 0.33}
    return {"schema_version": 1, "ruby": "0.0", "boot_seconds": 0.05, "marks": marks, "calls": {},
            "peak_rss_kib": 1000}


def ruby(args, mapping=lambda p: p):
    if args == ["--version"]:
        print("ruby 0.0 (fake)")
        return 0
    if args[0] == "-e":
        if "RUBY_DESCRIPTION" in args[1]:
            print("ruby 0.0 (fake)\n2.0.23", end="")
        elif "Asciidoctor::VERSION" in args[1]:
            print("2.0.23", end="")
        return 0
    hooked = args[0] == "-r"
    if hooked:
        args = args[2:]
    script = Path(args[0]).name
    if script == "asciidoc_ast.rb":
        if not hooked and "plain" in FAIL:
            sys.stderr.write("simulated extractor failure\n")
            return 1
        sys.stdout.write(snapshot(mapping(args[1]), args[2]))
        if hooked:
            sys.stderr.write("BIBLIOMATICS_NP0_PROFILE " + json.dumps(profile()) + "\n")
        return 0
    if script == "reuse.rb":
        mode, n = args[1], int(args[2])
        pairs = args[4:] if mode == "fork" else args[3:]
        results = []
        for root, entry in zip(pairs[::2], pairs[1::2]):
            text = snapshot(mapping(root), entry) if mode == "fork" else html(mapping(root), entry)
            for i in range(n):
                item = {"root": root, "entry": entry, "iteration": i, "ok": True, "seconds": 0.1,
                        "bytes": len(text), "sha256": hashlib.sha256(text.encode()).hexdigest()}
                if mode == "api":
                    item.update(read=0.01, parse=0.02, convert=0.03)
                else:
                    item["profile"] = profile()
                results.append(item)
        print(json.dumps({"schema_version": 1, "mode": mode, "results": results}))
        return 0
    return 2


def asciidoctor(args):
    if args == ["--version"]:
        print("Asciidoctor 2.0.23 [https://asciidoctor.org]")
        return 0
    out = Path(args[args.index("-o") + 1])
    out.write_text(html(".", args[-1]) + ("<index/>" if "-r" in args else ""))
    if "-r" in args:
        with open(os.environ["BOOKTOOL_PRINT_INDEX_TARGETS"], "x") as f:
            f.write("{}\n")
    sys.stderr.write("Input file: book.adoc\n  Time to read and parse source: 0.01000\n"
                     "  Time to convert document: 0.02000\n  Total time (read, parse and convert): 0.03000\n")
    return 0


def docker(args):
    command = args[0]
    if command in ("version", "info"):
        print("27.0" if command == "version" else "2")
        return 0
    if command == "image":
        print("sha256:fake")
        return 0
    if command == "rm":
        return 0
    if command == "exec":
        mounts = json.loads((STATE / (args[1] + ".json")).read_text())
        return ruby(args[3:], lambda p: remap(p, mounts))
    if command == "run":
        mounts, i, name = {}, 1, None
        while args[i] != "--entrypoint":
            if args[i] == "--mount":
                fields = dict(f.split("=", 1) for f in args[i + 1].split(",") if "=" in f)
                mounts[fields["target"]] = fields["source"]
            if args[i] == "--name":
                name = args[i + 1]
            i += 1
        entrypoint, rest = args[i + 1], args[i + 3:]
        if entrypoint == "sleep":
            (STATE / (name + ".json")).write_text(json.dumps(mounts))
            print("0" * 64)
            return 0
        return ruby(rest, lambda p: remap(p, mounts))
    return 2


def remap(path, mounts):
    for target, source in mounts.items():
        if path == target or path.startswith(target + "/"):
            return source + path[len(target):]
    return path


def tool(args):
    command = args[0]
    opts = dict(zip(args[1::2], args[2::2]))
    if command == "assets":
        d = Path(opts["--dir"])
        d.mkdir()
        for name in ("asciidoc_ast.rb", "print_index.rb", "print_index.css"):
            (d / name).write_text("# fake\n")
    elif command == "parse":
        Path(opts["--output"]).write_text(snapshot(opts["--root"], opts["--entry"]))
    elif command in ("document", "lint", "references"):
        Path(opts["--report"]).write_text("{}\n")
    elif command == "dependencies":
        print('{"required": [], "missing_optional": []}')
    elif command == "check":
        if "check" in FAIL:
            Path(opts["--report"]).write_text('{"blocking": 1, "check_scope": {"manuscript_unavailable": true}}\n')
            return 1
        report = {"blocking": 0}
        if "--snapshot-policy" in opts:
            parsed = opts["--snapshot-policy"] == "parse-on-miss" or "noreuse" in FAIL
            report["snapshots"] = [{"entry": "book.adoc", "source": "parsed" if parsed else "reused", "stored": True}]
        Path(opts["--report"]).write_text(json.dumps(report) + "\n")
    else:
        return 2
    return 0


if __name__ == "__main__":
    name, rest = sys.argv[1], sys.argv[2:]
    sys.exit({"ruby": ruby, "asciidoctor": asciidoctor, "docker": docker, "tool": tool}[name](rest))
