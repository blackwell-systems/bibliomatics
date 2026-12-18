"""Compare two renders by logical anchor rather than renderer destination name.

Vivliostyle names each destination after the served document URL, so the same
anchor has a different name when the publication has several spine items.
This comparison maps each name to its logical anchor (the text after the
encoded '#') and requires the same physical page for every anchor. It does not
replace the native edition comparison, which is still recorded unchanged.
"""
import hashlib
import json
import re
import subprocess

FRAGMENT = ":0023"
START = "(publication start)"
# Same row grammar as the native verifier's destination parser.
DEST = re.compile(r'^\s*([0-9]+)\s+\[[^\]]*\]\s+"([^"]*)"\s*$')


def destinations(pdf):
    out = subprocess.check_output(["pdfinfo", "-dests", str(pdf)], text=True, stderr=subprocess.DEVNULL)
    return parse(out)


def parse(text):
    """Return {name: page} from pdfinfo -dests output; reject unknown rows."""
    lines = text.strip().splitlines()
    if not lines or not lines[0].strip().startswith("Page") or "Destination" not in lines[0]:
        raise ValueError("unrecognized pdfinfo -dests output")
    names = {}
    for line in lines[1:]:
        if not line.strip():
            continue
        match = DEST.match(line)
        if not match or match.group(2) in names:
            raise ValueError("unrecognized or duplicate named destination row")
        names[match.group(2)] = int(match.group(1))
    return names


def logical(names):
    """Map anchors to pages; reject ambiguous or unnamed destinations."""
    anchors, documents = {}, {}
    for name, page in names.items():
        if name == "":
            # The renderer names the publication start with an empty string.
            anchors[START] = page
            documents[START] = ""
            continue
        if FRAGMENT not in name:
            raise ValueError(f"destination without fragment: {name}")
        document, anchor = name.rsplit(FRAGMENT, 1)
        if anchor in anchors:
            raise ValueError(f"ambiguous logical anchor: {anchor}")
        anchors[anchor] = page
        documents[anchor] = document
    return anchors, documents


def raster(pdf, pages, scratch):
    """SHA-256 of grayscale renders of selected pages at a fixed resolution."""
    digests = {}
    scratch.mkdir(parents=True, exist_ok=True)
    for page in pages:
        out = scratch / f"raster-{page}"
        subprocess.run(["pdftoppm", "-f", str(page), "-l", str(page), "-r", "50", "-gray",
                        "-singlefile", str(pdf), str(out)], check=True)
        digests[page] = hashlib.sha256(out.with_suffix(".pgm").read_bytes()).hexdigest()
    return digests


def compare(reference, candidate, edition, scratch):
    """Return a logical equivalence record for a candidate against a control."""
    ref_names, cand_names = destinations(reference), destinations(candidate)
    ref, ref_docs = logical(ref_names)
    cand, cand_docs = logical(cand_names)
    findings = []
    missing, extra = sorted(ref.keys() - cand.keys()), sorted(cand.keys() - ref.keys())
    moved = sorted(a for a in ref.keys() & cand.keys() if ref[a] != cand[a])
    if missing:
        findings.append(dict(rule="missing-anchors", count=len(missing), sample=missing[:10]))
    if extra:
        findings.append(dict(rule="extra-anchors", count=len(extra), sample=extra[:10]))
    if moved:
        findings.append(dict(rule="moved-anchors", count=len(moved),
                             sample=[dict(anchor=a, reference=ref[a], candidate=cand[a]) for a in moved[:10]]))
    # Destination names are expected to differ; every other edition finding counts.
    other = [f for f in edition["findings"] if f["rule"] != "named-destinations"]
    findings.extend(dict(rule="edition-" + f["rule"], page=f.get("page"), message=f["message"]) for f in other)
    pages = len(edition["reference"]["pages"])
    # Also every page with no extracted text: blank pages differ only in paint
    # (for example a missing page background), which text comparison cannot see.
    empty = {i for side in ("reference", "candidate") for i, page in enumerate(edition[side]["pages"], 1)
             if page["words"] == 0 and i <= pages}
    sample = sorted({1, 2, max(1, pages // 2), pages} | {p for p in ref.values()} | empty)
    if len(edition["candidate"]["pages"]) == pages:
        a = raster(reference, sample, scratch / "ref")
        b = raster(candidate, sample, scratch / "cand")
        differ = [p for p in sample if a[p] != b[p]]
        if differ:
            findings.append(dict(rule="raster", count=len(differ), pages=differ[:20]))
    else:
        sample = []
    return dict(schema_version=1, passed=not findings, findings=findings, anchors=len(ref),
                raster_pages=sample, edition_findings=[f["rule"] for f in edition["findings"]],
                reference_documents=sorted(set(ref_docs.values())),
                candidate_documents=sorted(set(cand_docs.values())))


def save(path, data):
    path.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n")
