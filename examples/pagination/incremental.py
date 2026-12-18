"""Incremental reuse of independently rendered layout units (PL3 prototype).

Every unit render goes through the #49 render cache (``bibliomatics
render-cache``, single-output mode), which decides reuse. Its key binds every
input file digest, the command (renderer, browser, fixed unit port) and an
identity string. The harness makes that key a complete unit identity:

* the input directory holds exactly what the renderer consumes: the unit HTML
  after its incoming state is applied (page counter start, and for the
  contents and index units the literal global page of every link target), the
  stylesheet, the image and the publication configuration;
* the identity string is a digest of the identity components below, including
  the incoming layout state and the toolchain, so the state is bound even where
  it is also visible in the HTML.

A unit is reused only on an exact key match; a partial match never reuses.
The Go cache also detects a missing output, a digest mismatch with its
metadata (corruption) and a key mismatch (stale), and publishes a new output
only after the command succeeds, by rename from a staging directory, so an
interrupted render publishes nothing. The command renders in scratch outside
its input directory and refuses a PDF that ``qpdf --check`` rejects.

A sidecar next to each cached PDF records the identity components of the
render that produced it, bound to the PDF digest and the cache key. It is not
consulted for reuse. It explains reuse decisions (which component changed),
and it lets a unit whose layout-relevant content is unchanged contribute its
length and anchors without a measuring render: the caller derives them again
from the verified cached PDF, never from recorded numbers.
"""
import hashlib
import json
import os
from pathlib import Path
import subprocess

SCHEMA = 2  # Unit identity and boundary contract version.
WRAPPER = """#!/usr/bin/env bash
# Render one prepared unit (PL3). Runs from the render-cache root.
set -euo pipefail
cli=$1; browser=$2; port=$3; input=$4; output=$5
# A DevTools URL attaches to a running browser (CLI 11.6.1 --browser-url).
case "$browser" in
  http://*) launch=(--browser-url "$browser") ;;
  *) launch=(--executable-browser "$browser") ;;
esac
mkdir -p scratch
tmp=$(mktemp -d "$PWD/scratch/unit.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
cp -R "$input/." "$tmp/"
(cd "$tmp" && "$cli" build -c vivliostyle.config.json --port "$port" "${launch[@]}" \\
  --timeout 2147483 -o unit.pdf)
# Exit status 3 means warnings only; anything else rejects the PDF.
qpdf --check "$tmp/unit.pdf" > /dev/null || [ $? -eq 3 ]
mv "$tmp/unit.pdf" "$output"
"""
# Toolchain identity keys that affect unit output (not the harness revision).
TOOLCHAIN = ("renderer", "viewer_sha256", "lock_sha256", "renderer_lock_sha256", "browser", "browser_sha256",
             "fonts", "node", "launcher_sha256")


def digest(data):
    if isinstance(data, str):
        data = data.encode()
    return hashlib.sha256(data).hexdigest()


def file_digest(path):
    return digest(Path(path).read_bytes())


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"))


def write_atomic(path, text):
    """Write a file by rename so that a reader sees the old or the new content."""
    path = Path(path)
    tmp = path.with_name(f".{path.name}.{os.getpid()}.tmp")
    tmp.write_text(text)
    os.replace(tmp, path)


def write_atomic_bytes(path, data):
    path = Path(path)
    tmp = path.with_name(f".{path.name}.{os.getpid()}.tmp")
    tmp.write_bytes(data)
    os.replace(tmp, path)


def content_id(document, source, styles, assets, toolchain):
    """Digest of everything that determines a unit's layout geometry.

    By the boundary contract, a unit's length and local anchor pages do not
    depend on its incoming state (start page, labels, printed page numbers),
    only on its prepared text, styles, assets and toolchain.
    """
    return digest(canonical(dict(schema=SCHEMA, document=document, source=source, styles=styles,
                                 assets=assets, toolchain=toolchain)))


def components(document, kind, source, style, assets, toolchain, port, incoming=None, files=None):
    """Identity components of one unit render.

    ``incoming`` is the layout state the unit receives: ``start`` (physical
    page), ``parity``, ``label`` and ``counter`` (the printed label and page
    counter value of its first page) and ``printed`` ({anchor: printed page} for
    every link target whose page the unit prints), or None for a measuring
    render without incoming state. ``files`` maps input file names to digests.
    """
    return dict(schema=SCHEMA, document=document, kind=kind, source=source, style=style, assets=assets,
                toolchain=toolchain, port=port, incoming=incoming, files=files or {})


def changes(prior, new):
    """Human-readable reasons why ``new`` differs from ``prior``; empty if equal."""
    if prior is None:
        return ["no prior identity"]
    out = []
    for key in ("schema", "document", "kind", "source", "style", "assets", "toolchain", "port"):
        if prior.get(key) != new.get(key):
            out.append(key)
    a, b = prior.get("incoming") or {}, new.get("incoming") or {}
    for key in ("start", "parity", "label", "counter"):
        if a.get(key) != b.get(key):
            out.append(f"{key} {a.get(key)}->{b.get(key)}")
    pa, pb = a.get("printed") or {}, b.get("printed") or {}
    moved = sorted(k for k in pa.keys() | pb.keys() if pa.get(k) != pb.get(k))
    if moved:
        digits = [k for k in moved if len(str(pa.get(k, ""))) != len(str(pb.get(k, ""))) and k in pa and k in pb]
        out.append(f"printed pages ({len(moved)} targets, {len(digits)} digit-width)" if digits
                   else f"printed pages ({len(moved)} targets)")
    if not out and prior.get("files") != new.get("files"):
        out.append("input files")
    return out


class UnitCache:
    """Unit renders keyed and published by ``bibliomatics render-cache``."""

    def __init__(self, root, tool, cli, browser, toolchain):
        self.root = Path(root).resolve()
        self.root.mkdir(parents=True, exist_ok=True)
        self.tool, self.cli, self.browser = str(tool), str(cli), str(browser)
        self.toolchain = digest(canonical({k: toolchain.get(k) for k in TOOLCHAIN}))
        wrapper = self.root / "render-unit.sh"
        if not wrapper.exists() or wrapper.read_text() != WRAPPER:
            write_atomic(wrapper, WRAPPER)

    @staticmethod
    def slot(document, kind):
        return f"units/{document.rsplit('.', 1)[0]}/{kind}.pdf"

    def inspect(self, rel):
        """State of a cache entry before use, and the identity that produced it.

        Returns (entry, prior) where entry is ``missing``, ``no-metadata``,
        ``corrupted`` (output digest differs from the cache metadata),
        ``foreign`` (metadata not written by the recorded render) or
        ``intact``; prior is the recorded identity components, or None when
        no sidecar is bound to this exact output and key.
        """
        pdf = self.root / rel
        meta = pdf.with_name(pdf.name + ".cache.json")
        side = pdf.with_name(pdf.stem + ".identity.json")
        if not pdf.is_file():
            return "missing", None
        try:
            record = json.loads(meta.read_text())
            key, expected = record["key"], record["output_sha256"]
        except (OSError, ValueError, KeyError, TypeError):
            return "no-metadata", None
        actual = file_digest(pdf)
        if actual != expected:
            return "corrupted", None
        try:
            sidecar = json.loads(side.read_text())
        except (OSError, ValueError):
            return "intact", None
        if not isinstance(sidecar, dict) or sidecar.get("output_sha256") != actual:
            return "intact", None
        if sidecar.get("key") != key:
            return "foreign", None
        return "intact", sidecar

    def seed(self, document, content):
        """The cached final PDF of a unit with the same layout content, or None.

        The caller derives length and anchors from the returned PDF.
        """
        entry, sidecar = self.inspect(self.slot(document, "final"))
        if entry != "intact" or sidecar is None or sidecar.get("content") != content:
            return None
        return self.root / self.slot(document, "final")

    def latest(self, document, kind):
        """The intact cached PDF for a slot whatever its identity, or None.

        Used only for a provisional value that the build then verifies.
        """
        entry, _ = self.inspect(self.slot(document, kind))
        return self.root / self.slot(document, kind) if entry in ("intact", "foreign") else None

    def prepare(self, document, kind, files):
        """Write the exact renderer inputs; return the input directory and file digests."""
        folder = self.root / "inputs" / f"{document.rsplit('.', 1)[0]}-{kind}"
        folder.mkdir(parents=True, exist_ok=True)
        for old in folder.iterdir():
            if old.name not in files:
                old.unlink()
        digests = {}
        for name, data in sorted(files.items()):
            target = folder / name
            if isinstance(data, Path):
                data = data.read_bytes()
            raw = data.encode() if isinstance(data, str) else data
            if not target.is_file() or target.read_bytes() != raw:
                target.write_bytes(raw)
            digests[name] = digest(raw)
        return folder.relative_to(self.root).as_posix(), digests

    def argv(self, rel, inputs, identity, port):
        return [self.tool, "render-cache", "--root", str(self.root), "--output", rel,
                "--identity", identity, "--input", "render-unit.sh", "--input", inputs, "--",
                "bash", "render-unit.sh", self.cli, self.browser, str(port), inputs, "{output}"]

    def begin(self, document, kind, files, port, source, state=None):
        """Inspect the entry, write the inputs and build the render-cache command.

        ``files`` must hold the unit HTML, ``layout.css``, ``pulse.svg`` and
        the configuration; ``source`` is the digest of the unit's prepared
        text before its incoming ``state`` was applied.
        """
        slot = self.slot(document, kind)
        entry, prior = self.inspect(slot)
        folder, digests = self.prepare(document, kind, files)
        parts = components(document, kind, source, digests["layout.css"], digests["pulse.svg"], self.toolchain,
                           port, state, digests)
        identity = f"pl3-unit/{SCHEMA} " + digest(canonical(parts))
        return dict(slot=slot, entry=entry, prior=prior, parts=parts, argv=self.argv(slot, folder, identity, port))

    def finish(self, job, status, content):
        """Classify the outcome and bind the sidecar; returns (reasons, unexplained, pdf)."""
        reasons, unexplained = self.classify(job["slot"], job["entry"], job["prior"], job["parts"], status)
        self.publish(job["slot"], job["parts"], content)
        return reasons, unexplained, self.root / job["slot"]

    def publish(self, rel, parts, content):
        """Bind the identity sidecar to the output and key just accepted."""
        pdf = self.root / rel
        record = json.loads(pdf.with_name(pdf.name + ".cache.json").read_text())
        sidecar = dict(schema=SCHEMA, components=parts, content=content, key=record["key"],
                       output_sha256=record["output_sha256"])
        if file_digest(pdf) != record["output_sha256"]:
            raise RuntimeError(f"{rel}: cached output changed after the cache accepted it")
        side = pdf.with_name(pdf.stem + ".identity.json")
        write_atomic(side, json.dumps(sidecar, sort_keys=True, indent=1) + "\n")

    def classify(self, rel, entry, prior, parts, status):
        """Reasons for one cache outcome; refuse a reuse that contradicts the identity."""
        recorded = prior["components"] if prior else None
        reasons = changes(recorded, parts)
        if entry != "intact":
            reasons = [f"entry {entry}"] + [r for r in reasons if r != "no prior identity"]
        if status == "reused":
            if entry not in ("intact", "foreign"):
                raise RuntimeError(f"{rel}: cache reused a {entry} entry")
            if recorded is not None and changes(recorded, parts):
                raise RuntimeError(f"{rel}: cache reused an entry whose identity changed: {reasons}")
            return [], False
        unexplained = entry == "intact" and recorded is not None and not changes(recorded, parts)
        return reasons, unexplained


def outcome(log):
    """Cache decision from the last line render-cache printed."""
    lines = [line for line in Path(log).read_text(errors="replace").splitlines() if line.strip()]
    last = lines[-1] if lines else ""
    if last.startswith("cache hit "):
        return "reused"
    if last.startswith("rendered "):
        return "rendered"
    raise RuntimeError(f"unrecognized render-cache result in {log}")


class SharedBrowser:
    """One long-lived Chromium that unit builds attach to (``--browser-url``).

    Launched with the pinned CLI's own headless build arguments by
    ``browser_server.mjs``. Each build opens and closes its own browser
    context, so units share the process but not pages, storage or cookies.
    If the browser exits, ``ensure`` launches a new one on the same port.
    """

    def __init__(self, renderer_dir, executable, port, log):
        self.args = ["node", str(Path(__file__).with_name("browser_server.mjs")), str(renderer_dir),
                     str(executable), str(port)]
        self.log, self.proc, self.url, self.launches = Path(log), None, None, 0

    def start(self):
        out = self.log.open("a")
        self.proc = subprocess.Popen(self.args, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=out,
                                     text=True, start_new_session=True)
        line = self.proc.stdout.readline().strip()
        if not line.startswith("READY "):
            self.stop()
            raise RuntimeError(f"shared browser did not start, see {self.log}")
        self.url, self.launches = line.split(" ", 1)[1], self.launches + 1
        return self.url

    def alive(self):
        return self.proc is not None and self.proc.poll() is None

    def ensure(self):
        if not self.alive():
            self.stop()
            self.start()
        return self.url

    def stop(self):
        if self.proc is None:
            return
        try:
            self.proc.stdin.close()
            self.proc.wait(timeout=30)
        except (OSError, subprocess.TimeoutExpired):
            os.killpg(self.proc.pid, 9)
            self.proc.wait()
        self.proc = None


def toolchain(identity, renderer_dir, launcher=None):
    """Toolchain identity of the selected renderer installation.

    ``launcher`` is the shared-browser launcher script, or None when every
    build launches its own browser.
    """
    out = {k: identity.get(k) for k in TOOLCHAIN}
    out["launcher_sha256"] = file_digest(launcher) if launcher else None
    lock = Path(renderer_dir) / "package-lock.json"
    out["renderer_lock_sha256"] = file_digest(lock) if lock.is_file() else None
    return out


def damage(root, faults):
    """Damage final cache entries for the recovery experiment.

    ``faults`` maps a fault name to a unit document. Returns the documents
    whose final must be rendered again. ``stale`` replaces the entry with
    another unit's complete entry (a valid cache record for different inputs);
    ``interrupted`` removes the output and leaves a staging directory with a
    truncated PDF, as an interrupted first render would.
    """
    root = Path(root)
    affected = []
    for fault, document in sorted(faults.items()):
        pdf = root / UnitCache.slot(document, "final")
        if not pdf.is_file():
            raise ValueError(f"no cached final for {document}")
        if fault == "missing":
            pdf.unlink()
        elif fault == "corrupted":
            data = bytearray(pdf.read_bytes())
            middle = len(data) // 2
            data[middle] ^= 0xFF
            pdf.write_bytes(bytes(data))
        elif fault == "stale":
            others = sorted(p for p in (root / "units").glob("*/final.pdf") if p != pdf
                            and p.parent.name not in {d.rsplit(".", 1)[0] for d in faults.values()})
            if not others:
                raise ValueError("no other entry to substitute")
            for suffix in (".pdf", ".pdf.cache.json", ".identity.json"):
                source = others[0].with_name("final" + suffix)
                pdf.with_name("final" + suffix).write_bytes(source.read_bytes())
        elif fault == "interrupted":
            stage = pdf.parent / ".booktool-render-interrupted"
            stage.mkdir(exist_ok=True)
            data = pdf.read_bytes()
            (stage / "final.pdf").write_bytes(data[:len(data) // 3])
            pdf.unlink()
        else:
            raise ValueError(f"unknown fault {fault}")
        affected.append(document)
    return sorted(affected)


def main():
    import argparse
    parser = argparse.ArgumentParser(description="Damage cached unit finals (PL3 recovery experiment).")
    parser.add_argument("root", type=Path)
    parser.add_argument("--fault", action="append", default=[], metavar="FAULT=DOCUMENT")
    args = parser.parse_args()
    faults = dict(item.split("=", 1) for item in args.fault)
    print(json.dumps(dict(faults=faults, documents=damage(args.root, faults)), sort_keys=True))


if __name__ == "__main__":
    main()
