"""Assemble independently rendered layout units into one PDF (PL2 prototype).

Each unit is one spine item rendered as its own publication. Its PDF names
destinations after its own served URL, links to anchors in other units as
external ``/URI`` actions, and only the front-matter unit carries the
outline (built by the CLI from the contents, with bare anchor names).
Assembly concatenates the kept pages with qpdf and then rewrites document
structure through ``qpdf --update-from-json``:

* one ``/Dests`` dictionary for every unit destination, renamed as if the
  whole book were one document at ``document_url``;
* every link to a unit document, whether a renamed destination or a
  cross-unit ``/URI``, becomes a ``/Dest`` to that name;
* outline entries point to the same names;
* when every unit is tagged, one structure tree is rebuilt from all of them
  (``tagging.py``) and page and annotation parent-tree keys are offset to
  match; when no unit is tagged the result is untagged. Mixed input is
  refused.

Every rewrite fails closed: an unknown anchor, a destination on a dropped
page, a second outline or unsupported catalog state is an error. Python
standard library and the qpdf CLI only.
"""
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess
import urllib.parse

import tagging

PREFIX = "viv-id-"
SAFE = frozenset("-_abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
# Catalog entries this prototype understands. Anything else is refused.
CATALOG = {"/Type", "/Pages", "/Dests", "/Outlines", "/Lang", "/MarkInfo",
           "/StructTreeRoot", "/ViewerPreferences"}


def encode(url):
    """Vivliostyle's destination name for a URL.

    Core 2.45.1 ``transformFragment`` (epub.ts lines 939-943) prefixes
    ``viv-id-`` to ``escapeNameStrToHex(url, ":")`` (base.ts lines 632-636),
    which replaces every UTF-16 code unit outside ``[-a-zA-Z0-9_]`` with a
    colon and four lowercase hex digits.
    """
    units = url.encode("utf-16-be")
    out = []
    for i in range(0, len(units), 2):
        code = int.from_bytes(units[i:i+2], "big")
        ch = chr(code) if code < 0xD800 or code > 0xDFFF else None
        out.append(ch if ch in SAFE else f":{code:04x}")
    return PREFIX + "".join(out)


def decode(name):
    """Return (document URL, fragment) for a renderer destination name."""
    if not name.startswith(PREFIX):
        raise ValueError(f"not a renderer destination name: {name}")
    text, units, i = name[len(PREFIX):], bytearray(), 0
    while i < len(text):
        if text[i] == ":":
            units += int(text[i+1:i+5], 16).to_bytes(2, "big")
            i += 5
        else:
            units += text[i].encode("utf-16-be")
            i += 1
    url = units.decode("utf-16-be")
    document, _, fragment = url.partition("#")
    return document, fragment


def document_of(url):
    """The document file name a served URL addresses."""
    return urllib.parse.urlsplit(url).path.rsplit("/", 1)[-1]


def starts(lengths):
    """Physical start page of each unit from the kept page counts.

    Every unit starts on a recto (its first element has a forced right
    break), so every start must be odd. A non-final unit therefore needs an
    even kept length, including any blank it rendered before its sentinel.
    """
    out, page = [], 1
    for n in lengths:
        if n < 1:
            raise ValueError("unit without pages")
        if page % 2 == 0:
            raise ValueError(f"unit would start on verso page {page}")
        out.append(page)
        page += n
    return out


def padded(lengths):
    """Kept lengths if each non-final odd unit gained one trailing blank."""
    return [n + n % 2 for n in lengths[:-1]] + lengths[-1:]


def qpdf_json(pdf):
    out = subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", "--json-key=pages",
                                   "--json-stream-data=none", str(pdf)])
    data = json.loads(out)
    header, objects = data["qpdf"]
    return header, objects, [p["object"] for p in data["pages"]]


class Graph:
    """Read access to a qpdf JSON v2 object graph."""

    def __init__(self, pdf):
        self.header, self.objects, self.pages = qpdf_json(pdf)
        self.index = {ref: i for i, ref in enumerate(self.pages)}

    def get(self, value):
        seen = 0
        while isinstance(value, str) and value.endswith(" R"):
            entry = self.objects["obj:" + value]
            value = entry["value"] if "value" in entry else entry["stream"]["dict"]
            seen += 1
            if seen > 32:
                raise ValueError("cyclic object reference")
        return value

    @property
    def root_ref(self):
        return self.objects["trailer"]["value"]["/Root"]

    @property
    def root(self):
        return self.get(self.root_ref)


def unit_destinations(graph):
    """{name: (page index, view)} from the catalog /Dests dictionary."""
    root = graph.root
    if "/Names" in root and "/Dests" in graph.get(root["/Names"]):
        raise ValueError("name-tree destinations are not supported")
    out = {}
    for key, value in graph.get(root.get("/Dests", {})).items():
        value = graph.get(value)
        if isinstance(value, dict):
            value = graph.get(value["/D"])
        page = graph.index.get(value[0])
        if page is None:
            raise ValueError(f"destination {key} is not on a page")
        out[key[1:]] = (page, value[1:])
    return out


def text(value):
    if not isinstance(value, str) or not value.startswith("u:"):
        raise ValueError("unsupported PDF string encoding")
    return value[2:]


def assemble(units, out, document_url, work, check=True):
    """Concatenate unit PDFs and rewrite destinations, links and outline.

    ``units`` lists dicts with ``pdf`` (path), ``document`` (the spine item
    file the unit renders, e.g. ``part1.html``) and ``pages`` (how many
    leading pages to keep, dropping an end sentinel page). The first unit is
    the primary file: its metadata, language and viewer preferences are kept.
    Returns a report of everything that was rewritten.
    """
    work = Path(work)
    documents = [u["document"] for u in units]
    if len(set(documents)) != len(documents):
        raise ValueError("duplicate unit document")
    with ThreadPoolExecutor(max_workers=4) as pool:  # One qpdf process per unit.
        graphs = list(pool.map(lambda u: Graph(u["pdf"]), units))
    lengths = [u["pages"] for u in units]
    first = starts(lengths)
    for unit, graph in zip(units, graphs):
        if not 1 <= unit["pages"] <= len(graph.pages):
            raise ValueError(f"{unit['document']}: cannot keep {unit['pages']} pages")
        unsupported = set(graph.root) - CATALOG
        if unsupported:
            raise ValueError(f"{unit['document']}: unsupported catalog entries {sorted(unsupported)}")
    if any("/Outlines" in g.root for g in graphs[1:]):
        raise ValueError("only the first unit may carry an outline")
    marked = ["/StructTreeRoot" in g.root for g in graphs]
    if any(marked) and not all(marked):
        raise ValueError("some units are tagged and some are not")
    tagged = all(marked)

    # Global destinations, named as one document at document_url.
    anchors, names = {}, {}
    for i, (unit, graph) in enumerate(zip(units, graphs)):
        for name, (page, view) in unit_destinations(graph).items():
            if name == "":
                if i == 0:
                    names[""] = (first[0] - 1 + page, view)
                continue
            source, anchor = decode(name)
            if document_of(source) != unit["document"]:
                raise ValueError(f"{unit['document']}: destination for another document: {name}")
            if page >= unit["pages"]:
                raise ValueError(f"{unit['document']}: destination {anchor} on a dropped page")
            if anchor in anchors:
                raise ValueError(f"anchor {anchor} has destinations in two units")
            target = encode(f"{document_url}#{anchor}")
            anchors[anchor] = target
            names[target] = (first[i] - 1 + page, view)

    def resolve(url):
        """Global name for a link URL that addresses a unit document."""
        if document_of(url.partition("#")[0]) not in documents:
            return None
        fragment = urllib.parse.unquote(url.partition("#")[2])
        if fragment not in anchors:
            raise ValueError(f"link to {url} has no destination in its unit")
        return anchors[fragment]

    stage = work / "stage.pdf"
    pages = []
    for unit in units:
        pages += [str(unit["pdf"]), f"1-{unit['pages']}"]
    subprocess.run(["qpdf", str(units[0]["pdf"]), "--pages", *pages, "--", str(stage)], check=True)
    merged = Graph(stage)
    if len(merged.pages) != sum(lengths):
        raise ValueError("concatenated page count differs from the kept pages")

    changed = {}
    report = dict(pages=len(merged.pages), starts=first, destinations=len(names),
                  links=dict(renamed=0, cross_unit=0, external=0), outline_items=0,
                  structure_removed=False, tagged=tagged)
    next_id = merged.header["maxobjectid"] + 1

    def alloc():
        nonlocal next_id
        next_id += 1
        return f"{next_id - 1} 0 R"

    def put(ref, value):
        changed["obj:" + ref] = {"value": value}

    if tagged:
        objects, struct_root, offsets, report["structure"] = tagging.merge(units, graphs, merged, first, alloc)
        for ref, value in objects.items():
            put(ref, value)
        owner = [u for u, n in enumerate(lengths) for _ in range(n)]

    def rekey(value, i):
        """The assembled parent-tree key of a unit-local key on assembled page ``i``."""
        return value + offsets[owner[i]]

    for i, ref in enumerate(merged.pages):
        page = dict(merged.get(ref))
        if tagged and "/StructParents" in page:
            page["/StructParents"] = rekey(page["/StructParents"], i)
        elif page.pop("/StructParents", None) is not None:
            report["structure_removed"] = True
        put(ref, page)
        annots = merged.get(page.get("/Annots", []))
        if isinstance(page.get("/Annots"), str):
            raise ValueError("indirect annotation arrays are not supported")
        for a in annots:
            if not isinstance(a, str):
                raise ValueError("inline annotations are not supported")
            annot = dict(merged.get(a))
            if tagged and "/StructParent" in annot:
                annot["/StructParent"] = rekey(annot["/StructParent"], i)
            else:
                annot.pop("/StructParent", None)
            if annot.get("/Subtype") == "/Link":
                if "/Dest" in annot and "/A" in annot:
                    raise ValueError(f"page {i+1}: link has both a destination and an action")
                if "/Dest" in annot:
                    dest = merged.get(annot["/Dest"])
                    if not isinstance(dest, str) or not dest.startswith("/"):
                        raise ValueError(f"page {i+1}: unsupported link destination")
                    source, fragment = decode(dest[1:])
                    target = resolve(f"{source}#{fragment}")
                    if target is None:
                        raise ValueError(f"page {i+1}: destination outside the units: {dest}")
                    annot["/Dest"] = "/" + target
                    report["links"]["renamed"] += 1
                elif "/A" in annot:
                    action = merged.get(annot["/A"])
                    if action.get("/S") == "/URI":
                        target = resolve(text(merged.get(action["/URI"])))
                        if target is None:
                            report["links"]["external"] += 1
                        else:
                            del annot["/A"]
                            annot["/Dest"] = "/" + target
                            report["links"]["cross_unit"] += 1
            put(a, annot)

    root = dict(merged.root)
    if tagged:
        root["/StructTreeRoot"] = struct_root
        root["/MarkInfo"] = {"/Type": "/MarkInfo", "/Marked": True}
    else:
        for key in ("/StructTreeRoot", "/MarkInfo"):
            if root.pop(key, None) is not None:
                report["structure_removed"] = True
    dests = {}
    for name, (page, view) in sorted(names.items()):
        dests["/" + name] = [merged.pages[page], *view]
    dests_ref = alloc()
    changed["obj:" + dests_ref] = {"value": dests}
    root["/Dests"] = dests_ref

    if "/Outlines" in root:
        def walk(ref):
            while ref:
                item = dict(merged.get(ref))
                if "/A" in item or "/Dest" not in item:
                    raise ValueError("unsupported outline entry")
                name = merged.get(item["/Dest"])[1:]
                anchor = decode(name)[1] if name.startswith(PREFIX) else urllib.parse.unquote(name)
                if anchor not in anchors:
                    raise ValueError(f"outline entry for unknown anchor {anchor}")
                item["/Dest"] = "/" + anchors[anchor]
                put(ref, item)
                report["outline_items"] += 1
                if "/First" in item:
                    walk(item["/First"])
                ref = item.get("/Next")
        walk(merged.get(root["/Outlines"]).get("/First"))
    put(merged.root_ref, root)

    update = work / "assemble.json"
    update.write_text(json.dumps({"qpdf": [merged.header, changed]}))
    subprocess.run(["qpdf", str(stage), f"--update-from-json={update}", str(out)], check=True)
    if check:  # A caller that rewrites the file again checks the final file instead.
        subprocess.run(["qpdf", "--check", str(out)], check=True, stdout=subprocess.DEVNULL)
    return report
