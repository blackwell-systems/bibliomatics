"""Public synthetic parser fixtures derived from the PL0 pagination manuscript.

Three variants share the same converted content:

- monolithic: the PL0 book.adoc exactly as examples/pagination/fixture.py emits it;
- split: one included file per chapter under chapters/, parts remain in book.adoc;
- tagged: split, plus every listing body included by tag from chapters/code/
  through an attribute-valued target, and every station paragraph starting
  with an attribute reference.

The pagination generator is loaded read-only by path. Nothing here parses
AsciiDoc in general: flatten() only understands the constructs this module
writes and exists so tests can prove the variants are line-for-line equivalent.
"""
import hashlib
import importlib.util
import json
import os
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
PAGINATION = HERE.parent / "pagination" / "fixture.py"
VARIANTS = ("monolithic", "split", "tagged")
ENTRY = "book.adoc"
# Attributes the tagged variant defines in its header. Equivalence checks
# substitute them back when comparing raw source captured by the extractor.
ATTRIBUTES = {"codedir": "code", "station-label": "Station"}
SVG = ('<svg xmlns="http://www.w3.org/2000/svg" width="180" height="40" viewBox="0 0 180 40">'
       '<path stroke="#658ad0" stroke-width="3" fill="none" d="M0 32H60V8H120V32H180"/></svg>')
# Minimal compatibility configuration so `check` and `dependencies` can run.
CONFIG = {"schema_version": 1, "profile": "compatibility-v1", "entries": [ENTRY]}


def _pagination():
    # The generator imports sibling modules (for example designs.py). Make its
    # directory importable while it loads, after this directory so no harness
    # module is shadowed.
    spec = importlib.util.spec_from_file_location("pl0_pagination_fixture", PAGINATION)
    module = importlib.util.module_from_spec(spec)
    directory = str(PAGINATION.parent)
    added = directory not in sys.path
    if added:
        sys.path.append(directory)
    try:
        spec.loader.exec_module(module)
    finally:
        if added:
            sys.path.remove(directory)
    return module


def scales():
    return tuple(_pagination().SCALES)


def manuscript(scale):
    return _pagination().manuscript(scale)


def logical_lines(text):
    """Lines as a line-oriented reader sees them: a final newline ends the last line."""
    lines = text.split("\n")
    if text.endswith("\n"):
        lines.pop()
    return lines


def join(lines):
    return "\n".join(lines) + "\n"


def split(text):
    """Move each chapter into chapters/unit-N.adoc; keep header and parts."""
    master, files, chunk, name = [], {}, None, None
    for line in logical_lines(text):
        starts_part = line.startswith("= ") and chunk is not None
        if line.startswith("[#unit-") or starts_part:
            if chunk is not None:
                files[name] = join(chunk)
                chunk = None
        if line.startswith("[#unit-"):
            name = "chapters/" + line[2:-1] + ".adoc"
            chunk = [line]
            master.append("include::" + name + "[]")
        elif chunk is not None:
            chunk.append(line)
        else:
            master.append(line)
    if chunk is not None:
        files[name] = join(chunk)
    if not files:
        raise ValueError("manuscript has no chapter anchors")
    return {ENTRY: join(master), **files}


def tag(files):
    """Include listing bodies by tag and reference the station label attribute."""
    out = {}
    for path, text in files.items():
        lines = logical_lines(text)
        if path == ENTRY:
            blank = lines.index("")
            lines[blank:blank] = [f":{k}: {v}" for k, v in ATTRIBUTES.items()]
            out[path] = join(lines)
            continue
        unit = Path(path).stem
        body, code, count, i = [], [], 0, 0
        while i < len(lines):
            line = lines[i]
            if line.startswith(ATTRIBUTES["station-label"] + " "):
                line = "{station-label}" + line[len(ATTRIBUTES["station-label"]):]
            body.append(line)
            if line == "[source]" and i + 1 < len(lines) and lines[i + 1] == "----":
                end = lines.index("----", i + 2)
                name = f"station-{count:04}"
                count += 1
                code.extend([f"# tag::{name}[]", *lines[i + 2:end], f"# end::{name}[]"])
                body.extend(["----", "include::{codedir}/" + unit + ".py[tag=" + name + "]", "----"])
                i = end + 1
                continue
            i += 1
        out[path] = join(body)
        out[str(Path(path).parent / ATTRIBUTES["codedir"] / (unit + ".py"))] = join(code)
    return out


def sources(scale, variant):
    """Return {root-relative path: text} for one fixture variant."""
    text = manuscript(scale)
    if variant == "monolithic":
        return {ENTRY: text}
    if variant == "split":
        return split(text)
    if variant == "tagged":
        return tag(split(text))
    raise ValueError("unsupported variant")


def _tagged(lines, name):
    start, end = f"tag::{name}[]", f"end::{name}[]"
    begin = [i for i, line in enumerate(lines) if line.endswith(start)]
    finish = [i for i, line in enumerate(lines) if line.endswith(end)]
    if len(begin) != 1 or len(finish) != 1 or finish[0] < begin[0]:
        raise ValueError("ambiguous or missing tag " + name)
    return lines[begin[0] + 1:finish[0]]


def flatten(files, path=ENTRY, attributes=None):
    """Expand the include forms this module writes. Test helper, not a parser."""
    attributes = dict(ATTRIBUTES if attributes is None else attributes)
    result = []
    for line in logical_lines(files[path]):
        if line.startswith("include::"):
            target, _, spec = line[len("include::"):-1].partition("[")
            for name, value in attributes.items():
                target = target.replace("{" + name + "}", value)
            child = str(Path(path).parent / target) if Path(path).parent != Path(".") else target
            if spec == "":
                result.extend(logical_lines(flatten(files, child, attributes)))
            elif spec.startswith("tag="):
                result.extend(_tagged(logical_lines(files[child]), spec[len("tag="):]))
            else:
                raise ValueError("unsupported include " + line)
            continue
        for name, value in attributes.items():
            line = line.replace("{" + name + "}", value)
        result.append(line)
    return join(result)


def without_definitions(text):
    """Drop the header attribute entries the tagged variant adds."""
    defined = {f":{k}: {v}" for k, v in ATTRIBUTES.items()}
    return join([line for line in logical_lines(text) if line not in defined])


def counts(files):
    """Byte, line and whitespace-word counts over every source file."""
    texts = list(files.values())
    return {
        "files": len(texts),
        "bytes": sum(len(t.encode()) for t in texts),
        "lines": sum(len(logical_lines(t)) for t in texts),
        "words": sum(len(t.split()) for t in texts),
        "include_directives": sum(line.startswith("include::")
                                  for t in texts for line in logical_lines(t)),
    }


def age(root, seconds=3600):
    """Date every fixture file in the past.

    Parse snapshot reuse refuses to store a snapshot whose inputs changed
    within two seconds of the parse, so freshly written fixtures would
    otherwise never be stored. Contents are unchanged.
    """
    stamp = time.time() - seconds
    for path in root.rglob("*"):
        if path.is_file():
            os.utime(path, (stamp, stamp))


def write(root, scale, variant):
    """Write one fixture root and return its description.

    The root holds only fixture inputs so parser checks see no harness output.
    """
    files = sources(scale, variant)
    root.mkdir(parents=True)
    digest = hashlib.sha256()
    hashes = {}
    for rel in sorted(files):
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(files[rel])
        hashes[rel] = hashlib.sha256(files[rel].encode()).hexdigest()
        digest.update(rel.encode() + b"\0" + hashes[rel].encode() + b"\n")
    (root / "pulse.svg").write_text(SVG)
    (root / "bookcheck.json").write_text(json.dumps(CONFIG, indent=2) + "\n")
    effective = without_definitions(flatten(files))
    return {
        "name": f"{variant}-{scale}",
        "scale": scale,
        "variant": variant,
        "entry": ENTRY,
        "source": counts(files),
        "effective": counts({ENTRY: effective}),
        "effective_sha256": hashlib.sha256(effective.encode()).hexdigest(),
        "sources_sha256": digest.hexdigest(),
        "file_sha256": hashes,
    }
