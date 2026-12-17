"""Sequential PL0 reference. Run from a clean checkout with trusted tools."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import shutil
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import time

LAYOUTS = ("monolithic", "manifest", "spine", "spine-strings", "units")

from fixture import HERE, SCALES, THEMES, generate
import logical
import partition
from profile_run import measure

ROOT = HERE.parents[1]
TOOL = ROOT / "build/bibliomatics"
CLI = HERE / "node_modules/.bin/vivliostyle"


def sha(file):
    return hashlib.sha256(file.read_bytes()).hexdigest()


def output(*args):
    return subprocess.check_output(args, text=True, stderr=subprocess.STDOUT).strip()


def save(path, data):
    path.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n")


def identity(browser):
    versions = {}
    for name in ("cli", "core", "viewer"):
        pkg = HERE / f"node_modules/@vivliostyle/{name}/package.json"
        versions[name] = json.loads(pkg.read_text())["version"]
    if versions != dict(cli="11.3.3", core="2.45.1", viewer="2.45.1"):
        raise RuntimeError("unexpected renderer installation")
    fonts = {f: sha(Path(output("fc-match", "-f", "%{file}", f)))
             for f in ("DejaVu Sans", "DejaVu Sans Mono")}
    return dict(dirty=bool(output("git", "status", "--porcelain")), revision=output("git", "rev-parse", "HEAD"), platform=platform.platform(),
                cores=os.cpu_count(), physical_bytes=os.sysconf("SC_PAGE_SIZE")*os.sysconf("SC_PHYS_PAGES"),
                browser=output(browser, "--version"), browser_sha256=sha(browser), renderer=versions,
                lock_sha256=sha(HERE/"package-lock.json"), toolkit_sha256=sha(TOOL), fonts=fonts,
                node=output("node", "--version"), converter=output("asciidoctor", "--version").splitlines()[0],
                qpdf=output("qpdf", "--version").splitlines()[0], poppler=output("pdfinfo", "-v").splitlines()[0],
                go=output("go", "version"), runner_image=os.getenv("ImageVersion"))


def expectations(pages, targets, port, names=None):
    """Build the preflight manifest.

    The monolithic control keeps its predicted destination prefix. Layouts
    with configured entries use the names the renderer actually emitted, and
    each index occurrence must map to exactly one of them.
    """
    index, = [i for i, page in enumerate(pages, 1) if "Index" in map(str.strip, page.splitlines())]
    prefix = f"viv-id-http:003a:002f:002flocalhost:003a{port}:002fvivliostyle:002fbook:002ehtml:0023"
    entries = targets["entries"]
    if [e["term"] for e in entries] != [f"{x} {i}" for x in ["Channel", "Sensor"] for i in range(8)]:
        raise ValueError("incomplete logical index")

    def name(anchor):
        if names is None:
            return prefix + anchor
        found = [n for n in names if n.endswith(logical.FRAGMENT + anchor)]
        if len(found) != 1:
            raise ValueError(f"index occurrence {anchor} has {len(found)} destinations")
        return found[0]
    return dict(schema_version=1, embedded_fonts=True, internal_links=True, min_internal_links=16,
                print_index=dict(first_numbered_page=1, first_label=1, entries=[
                    dict(page=index, term=e["term"], destinations=[name(d) for d in e["destinations"]])
                    for e in entries]))


def units(path, record, args):
    """Render every spine item as an independent publication; no assembly.

    Each unit gets its own directory, configuration, port and browser, and
    the units run through a pool of ``--workers``. Cross-unit references stay
    unresolved and blank-page parity is not reconciled, so the output is a
    timing and length measurement only, never an equivalent edition.
    """
    split = partition.write(path, (path/"book.html").read_text(), "Field instruments", ("instrument", "h2"))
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
    generate(path, path.parent/"assets", args.scale, args.theme)
    record["generation_seconds"] = time.monotonic()-start
    record["image_sha256"] = sha(path/"pulse.svg")
    record["source_sha256"] = sha(path/"book.adoc")
    record["style_sha256"] = sha(path/"layout.css")
    env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(path/"targets.json"))
    measure(path, record, "convert", ["asciidoctor", "--failure-level", "WARN", "-r",
            path.parent/"assets/print_index.rb", "-a", "stylesheet=layout.css", "-a", "linkcss",
            "-a", "webfonts!", "book.adoc"], env)
    if args.layout == "units":
        units(path, record, args)
        record.update(seconds=time.monotonic()-start, passed=True)
        return
    # The pinned CLI rejects zero after layout. Use its longest safe timer interval.
    if args.layout == "monolithic":
        source = ["book.html"]
    else:
        # Configured entries: one item for the control, one per part for the spine.
        if args.layout.startswith("spine"):
            # The fixture's running head is the instrument string set by each h2.
            strings = ("instrument", "h2") if args.layout == "spine-strings" else None
            split = partition.write(path, (path/"book.html").read_text(), "Field instruments", strings)
            save(path/"partition.json", split)
            record["partition"] = {k: v for k, v in split.items() if k != "anchor_owner"}
        else:
            save(path/"vivliostyle.config.json", dict(title="Field instruments", entry=["book.html"], workspaceDir="."))
        record["config_sha256"] = sha(path/"vivliostyle.config.json")
        source = ["-c", "vivliostyle.config.json"]
    measure(path, record, "render", [CLI, "build", *source, "--port", str(args.port),
            "--executable-browser", args.browser, "--timeout", "2147483", "-o", "book.pdf"])
    pdf = path/"book.pdf"
    record.update(pdf_sha256=sha(pdf), pdf_bytes=pdf.stat().st_size)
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
    save(path/"manifest.json", expectations(pages, targets, args.port, names))
    measure(path, record, "verify", [TOOL, "pdf-verify", "--input", pdf, "--manifest",
            "manifest.json", "--report", "preflight.json"])
    result = json.loads((path/"preflight.json").read_text())
    if not (result["passed"] and result["pages"] == len(pages)
            and result["pdf_sha256"] == sha(pdf) and len(result["print_index"]) == 16):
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


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scale", type=int, choices=SCALES, default=16)
    parser.add_argument("--theme", choices=THEMES, default="light")
    parser.add_argument("--repetitions", type=int, choices=range(1, 6), default=2)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--layout", choices=LAYOUTS, default="monolithic")
    parser.add_argument("--workers", type=int, choices=range(1, 5), default=1,
                        help="concurrent unit renders for --layout units")
    parser.add_argument("--reference", type=Path,
                        help="independent monolithic PDF from the same host, port and theme")
    args = parser.parse_args()
    if not 10240 <= args.port <= 65535:
        parser.error("use an isolated five-digit port")
    args.browser = args.browser.resolve(strict=True)
    if args.reference:
        args.reference = args.reference.resolve(strict=True)
    if args.layout == "units" and args.reference:
        parser.error("independent units are not assembled; compare them only after reconciliation")
    if args.port + 1 + 8 > 65535:
        parser.error("units need the following ports to be free as well")
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, nominal_scale=args.scale, theme=args.theme, port=args.port,
                  layout=args.layout, cache="disabled", runs=[], passed=False)
    try:
        report["identity"] = identity(args.browser)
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
        if args.layout == "units":
            report["workers"] = args.workers
    finally:
        save(out/"report.json", report)


if __name__ == "__main__":
    main()
