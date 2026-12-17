"""Multi-theme batch benchmark of the PL0 pagination fixture (#49).

One shared conversion stage feeds one render stage per theme, scheduled by
`render-cache --plan`. Scenarios: cold sequential, warm, forced parallel,
single-theme edit, shared-input edit and interrupted-then-resumed. Every PDF
passes native preflight with every print-index entry. Forced parallel and
resumed PDFs must match the clean sequential PDF of the same theme under the
native edition comparison. Public synthetic fixture; Linux CI host; not a
release receipt or consumer performance claim.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tarfile
import time

HERE = Path(__file__).resolve().parent
PAGINATION = HERE.parent / "pagination"
sys.path.insert(0, str(PAGINATION))
from fixture import generate  # noqa: E402
from benchmark import expectations  # noqa: E402

PORT = 14600
CONVERT = """#!/usr/bin/env bash
set -euo pipefail
output=$1
tmp=$(mktemp -d "$PWD/scratch/convert.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
cp source/book.adoc "$tmp/book.adoc"
(
  cd "$tmp"
  BOOKTOOL_PRINT_INDEX_TARGETS="$tmp/targets.json" asciidoctor --failure-level WARN \\
    -r "$OLDPWD/source/print_index.rb" -a stylesheet=layout.css -a linkcss -a 'webfonts!' book.adoc
)
tar -C "$tmp" -cf "$output" book.html targets.json
"""
RENDER = """#!/usr/bin/env bash
set -euo pipefail
cli=$1; browser=$2; theme=$3; port=$4; output=$5
tmp=$(mktemp -d "$PWD/scratch/$theme.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
tar -C "$tmp" -xf build/book.tar
cp "source/themes/$theme.css" "$tmp/layout.css"
cp source/pulse.svg "$tmp/pulse.svg"
(cd "$tmp" && "$cli" build book.html --port "$port" --executable-browser "$browser" --timeout 2147483 -o book.pdf)
tar -C "$tmp" -cf "$output" book.pdf targets.json
"""


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def prepare(work, args):
    source = work / "source"
    (source / "themes").mkdir(parents=True)
    (work / "scratch").mkdir()
    subprocess.run([args.tool, "assets", "--dir", str(work / "assets")], check=True)
    shutil.copy2(work / "assets/print_index.rb", source / "print_index.rb")
    for theme in args.themes:
        scratch = work / "scratch" / f"gen-{theme}"
        scratch.mkdir()
        generate(scratch, work / "assets", args.scale, theme, args.chapters)
        shutil.copy2(scratch / "layout.css", source / "themes" / f"{theme}.css")
        shutil.copy2(scratch / "book.adoc", source / "book.adoc")
        shutil.copy2(scratch / "pulse.svg", source / "pulse.svg")
        shutil.rmtree(scratch)
    (source / "convert.sh").write_text(CONVERT)
    (source / "render.sh").write_text(RENDER)
    viewer = PAGINATION / "node_modules/@vivliostyle/viewer/lib/js/vivliostyle-viewer.js"
    identity = {"tool": sha(args.tool), "lock": sha(PAGINATION / "package-lock.json"), "viewer": sha(viewer),
                "browser": subprocess.check_output([args.browser, "--version"], text=True).strip(),
                "converter": subprocess.check_output(["asciidoctor", "--version"], text=True).splitlines()[0]}
    (source / "toolchain.txt").write_text(json.dumps(identity, sort_keys=True) + "\n")
    toolchain = hashlib.sha256((source / "toolchain.txt").read_bytes()).hexdigest()
    stages = [{"id": "convert", "inputs": ["source/book.adoc", "source/print_index.rb", "source/convert.sh",
                                           "source/toolchain.txt"],
               "output": "build/book.tar", "command": ["bash", "source/convert.sh", "{output}"],
               "identity": toolchain, "timeout_seconds": 600}]
    for i, theme in enumerate(args.themes):
        stages.append({"id": f"pdf-{theme}", "depends_on": ["convert"],
                       "inputs": [f"source/themes/{theme}.css", "source/pulse.svg", "source/render.sh",
                                  "source/toolchain.txt"],
                       "output": f"build/{theme}.tar",
                       "command": ["bash", "source/render.sh", str(args.cli), str(args.browser), theme,
                                   str(PORT + i), "{output}"],
                       "identity": toolchain, "timeout_seconds": 3600})
    (work / "plan.json").write_text(json.dumps({"schema_version": 1, "stages": stages}, indent=2) + "\n")
    return identity


def batch(work, args, name, workers, force=False, interrupt_after=None):
    """Run one batch. With interrupt_after, stop it once that output exists."""
    argv = [str(args.tool), "render-cache", "--root", ".", "--plan", "plan.json", "--workers", str(workers)]
    if force:
        argv.append("--force")
    report, log = args.out / "reports" / f"{name}.json", args.out / "reports" / f"{name}.log"
    start = time.monotonic()
    with report.open("w") as out, log.open("w") as err:
        proc = subprocess.Popen(argv, cwd=work, stdout=out, stderr=err)
        if interrupt_after:
            target = work / interrupt_after
            mark = target.stat().st_mtime_ns if target.exists() else None
            while proc.poll() is None:
                if target.exists() and target.stat().st_mtime_ns != mark:
                    proc.send_signal(signal.SIGTERM)
                    break
                time.sleep(0.2)
        status = proc.wait()
    elapsed = time.monotonic() - start
    result = json.loads(report.read_text()) if report.stat().st_size else {"stages": []}
    statuses = {s["id"]: s["status"] for s in result.get("stages", [])}
    return dict(name=name, workers=workers, force=force, exit=status, seconds=round(elapsed, 3),
                elapsed_ms=result.get("elapsed_ms"), statuses=statuses,
                stages=[{k: s.get(k) for k in ("id", "status", "elapsed_ms")} for s in result.get("stages", [])])


def collect(work, args, name):
    """Extract and preflight every theme PDF of the current workspace state."""
    checked = {}
    for i, theme in enumerate(args.themes):
        folder = args.out / "pdfs" / name / theme
        folder.mkdir(parents=True)
        with tarfile.open(work / "build" / f"{theme}.tar") as archive:
            archive.extractall(folder, filter="data")
        pdf = folder / "book.pdf"
        subprocess.run(["qpdf", "--check", str(pdf)], check=True, stdout=subprocess.DEVNULL)
        text = subprocess.check_output(["pdftotext", "-layout", str(pdf), "-"], text=True).split("\f")
        if text.pop() != "":
            raise ValueError("missing final page delimiter")
        targets = json.loads((folder / "targets.json").read_text())
        manifest = expectations(text, targets, PORT + i, chapters=args.chapters)
        (folder / "manifest.json").write_text(json.dumps(manifest) + "\n")
        subprocess.run([str(args.tool), "pdf-verify", "--input", str(pdf), "--manifest", str(folder / "manifest.json"),
                        "--report", str(folder / "preflight.json")], check=True, stdout=subprocess.DEVNULL)
        preflight = json.loads((folder / "preflight.json").read_text())
        if not (preflight["passed"] and len(preflight["print_index"]) == 2 * args.chapters):
            raise RuntimeError(f"{name} {theme}: preflight failed")
        checked[theme] = dict(pages=len(text), pdf_sha256=sha(pdf))
    return checked


def compare(args, reference, candidate):
    results = {}
    for theme in args.themes:
        a = args.out / "pdfs" / reference / theme / "book.pdf"
        b = args.out / "pdfs" / candidate / theme / "book.pdf"
        report = args.out / "reports" / f"parity-{candidate}-{theme}.json"
        status = subprocess.run([str(args.tool), "pdf-compare", "--mode", "edition", "--reference", str(a),
                                 "--candidate", str(b), "--report", str(report)], stdout=subprocess.DEVNULL).returncode
        results[theme] = status == 0
    return results


def expect(record, rendered, hits):
    statuses = record["statuses"]
    ok = (record["exit"] == 0 and sorted(k for k, v in statuses.items() if v == "rendered") == sorted(rendered)
          and sorted(k for k, v in statuses.items() if v == "cache-hit") == sorted(hits))
    record["expected"] = ok
    if not ok:
        raise RuntimeError(f"{record['name']}: unexpected stage statuses {statuses}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tool", type=Path, required=True)
    parser.add_argument("--cli", type=Path, required=True)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--scale", type=int, default=500)
    parser.add_argument("--chapters", type=int, default=8)
    parser.add_argument("--themes", default="light,dark,wide")
    parser.add_argument("--workers", default="2,3")
    args = parser.parse_args()
    args.themes = args.themes.split(",")
    for name in ("tool", "cli", "browser"):
        setattr(args, name, getattr(args, name).resolve(strict=True))
    args.out = args.out.resolve()
    args.out.mkdir()
    (args.out / "reports").mkdir()
    work = args.out / "work"
    work.mkdir()
    summary = dict(schema_version=1, scale=args.scale, chapters=args.chapters, themes=args.themes,
                   scope="public synthetic fixture; not consumer performance or release acceptance", runs=[])
    pdfs = [f"pdf-{t}" for t in args.themes]
    try:
        summary["identity"] = prepare(work, args)
        cold = batch(work, args, "cold-sequential", 1)
        expect(cold, ["convert", *pdfs], [])
        summary["runs"].append(cold)
        summary["sequential_pdfs"] = collect(work, args, "cold-sequential")
        warm = batch(work, args, "warm", max(int(w) for w in args.workers.split(",")))
        expect(warm, [], ["convert", *pdfs])
        summary["runs"].append(warm)
        for workers in (int(w) for w in args.workers.split(",")):
            name = f"forced-parallel-w{workers}"
            run = batch(work, args, name, workers, force=True)
            expect(run, ["convert", *pdfs], [])
            collect(work, args, name)
            run["parity"] = compare(args, "cold-sequential", name)
            summary["runs"].append(run)
        theme = args.themes[0]
        with (work / "source/themes" / f"{theme}.css").open("a") as css:
            css.write("\n/* identity-only theme change */\n")
        edit = batch(work, args, "single-theme-edit", 2)
        expect(edit, [f"pdf-{theme}"], ["convert", *[p for p in pdfs if p != f"pdf-{theme}"]])
        summary["runs"].append(edit)
        with (work / "source/book.adoc").open("a") as adoc:
            adoc.write("\n// identity-only manuscript change\n")
        shared = batch(work, args, "shared-input-edit", 2)
        expect(shared, ["convert", *pdfs], [])
        summary["runs"].append(shared)
        # Interrupt a forced rebuild once the first theme is republished, then resume.
        stopped = batch(work, args, "interrupted", 1, force=True, interrupt_after=f"build/{args.themes[0]}.tar")
        stopped["expected"] = stopped["exit"] != 0 and any(v in ("cancelled", "failed") for v in stopped["statuses"].values())
        summary["runs"].append(stopped)
        resumed = batch(work, args, "resumed", 2)
        done = [k for k, v in stopped["statuses"].items() if v == "rendered"]
        expect(resumed, [p for p in ["convert", *pdfs] if p not in done], done)
        collect(work, args, "resumed")
        resumed["parity"] = compare(args, "cold-sequential", "resumed")
        summary["runs"].append(resumed)
        parity = [ok for r in summary["runs"] for ok in r.get("parity", {}).values()]
        summary["passed"] = bool(parity) and all(parity) and all(r.get("expected") for r in summary["runs"])
    finally:
        (args.out / "reports/summary.json").write_text(json.dumps(summary, indent=2) + "\n")
    if not summary.get("passed"):
        raise SystemExit("batch benchmark failed; see reports/summary.json")


if __name__ == "__main__":
    main()
