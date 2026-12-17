"""Sequential PL0 reference. Run from a clean checkout with trusted tools."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import time

from fixture import HERE, SCALES, THEMES, generate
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


def expectations(pages, targets, port):
    index, = [i for i, page in enumerate(pages, 1) if "Index" in map(str.strip, page.splitlines())]
    prefix = f"viv-id-http:003a:002f:002flocalhost:003a{port}:002fvivliostyle:002fbook:002ehtml:0023"
    entries = targets["entries"]
    if [e["term"] for e in entries] != [f"{x} {i}" for x in ["Channel", "Sensor"] for i in range(8)]:
        raise ValueError("incomplete logical index")
    return dict(schema_version=1, embedded_fonts=True, internal_links=True, min_internal_links=16,
                print_index=dict(first_numbered_page=1, first_label=1, entries=[
                    dict(page=index, term=e["term"], destinations=[prefix+d for d in e["destinations"]])
                    for e in entries]))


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
    # The pinned CLI rejects zero after layout. Use its longest safe timer interval.
    measure(path, record, "render", [CLI, "build", "book.html", "--port", str(args.port),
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
    save(path/"manifest.json", expectations(pages, targets, args.port))
    measure(path, record, "verify", [TOOL, "pdf-verify", "--input", pdf, "--manifest",
            "manifest.json", "--report", "preflight.json"])
    result = json.loads((path/"preflight.json").read_text())
    if not (result["passed"] and result["pages"] == len(pages)
            and result["pdf_sha256"] == sha(pdf) and len(result["print_index"]) == 16):
        raise RuntimeError("preflight identity or page count mismatch")
    if record["ordinal"]:
        measure(path, record, "compare", [TOOL, "pdf-compare", "--mode", "edition",
                "--reference", path.parent/"run0/book.pdf", "--candidate", pdf, "--report", "parity.json"])
    record.update(seconds=time.monotonic()-start, passed=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scale", type=int, choices=SCALES, default=16)
    parser.add_argument("--theme", choices=THEMES, default="light")
    parser.add_argument("--repetitions", type=int, choices=range(1, 6), default=2)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    if not 10240 <= args.port <= 65535:
        parser.error("use an isolated five-digit port")
    args.browser = args.browser.resolve(strict=True)
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, nominal_scale=args.scale, theme=args.theme, port=args.port,
                  cache="disabled", runs=[], passed=False)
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
    finally:
        save(out/"report.json", report)


if __name__ == "__main__":
    main()
