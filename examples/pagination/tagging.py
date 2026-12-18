"""Merge the logical structure of unit PDFs into the assembled PDF (PL3).

Concatenating pages keeps only the primary file's structure tree, with
parent-tree keys that no longer match, so assembly used to remove tagging.
This module rebuilds one tree from every unit instead:

* one ``/Document`` element whose kids are the kids of each unit's
  ``/Document`` element, in unit order;
* every structure element and attribute object of each unit copied under a
  new object number, with ``/Pg`` page references and ``/OBJR`` annotation
  references mapped to the assembled pages and annotations;
* one flat parent tree: each unit's keys are offset by the keys of the units
  before it, and the caller offsets page ``/StructParents`` and annotation
  ``/StructParent`` values by the same amount;
* element IDs (``/ID``, used by table ``/Headers`` attributes) prefixed per
  unit, because each unit numbers its nodes from the start, and one flat ID
  tree.

Content on a dropped sentinel page has no assembled page: its marked-content
references are removed, and elements left without kids are removed. Every
step fails closed on structure it does not understand (streams in the
structure, role or class maps that differ between units, nested ID strings).
"""
import base64
import json
import re
import subprocess

REF = re.compile(r"^[0-9]+ [0-9]+ R$")
DROPPED = object()
KNOWN_ROOT = {"/Type", "/K", "/ParentTree", "/ParentTreeNextKey", "/IDTree", "/RoleMap", "/ClassMap"}


def is_ref(value):
    return isinstance(value, str) and REF.match(value) is not None


def tree_items(get, node, key):
    """Flatten a number tree (``/Nums``) or name tree (``/Names``) into pairs."""
    node = get(node)
    out = []
    if key in node:
        flat = get(node[key])
        out += list(zip(flat[0::2], flat[1::2]))
    for kid in get(node.get("/Kids", [])):
        out += tree_items(get, kid, key)
    return out


def kids(objects, element):
    """An element's /K items: a single item, an array, or an indirect array."""
    items = element.get("/K", [])
    if is_ref(items):
        entry = objects["obj:" + items]
        if isinstance(entry.get("value"), list):
            items = entry["value"]
    return items if isinstance(items, list) else [items]


def is_element(objects, item):
    """Whether a /K item is a structure element (indirect or direct)."""
    if is_ref(item):
        entry = objects["obj:" + item]
        item = entry.get("value")
    return isinstance(item, dict) and "/S" in item and item.get("/Type", "/StructElem") == "/StructElem"


def prefixed(text, prefix):
    if not isinstance(text, str) or not text.startswith("u:"):
        raise ValueError(f"unsupported structure element ID {text!r}")
    return "u:" + prefix + text[2:]


def merge(units, graphs, merged, first, alloc):
    """Rebuild one structure tree for the assembled pages.

    ``units`` and ``graphs`` are the unit records and their parsed PDFs,
    ``merged`` the parsed concatenated PDF, ``first`` the first assembled
    page index (1-based) of each unit and ``alloc()`` returns a new object
    reference. Returns (objects, root reference, key offsets, report) where
    ``objects`` maps new references to values for the caller to write.
    """
    objects, offsets = {}, []
    root_ref, doc_ref = alloc(), alloc()
    top, nums, ids = [], [], []
    roles = None
    report = dict(elements=0, dropped_marked_content=0, removed_elements=0, units=len(units))
    next_key = 0
    for u, (unit, graph) in enumerate(zip(units, graphs)):
        root = graph.root
        tree = graph.get(root["/StructTreeRoot"])
        unknown = set(tree) - KNOWN_ROOT
        if unknown:
            raise ValueError(f"{unit['document']}: unsupported structure tree entries {sorted(unknown)}")
        maps = {k: tree.get(k) for k in ("/RoleMap", "/ClassMap")}
        maps = {k: (graph.get(v) if v is not None else None) for k, v in maps.items()}
        if roles is None:
            roles = maps
        elif maps != roles:
            raise ValueError(f"{unit['document']}: role or class map differs between units")
        kept = set(graph.pages[:unit["pages"]])
        page_map, annot_map, dropped = {}, {}, set(graph.pages[unit["pages"]:])
        for p, ref in enumerate(graph.pages):
            annots = graph.get(graph.get(ref).get("/Annots", []))
            if ref not in kept:
                dropped.update(annots)
                continue
            target = merged.pages[first[u] - 1 + p]
            page_map[ref] = target
            assembled = merged.get(merged.get(target).get("/Annots", []))
            if len(annots) != len(assembled):
                raise ValueError(f"{unit['document']}: page {p + 1} annotations differ after concatenation")
            annot_map.update(zip(annots, assembled))
        unit_ids = {key for key, _ in tree_items(graph.get, tree["/IDTree"], "/Names")} if "/IDTree" in tree else set()
        prefix = f"u{u}-"
        copies = {}
        document_ref = tree["/K"]
        document = graph.get(document_ref)
        if not is_ref(document_ref) or not isinstance(document, dict) or document.get("/S") != "/Document":
            raise ValueError(f"{unit['document']}: structure root is not one Document element")
        unit_kids = kids(graph.objects, document)
        direct = [k for k in unit_kids if not is_element(graph.objects, k)]
        # Marked content directly under a unit's Document moves to one element of its own,
        # which then also owns the parent-tree entries that named the unit's Document.
        holder = alloc() if direct else doc_ref

        def copy(value, key=None):
            if is_ref(value):
                if value in page_map:
                    return page_map[value]
                if value in annot_map:
                    return annot_map[value]
                if value in dropped:
                    return DROPPED
                if value == root["/StructTreeRoot"]:
                    return root_ref
                if value == document_ref:
                    return holder
                if value not in copies:
                    entry = graph.objects["obj:" + value]
                    if "value" not in entry:
                        raise ValueError(f"{unit['document']}: stream {value} in the structure tree")
                    copies[value] = alloc()
                    objects[copies[value]] = copy(entry["value"])
                return copies[value]
            if isinstance(value, dict):
                return {k: copy(v, k) for k, v in value.items()}
            if isinstance(value, list):
                return [copy(v, key) for v in value]
            if key in ("/ID", "/Headers") and value in unit_ids:
                return prefixed(value, prefix)
            return value
        if u == 0:
            lang = document.get("/Lang")
        for kid in unit_kids:
            if not is_element(graph.objects, kid):
                if holder not in top:
                    element = {"/Type": "/StructElem", "/S": "/NonStruct", "/P": doc_ref,
                               "/K": [copy(k) for k in direct]}
                    if "/Pg" in document:
                        element["/Pg"] = copy(document["/Pg"])
                    objects[holder] = element
                    top.append(holder)
                continue
            if not is_ref(kid):
                kid_ref = alloc()  # A direct element becomes indirect so that it can be the parent of its kids.
                objects[kid_ref] = dict(copy(kid), **{"/P": doc_ref})
                top.append(kid_ref)
                continue
            new = copy(kid)
            objects[new] = dict(objects[new], **{"/P": doc_ref})
            top.append(new)
        keys = tree_items(graph.get, tree["/ParentTree"], "/Nums")
        # Keys of dropped pages and their annotations have no assembled owner.
        gone = {graph.get(ref).get("/StructParents") for ref in graph.pages[unit["pages"]:]}
        gone |= {graph.get(a).get("/StructParent") for a in dropped if isinstance(graph.get(a), dict)}
        for key, value in keys:
            if key not in gone:
                nums.append((key + next_key, copy(value)))
        for key, value in (tree_items(graph.get, tree["/IDTree"], "/Names") if "/IDTree" in tree else []):
            ids.append((prefixed(key, prefix), copy(value)))
        offsets.append(next_key)
        next_key += max([k for k, _ in keys] + [graph.get(tree.get("/ParentTreeNextKey", 0)) - 1]) + 1
    report["removed_elements"], report["dropped_marked_content"] = prune(objects, top)
    for ref, value in objects.items():
        if isinstance(value, dict) and value.get("/Type") == "/StructElem":
            report["elements"] += 1
    tree = {"/Type": "/StructTreeRoot", "/K": doc_ref, "/ParentTreeNextKey": next_key}
    tree_nums = alloc()
    objects[tree_nums] = {"/Type": "/ParentTree", "/Nums": [x for k, v in sorted(nums) for x in (k, v)]}
    tree["/ParentTree"] = tree_nums
    if ids:
        id_tree = alloc()
        objects[id_tree] = {"/Names": [x for k, v in sorted(ids) for x in (k, v)]}
        tree["/IDTree"] = id_tree
    for k, v in roles.items():
        if v is not None:
            tree[k] = v
    objects[root_ref] = tree
    document = {"/Type": "/StructElem", "/S": "/Document", "/P": root_ref, "/K": top}
    if lang is not None:
        document["/Lang"] = lang
    objects[doc_ref] = document
    # Parent-tree arrays may name removed elements; such entries become null.
    for value in objects.values():
        if isinstance(value, dict) and value.get("/Type") == "/ParentTree":
            value["/Nums"] = [None if is_ref(x) and x not in objects else x for x in value["/Nums"]]
    report["parent_tree_keys"] = next_key
    return objects, root_ref, offsets, report


def prune(objects, top):
    """Remove references to dropped pages and elements left empty; return counts."""
    removed = dropped = 0
    changed = True
    while changed:
        changed = False
        for ref, value in list(objects.items()):
            if not (isinstance(value, dict) and value.get("/Type") == "/StructElem"):
                continue
            items = value.get("/K", [])
            items = items if isinstance(items, list) else [items]
            page_gone = value.get("/Pg") is DROPPED
            keep = []
            for item in items:
                if isinstance(item, int) and page_gone:
                    dropped += 1
                elif isinstance(item, dict) and (item.get("/Pg") is DROPPED or item.get("/Obj") is DROPPED):
                    dropped += 1
                elif is_ref(item) and item not in objects:
                    pass  # A removed element.
                else:
                    keep.append(item)
            if page_gone:
                value = {k: v for k, v in value.items() if k != "/Pg"}
            if not keep:
                del objects[ref]
                removed += 1
                changed = True
                continue
            if len(keep) != len(items) or page_gone:
                value = dict(value, **{"/K": keep})
                changed = True
            objects[ref] = value
    top[:] = [k for k in top if k in objects]
    for value in objects.values():
        if isinstance(value, dict):
            for k, v in list(value.items()):
                if v is DROPPED:
                    raise ValueError(f"unresolved reference to a dropped page in {k}")
    return removed, dropped


def check(pdf):
    """Structural validity of a tagged PDF; returns a report with ``passed``.

    Checks that the catalog is marked and has a structure tree, that every
    page's marked-content IDs resolve through the parent tree to an element
    on that page, that every annotation key resolves to an element with an
    object reference to it, and that every element's parent links back.
    """
    data = json.loads(subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", "--json-key=pages",
                                               "--json-stream-data=inline", "--decode-level=generalized",
                                               str(pdf)]))
    objects = data["qpdf"][1]
    page_refs = [p["object"] for p in data["pages"]]

    def get(value):
        while is_ref(value):
            entry = objects["obj:" + value]
            value = entry["value"] if "value" in entry else entry["stream"]["dict"]
        return value
    root = get(objects["trailer"]["value"]["/Root"])
    findings = []
    if not get(root.get("/MarkInfo", {})).get("/Marked"):
        findings.append("catalog not marked")
    if "/StructTreeRoot" not in root:
        return dict(passed=False, tagged=False, findings=findings + ["no structure tree"])
    tree = get(root["/StructTreeRoot"])

    parent = dict(tree_items(get, tree["/ParentTree"], "/Nums"))
    roles, elements = {}, 0
    seen, todo = set(), [(tree["/K"], root["/StructTreeRoot"])]
    while todo:
        ref, expected = todo.pop()
        if not is_ref(ref) or ref in seen:
            continue
        seen.add(ref)
        element = get(ref)
        elements += 1
        roles[element.get("/S")] = roles.get(element.get("/S"), 0) + 1
        if element.get("/P") != expected:
            findings.append(f"{ref}: parent link")
        for item in kids(objects, element):
            if is_ref(item) and is_element(objects, item):
                todo.append((item, ref))
            elif is_element(objects, item):
                findings.append(f"{ref}: direct structure element")
    marked = 0
    for index, ref in enumerate(page_refs, 1):
        page = get(ref)
        streams = page.get("/Contents", [])
        if is_ref(streams) and "value" in objects["obj:" + streams]:
            streams = objects["obj:" + streams]["value"]
        streams = streams if isinstance(streams, list) else [streams]
        text = "".join(base64.b64decode(objects["obj:" + ref]["stream"].get("data", "")).decode("latin-1")
                       for ref in streams)
        mcids = [int(m) for m in re.findall(r"/MCID\s+([0-9]+)", text)]
        if mcids and "/StructParents" not in page:
            findings.append(f"page {index}: marked content without /StructParents")
            continue
        if not mcids:
            continue
        array = get(parent.get(page["/StructParents"]))
        if not isinstance(array, list):
            findings.append(f"page {index}: no parent tree array")
            continue
        for mcid in mcids:
            marked += 1
            owner = array[mcid] if mcid < len(array) else None
            if not is_ref(owner) or owner not in seen:
                findings.append(f"page {index}: MCID {mcid} has no element")
        for a in get(page.get("/Annots", [])):
            annot = get(a)
            if "/StructParent" in annot:
                owner = parent.get(annot["/StructParent"])
                if not is_ref(owner) or owner not in seen:
                    findings.append(f"page {index}: annotation without element")
    return dict(passed=not findings, tagged=True, findings=findings[:20], finding_count=len(findings),
                elements=elements, marked_content=marked, roles=roles)


MARKED = re.compile(rb"/[A-Za-z][A-Za-z0-9]*\s*<<\s*/MCID\s+[0-9]+\s*>>\s*BDC")
SEMANTIC = ("/H1", "/H2", "/H3", "/Table", "/TR", "/TH", "/TD", "/Figure", "/L", "/LI", "/Lbl", "/Code", "/Aside")


def artifacts(source, out, work):
    """Copy ``source`` with all marked content turned into artifacts.

    Used for the folio sheet: once overlaid, its folios are pagination
    artifacts of the assembled pages, not content of its own discarded
    structure tree, so no marked-content ID may dangle.
    """
    data = json.loads(subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", "--json-key=pages",
                                               "--json-stream-data=inline", "--decode-level=generalized",
                                               str(source)]))
    header, objects = data["qpdf"]
    changed, count = {}, 0
    for page in data["pages"]:
        refs = [page["object"]]
        for ref in page["contents"]:
            entry = objects["obj:" + ref]["stream"]
            text, n = MARKED.subn(b"/Artifact BMC", base64.b64decode(entry.get("data", "")))
            count += n
            stream_dict = {k: v for k, v in entry["dict"].items() if k not in ("/Filter", "/DecodeParms", "/Length")}
            changed["obj:" + ref] = {"stream": {"dict": stream_dict, "data": base64.b64encode(text).decode()}}
        for ref in refs:
            value = dict(objects["obj:" + ref]["value"])
            value.pop("/StructParents", None)
            changed["obj:" + ref] = {"value": value}
    root_ref = objects["trailer"]["value"]["/Root"]
    root = {k: v for k, v in objects["obj:" + root_ref]["value"].items() if k not in ("/StructTreeRoot", "/MarkInfo")}
    changed["obj:" + root_ref] = {"value": root}
    update = work / "artifacts.json"
    update.write_text(json.dumps({"qpdf": [header, changed]}))
    subprocess.run(["qpdf", str(source), f"--update-from-json={update}", str(out)], check=True)
    return count


def compare(candidate, reference, artifact_folios=0):
    """Semantic element counts of a candidate against its control.

    The renderer tags each page's margin boxes (running head, folio) as
    ``/Aside``. With overlaid folios, ``artifact_folios`` pages carry their
    folio as an artifact instead, so the control has that many more.
    """
    a, b = (dict(r.get("roles", {})) for r in (candidate, reference))
    expected = dict(b, **{"/Aside": b.get("/Aside", 0) - artifact_folios})
    differ = {role: [a.get(role, 0), expected.get(role, 0)] for role in SEMANTIC
              if a.get(role, 0) != expected.get(role, 0)}
    return dict(roles_match=not differ, role_differences=differ, control_roles=b, artifact_folios=artifact_folios)


def _unicode_map(text):
    """A ToUnicode CMap's code to text mapping (bfchar and bfrange)."""
    out = {}
    for block in re.findall(r"beginbfchar(.*?)endbfchar", text, re.S):
        for src, dst in re.findall(r"<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>", block):
            out[int(src, 16)] = bytes.fromhex(dst).decode("utf-16-be", "replace")
    for block in re.findall(r"beginbfrange(.*?)endbfrange", text, re.S):
        for lo, hi, dst in re.findall(r"<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>", block):
            base = int(dst, 16)
            for k, code in enumerate(range(int(lo, 16), int(hi, 16) + 1)):
                out[code] = chr(base + k)
    return out


def folio_asides(pdf, expected):
    """The structure subtrees of the folios a monolithic render tags.

    ``expected`` maps each 1-based page whose folio the units build overlaid
    to the folio text it printed there. A page's folio is the /Aside on that
    page whose marked content (decoded through the fonts' ToUnicode maps)
    is exactly that text, whatever its counter style or prefix. Returns, per
    page, the role counts of that subtree.
    """
    data = json.loads(subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", "--json-key=pages",
                                               "--json-stream-data=inline", "--decode-level=generalized",
                                               str(pdf)]))
    objects = data["qpdf"][1]

    def get(value):
        while is_ref(value):
            entry = objects["obj:" + value]
            value = entry["value"] if "value" in entry else entry["stream"]["dict"]
        return value

    def stream(ref):
        return base64.b64decode(objects["obj:" + ref]["stream"].get("data", "")).decode("latin-1")
    page_index = {p["object"]: i for i, p in enumerate(data["pages"], 1)}
    texts = {}  # (page, mcid) -> text
    for page_ref, index in page_index.items():
        page = get(page_ref)
        fonts = get(get(page.get("/Resources", {})).get("/Font", {}))
        cmaps = {}
        for name, ref in fonts.items():
            font = get(ref)
            cmaps[name] = _unicode_map(stream(font["/ToUnicode"])) if is_ref(font.get("/ToUnicode")) else {}
        contents = page.get("/Contents", [])
        contents = contents if isinstance(contents, list) else [contents]
        font, stack = None, []
        for token in re.finditer(r"/([A-Za-z0-9_.+-]+)\s+[0-9.]+\s+Tf|<<\s*/MCID\s+([0-9]+)\s*>>\s*BDC|\bBDC\b|\bBMC\b|\bEMC\b|"
                                 r"<([0-9A-Fa-f]*)>\s*Tj|\[([^\]]*)\]\s*TJ", "".join(stream(c) for c in contents)):
            if token.group(1):
                font = "/" + token.group(1)
            elif token.group(2):
                stack.append(int(token.group(2)))
            elif token.group(0) in ("BDC", "BMC"):
                stack.append(None)
            elif token.group(0) == "EMC":
                if stack:
                    stack.pop()
            else:
                hexes = [token.group(3)] if token.group(3) is not None else re.findall(r"<([0-9A-Fa-f]*)>", token.group(4))
                mcid = next((m for m in reversed(stack) if m is not None), None)
                if mcid is None:
                    continue
                cmap = cmaps.get(font, {})
                for h in hexes:
                    codes = [int(h[k:k + 4], 16) for k in range(0, len(h), 4)]
                    texts[(index, mcid)] = texts.get((index, mcid), "") + "".join(cmap.get(c, "") for c in codes)
    root = get(objects["trailer"]["value"]["/Root"])
    tree = get(root["/StructTreeRoot"])
    out = {}

    def subtree(ref, page):
        """Role counts, text and pages of an element's subtree."""
        element = get(ref)
        page = page_index.get(element.get("/Pg"), page)
        roles, text, pages = {element.get("/S"): 1}, "", set()
        for item in kids(objects, element):
            if is_ref(item) and is_element(objects, item):
                r, t, p = subtree(item, page)
                text, pages = text + t, pages | p
                for k, v in r.items():
                    roles[k] = roles.get(k, 0) + v
            else:
                value = get(item)
                if isinstance(value, int):
                    text += texts.get((page, value), "")
                    pages.add(page)
                elif isinstance(value, dict) and "/MCID" in value:
                    p = page_index.get(value.get("/Pg"), page)
                    text += texts.get((p, value["/MCID"]), "")
                    pages.add(p)
        return roles, text, pages

    def walk(ref, page):
        if not (is_ref(ref) and is_element(objects, ref)):
            return
        element = get(ref)
        page = page_index.get(element.get("/Pg"), page)
        if element.get("/S") == "/Aside":
            roles, text, pages = subtree(ref, page)
            if len(pages) == 1:
                (p,) = pages
                if p in expected and " ".join(text.split()) == expected[p] and p not in out:
                    out[p] = roles
            return
        for item in kids(objects, element):
            walk(item, page)
    top = tree["/K"]
    for item in (top if isinstance(top, list) else [top]):
        walk(item, 0)
    return out
