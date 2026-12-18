"""Stable index occurrence anchors for the fixture's converter path (PL3).

The print-index extension names occurrence anchors with one counter in
document order (``tbk-index-occurrence-N``), so adding a term renames every
later occurrence anchor and changes every later layout unit. This transform,
applied once to the converted HTML and its target sidecar (control and
candidates alike), renames each occurrence anchor after its owning section
and its ordinal within that section: ``tbk-ix-<section id>-<k>``. An edit
then renames anchors only inside the edited section.

A consumer's converter can provide the same property if occurrence anchors
are derived from a stable section identity (an explicit or otherwise
edit-stable section ID) plus a section-local ordinal, rather than from a
document-wide counter.
"""
import json
import re

OCCURRENCE = re.compile(r'\sid="(tbk-index-occurrence-[0-9]+)"')
SECTION = re.compile(r'<h[1-6]\b[^>]*\sid="([^"]+)"')
ANY_ID = re.compile(r'\sid="([^"]+)"')


def renames(html):
    """{old anchor: new anchor} for every occurrence anchor."""
    sections = [(m.start(), m.group(1)) for m in SECTION.finditer(html)]
    existing = set(ANY_ID.findall(html))
    out, ordinal = {}, {}
    for match in OCCURRENCE.finditer(html):
        owner = "front"
        for at, section in sections:
            if at > match.start():
                break
            owner = section
        ordinal[owner] = ordinal.get(owner, 0) + 1
        new = f"tbk-ix-{owner}-{ordinal[owner]}"
        if new in existing or new in out.values():
            raise ValueError(f"stable anchor {new} already exists")
        out[match.group(1)] = new
    return out


def apply(html, targets):
    """Return (html, targets) with stable occurrence anchors."""
    names = renames(html)

    def swap(match):
        return match.group(1) + names.get(match.group(2), match.group(2)) + match.group(3)
    html = re.sub(r'((?:\sid|\shref)="#?)(tbk-index-occurrence-[0-9]+)(")', swap, html)
    if re.search(r"tbk-index-occurrence-[0-9]", html):
        raise ValueError("unrewritten occurrence anchor reference")
    entries = []
    for entry in targets["entries"]:
        # Anchors the converter already made section-local (its
        # :tbk-index-anchors: section mode) stay as they are.
        missing = [d for d in entry["destinations"] if d not in names and not d.startswith("tbk-ix-")]
        if missing:
            raise ValueError(f"index destination without an occurrence anchor: {missing[:3]}")
        entries.append(dict(entry, destinations=[names.get(d, d) for d in entry["destinations"]]))
    return html, dict(targets, entries=entries)


def rewrite(path):
    """Apply to ``book.html`` and ``targets.json`` in ``path``; return the rename count."""
    html, targets = (path / "book.html").read_text(), json.loads((path / "targets.json").read_text())
    html, targets = apply(html, targets)
    (path / "book.html").write_text(html)
    (path / "targets.json").write_text(json.dumps(targets, indent=2) + "\n")
    return sum(len(e["destinations"]) for e in targets["entries"])
