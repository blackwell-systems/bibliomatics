#!/usr/bin/env python3
"""Deterministic checks for a documented subset of AsciiDoc and book registries."""
import argparse
import json
import re
import subprocess
import sys
from pathlib import Path
from .policy import Policy, Diagnostic, evaluate, read_baseline, write_baseline
from .adapters import LanguageRegistry

ID = re.compile(r"^\[#([\w.-]+)\]$|^\[\[([\w.-]+)(?:,[^\]]+)?\]\]$")
INCLUDE = re.compile(r"^include::([^\[]+)\[([^\]]*)\]$")
XREF = re.compile(r"<<([\w.-]+)(?:,[^>]+)?>>|(?<!\w)xref:([\w.-]+)\[[^\]]*\]")
TAG = re.compile(r"^\s*(?://|#)\s*(tag|end)::([\w.-]+)\[\]\s*$")


class Check:
    def __init__(self, root, config):
        self.root = root.resolve()
        self.config = config
        self.policy = Policy(config)
        self.languages = LanguageRegistry(config.get("languages", {}))
        self.errors = []
        self.diagnostics = []
        self.locations = {}
        self.ids = {}
        self.refs = []
        self.dependencies = {}
        self.source_order = []
        self.concept_uses = []
        self.example_sources = set()

    def error(self, where, message, rule="integrity"):
        severity = self.policy.severity(rule)
        if severity == "off":
            return
        anchor, source = self.locations.get(str(where), ("", ""))
        diagnostic = Diagnostic(rule, severity, str(where), message, anchor, source)
        self.diagnostics.append(diagnostic)
        if severity == "error":
            self.errors.append(f"{where}: {message}")

    def path(self, value, base=None):
        p = ((base or self.root) / value).resolve()
        if not p.is_relative_to(self.root):
            raise ValueError(f"path escapes book root: {value}")
        return p

    def relative(self, p):
        return p.relative_to(self.root).as_posix()

    def read_json(self, name, default):
        if name not in self.config:
            return default
        p = self.path(self.config[name])
        return json.loads(p.read_text(encoding="utf-8"))

    def resolve(self, target, base):
        attrs = self.config.get("attributes", {})
        # Configured path attributes are root-relative, unlike ordinary includes.
        match = re.match(r"^\{([\w-]+)\}(?:/|$)", target)
        if match:
            key = match.group(1)
            if key not in attrs:
                raise ValueError(f"unknown path attribute: {key}")
            return self.path(target[match.end():], self.path(attrs[key]))
        if "{" in target or "://" in target:
            raise ValueError(f"unsupported include target: {target}")
        return self.path(target, base)

    def record(self, owner, target):
        self.dependencies.setdefault(owner, set()).add(target)

    def listing(self, path, attrs, where):
        text = path.read_text(encoding="utf-8").splitlines()
        wanted = re.search(r"(?:^|,)\s*tag=([\w.-]+)(?:,|$)", attrs)
        if re.search(r"(?:^|,)\s*(?:tags|lines)=", attrs):
            self.error(where, "only single tag= includes supported by listing checker", "unsupported-syntax")
            return []
        stack = []
        seen = set()
        out = []
        for line in text:
            marker = TAG.match(line)
            if marker:
                kind, name = marker.groups()
                if kind == "tag":
                    if name in seen:
                        self.error(where, f"duplicate tag {name} in {self.relative(path)}")
                    seen.add(name)
                    stack.append(name)
                elif not stack or stack[-1] != name:
                    self.error(where, f"unbalanced end tag {name}")
                else:
                    stack.pop()
                continue
            if not wanted or wanted.group(1) in stack:
                out.append(line)
        if stack:
            self.error(where, f"unclosed tags: {', '.join(stack)}")
        if wanted and wanted.group(1) not in seen:
            self.error(where, f"missing tag {wanted.group(1)}")
        if "indent=0" in attrs:
            nonempty = [len(s.expandtabs(4)) - len(s.expandtabs(4).lstrip()) for s in out if s.strip()]
            cut = min(nonempty, default=0)
            out = [s.expandtabs(4)[cut:] for s in out]
        return out

    def scan(self, path, owner, stack=()):
        rel = self.relative(path)
        if path in stack:
            self.error(rel, "cyclic manuscript include")
            return
        self.record(owner, rel)
        lines = path.read_text(encoding="utf-8").splitlines()
        if path.suffix != ".adoc":
            return
        block = None
        body = []
        block_start = ""
        role = ""
        anchor = ""
        for n, raw in enumerate(lines, 1):
            line = raw.strip()
            where = f"{rel}:{n}"
            self.locations[where] = (anchor, line)
            if block == "////":
                if line == block:
                    block = None
                continue
            if block:
                if line == block:
                    visible = list(body)
                    while visible and not visible[0].strip():
                        visible.pop(0)
                    while visible and not visible[-1].strip():
                        visible.pop()
                    limits = self.config.get("listing", {})
                    max_lines = limits.get("lines", 30)
                    max_cols = limits.get("columns", 72)
                    if len(visible) > max_lines:
                        self.error(block_start, f"listing has {len(visible)} lines (limit {max_lines})", "listing-size")
                    if "role=wrap" not in role and any(len(s.expandtabs(4)) > max_cols for s in visible):
                        self.error(block_start, f"listing exceeds {max_cols} columns", "listing-size")
                    block = None
                    role = ""
                    continue
                inc = INCLUDE.fullmatch(line)
                if inc:
                    try:
                        target = self.resolve(inc[1], path.parent)
                        target_rel = self.relative(target)
                        self.record(owner, target_rel)
                        self.example_sources.add(target_rel)
                        body.extend(self.listing(target, inc[2], where))
                    except (OSError, ValueError) as e:
                        self.error(where, str(e))
                else:
                    body.append(raw)
                continue
            if line in ("----", "....", "////"):
                block, block_start, body = line, where, []
                continue
            if line.startswith("//"):
                match = re.fullmatch(r"//\s*(requires|defines):\s*(.+)", line)
                if match:
                    for concept in match[2].split(","):
                        self.concept_uses.append((match[1], concept.strip(), where, len(self.source_order)))
                continue
            ident = ID.fullmatch(line)
            if ident:
                key = ident[1] or ident[2]
                anchor = key
                if key in self.ids:
                    self.error(where, f"duplicate ID {key}; first at {self.ids[key]}", "cross-reference")
                else:
                    self.ids[key] = where
                self.source_order.append(key)
                continue
            inc = INCLUDE.fullmatch(line)
            if inc:
                try:
                    target = self.resolve(inc[1], path.parent)
                    self.scan(target, owner, (*stack, path))
                except (OSError, ValueError) as e:
                    self.error(where, str(e))
                continue
            if line.startswith("[") and line.endswith("]"):
                role = line
                continue
            if line.startswith(":") or line.startswith("="):
                continue
            if line.startswith("image::"):
                m = re.fullmatch(r"image::([^\[]+)\[([^\]]*)\]", line)
                if not m or not m[2].split(",")[0].strip():
                    self.error(where, "figure needs descriptive alt text", "alt-text")
                if m:
                    try:
                        target = self.resolve(m[1], path.parent)
                        self.record(owner, self.relative(target))
                        if not target.is_file():
                            self.error(where, f"missing image {m[1]}")
                    except ValueError as e:
                        self.error(where, str(e))
                continue
            if line:
                role = ""
            for m in XREF.finditer(line):
                self.refs.append((m[1] or m[2], where))
            prose = re.sub(r"\x60[^\x60]*\x60|https?://\S+", "", line)
            if self.config.get("prose", {}).get("no_em_dash", False) and ("—" in prose or re.search(r"\s--\s", prose)):
                self.error(where, "em dash in prose", "prose")
            for term in self.config.get("prose", {}).get("forbidden", []):
                if re.search(r"\b" + re.escape(term) + r"\b", prose, re.I):
                    self.error(where, f"forbidden prose term: {term}", "prose")
        if block:
            self.error(block_start, f"unclosed block {block}")

    def manuscript(self):
        entries = self.config.get("entries", [])
        if not entries:
            self.error("config", "at least one manuscript entry is required")
        for name in entries:
            self.scan(self.path(name), name)
        for key, where in self.refs:
            if key not in self.ids:
                self.error(where, f"unresolved cross-reference {key}", "cross-reference")

    def concepts(self, release):
        if self.policy.severity("concepts") == "off":
            return
        concepts = self.read_json("concepts", {})
        seen, visiting = set(), set()
        def visit(key):
            if key in visiting:
                self.error("concepts", f"prerequisite cycle involving {key}", "concepts")
                return
            if key in seen:
                return
            if key not in concepts:
                self.error("concepts", f"unknown prerequisite {key}", "concepts")
                return
            visiting.add(key)
            item = concepts[key]
            anchor = item.get("defined_at")
            if anchor not in self.ids:
                self.error(key, f"definition anchor does not exist: {anchor}", "concepts")
            for dependency in item.get("requires", []):
                visit(dependency)
            visiting.remove(key)
            seen.add(key)
        for key in concepts:
            visit(key)
        declared = {}
        for kind, key, where, position in self.concept_uses:
            if key not in concepts:
                self.error(where, f"unknown concept {key}", "concepts")
            elif kind == "defines":
                if key in declared:
                    self.error(where, f"duplicate concept definition {key}", "concepts")
                declared[key] = position
                expected = concepts[key].get("defined_at")
                if position == 0 or self.source_order[position-1] != expected:
                    self.error(where, f"definition marker must follow anchor {expected}", "concepts")
        for kind, key, where, position in self.concept_uses:
            if kind == "requires" and key in concepts:
                if key not in declared:
                    self.error(where, f"missing explicit definition marker for {key}", "concepts")
                elif declared[key] > position:
                    self.error(where, f"declared prerequisite appears later: {key}", "concepts")
        for key, position in declared.items():
            for dependency in concepts[key].get("requires", []):
                if dependency not in declared or declared[dependency] >= position:
                    self.error(key, f"prerequisite not defined earlier: {dependency}", "concepts")
        if release:
            for key in concepts.keys() - declared.keys():
                self.error(key, "missing definition marker", "concepts")

    def registries(self, release):
        for name in ("claims", "findings"):
            if self.policy.severity(name) == "off":
                continue
            seen = set()
            for row in self.read_json(name, []):
                key = row.get("id")
                if not key or key in seen:
                    self.error(name, f"missing or duplicate ID {key}")
                seen.add(key)
                if row.get("section") not in self.ids:
                    self.error(key, "unknown section anchor")
                if name == "claims":
                    if not all(row.get(k) for k in ("claim", "evidence", "status")):
                        self.error(key, "claim, evidence and status required")
                    if row.get("status") not in ("pending", "verified"):
                        self.error(key, "invalid claim status")
                    if row.get("status") == "verified" and not row.get("verified_against"):
                        self.error(key, "verified claim needs version or evidence revision")
                    if release and row.get("status") != "verified":
                        self.error(key, "claim awaits verification", "claims")
                else:
                    if not all(row.get(k) for k in ("description", "severity", "status")):
                        self.error(key, "description, severity and status required")
                    if row.get("severity") not in ("must-fix", "should-fix", "note"):
                        self.error(key, "invalid finding severity")
                    if row.get("status") not in ("open", "resolved", "accepted"):
                        self.error(key, "invalid finding status")
                    if row.get("status") in ("resolved", "accepted") and not row.get("resolution"):
                        self.error(key, "closed finding needs resolution")
                    if release and row.get("severity") != "note" and row.get("status") == "open":
                        self.error(key, "unresolved review finding", "findings")

    def examples(self, run, release):
        ids, sources = set(), set()
        for row in self.read_json("examples", []):
            key = row.get("id")
            if not key or key in ids:
                self.error("examples", f"missing or duplicate ID {key}")
            ids.add(key)
            try:
                for name in row["sources"]:
                    p = self.path(name)
                    if not p.is_file():
                        self.error(key, f"missing source {name}")
                    sources.add(self.relative(p))
                cwd = self.path(row.get("cwd", "."))
                if not cwd.is_dir():
                    self.error(key, "missing example working directory")
                adapter, cmd = self.languages.command(row)
                timeout = row.get("timeout", 60)
                if not isinstance(timeout, int) or not 0 < timeout <= 600:
                    raise ValueError("timeout must be 1–600 seconds")
                golden = self.path(row["stdout"]) if "stdout" in row else None
                if golden and not golden.is_file():
                    self.error(key, "missing golden output")
                if run:
                    adapter.verify_runtime(cwd)
                    result = subprocess.run(cmd, cwd=cwd, capture_output=True, timeout=timeout, check=False)
                    if result.returncode != row.get("exit", 0):
                        self.error(key, f"unexpected exit {result.returncode}: {result.stderr.decode(errors='replace')[:500]}", "example-execution")
                    if golden and result.stdout.replace(b"\r\n", b"\n") != golden.read_bytes().replace(b"\r\n", b"\n"):
                        self.error(key, "stdout differs from golden", "example-execution")
            except (OSError, KeyError, ValueError, subprocess.TimeoutExpired, subprocess.CalledProcessError) as e:
                self.error(key, str(e))
        for name in sorted(self.example_sources - sources):
            if Path(name).suffix in self.config.get("example_source_suffixes", [".go", ".py", ".rs", ".java", ".js"]):
                self.error(name, "included source is absent from example manifest", "example-manifest")
        if release and not run:
            self.error("examples", "release checks require --run-examples", "example-execution")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path.cwd())
    parser.add_argument("--config", default="bookcheck.json")
    parser.add_argument("--run-examples", action="store_true", help="execute commands from trusted manifests")
    parser.add_argument("--release", action="store_true")
    parser.add_argument("--changed", nargs="*", help="report affected entry points, not a release check")
    parser.add_argument("--report", type=Path, help="write structured diagnostic report")
    parser.add_argument("--baseline", help="root-relative approved debt baseline")
    parser.add_argument("--write-baseline", help="explicitly record current eligible debt; never used in CI")
    args = parser.parse_args()
    try:
        root = args.root.resolve()
        cfg = json.loads((root / args.config).read_text(encoding="utf-8"))
        check = Check(root, cfg)
        check.policy.validate_required(cfg)
        check.manuscript()
        check.concepts(args.release)
        check.registries(args.release)
        check.examples(args.run_examples, args.release)
        if args.changed is not None:
            changed = {check.relative(check.path(p)) for p in args.changed}
            shared = set(cfg.get("global_dependencies", []))
            if changed & shared or any(p.startswith(tuple(cfg.get("global_prefixes", []))) for p in changed):
                affected = sorted(check.dependencies)
            else:
                affected = sorted(k for k, deps in check.dependencies.items() if deps & changed)
            print(json.dumps({"affected_entries": affected}, indent=2))
        if args.baseline and args.write_baseline:
            raise ValueError("choose --baseline or --write-baseline")
        if args.release and args.write_baseline:
            raise ValueError("cannot record debt in a release check")
        baseline_name = args.baseline or cfg.get("baseline")
        if args.write_baseline:
            write_baseline(check.path(args.write_baseline), check.policy, check.diagnostics)
        baseline = read_baseline(check.path(baseline_name), check.policy) if baseline_name and not args.write_baseline else None
        report = evaluate(check.policy, check.diagnostics, baseline)
        for item in report["diagnostics"]:
            print(f'{item["severity"]} [{item["rule"]}] {item["where"]}: {item["message"]} ({item["disposition"]})', file=sys.stderr)
        for stale in report["stale_baseline"]:
            print(f"stale baseline entry: {stale}; remove fixed debt", file=sys.stderr)
        if args.report:
            args.report.parent.mkdir(parents=True, exist_ok=True)
            args.report.write_text(json.dumps(report, indent=2) + "\n")
        print(f'bookcheck: {len(check.ids)} IDs, {len(check.refs)} references, {report["blocking"]} blocking findings', file=sys.stderr)
        return int(bool(report["blocking"]))
    except (OSError, ValueError, TypeError, KeyError) as e:
        print(f"bookcheck: {e}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
