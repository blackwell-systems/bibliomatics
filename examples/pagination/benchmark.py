"""Sequential PL0 reference. Run from a clean checkout with trusted tools."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import shutil
import json
import os
from pathlib import Path
import platform
import re
import signal
import statistics
import subprocess
import time

LAYOUTS = ("monolithic", "manifest", "spine", "spine-strings", "spine-reconciled", "spine-spliced", "units",
           "units-assembled")

from fixture import BLANK_FOLIOS, HERE, SCALES, SHAPES, THEMES, generate, index_terms
import designs
import edits
import incremental
import logical
import partition
import processes
import profile_run
import stableids
import tagging
from profile_run import measure
import unitplan
import unitdesigns
import xrefs

ROOT = HERE.parents[1]
TOOL = ROOT / "build/bibliomatics"
# Selectable pinned renderer installations; 11.3.3 is the hosted baseline. Each
# directory has its own lockfile, and identity() checks the installed versions.
RENDERERS = {
    "11.3.3": (HERE, dict(cli="11.3.3", core="2.45.1", viewer="2.45.1")),
    "11.6.1": (HERE / "renderers/11.6.1", dict(cli="11.6.1", core="2.47.2", viewer="2.47.2")),
}
RENDERER = HERE
BROWSER_PORT = 400  # Offset of the shared browser's DevTools port above --port.
CLI = HERE / "node_modules/.bin/vivliostyle"


def use_renderer(version):
    """Select the renderer installation for this process."""
    global RENDERER, CLI
    RENDERER = RENDERERS[version][0]
    CLI = RENDERER / "node_modules/.bin/vivliostyle"


def expected_versions():
    return next(expected for folder, expected in RENDERERS.values() if folder == RENDERER)


def sha(file):
    return hashlib.sha256(file.read_bytes()).hexdigest()


def output(*args):
    return subprocess.check_output(args, text=True, stderr=subprocess.STDOUT).strip()


def save(path, data):
    path.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n")


def identity(browser):
    versions = {}
    for name in ("cli", "core", "viewer"):
        pkg = RENDERER / f"node_modules/@vivliostyle/{name}/package.json"
        versions[name] = json.loads(pkg.read_text())["version"]
    if versions != expected_versions():
        raise RuntimeError("unexpected renderer installation")
    fonts = {f: sha(Path(output("fc-match", "-f", "%{file}", f)))
             for f in ("DejaVu Sans", "DejaVu Sans Mono")}
    return dict(dirty=bool(output("git", "status", "--porcelain")), revision=output("git", "rev-parse", "HEAD"), platform=platform.platform(),
                cores=os.cpu_count(), physical_bytes=os.sysconf("SC_PAGE_SIZE")*os.sysconf("SC_PHYS_PAGES"),
                browser=output(browser, "--version"), browser_sha256=sha(browser), renderer=versions,
                lock_sha256=sha(HERE/"package-lock.json"), toolkit_sha256=sha(TOOL), fonts=fonts,
                viewer_sha256=sha(RENDERER/"node_modules/@vivliostyle/viewer/lib/js/vivliostyle-viewer.js"),
                node=output("node", "--version"), converter=output("asciidoctor", "--version").splitlines()[0],
                qpdf=output("qpdf", "--version").splitlines()[0], poppler=output("pdfinfo", "-v").splitlines()[0],
                go=output("go", "version"), runner_image=os.getenv("ImageVersion"))


def expectations(pages, targets, port, names=None, chapters=8, first_numbered_page=1, terms=None):
    """Build the preflight manifest.

    ``terms`` lists the expected index terms (default: the unedited fixture's).

    ``first_numbered_page`` is the physical page printed as 1 (the body
    start when the front matter has its own numbering).

    The monolithic control keeps its predicted destination prefix. Layouts
    with configured entries use the names the renderer actually emitted, and
    each index occurrence must map to exactly one of them.
    """
    headed = [i for i, page in enumerate(pages, 1) if "Index" in map(str.strip, page.splitlines())]
    if not headed:
        raise ValueError("missing index heading")
    first = headed[0]
    prefix = f"viv-id-http:003a:002f:002flocalhost:003a{port}:002fvivliostyle:002fbook:002ehtml:0023"
    entries = targets["entries"]
    if [e["term"] for e in entries] != (terms or index_terms(chapters)):
        raise ValueError("incomplete logical index")

    def name(anchor):
        if names is None:
            return prefix + anchor
        found = [n for n in names if n.endswith(logical.FRAGMENT + anchor)]
        if len(found) != 1:
            raise ValueError(f"index occurrence {anchor} has {len(found)} destinations")
        return found[0]
    def listed(term):
        # A long index continues on later pages under a repeated running head.
        pattern = re.compile(rf"(?:^|\s){re.escape(term)}(?=[\s,]|$)")
        found = [i for i in range(first, len(pages) + 1)
                 if any(pattern.search(line) for line in pages[i - 1].splitlines())]
        if len(found) != 1:
            raise ValueError(f"index term {term} listed on {len(found)} pages")
        return found[0]
    return dict(schema_version=1, embedded_fonts=True, internal_links=True, min_internal_links=2*chapters,
                print_index=dict(first_numbered_page=first_numbered_page, first_label=1, entries=[
                    dict(page=listed(e["term"]), term=e["term"], destinations=[name(d) for d in e["destinations"]])
                    for e in entries]))


def profiled(path, args):
    """Return the browser to launch and a callback, starting a CPU profiler.

    A wrapper adds a fixed remote debugging port (the last value of a repeated
    switch wins, and the CLI reads the port the browser reports), so the
    profiler can attach to the viewer page while the CLI keeps control.
    """
    if not args.profile_cpu:
        return args.browser, None, None
    port = args.port + 100
    wrapper = path/"browser-cdp.sh"
    wrapper.write_text(f'#!/bin/sh\nexec "{args.browser}" "$@" --remote-debugging-port={port}\n')
    wrapper.chmod(0o755)
    stop = path/"profile.stop"
    log = (path/"profiler.log").open("w")
    proc = subprocess.Popen(["node", str(HERE/"cdp_profile.mjs"), str(port), str(path/"render.cpuprofile"),
                             str(stop), "2000"], stdout=log, stderr=subprocess.STDOUT)

    def on_marker(key):
        if key == "export":
            stop.touch()  # Layout finished: collect the profile before PDF export.
    return wrapper, on_marker, proc


def finish_profile(path, record, proc):
    if proc is None:
        return
    proc.wait(timeout=180)
    record["profiler_returncode"] = proc.returncode
    if proc.returncode == 0:
        summary = subprocess.check_output(["python3", str(HERE/"profile_summary.py"), str(path/"render.cpuprofile"),
                                           "--maps", str(RENDERER/"node_modules/@vivliostyle"), "--top", "60"], text=True)
        (path/"profile-summary.json").write_text(summary)
        record["profile"] = {k: v for k, v in json.loads(summary).items() if k in ("profiled_ms", "samples")}


def word_counts(pdf):
    text = subprocess.check_output(["pdftotext", "-layout", str(pdf), "-"], text=True).split("\f")
    if text.pop() != "":
        raise ValueError("missing final page delimiter")
    return [len(page.split()) for page in text]


def blank_owners(blanks, anchors, owner, items):
    """Name the item that ends before each renderer-inserted blank.

    Blanks occur only at item starts. The owner of the last destination
    before a blank is the item that ends there, and the owner of the first
    destination after it is the item that starts there; when both exist they
    must be adjacent. The publication start belongs to the first item.
    """
    owners = dict(owner)
    owners[logical.START] = items[0]
    placed = sorted((page, items.index(owners[a])) for a, page in anchors.items() if a in owners)
    after = []
    for blank in blanks:
        before = [i for page, i in placed if page < blank]
        later = [i for page, i in placed if page > blank]
        ending = max(before) if before else None
        starting = min(later) if later else None
        if ending is None and starting is None:
            raise ValueError(f"cannot place blank page {blank}")
        if ending is None:
            ending = starting - 1
        if starting is not None and starting != ending + 1:
            raise ValueError(f"blank page {blank} is not between adjacent items")
        if ending < 0 or ending >= len(items) - 1:
            raise ValueError(f"blank page {blank} has no following item")
        after.append(items[ending])
    if len(set(after)) != len(after):
        raise ValueError("repeated spread blank after one item")
    return set(after)


def numbered_blanks(blanks, anchors, page_labels="decimal"):
    """Blank pages that carry a folio by design and so need reconciliation.

    With front-matter labels the blank before the body start is unnumbered in
    the control too (``@page front:blank``), so the renderer-inserted blank
    already matches it and is left alone.
    """
    if page_labels == "decimal":
        return list(blanks)
    if designs.BODY_ANCHOR not in anchors:
        raise ValueError("no body start destination for front-matter labels")
    labels = designs.Labels(anchors[designs.BODY_ANCHOR])
    return [b for b in blanks if labels.numbered(b)]


def spread_blanks(pdf, split, page_labels="decimal"):
    """Find renderer-inserted recto blanks and the items that precede them.

    Every page laid out inside a spine item carries a folio, so a page with no
    extracted words is a blank the renderer inserted at an item start, unless
    the design leaves that blank unnumbered.
    """
    anchors, _ = logical.logical(logical.destinations(pdf))
    blanks = [page for page, count in enumerate(word_counts(pdf), 1) if count == 0]
    blanks = numbered_blanks(blanks, anchors, page_labels)
    return blanks, blank_owners(blanks, anchors, split["anchor_owner"], split["items"])


def standin(path, items, blanks, labels=None):
    """Write a document whose pages are numbered blanks for the given pages.

    Each page uses the same stylesheet and the explicit boundary-blank page
    rule, so its paint (background, folio, empty running head) is produced by
    the same renderer, and resets the page counter to the folio it replaces:
    the printed body number, not the physical page, when labels restart.
    """
    labels = labels or designs.Labels()
    first = path.joinpath(items[0]).read_text()
    head = re.search(r"(?s)\A(.*?)<body", first)
    if not head:
        raise ValueError("cannot reuse the first item's head")
    pages = "".join(f'<div class="tbk-boundary-blank" style="counter-reset: page {labels.number(n)}"></div>\n'
                    for n in blanks)
    opening = head.group(1).replace("</head>", partition.BLANK_STYLE + "\n</head>", 1)
    path.joinpath("standin.html").write_text(opening + "<body>\n" + pages + "</body>\n</html>\n")
    save(path/"standin.config.json", dict(title="Blank pages", entry=["standin.html"], workspaceDir="."))


def splice(provisional, standin, blanks, out):
    """Replace each listed page of provisional with the next stand-in page."""
    total = int(next(line.split()[-1] for line in output("pdfinfo", str(provisional)).splitlines()
                     if line.startswith("Pages:")))
    args, cursor = [], 1
    for i, page in enumerate(blanks, 1):
        if cursor <= page - 1:
            args += [str(provisional), f"{cursor}-{page - 1}"]
        args += [str(standin), str(i)]
        cursor = page + 1
    if cursor <= total:
        args += [str(provisional), f"{cursor}-{total}"]
    # Pages kept from the primary file keep its named destinations and links.
    subprocess.run(["qpdf", str(provisional), "--pages", *args, "--", str(out)], check=True)


def refusal(layout, page_labels):
    """Why a layout cannot honour the fixture design, or None."""
    if page_labels != "decimal" and layout.startswith("spine"):
        # The next spine item's page counter is the previous item's last page
        # counter plus one (Core 2.45.1 epub.ts lines 4131-4142), and the blank
        # inserted at an item start counts, so pages that do not increment the
        # counter (the front matter) cannot end a spine item.
        return "front-matter page labels are not supported across spine items; use monolithic, manifest or units-assembled"
    return None


def labels(pdf, page_labels):
    """Printed labels of a rendered PDF: the body start is its first part heading."""
    if page_labels == "decimal":
        return designs.Labels()
    anchors, _ = logical.logical(logical.destinations(pdf))
    if designs.BODY_ANCHOR not in anchors:
        raise ValueError("no body start destination for front-matter labels")
    return designs.Labels(anchors[designs.BODY_ANCHOR])


def edited(path, args, reused):
    """The unit holding the edited chapter and whether every body unit before it was reused."""
    items, owner, _ = partition.split((path/"book.html").read_text(), args.split, index=True)
    names = list(items)
    unit = owner[f"unit-{edits.chapter(args.chapters)}"]
    upstream = names[1:names.index(unit)]
    downstream = names[names.index(unit) + 1:-1]
    return dict(edited_unit=unit, upstream=upstream, upstream_reused=set(upstream) <= set(reused),
                downstream=downstream, downstream_reused=set(downstream) <= set(reused))


def units(path, record, args):
    """Render every spine item as an independent publication; no assembly.

    Each unit gets its own directory, configuration, port and browser, and
    the units run through a pool of ``--workers``. Cross-unit references stay
    unresolved and blank-page parity is not reconciled, so the output is a
    timing and length measurement only, never an equivalent edition.
    """
    split = partition.write(path, (path/"book.html").read_text(), "Field instruments", ("instrument", "h2"),
                            args.split)
    save(path/"partition.json", split)
    record["partition"] = {k: v for k, v in split.items() if k != "anchor_owner"}
    jobs = []
    for i, item in enumerate(split["items"]):
        unit = path/f"unit{i}"
        unit.mkdir()
        for name in (item, "layout.css", "pulse.svg"):
            shutil.copy2(path/name, unit/name)
        save(unit/"vivliostyle.config.json", dict(title="Field instruments", entry=[item], workspaceDir="."))
        jobs.append((i, unit))

    def render(job):
        i, unit = job
        stages = dict(stages=[])
        measure(unit, stages, "render", [CLI, "build", "-c", "vivliostyle.config.json", "--port",
                str(args.port + 1 + i), "--executable-browser", args.browser, "--timeout", "2147483",
                "-o", "unit.pdf"])
        stage, = stages["stages"]
        pdf = unit/"unit.pdf"
        info = output("pdfinfo", str(pdf))
        pages = int(next(line.split()[-1] for line in info.splitlines() if line.startswith("Pages:")))
        return dict(unit=i, pages=pages, pdf_sha256=sha(pdf), render=stage)
    begin = time.monotonic()
    with ThreadPoolExecutor(max_workers=args.workers) as pool:
        record["units"] = list(pool.map(render, jobs))
    record.update(units_wall_seconds=time.monotonic()-begin, workers=args.workers, assembled=False,
                  pages=sum(u["pages"] for u in record["units"]),
                  units_render_seconds_sum=sum(u["render"]["seconds"] for u in record["units"]),
                  units_render_seconds_max=max(u["render"]["seconds"] for u in record["units"]))


def run(path, record, args):
    start = time.monotonic()
    path.mkdir()
    generate(path, path.parent/"assets", args.scale, args.theme, args.chapters, args.blank_folios,
             args.page_labels, args.footnotes)
    xrefs.apply(path, args.xrefs, args.chapters, SHAPES[args.chapters], args.scale)  # Design first, then the edit.
    unitdesigns.apply(path, unitdesigns.parse(args.units_design))
    edits.apply(path, args.edit, args.chapters, args.digit_pages)  # Control and candidates alike; None is unchanged.
    record["generation_seconds"] = time.monotonic()-start
    record["image_sha256"] = sha(path/"pulse.svg")
    record["source_sha256"] = sha(path/"book.adoc")
    record["style_sha256"] = sha(path/"layout.css")
    env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(path/"targets.json"))
    measure(path, record, "convert", ["asciidoctor", "--failure-level", "WARN", "-r",
            path.parent/"assets/print_index.rb", "-a", "stylesheet=layout.css", "-a", "linkcss",
            "-a", "webfonts!", "book.adoc"], env)
    if args.page_labels != "decimal" and designs.element_page_resets((path/"layout.css").read_text()):
        raise ValueError("element page-counter resets print a nested scope on every page; use @page")
    unitdesigns.converted(path, unitdesigns.parse(args.units_design))  # Control and candidates alike.
    if args.stable_index_ids:
        # Applied once to the converted HTML and its targets, for the control and every layout.
        record["stable_index_ids"] = stableids.rewrite(path)
    if args.footnotes == "paged":
        # Applied once to the converted HTML, so the control and every layout share it.
        html, notes = designs.paged_footnotes((path/"book.html").read_text())
        (path/"book.html").write_text(html)
        save(path/"footnotes.json", notes)
        record["paged_footnotes"] = len(notes)
    if args.layout == "units":
        units(path, record, args)
        record.update(seconds=time.monotonic()-start, passed=True)
        return
    # The pinned CLI rejects zero after layout. Use its longest safe timer interval.
    fallback = False
    if args.layout == "units-assembled" and args.unit_cache:
        browser, launcher, target = None, None, args.browser
        if args.unit_browser == "shared":
            launcher = HERE/"browser_server.mjs"
            browser = incremental.SharedBrowser(RENDERER, args.browser, args.port + BROWSER_PORT, path/"browser.log")
            target = browser.start()
        cache = incremental.UnitCache(args.unit_cache, TOOL, CLI, target,
                                      incremental.toolchain(args.toolchain, RENDERER, launcher))
        try:
            build = unitplan.build_overlay if args.unit_folios == "overlay" else unitplan.build
            build(path, record, args, CLI, cache, browser)  # Writes book.pdf; verified below.
            record["incremental"].update(edited(path, args, record["incremental"]["reused_finals"]),
                                         unit_folios=args.unit_folios, unit_browser=args.unit_browser,
                                         browser_launches=browser.launches if browser else None)
        except unitplan.Unconverged as e:
            # Bounds exceeded: refuse the units and render the sequential edition instead.
            record["incremental"] = dict(cache=str(cache.root), fallback=str(e))
            fallback = True
            source = ["book.html"]
        finally:
            if browser is not None:
                browser.stop()
    elif args.layout == "units-assembled":
        unitplan.build(path, record, args, CLI)  # Writes book.pdf; verified below.
    elif args.layout == "monolithic":
        source = ["book.html"]
    else:
        # Configured entries: one item for the control, one per part for the spine.
        if args.layout.startswith("spine"):
            # The fixture's running head is the instrument string set by each h2.
            strings = None if args.layout == "spine" else ("instrument", "h2")
            html = (path/"book.html").read_text()
            split = partition.write(path, html, "Field instruments", strings, args.split)
            if args.layout == "spine-spliced":
                # One full pass, then replace only the inserted blanks with numbered ones.
                measure(path, record, "render-provisional", [CLI, "build", "-c", "vivliostyle.config.json",
                        "--port", str(args.port), "--executable-browser", args.browser,
                        "--timeout", "2147483", "-o", "provisional.pdf"])
                blanks, after = spread_blanks(path/"provisional.pdf", split, args.page_labels)
                record["reconciliation"] = dict(provisional_blank_pages=blanks, padded_items=[], final_pass=False,
                                                spliced_pages=blanks)
                if blanks:
                    standin(path, split["items"], blanks, labels(path/"provisional.pdf", args.page_labels))
                    measure(path, record, "render-standin", [CLI, "build", "-c", "standin.config.json",
                            "--port", str(args.port), "--executable-browser", args.browser,
                            "--timeout", "2147483", "-o", "standin.pdf"])
                    count = int(next(line.split()[-1] for line in output("pdfinfo", str(path/"standin.pdf")).splitlines()
                                     if line.startswith("Pages:")))
                    if count != len(blanks):
                        raise RuntimeError(f"stand-in has {count} pages for {len(blanks)} blanks")
                    splice(path/"provisional.pdf", path/"standin.pdf", blanks, path/"book.pdf")
                else:
                    shutil.copy2(path/"provisional.pdf", path/"book.pdf")
            if args.layout == "spine-reconciled":
                # Pass 1: provisional layout to learn where recto blanks are inserted.
                measure(path, record, "render-provisional", [CLI, "build", "-c", "vivliostyle.config.json",
                        "--port", str(args.port), "--executable-browser", args.browser,
                        "--timeout", "2147483", "-o", "provisional.pdf"])
                blanks, after = spread_blanks(path/"provisional.pdf", split, args.page_labels)
                record["reconciliation"] = dict(provisional_blank_pages=blanks, padded_items=sorted(after),
                                                final_pass=bool(after))
                if after:
                    split = partition.write(path, html, "Field instruments", strings, args.split, after)
                else:
                    # Nothing to reconcile: the provisional render is already final.
                    shutil.copy2(path/"provisional.pdf", path/"book.pdf")
            save(path/"partition.json", split)
            record["partition"] = {k: v for k, v in split.items() if k not in ("anchor_owner", "first_anchors")}
        else:
            save(path/"vivliostyle.config.json", dict(title="Field instruments", entry=["book.html"], workspaceDir="."))
        record["config_sha256"] = sha(path/"vivliostyle.config.json")
        source = ["-c", "vivliostyle.config.json"]
    if (args.layout != "units-assembled" or fallback) and record.get("reconciliation", {}).get("final_pass", True):
        browser, on_marker, profiler = profiled(path, args)
        measure(path, record, "render", [CLI, "build", *source, "--port", str(args.port),
                "--executable-browser", browser, "--timeout", "2147483", "-o", "book.pdf"],
                on_marker=on_marker)
        finish_profile(path, record, profiler)
    pdf = path/"book.pdf"
    record.update(pdf_sha256=sha(pdf), pdf_bytes=pdf.stat().st_size)
    if args.layout == "spine-reconciled":
        record["reconciliation"]["final_blank_pages"] = [
            page for page, count in enumerate(word_counts(pdf), 1) if count == 0]
    measure(path, record, "structure", ["qpdf", "--check", pdf])
    measure(path, record, "extract", ["pdftotext", "-layout", pdf, "text.txt"])
    pages = (path/"text.txt").read_text().split("\f")
    if pages.pop() != "":
        raise ValueError("missing final page delimiter")
    record["pages"] = len(pages)
    targets = json.loads((path/"targets.json").read_text())
    names = None if args.layout == "monolithic" else logical.destinations(pdf)
    if names is not None:
        record["destination_documents"] = sorted({n.rsplit(logical.FRAGMENT, 1)[0] for n in names})
    printed = labels(pdf, args.page_labels)
    if args.page_labels != "decimal" or args.footnotes != "endnotes":
        # Opt-in designs: every printed folio, and every note on its reference's page.
        designs.check_folios(pages, printed)
        record["first_numbered_page"] = printed.body or 1
        record["page_labels_in_catalog"] = "/PageLabels" in designs.catalog_keys(pdf)
        anchors, _ = logical.logical(logical.destinations(pdf))
        record["contents_labels"] = designs.check_contents(
            pages, designs.contents((path/"book.html").read_text()), anchors, printed)
    if args.footnotes == "paged":
        notes = {int(n): text for n, text in json.loads((path/"footnotes.json").read_text()).items()}
        record["footnote_pages"] = designs.footnote_placement(anchors, pages, notes)
    # Index terms of the (edited) fixture, with any a PL3 unit design adds.
    terms = sorted(edits.terms(args.chapters, args.edit) + unitdesigns.terms(unitdesigns.parse(args.units_design)), key=str.lower)
    save(path/"manifest.json", expectations(pages, targets, args.port, names, args.chapters, printed.body or 1, terms))
    begin = time.monotonic()
    record["tagging"] = tagging.check(pdf)
    if args.reference:
        overlaid = args.layout == "units-assembled" and args.unit_folios == "overlay" and not fallback
        folios = len(pages) if overlaid else 0
        record["tagging"].update(tagging.compare(record["tagging"], tagging.check(args.reference), folios))
    record["tagging"]["seconds"] = time.monotonic() - begin
    measure(path, record, "verify", [TOOL, "pdf-verify", "--input", pdf, "--manifest",
            "manifest.json", "--report", "preflight.json"])
    result = json.loads((path/"preflight.json").read_text())
    if not (result["passed"] and result["pages"] == len(pages)
            and result["pdf_sha256"] == sha(pdf) and len(result["print_index"]) == len(terms)):
        raise RuntimeError("preflight identity or page count mismatch")
    if record["ordinal"]:
        measure(path, record, "compare", [TOOL, "pdf-compare", "--mode", "edition",
                "--reference", path.parent/"run0/book.pdf", "--candidate", pdf, "--report", "parity.json"])
    if args.reference:
        # Different layouts are expected to differ in destination names only.
        begin = time.monotonic()
        status = subprocess.run([TOOL, "pdf-compare", "--mode", "edition", "--reference", args.reference,
                                 "--candidate", pdf, "--report", path/"control.json"]).returncode
        if status not in (0, 1):
            raise RuntimeError("control comparison failed to run")
        edition = json.loads((path/"control.json").read_text())
        result = logical.compare(args.reference, pdf, edition, path/"raster")
        result.update(edition_exit=status, seconds=time.monotonic()-begin)
        logical.save(path/"logical.json", result)
        record["control"] = result
    record.update(seconds=time.monotonic()-start, passed=True)


class Interrupted(BaseException):
    """SIGTERM: stop every started process, record the report and exit."""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scale", type=int, choices=SCALES, default=16)
    parser.add_argument("--theme", choices=THEMES, default="light")
    parser.add_argument("--repetitions", type=int, choices=range(1, 6), default=2)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--layout", choices=LAYOUTS, default="monolithic")
    parser.add_argument("--renderer", choices=sorted(RENDERERS), default="11.3.3",
                        help="pinned renderer installation (11.6.1 includes the upstream page-start fix)")
    parser.add_argument("--profile-cpu", action="store_true",
                        help="sample the renderer page's CPU profile through layout (adds overhead)")
    parser.add_argument("--blank-folios", choices=BLANK_FOLIOS, default="numbered",
                        help="edition design for intentionally blank pages (control and candidate alike)")
    parser.add_argument("--page-labels", choices=designs.PAGE_LABELS, default="decimal",
                        help="front-roman: roman front matter, body restarting at 1 (control and candidate alike)")
    parser.add_argument("--footnotes", choices=designs.FOOTNOTES, default="endnotes",
                        help="paged: each note on its reference's page (control and candidate alike)")
    parser.add_argument("--chapters", type=int, choices=sorted(SHAPES), default=8,
                        help="instruments (chapters); 48 groups four per sector")
    parser.add_argument("--split", choices=partition.GRANULARITY, default="part",
                        help="spine item boundary for spine and units layouts")
    parser.add_argument("--workers", type=int, choices=range(1, 5), default=1,
                        help="concurrent unit renders for --layout units and units-assembled")
    parser.add_argument("--schedule", choices=unitplan.POLICIES, default="pipelined",
                        help="unit render order for --layout units-assembled")
    parser.add_argument("--edit", choices=edits.CASES,
                        help="deterministic fixture edit (control and candidate alike, PL3)")
    parser.add_argument("--unit-cache", type=Path,
                        help="persistent render-cache root for incremental units-assembled renders (PL3)")
    parser.add_argument("--unit-folios", choices=("inline", "overlay"), default="inline",
                        help="overlay: start-independent units and one folio overlay (needs --unit-cache)")
    parser.add_argument("--unit-browser", choices=("launch", "shared"), default="launch",
                        help="shared: unit builds attach to one long-lived browser (renderer 11.6.1, --unit-cache)")
    parser.add_argument("--units-design", default="",
                        help="comma-separated PL3 unit contract designs: " + ", ".join(unitdesigns.DESIGNS))
    parser.add_argument("--xrefs", choices=xrefs.XREFS, default="none",
                        help="pages: body cross-references and digit probes that print target pages (PL2 stress)")
    parser.add_argument("--digit-pages", type=int, default=edits.DIGITS_PAGES,
                        help="pages the digits edit adds (to push a target across a power of ten)")
    parser.add_argument("--max-iterations", type=int, default=4, choices=range(1, 11),
                        help="bound on page-reference reconciliation rounds before the sequential fallback")
    parser.add_argument("--unit-timeout", type=float,
                        help="seconds before a unit render is stopped and the run fails")
    parser.add_argument("--stable-index-ids", action="store_true",
                        help="section-local index occurrence anchors (control and candidate alike)")
    parser.add_argument("--reference", type=Path,
                        help="independent monolithic PDF from the same host, port and theme")
    args = parser.parse_args()
    use_renderer(args.renderer)
    if not 10240 <= args.port <= 65535:
        parser.error("use an isolated five-digit port")
    args.browser = args.browser.resolve(strict=True)
    if args.reference:
        args.reference = args.reference.resolve(strict=True)
    if refusal(args.layout, args.page_labels):
        parser.error(refusal(args.layout, args.page_labels))
    if args.layout in ("spine-reconciled", "spine-spliced") and args.blank_folios == "none":
        parser.error("reconciliation finds inserted blanks by their missing folio; use spine-strings")
    if args.unit_cache and args.layout != "units-assembled":
        parser.error("--unit-cache applies to --layout units-assembled")
    if (args.unit_folios != "inline" or args.unit_browser != "launch") and not args.unit_cache:
        parser.error("--unit-folios and --unit-browser need --unit-cache")
    if args.unit_browser == "shared" and args.renderer == "11.3.3":
        parser.error("--unit-browser shared needs a renderer with --browser-url (11.6.1)")
    if args.unit_folios == "overlay" and unitplan.refuse_overlay(args):
        parser.error(unitplan.refuse_overlay(args))
    if args.layout == "units" and args.reference:
        parser.error("independent units are not assembled; compare them only after reconciliation")
    if args.port + 1 + 8 > 65535:
        parser.error("units need the following ports to be free as well")
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, nominal_scale=args.scale, theme=args.theme, port=args.port,
                  layout=args.layout, split=args.split, chapters=args.chapters, schedule=args.schedule,
                  blank_folios=args.blank_folios, page_labels=args.page_labels, footnotes=args.footnotes,
                  renderer=args.renderer, edit=args.edit, unit_folios=args.unit_folios,
                  unit_browser=args.unit_browser, stable_index_ids=args.stable_index_ids,
                  xrefs=args.xrefs, max_iterations=args.max_iterations,
                  cache=str(args.unit_cache.resolve()) if args.unit_cache else "disabled",
                  runs=[], passed=False, processes=dict(subreaper=processes.subreaper()))

    def interrupted(signum, frame):
        # Stop the process tree first, so worker threads waiting on renders return.
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        report["processes"]["at_interrupt"] = sorted(processes.descendants().values())
        processes.stop(sorted(profile_run.RUNNING))
        raise Interrupted(f"signal {signum}")
    signal.signal(signal.SIGTERM, interrupted)
    status = 0
    try:
        report["identity"] = identity(args.browser)
        args.toolchain = report["identity"]
        subprocess.run([TOOL, "assets", "--dir", out/"assets"], check=True)
        for i in range(args.repetitions):
            record = dict(ordinal=i, stages=[], passed=False)
            report["runs"].append(record)
            run(out/f"run{i}", record, args)
            save(out/"report.json", report)
        durations = [r["seconds"] for r in report["runs"]]
        report.update(passed=True, median_seconds=statistics.median(durations),
                      range_seconds=max(durations)-min(durations))
        if args.reference:
            report["equivalent"] = all(r["control"]["passed"] for r in report["runs"])
        if args.layout in ("units", "units-assembled"):
            report["workers"] = args.workers
    except Interrupted as e:
        report["interrupted"] = str(e)
        status = 143
    finally:
        # Every process this run started, including detached browsers, must be gone.
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        left = processes.descendants()
        report["processes"].update(leftover=sorted(left.values()),
                                   remaining=sorted(processes.stop(sorted(profile_run.RUNNING)).values()))
        save(out/"report.json", report)
    if status:
        os._exit(status)


if __name__ == "__main__":
    main()
