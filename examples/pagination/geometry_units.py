"""PL4 with layout units: lay each unit out once and print it once per appearance.

Each unit of the assembled layout (unitplan.py, PL2) is rendered through the
PL4 hook, so its final render prints the primary appearance and every derived
appearance from one layout. Measuring renders print nothing extra. Every
appearance is then assembled from its own unit PDFs with the same lengths,
starts and destinations as the primary.

Equivalence, per appearance:

* against the same appearance assembled from plain unit renders (the PL2
  pipeline run separately for that theme): object by object with volatile
  fields masked, and by raster;
* against the separately rendered monolithic control of that theme: the
  logical anchor comparison and edition findings (as for PL2 assembled
  units), plus a full-page raster comparison.

Run on a hosted runner only (see .github/workflows/pagination-geometry.yml).
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import time
from types import SimpleNamespace

from appearance import PAINT_PATTERN, Refused, contract
import assemble
import benchmark
import geometry
from fixture import HERE, SCALES, SHAPES
import logical
import partition
import unitplan


def wrapper(path, spec):
    """A CLI stand-in for unitplan: final unit renders go through the PL4 hook."""
    benchmark.save(path / "pl4-spec.json", spec)
    entry = benchmark.RENDERER / "node_modules/@vivliostyle/cli/dist/cli.js"
    script = path / "pl4-cli.sh"
    script.write_text(
        "#!/bin/sh\n"
        "# Measuring renders only report lengths and anchors: render them plainly.\n"
        f'case "$(pwd -P)" in *-measure*) exec "{benchmark.CLI}" "$@" ;; esac\n'
        f'PL4_SPEC="{path / "pl4-spec.json"}" exec node --import "{(HERE / "geometry_hook.mjs").as_uri()}" '
        f'"{entry}" "$@"\n')
    script.chmod(script.stat().st_mode | stat.S_IXUSR)
    return script


def unit_args(args):
    return SimpleNamespace(browser=args.browser, port=args.port, split=args.split, workers=args.workers,
                           schedule=args.schedule, page_labels="decimal", blank_folios="numbered")


def build(path, record, args, cli):
    begin = time.monotonic()
    unitplan.build(path, record, unit_args(args), cli)
    record["seconds"] = time.monotonic() - begin


def assemble_theme(path, record, theme, port):
    """Assemble one derived appearance from the unit PDFs printed next to the primary ones."""
    names = record["partition"]["items"]
    units = [dict(pdf=path / u["unit"] / f"unit.pdf.{theme}.pdf", document=names[i], pages=u["length"])
             for i, u in enumerate(record["units"])]
    missing = [str(u["pdf"]) for u in units if not u["pdf"].exists()]
    if missing:
        raise RuntimeError(f"{theme}: no derived unit PDFs {missing[:3]}")
    work = path / f"assemble-{theme}"
    work.mkdir()
    begin = time.monotonic()
    report = assemble.assemble(units, path / f"{theme}.pdf.partial", f"http://localhost:{port}/vivliostyle/book.html",
                               work)
    (path / f"{theme}.pdf.partial").replace(path / f"{theme}.pdf")
    return dict(seconds=time.monotonic() - begin, tagged=report.get("tagged"))


def preflight(path, pdf, args):
    """Native preflight with the destination names the assembled PDF carries."""
    text = path / f"{pdf.stem}.txt"
    subprocess.run(["pdftotext", "-layout", str(pdf), str(text)], check=True)
    pages = text.read_text().split("\f")
    if pages.pop() != "":
        raise ValueError("missing final page delimiter")
    targets = json.loads((path / "targets.json").read_text())
    manifest = path / f"{pdf.stem}.manifest.json"
    benchmark.save(manifest, benchmark.expectations(pages, targets, args.port, logical.destinations(pdf),
                                                    args.chapters))
    out = path / f"{pdf.stem}.preflight.json"
    subprocess.run([str(benchmark.TOOL), "pdf-verify", "--input", str(pdf), "--manifest", str(manifest),
                    "--report", str(out)], check=True)
    result = json.loads(out.read_text())
    if not (result["passed"] and result["pages"] == len(pages)):
        raise RuntimeError(f"preflight failed for {pdf}")
    return dict(passed=True, pages=len(pages))


def against_units(reference, candidate, out, dpi):
    """The same appearance assembled from plain unit renders: exact comparison."""
    out.mkdir(parents=True, exist_ok=True)
    result = dict(structure=geometry.structure_diff(reference, candidate, out / "qdf"),
                  raster=geometry.raster_diff(reference, candidate, out / "raster", dpi),
                  reference=geometry.facts(reference), candidate=geometry.facts(candidate))
    result["passed"] = not result["raster"]["differing"] and result["structure"]["masked_differing_lines"] == 0
    return result


def against_control(control, candidate, out, dpi):
    """The monolithic control of the same theme: the PL2 logical criterion plus every page's raster."""
    result = geometry.equivalence(control, candidate, out, dpi)
    result["passed"] = result["logical"]["passed"] and not result["raster"]["differing"]
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--scale", type=int, choices=SCALES, default=16)
    parser.add_argument("--chapters", type=int, choices=sorted(SHAPES), default=8)
    parser.add_argument("--themes", default="light,dark")
    parser.add_argument("--theme-style", choices=geometry.STYLES, default="fixture")
    parser.add_argument("--split", choices=partition.GRANULARITY, default="chapter")
    parser.add_argument("--workers", type=int, choices=range(1, 5), default=2)
    parser.add_argument("--schedule", choices=unitplan.POLICIES, default="pipelined")
    parser.add_argument("--dpi", type=int, default=40)
    parser.add_argument("--port", type=int, default=14571)
    args = parser.parse_args()
    themes = args.themes.split(",")
    if len(set(themes)) != len(themes) or len(themes) < 2 or not set(themes) <= set(geometry.THEMES):
        parser.error(f"choose two or more distinct themes from {', '.join(geometry.THEMES)}")
    benchmark.use_renderer(geometry.RENDERER)
    args.browser = args.browser.resolve(strict=True)
    primary, others = themes[0], themes[1:]
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, scale=args.scale, chapters=args.chapters, renderer=geometry.RENDERER,
                  themes=themes, theme_style=args.theme_style, split=args.split, workers=args.workers,
                  schedule=args.schedule, port=args.port, passed=False)
    try:
        report["identity"] = benchmark.identity(args.browser)
        assets = out / "assets"
        subprocess.run([str(benchmark.TOOL), "assets", "--dir", str(assets)], check=True)
        report["prepare"] = {}
        dirs = [("pl4-units", primary)] + [(f"{kind}-{t}", t) for kind in ("control", "units") for t in themes]
        for name, theme in dirs:
            record = report["prepare"].setdefault(name, dict(stages=[]))
            geometry.prepare(out / name, assets, args.scale, theme, args.chapters, record, "none", args.theme_style)
        if report["prepare"]["pl4-units"]["sources"] != report["prepare"][f"units-{primary}"]["sources"]:
            raise RuntimeError("the PL4 units and the primary units have different sources")
        transforms = {}
        report["contracts"] = {}
        for theme in others:
            try:
                transforms[theme] = contract(out / "pl4-units", out / f"control-{theme}")
                report["contracts"][theme] = dict(accepted=True)
            except Refused as e:
                report["contracts"][theme] = dict(accepted=False, reason=str(e))
        spec = dict(chunk=geometry.CHUNK[0], sha256=geometry.CHUNK[1], paint=PAINT_PATTERN, fingerprint=True,
                    report="pl4-run.json", production=True, lanes=1,
                    derived=[dict(theme=t, output=f"{{output}}.{t}.pdf", transform=transforms[t])
                             for t in others if t in transforms])
        cli = wrapper(out / "pl4-units", spec)
        warm = dict(stages=[])
        geometry.prepare(out / "warmup", assets, 16, primary, 8, warm, "none", args.theme_style)
        geometry.render(out / "warmup", warm, args)
        # Separate monolithic renders, separate unit builds, then PL4 units.
        report["controls"], report["units"] = {}, {}
        for theme in themes:
            record = report["controls"][theme] = dict(stages=[])
            geometry.render(out / f"control-{theme}", record, args)
            benchmark.save(out / "report.json", report)
        for theme in themes:
            record = report["units"][theme] = dict(stages=[])
            build(out / f"units-{theme}", record, args, benchmark.CLI)
            benchmark.save(out / "report.json", report)
        pl4 = report["pl4"] = dict(stages=[])
        build(out / "pl4-units", pl4, args, cli)
        hooks = {}
        for u in pl4["units"]:
            hook = json.loads((out / "pl4-units" / u["unit"] / "pl4-run.json").read_text())
            hooks[u["unit"]] = dict(derived=[(d["theme"], d["printed"], d.get("refused")) for d in hook["derived"]],
                                    events=hook["events"])
            if any(not d["printed"] for d in hook["derived"]):
                raise RuntimeError(f"{u['unit']}: derived appearance refused {hook['derived']}")
        pl4["hooks"] = hooks
        pl4["assembly"] = {t: assemble_theme(out / "pl4-units", pl4, t, args.port) for t in transforms}
        benchmark.save(out / "report.json", report)
        # Verification.
        report["equivalence"] = {}
        for theme in themes:
            candidate = out / "pl4-units" / ("book.pdf" if theme == primary else f"{theme}.pdf")
            plain = out / f"units-{theme}" / "book.pdf"
            control = out / f"control-{theme}" / "book.pdf"
            report["equivalence"][theme] = dict(
                preflight=preflight(out / "pl4-units", candidate, args),
                units=against_units(plain, candidate, out / "compare-units" / theme, args.dpi),
                control=against_control(control, candidate, out / "compare-control" / theme, args.dpi),
                plain_units_control=against_control(control, plain, out / "compare-plain" / theme, args.dpi))
            benchmark.save(out / "report.json", report)
        report["timing"] = timing(report, themes, transforms)
        report["passed"] = (len(transforms) == len(others) and all(
            e["units"]["passed"] and e["control"]["passed"] for e in report["equivalence"].values()))
    finally:
        benchmark.save(out / "report.json", report)
    if not report["passed"]:
        raise SystemExit("PL4 unit appearances are not equivalent")


def timing(report, themes, transforms):
    """Separate monolithic renders, separate unit builds and PL4 units, all appearances."""
    stage = geometry.stage
    hook = {}
    for unit in report["pl4"]["hooks"].values():
        for kind, seconds in geometry.hook_totals(unit["events"]).items():
            hook[kind] = hook.get(kind, 0) + seconds
    units = {t: r["seconds"] for t, r in report["units"].items()}
    # Marginal cost of re-rendering one changed unit in every appearance:
    # one PL4 final render against one plain final render per theme.
    per_unit = []
    for i, u in enumerate(report["pl4"]["units"]):
        events = report["pl4"]["hooks"][u["unit"]]["events"]
        per_unit.append(dict(
            unit=i, pages=u["length"], pl4_seconds=u["seconds"],
            pl4_phases=u["render"].get("phase_seconds"),
            prints={e["name"].split(":", 1)[1]: e["ms"] / 1000 for e in events if e["name"].startswith("print:")},
            separate_seconds={t: report["units"][t]["units"][i]["seconds"] for t in themes}))
    for row in per_unit:
        row["separate_total"] = sum(row["separate_seconds"].values())
    pl4_assembly = sum(a["seconds"] for a in report["pl4"]["assembly"].values())
    return dict(
        monolithic={t: stage(report["controls"][t])["seconds"] for t in themes},
        monolithic_total=sum(stage(report["controls"][t])["seconds"] for t in themes),
        units=units, units_total=sum(units.values()),
        units_wall={t: r["units_wall_seconds"] for t, r in report["units"].items()},
        pl4_units=report["pl4"]["seconds"] + pl4_assembly, pl4_units_build=report["pl4"]["seconds"],
        pl4_units_wall=report["pl4"]["units_wall_seconds"], pl4_extra_assembly=pl4_assembly,
        pl4_unit_hook_seconds=hook, per_unit=per_unit,
        changed_unit_mean=dict(pl4=sum(r["pl4_seconds"] for r in per_unit) / len(per_unit),
                               separate=sum(r["separate_total"] for r in per_unit) / len(per_unit)),
        assembly_per_appearance={t: a["seconds"] for t, a in report["pl4"]["assembly"].items()})


if __name__ == "__main__":
    main()
