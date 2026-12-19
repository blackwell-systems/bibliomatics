"""Acceptance of `bibliomatics units render` against a monolithic control (PL3 on the driver).

Given a monolithic CLI control run directory from benchmark.py (with its
converted book.html, stylesheet, image, index targets and book.pdf) and a
persistent workspace (which holds the units render cache across builds),
this:

1. copies the control's converted edition into the workspace and writes the
   units configuration there (render section on the driver);
2. runs `bibliomatics units check`, `units render` and `units verify`;
3. compares the assembled PDF with the control under the PL3 gates: native
   preflight with every print-index entry, the native edition comparison
   (destination names included), the logical anchor comparison and sampled
   and blank-page rasters, and the structure-tree check with the control's
   semantic element counts (one /Aside per page fewer, for the artifact
   folios).

Writes a JSON result; exits nonzero unless every gate passes. Public
synthetic fixture only; run on Actions, not locally.
"""
import argparse
import json
from pathlib import Path
import subprocess
import sys
import time

import benchmark
import edits
import logical
import tagging
import unitdesigns
import viewlaw


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--control", type=Path, required=True, help="monolithic run directory (benchmark run0)")
    parser.add_argument("--viewer-lib", type=Path, required=True)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--workspace", type=Path, required=True, help="units workspace; its cache persists across builds")
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--chapters", type=int, default=8)
    parser.add_argument("--edit", choices=edits.CASES)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--workers", type=int, default=2)
    parser.add_argument("--unit-timeout", type=int, default=300, help="seconds before one unit render fails")
    parser.add_argument("--browsers", type=int, default=1)
    parser.add_argument("--xrefs", choices=("none", "pages"), default="none",
                        help="the control uses the page-number cross-reference design (declares its page references)")
    parser.add_argument("--units-design", default="", help="the control's PL3 unit designs (comma-separated)")
    parser.add_argument("--max-iterations", type=int, default=4)
    parser.add_argument("--expect-fallback", action="store_true",
                        help="require a recorded monolithic fallback instead of a units build")
    parser.add_argument("--expect-refusal", help="require units render to refuse with this message")
    parser.add_argument("--min-changed-rounds", type=int, default=0,
                        help="require at least this many reconciliation rounds that changed a unit")
    parser.add_argument("--previous-manifest", type=Path,
                        help="the manifest of an earlier passing build of the same workspace (its units.pdf beside it): "
                             "check targeted verification (#54 item 6) of this build against it")
    parser.add_argument("--check-scope", choices=["full", "changed", "both"], default="full",
                        help="render.check_scope: changed checks only what differs from the previous build (draft; "
                             "units verify must refuse it), both also runs the full checks and requires agreement")
    parser.add_argument("--expect-targeted", type=int,
                        help="with --previous-manifest: require exactly this many targeted pages (0 for an unchanged rebuild)")
    args = parser.parse_args()
    run, out, ws = args.control.resolve(), args.out.resolve(), args.workspace.resolve()
    out.mkdir(parents=True)
    ws.mkdir(parents=True, exist_ok=True)
    for name in ("book.html", "layout.css", "pulse.svg"):
        (ws / name).write_bytes((run / name).read_bytes())
    tool = str(benchmark.TOOL)
    config = dict(schema_version=1, entry="book.html", split=dict(by="part", isolate_index=True),
                  running_strings=[dict(name="instrument", **{"from": "h2"})], local_counters=["station"],
                  render=dict(viewer_lib=str(args.viewer_lib.resolve()), browser=str(args.browser.resolve()),
                              output="units.pdf", cache="cache", port=args.port,
                              workers=args.workers, timeout_seconds=args.unit_timeout, browsers=args.browsers, max_iterations=args.max_iterations,
                              check_scope=args.check_scope))
    if args.xrefs == "pages":
        config["page_references"] = [".pageref a::after", ".tbk-digit-box a::after"]
    config.update(unitdesigns.config(unitdesigns.parse(args.units_design)))
    config_path = ws / "units.json"
    config_path.write_text(json.dumps(config, indent=2) + "\n")
    result = dict(schema_version=1, control=str(run), edit=args.edit, gates={}, passed=False)

    def gate(name, ok, **detail):
        result["gates"][name] = dict(passed=bool(ok), **detail)

    try:
        check = subprocess.run([tool, "units", "check", "--config", str(config_path), "--report", str(out / "contract.json")],
                               capture_output=True, text=True)
        gate("contract", check.returncode == 0, exit=check.returncode)
        begin = time.monotonic()
        render = subprocess.run([tool, "units", "render", "--config", str(config_path), "--manifest", str(out / "manifest.json")],
                                capture_output=True, text=True)
        result["render_seconds"] = time.monotonic() - begin
        (out / "render.log").write_text(render.stdout + render.stderr)
        if args.expect_refusal:
            refused = render.returncode != 0 and args.expect_refusal in (render.stdout + render.stderr)
            gate("refusal", refused, exit=render.returncode, expected=args.expect_refusal)
            result["passed"] = refused
            return result
        gate("render", render.returncode == 0, exit=render.returncode)
        if render.returncode != 0:
            return result
        manifest = json.loads((out / "manifest.json").read_text())
        result["manifest"] = {k: manifest.get(k) for k in ("pages", "iterations", "fallback", "gates", "seconds", "browser", "reused",
                                                           "folio_pages", "assembly")}
        result["units"] = [{k: u.get(k) for k in ("name", "kind", "pages", "start", "status", "elapsed_ms",
                                                   "impact_links", "impact_ms")} for u in manifest["units"]]
        result["rendered"] = sorted(u["name"] for u in manifest["units"] if u["status"] == "rendered")
        result["reasons"] = {u["name"]: u.get("reasons", []) for u in manifest["units"] if u["status"] == "rendered"}
        gate("explained", not manifest.get("unexplained"), unexplained=manifest.get("unexplained") or [])
        changed = sum(1 for it in manifest.get("iterations") or [] if it.get("changed"))
        if args.expect_fallback:
            gate("fallback", manifest.get("fallback") is not None, fallback=manifest.get("fallback"))
        else:
            gate("reconcile", manifest.get("fallback") is None and changed >= args.min_changed_rounds,
                 changed_rounds=changed, fallback=manifest.get("fallback"))
        verify = subprocess.run([tool, "units", "verify", "--config", str(config_path), "--manifest", str(out / "manifest.json")],
                                capture_output=True, text=True)
        if args.check_scope == "changed":
            # A draft's scoped checks: verify must refuse the manifest.
            gate("verify", verify.returncode != 0 and "scoped" in verify.stdout + verify.stderr, exit=verify.returncode)
        else:
            gate("verify", verify.returncode == 0, exit=verify.returncode)
        if args.check_scope != "full":
            scopes = manifest.get("check_scopes") or []
            changed = [r for r in scopes if r.get("scope") == "changed"]
            ok = manifest.get("check_scope") == args.check_scope and len(changed) == len(scopes) > 0
            if args.check_scope == "both":
                ok = ok and all(r.get("agreed") is True for r in scopes)
            gate("check-scope", ok, scopes=[{k: r.get(k) for k in ("appearance", "scope", "reason", "pages", "agreed", "full_checks")} for r in scopes])
        pdf, control = ws / "units.pdf", run / "book.pdf"
        (out / "units.pdf").write_bytes(pdf.read_bytes())
        folios = 0 if manifest.get("fallback") else manifest.get("folio_pages")
        printed = {} if manifest.get("fallback") else overlaid_folios(manifest)
        for name, g in output_gates(tool, pdf, control, run / "targets.json", args.chapters, args.edit, args.port,
                                    out, folios, printed=printed,
                                    extra_terms=unitdesigns.terms(unitdesigns.parse(args.units_design)),
                                    manifest=manifest).items():
            result["gates"][name] = g
        if args.previous_manifest:
            g = targeted_gate(tool, out / "manifest.json", args.previous_manifest.resolve(), pdf, control, out)
            if args.expect_targeted is not None:
                g["expected_targeted"] = args.expect_targeted
                g["passed"] = g["passed"] and g.get("targeted") == args.expect_targeted
            result["gates"]["targeted"] = g
        result["passed"] = all(g["passed"] for g in result["gates"].values())
        return result
    finally:
        (out / "result.json").write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")


def targeted_gate(tool, manifest, previous, pdf, control, out, appearance=None, previous_pdf=None):
    """Targeted verification of this build against an earlier one (#54 item 6).

    `units pages` must target every page whose raster differs from the
    earlier build's output (a full visual comparison of the two outputs
    finds them), and visual --pages against the control must give, for
    every targeted page, the full comparison's entry. With ``appearance``,
    the selection is that appearance's and ``previous_pdf`` its earlier
    output (default: the earlier build's units.pdf).
    """
    selection = out / "targeted-pages.json"
    out.mkdir(parents=True, exist_ok=True)
    extra = ["--appearance", appearance] if appearance else []
    p = subprocess.run([tool, "units", "pages", "--manifest", str(manifest), "--previous", str(previous),
                        *extra, "--out", str(selection)], capture_output=True, text=True)
    if p.returncode != 0:
        return dict(passed=False, exit=p.returncode, error=p.stderr[-2000:])
    pages = json.loads(selection.read_text())
    targeted = set(pages["pages"])

    def visual(reference, candidate, name, extra=()):
        path = out / f"{name}.json"
        begin = time.monotonic()
        subprocess.run([tool, "visual", "--reference", str(reference), "--candidate", str(candidate), "--dpi", "96",
                        *extra, "--report", str(path)], capture_output=True, text=True)
        return json.loads(path.read_text()), round(time.monotonic() - begin, 2)

    # Pages whose raster changed since the earlier build.
    since, since_seconds = visual(previous_pdf or previous.parent / "units.pdf", pdf, "visual-since-previous")
    changed = sorted(pg["page"] for pg in since["pages"] if not pg["same_dimensions"] or pg["changed_pixels"])
    changed += list(range(len(since["pages"]) + 1, since["candidate_pages"] + 1))
    missed = sorted(set(changed) - targeted)
    # Targeted against the control equals full against the control.
    full, full_seconds = visual(control, pdf, "visual-full")
    part, part_seconds = visual(control, pdf, "visual-targeted", ("--pages", str(selection)))
    by_page = {pg["page"]: pg for pg in full["pages"]}
    unequal = [pg["page"] for pg in part["pages"] if pg != by_page.get(pg["page"])]
    want = sorted(pg for pg in targeted if pg in by_page)
    ok = (not missed and not unequal and part.get("scope") == "targeted" and full.get("scope") == "full"
          and [pg["page"] for pg in part["pages"]] == want)
    return dict(passed=ok, targeted=len(targeted), total=pages["total_pages"], ranges=pages["ranges"][:20],
                changed_since_previous=len(changed), missed=missed[:20], unequal=unequal[:20],
                seconds=dict(full=full_seconds, targeted=part_seconds, since_previous=since_seconds))


def overlaid_folios(manifest):
    """The folio each page of a units build printed: page -> text.

    Built from the manifest (each unit's start, pages and unnumbered pages);
    the units contract prints the continuous decimal page number.
    """
    out = {}
    for unit in manifest.get("units") or []:
        unnumbered = set(unit.get("unnumbered") or [])
        for k in range(unit["pages"]):
            if k + 1 not in unnumbered:
                out[unit["start"] + k] = str(unit["start"] + k)
    return out


def output_gates(tool, pdf, control, targets_path, chapters, edit, port, out, folios=None, nonstruct=True,
                 printed=None, extra_terms=(), manifest=None):
    """The PL3 gates of one assembled output against its monolithic control.

    ``folios`` is the number of pages whose folio is an overlaid artifact
    (0 for a monolithic fallback; None means every page).
    """
    gates = {}

    def gate(name, ok, **detail):
        gates[name] = dict(passed=bool(ok), **detail)

    out.mkdir(parents=True, exist_ok=True)
    text = subprocess.check_output(["pdftotext", "-layout", str(pdf), "-"], text=True).split("\f")
    text.pop()
    targets = json.loads(Path(targets_path).read_text())
    names = logical.destinations(pdf)
    terms = sorted(edits.terms(chapters, edit) + list(extra_terms), key=str.lower)
    manifest_path = out / "preflight-manifest.json"
    benchmark.save(manifest_path, benchmark.expectations(text, targets, port, names, chapters, 1, terms))
    preflight = subprocess.run([tool, "pdf-verify", "--input", str(pdf), "--manifest", str(manifest_path),
                                "--report", str(out / "preflight.json")], capture_output=True, text=True)
    gate("preflight", preflight.returncode == 0, exit=preflight.returncode)
    status = subprocess.run([tool, "pdf-compare", "--mode", "edition", "--reference", str(control), "--candidate", str(pdf),
                             "--report", str(out / "edition.json")]).returncode
    edition = json.loads((out / "edition.json").read_text())
    gate("edition", status == 0, findings=[f["rule"] for f in edition["findings"]][:10])
    compared = logical.compare(control, pdf, edition, out / "raster")
    logical.save(out / "logical.json", compared)
    gate("logical", compared["passed"], findings=[f["rule"] for f in compared["findings"]])
    tags = tagging.check(pdf)
    # Overlaid folios are artifacts; a monolithic fallback keeps the renderer's tagged folios.
    tags.update(tagging.compare(tags, tagging.check(control), len(text) if folios is None else folios))
    gate("tagging", tags["passed"] and tags["roles_match"], differences=tags["role_differences"])
    # Every structure role, /NonStruct groupings included (unless nonstruct
    # is False), must equal the control's, except that each overlaid folio is
    # an artifact: exactly the control's folio /Aside subtree is absent on
    # every page whose folio is overlaid (identified by its marked content
    # showing the page number), and the number of such pages must be the
    # number of overlaid folios.
    got = dict(tags.get("roles", {}))
    want = dict(tagging.check(control).get("roles", {}))
    overlaid = len(text) if folios is None else folios
    if printed is None:
        printed = {p: str(p) for p in range(1, len(text) + 1)} if folios != 0 else {}
    folio_trees = tagging.folio_asides(control, printed) if printed else {}
    for roles in folio_trees.values():
        for role, n in roles.items():
            want[role] = want.get(role, 0) - n
    differ = {r: [got.get(r, 0), want.get(r, 0)] for r in sorted(set(got) | set(want))
              if got.get(r, 0) != want.get(r, 0) and (nonstruct or r != "/NonStruct")}
    gate("roles-all", not differ and len(folio_trees) == overlaid and set(folio_trees) == set(printed), differences=differ,
         folio_subtrees=len(folio_trees), overlaid_folios=overlaid,
         nonstruct=[got.get("/NonStruct", 0), want.get("/NonStruct", 0)])
    # Every named destination (by anchor) has the control's page and view
    # exactly, the document outline (titles, target anchors, pages and views,
    # nesting) and the catalog's entries equal the control's.
    mine_d, theirs_d = destinations(pdf), destinations(control)
    differ_d = [[a, mine_d.get(a), theirs_d.get(a)] for a in sorted(set(mine_d) | set(theirs_d)) if mine_d.get(a) != theirs_d.get(a)]
    gate("destinations", not differ_d, count=[len(mine_d), len(theirs_d)], differences=len(differ_d), sample=differ_d[:5])
    mine, theirs = document_outline(pdf), document_outline(control)
    gate("outline", mine == theirs, entries=[len(mine), len(theirs)],
         first_difference=next(([a, b] for a, b in zip(mine + [None] * len(theirs), theirs + [None] * len(mine)) if a != b), None))
    keys = [catalog_keys(pdf), catalog_keys(control)]
    gate("catalog", keys[0] == keys[1], keys=keys)
    # The view law (viewlaw.py) applied to the control's own destinations,
    # from the tops the units build measured, must give the control's tops
    # exactly: the renderer still snaps as assembly assumes. Every /XYZ
    # destination but the document's own must have a measured top.
    if manifest is not None and not manifest.get("fallback"):
        measured = viewlaw.unit_targets(manifest)
        base = theirs_d[""][1][2]
        paper = viewlaw.paper(page_heights(control))
        missing, wrong, checked, outside = [], [], 0, 0
        for anchor, (page, view) in sorted(theirs_d.items()):
            if anchor == "" or view[0] != "/XYZ":
                continue
            if anchor not in measured:
                missing.append(anchor)
                continue
            want = viewlaw.top(float(base), measured[anchor], page - 1, paper)
            if want is None:
                outside += 1  # beyond the law's range: units render refuses the build
                continue
            checked += 1
            if want != view[2]:
                wrong.append([anchor, page, view[2], want])
        gate("view-law", not missing and not wrong and not outside, checked=checked, outside_range=outside, missing=missing[:5],
             wrong=len(wrong), sample=wrong[:5])
    return gates


def page_heights(pdf):
    """Each page's media box height in points."""
    get, _, pages = _graph(pdf)
    out = []
    for ref in sorted(pages, key=pages.get):
        node = get(ref)
        while "/MediaBox" not in node and "/Parent" in node:
            node = get(node["/Parent"])
        box = get(node["/MediaBox"])
        out.append(float(box[3]) - float(box[1]))
    return out


def _graph(pdf):
    data = json.loads(subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", "--json-key=pages",
                                               "--json-stream-data=none", str(pdf)]))
    objects = data["qpdf"][1]
    pages = {p["object"]: i + 1 for i, p in enumerate(data["pages"])}

    def get(ref):
        return objects.get("obj:" + ref, {}).get("value") if isinstance(ref, str) and ref.endswith(" R") else ref
    return get, get(objects["trailer"]["value"]["/Root"]), pages


def catalog_keys(pdf):
    """The document catalog's entry names."""
    _, root, _ = _graph(pdf)
    return sorted(root)


def _anchor(name):
    """The fragment of a renderer destination name (viv-id- escaped URL)."""
    text = name.lstrip("/")
    text = text[len("viv-id-"):] if text.startswith("viv-id-") else text
    out, i = [], 0
    while i < len(text):
        if text[i] == ":" and i + 5 <= len(text):
            out.append(chr(int(text[i + 1:i + 5], 16)))
            i += 5
        else:
            out.append(text[i])
            i += 1
    return "".join(out).split("#", 1)[-1]


def destinations(pdf):
    """{anchor: (page, view)} of the named destinations, the view exactly as written."""
    get, root, pages = _graph(pdf)
    out = {}
    for name, value in (get(root.get("/Dests")) or {}).items():
        value = get(value)
        if isinstance(value, dict):
            value = get(value.get("/D"))
        out[_anchor(name)] = (pages.get(value[0]), tuple(str(x) for x in value[1:]))
    return out


def document_outline(pdf):
    """[(depth, title, anchor, page, view, count)] of the outline in order."""
    get, root, pages = _graph(pdf)
    dests = get(root.get("/Dests")) or {}
    out = []

    def walk(ref, depth):
        seen = 0
        while ref and seen < 100000:
            seen += 1
            item = get(ref)
            name = get(item.get("/Dest"))
            page, view = None, None
            if isinstance(name, str):
                target = get(dests.get(name))
                if isinstance(target, dict):
                    target = get(target.get("/D"))
                page = pages.get(target[0]) if target else None
                view = tuple(str(x) for x in target[1:]) if target else None
                name = _anchor(name)
            out.append((depth, item.get("/Title"), name, page, view, item.get("/Count")))
            if item.get("/First"):
                walk(item["/First"], depth + 1)
            ref = item.get("/Next")
    outline = get(root.get("/Outlines"))
    if outline:
        walk(outline.get("/First"), 0)
    return out


if __name__ == "__main__":
    sys.exit(0 if main()["passed"] else 1)
