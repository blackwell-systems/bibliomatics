#!/usr/bin/env python3
"""Cache a trusted render command using explicit inputs and toolchain identity."""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def fingerprint(root, inputs, command, identity):
    paths = {}
    for name in inputs:
        p = (root / name).resolve()
        if not p.is_relative_to(root):
            raise ValueError(f"input escapes root: {name}")
        if not p.exists():
            raise ValueError(f"missing input: {name}")
        children = sorted(p.rglob("*")) if p.is_dir() else [p]
        for child in children:
            if child.is_symlink():
                raise ValueError(f"symlink input unsupported: {child}")
            if child.is_file():
                paths[child.relative_to(root).as_posix()] = digest(child)
    payload = {"inputs": paths, "command": command, "identity": identity}
    return hashlib.sha256(json.dumps(payload, sort_keys=True).encode()).hexdigest()


def render(root, inputs, output, command, identity, force=False):
    root = root.resolve()
    output = (root / output).resolve()
    if not output.is_relative_to(root):
        raise ValueError("output escapes root")
    if not command or sum(part.count("{output}") for part in command) != 1:
        raise ValueError("command needs exactly one {output} placeholder")
    if not identity:
        raise ValueError("toolchain identity required")
    for name in inputs:
        p = (root / name).resolve()
        if output == p or output.is_relative_to(p):
            raise ValueError("output must not be inside an input")
    key = fingerprint(root, inputs, command, identity)
    meta = output.with_name(output.name + ".cache.json")
    if not force and output.is_file() and meta.is_file():
        try:
            old = json.loads(meta.read_text())
            if old == {"key": key, "output_sha256": digest(output)}:
                return False
        except (OSError, ValueError):
            pass
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output.parent) as temp:
        stage = Path(temp) / output.name
        args = [part.replace("{output}", str(stage)) for part in command]
        subprocess.run(args, cwd=root, check=True)
        if not stage.is_file() or stage.stat().st_size == 0:
            raise ValueError("renderer did not create a nonempty output")
        if fingerprint(root, inputs, command, identity) != key:
            raise ValueError("render inputs changed during rendering")
        record = {"key": key, "output_sha256": digest(stage)}
        staged_meta = Path(temp) / meta.name
        staged_meta.write_text(json.dumps(record, indent=2) + "\n")
        os.replace(stage, output)
        os.replace(staged_meta, meta)
    return True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path.cwd())
    parser.add_argument("--input", action="append", required=True)
    parser.add_argument("--output", required=True)
    parser.add_argument("--identity", required=True, help="consumer-supplied tool versions and environment key")
    parser.add_argument("--force", action="store_true")
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    try:
        command = args.command[1:] if args.command[:1] == ["--"] else args.command
        changed = render(args.root, args.input, args.output, command, args.identity, args.force)
        print("rendered" if changed else "cache hit", args.output)
        return 0
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        print(f"rendercache: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
