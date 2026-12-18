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
from concurrent.futures import ThreadPoolExecutor
import re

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


def derived_units(path, record, theme):
    names = record["partition"]["items"]
    units = [dict(pdf=path / u["unit"] / f"unit.pdf.{theme}.pdf", document=names[i], pages=u["length"])
             for i, u in enumerate(record["units"])]
    missing = [str(u["pdf"]) for u in units if not u["pdf"].exists()]
    if missing:
        raise RuntimeError(f"{theme}: no derived unit PDFs {missing[:3]}")
    return units


def assemble_theme(path, record, theme, port, out=None):
    """Assemble one derived appearance from its unit PDFs with the full PL2 assembly."""
    units = derived_units(path, record, theme)
    out = out or path / f"{theme}.pdf"
    work = path / f"assemble-{out.stem}"
    work.mkdir()
    begin = time.monotonic()
    report = assemble.assemble(units, out.with_name(out.name + ".partial"),
                               f"http://localhost:{port}/vivliostyle/book.html", work)
    out.with_name(out.name + ".partial").replace(out)
    return dict(seconds=time.monotonic() - begin, tagged=report.get("tagged"))


# Values that differ between two prints of the same layout without changing
# the document: browser node identifiers of structure elements, and dates.
NODE_ID = re.compile(r"^u:(?:u[0-9]+-)?node[0-9]+$")
DATE = re.compile(r"^u:D:[0-9]{14}")


def same_shape(a, b, path="", limit=10):
    """Differences between two qpdf JSON values, ignoring node IDs and dates."""
    if isinstance(a, str) and isinstance(b, str):
        if a == b or (NODE_ID.match(a) and NODE_ID.match(b)) or (DATE.match(a) and DATE.match(b)):
            return []
        return [(path, a[:80], b[:80])]
    if isinstance(a, dict) and isinstance(b, dict):
        if a.keys() != b.keys():
            return [(path, sorted(a)[:12], sorted(b)[:12])]
        out = []
        for k in a:
            out += same_shape(a[k], b[k], f"{path}/{k}", limit)
            if len(out) >= limit:
                break
        return out
    if isinstance(a, list) and isinstance(b, list):
        if len(a) != len(b):
            return [(path, len(a), len(b))]
        out = []
        for i, (x, y) in enumerate(zip(a, b)):
            out += same_shape(x, y, f"{path}[{i}]", limit)
            if len(out) >= limit:
                break
        return out
    return [] if a == b else [(path, a, b)]


def stage_differences(reference, candidate, limit=10):
    """Where two concatenated stages differ in anything but stream data, lengths and volatile values.

    Equal stages have the same objects under the same numbers, the same page
    and annotation dictionaries and the same structure trees (so the same
    marked-content IDs), and differ only in what the streams draw.
    """
    if reference.header != candidate.header:
        return [("header", reference.header, candidate.header)]
    if reference.objects.keys() != candidate.objects.keys():
        return [("objects", len(reference.objects), len(candidate.objects))]
    out = []
    for key, x in reference.objects.items():
        y = candidate.objects[key]
        if key == "trailer":
            x, y = ({k: v for k, v in e["value"].items() if k != "/ID"} for e in (x, y))
        elif ("stream" in x) != ("stream" in y):
            return [(key, "stream", "value")]
        elif "stream" in x:
            x, y = ({k: v for k, v in e["stream"]["dict"].items() if k != "/Length"} for e in (x, y))
        else:
            x, y = x["value"], y["value"]
        out += [(key, *d) for d in same_shape(x, y, limit=limit)]
        if len(out) >= limit:
            break
    return out


def assemble_like(path, record, theme, out):
    """Assemble a derived appearance by reusing the primary assembly's rewrite.

    The derived unit PDFs are concatenated exactly as the primary ones were.
    If the concatenated stage has the primary stage's object graph (same
    objects and numbers, page, annotation and structure dictionaries equal up
    to node IDs and dates; only stream data and lengths may differ), the
    primary's recorded rewrite (destinations, links, outline, merged
    structure tree, parent-tree keys) applies to it unchanged. Otherwise it is
    refused and the caller assembles in full.
    """
    primary_stage, rewrite = path / "stage.pdf", path / "assemble.json"
    if not (primary_stage.exists() and rewrite.exists()):
        return dict(refused="no recorded primary assembly")
    units = derived_units(path, record, theme)
    work = path / f"assemble-like-{theme}"
    work.mkdir()
    begin = time.monotonic()
    pages = []
    for unit in units:
        pages += [str(unit["pdf"]), f"1-{unit['pages']}"]
    stage = work / "stage.pdf"
    subprocess.run(["qpdf", str(units[0]["pdf"]), "--pages", *pages, "--", str(stage)], check=True)
    concatenated = time.monotonic()
    with ThreadPoolExecutor(max_workers=2) as pool:
        reference, candidate = pool.map(assemble.Graph, (primary_stage, stage))
    differences = stage_differences(reference, candidate)
    compared = time.monotonic()
    if differences:
        return dict(refused="derived stage differs from the primary stage", differences=differences[:10],
                    seconds=compared - begin)
    partial = out.with_name(out.name + ".partial")
    subprocess.run(["qpdf", str(stage), f"--update-from-json={rewrite}", str(partial)], check=True)
    subprocess.run(["qpdf", "--check", str(partial)], check=True, stdout=subprocess.DEVNULL)
    partial.replace(out)
    done = time.monotonic()
    return dict(seconds=done - begin, phases=dict(concatenate=concatenated - begin, compare=compared - concatenated,
                                                  rewrite=done - compared))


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
        # Each derived appearance is assembled twice: reusing the primary
        # assembly (the candidate output) and in full (the reference).
        pl4["derived_assembly"], pl4["derived_assembly_like"] = {}, {}
        for t in transforms:
            pl4["derived_assembly_like"][t] = assemble_like(out / "pl4-units", pl4, t, out / "pl4-units" / f"{t}.pdf")
            full = out / "pl4-units" / f"{t}-full.pdf"
            pl4["derived_assembly"][t] = assemble_theme(out / "pl4-units", pl4, t, args.port, full)
            if "refused" in pl4["derived_assembly_like"][t]:
                shutil.copy2(full, out / "pl4-units" / f"{t}.pdf")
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
            if theme != primary:
                full = out / "pl4-units" / f"{theme}-full.pdf"
                report["equivalence"][theme]["full_assembly"] = against_units(
                    full, candidate, out / "compare-full" / theme, args.dpi)
            benchmark.save(out / "report.json", report)
        report["timing"] = timing(report, themes, transforms)
        report["passed"] = (len(transforms) == len(others) and all(
            e["units"]["passed"] and e["control"]["passed"] and e.get("full_assembly", {}).get("passed", True)
            for e in report["equivalence"].values())
            and not any("refused" in a for a in pl4["derived_assembly_like"].values()))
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
    pl4_assembly = sum(a["seconds"] for a in report["pl4"]["derived_assembly"].values())
    like = report["pl4"].get("derived_assembly_like", {})
    return dict(
        monolithic={t: stage(report["controls"][t])["seconds"] for t in themes},
        monolithic_total=sum(stage(report["controls"][t])["seconds"] for t in themes),
        units=units, units_total=sum(units.values()),
        units_wall={t: r["units_wall_seconds"] for t, r in report["units"].items()},
        pl4_units=report["pl4"]["seconds"] + pl4_assembly, pl4_units_build=report["pl4"]["seconds"],
        pl4_units_wall=report["pl4"]["units_wall_seconds"], pl4_extra_assembly=pl4_assembly,
        pl4_units_reusing_assembly=report["pl4"]["seconds"] + sum(a.get("seconds") or 0 for a in like.values()),
        pl4_unit_hook_seconds=hook, per_unit=per_unit,
        changed_unit_mean=dict(pl4=sum(r["pl4_seconds"] for r in per_unit) / len(per_unit),
                               separate=sum(r["separate_total"] for r in per_unit) / len(per_unit)),
        assembly_per_appearance={t: a["seconds"] for t, a in report["pl4"]["derived_assembly"].items()},
        assembly_like_per_appearance={t: a.get("seconds") for t, a in like.items()},
        assembly_like_refused={t: a["refused"] for t, a in like.items() if "refused" in a},
        primary_assembly=report["pl4"]["assembly"]["seconds"])


if __name__ == "__main__":
    main()
