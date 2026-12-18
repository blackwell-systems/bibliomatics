"""PL4: lay a multi-theme edition out once and print it once per appearance.

Themes share geometry when appearance.contract accepts them: stylesheets equal
without paint, converted HTML equal except theme image sources of equal
intrinsic size. One layout in the viewer is then printed once per appearance:
the primary theme as laid out, each derived theme after a paint-only
transform of the laid-out DOM (geometry_hook.mjs). The contract is checked
before rendering and the geometry is fingerprinted in the browser before
every print; a theme that fails either is refused and rendered separately.
Each derived PDF is compared with an independent render of its own theme on
the same renderer and port.

Run on a hosted runner only (see .github/workflows/pagination-geometry.yml).
"""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import statistics
import subprocess

from appearance import (EXTRA_THEMES, PAINT_PATTERN, ROLE_ADOC, ROLE_BASE, THEME_STROKE, Refused, contract, custom_theme,
                        pulse_png, role_theme)
import benchmark
import designs
from fixture import ACCEPTANCE, HERE, SCALES, SHAPES, generate
import logical
from profile_run import measure

RENDERER = "11.6.1"
# The CLI 11.6.1 build chunk rewritten in memory by geometry_loader.mjs.
CHUNK = ("build-DWlNHY1h.js", "a4f86995784c3e0ff0262ab7cbe493d7f3a80a20eea27a094e09b47f935034bb")
THEMES = ("light", "dark", *EXTRA_THEMES)
STYLES = ("fixture", "custom", "roles")
IMAGES = ("none", "svg", "png")
# Negative control for the in-browser gate: a transform that moves text must be
# refused as a geometry change and never printed. On by default for research
# runs; --no-probe measures the production path without it.
PROBE = dict(theme="probe-geometry-change", output="/nonexistent/probe.pdf",
             transform=dict(palette=[], pageSet=[dict(target="p", property="padding-top", value="3px")],
                            images={}, residue=[], require_mapped=False))


def prepare(path, assets, scale, theme, chapters, record, images="none", style="fixture"):
    """Generate and convert one theme's sources exactly as the benchmark does.

    Fixture light, dark and wide are generated unchanged. Other themes, and
    every theme in the custom-property style, start from the light fixture and
    replace its theme stylesheet only.
    """
    path.mkdir()
    sources(path, assets, scale, theme, chapters, style)
    env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(path / "targets.json"))
    measure(path, record, "convert", ["asciidoctor", "--failure-level", "WARN", "-r",
            assets / "print_index.rb", "-a", "stylesheet=layout.css", "-a", "linkcss",
            "-a", "webfonts!", "book.adoc"], env)
    if style == "roles":
        # A shared base stylesheet, linked before the theme's own.
        (path / "base.css").write_text(ROLE_BASE)
        html = (path / "book.html").read_text()
        link = '<link rel="stylesheet"'
        if link not in html:
            raise ValueError("no stylesheet link to precede")
        (path / "book.html").write_text(html.replace(link, '<link rel="stylesheet" href="base.css">\n' + link, 1))
    if images != "none":
        # The roles style writes theme image sources with a leading "./", as
        # Asciidoctor does with imagesdir=. .
        themed(path, theme, images, "./" if style == "roles" else "")
    record["sources"] = {name: benchmark.sha(path / name) for name in sorted(os.listdir(path))
                         if (path / name).is_file() and not name.endswith(".log")}


def sources(path, assets, scale, theme, chapters, style="fixture"):
    """Write the AsciiDoc source, stylesheet and image for one theme."""
    native = style == "fixture" and theme in ("light", "dark", "wide")
    generate(path, assets, scale, theme if native or theme == "wide" else "light", chapters)
    if not native:
        css = (path / "layout.css").read_text()
        light = (ACCEPTANCE / "light.css").read_text()
        if css.count(light) != 1:
            raise ValueError("cannot locate the light theme stylesheet")
        if style == "roles":
            replacement = role_theme(theme)
            # Admonitions and an inline diagram for the scoped and numeric roles.
            with (path / "book.adoc").open("a") as f:
                f.write(ROLE_ADOC)
        elif style == "custom":
            replacement = custom_theme("light" if theme == "wide" else theme)
        else:
            replacement = EXTRA_THEMES[theme]
        (path / "layout.css").write_text(css.replace(light, replacement))


def themed(path, theme, kind="svg", prefix=""):
    """Replace the shared pulse image with a theme-specific one of equal size."""
    name = f"pulse-{theme}.{kind}"
    if kind == "svg":
        svg = (path / "pulse.svg").read_text().replace('stroke="#658ad0"', f'stroke="{THEME_STROKE[theme]}"')
        if svg == (path / "pulse.svg").read_text():
            raise ValueError("pulse image has no stroke to vary")
        (path / name).write_text(svg)
    elif kind == "png":
        (path / name).write_bytes(pulse_png(THEME_STROKE[theme]))
    else:
        raise ValueError("unsupported theme image kind")
    (path / "pulse.svg").unlink()
    html = (path / "book.html").read_text()
    if html.count('src="pulse.svg"') < 1:
        raise ValueError("no pulse image references")
    (path / "book.html").write_text(html.replace('src="pulse.svg"', f'src="{prefix}{name}"'))


def cli(args, out, spec=None):
    """The CLI build command, preloaded with the hook when a spec is given."""
    base = ["build", "book.html", "--port", str(args.port), "--executable-browser", str(args.browser),
            "--timeout", "2147483", "-o", out]
    if spec is None:
        return [str(benchmark.CLI), *base]
    entry = benchmark.RENDERER / "node_modules/@vivliostyle/cli/dist/cli.js"
    return ["node", "--import", (HERE / "geometry_hook.mjs").as_uri(), str(entry), *base]


def render(path, record, args, spec=None):
    env = None
    if spec is not None:
        benchmark.save(path / "pl4-spec.json", spec)
        env = dict(os.environ, PL4_SPEC=str(path / "pl4-spec.json"))
    measure(path, record, "render", cli(args, "book.pdf", spec), env)


def pages_of(pdf):
    info = benchmark.output("pdfinfo", str(pdf))
    return int(next(line.split()[-1] for line in info.splitlines() if line.startswith("Pages:")))


def preflight(path, pdf, record, args):
    """The benchmark's native preflight for a monolithic render, on any output PDF."""
    stem = pdf.stem
    text = path / f"{stem}.txt"
    subprocess.run(["pdftotext", "-layout", str(pdf), str(text)], check=True)
    pages = text.read_text().split("\f")
    if pages.pop() != "":
        raise ValueError("missing final page delimiter")
    targets = json.loads((path / "targets.json").read_text())
    manifest = path / f"{stem}.manifest.json"
    benchmark.save(manifest, benchmark.expectations(pages, targets, args.port, None, args.chapters))
    report = path / f"{stem}.preflight.json"
    subprocess.run([str(benchmark.TOOL), "pdf-verify", "--input", str(pdf), "--manifest", str(manifest),
                    "--report", str(report)], check=True)
    result = json.loads(report.read_text())
    ok = result["passed"] and result["pages"] == len(pages) and result["pdf_sha256"] == benchmark.sha(pdf)
    record[f"{stem}_preflight"] = dict(passed=ok, pages=len(pages))
    if not ok:
        raise RuntimeError(f"preflight failed for {pdf}")


def outline_count(items):
    return sum(1 + outline_count(item.get("kids", [])) for item in items)


def facts(pdf):
    """File size, tagging, outline and destination facts of a PDF."""
    raw = subprocess.check_output(["qpdf", "--json=2", "--json-key=outlines", str(pdf)])
    keys = designs.catalog_keys(pdf)
    return dict(bytes=pdf.stat().st_size, sha256=benchmark.sha(pdf), pages=pages_of(pdf),
                catalog_keys=keys, tagged="/StructTreeRoot" in keys,
                outline_items=outline_count(json.loads(raw).get("outlines", [])),
                named_destinations=len(logical.destinations(pdf)))


def ppm(file):
    """(width, height, bytes) of a binary P6 file written by pdftoppm."""
    data = file.read_bytes()
    m = re.match(rb"P6\s+(\d+)\s+(\d+)\s+255\s", data)
    if not m:
        raise ValueError(f"unexpected raster format in {file}")
    return int(m.group(1)), int(m.group(2)), data[m.end():]


def raster_diff(reference, candidate, scratch, dpi, batch=50):
    """Compare every page in color at ``dpi``; describe each differing page.

    Returns {pages, identical, differing: [{page, pixels, strong, max_delta,
    box: [x0, y0, x1, y1] in pixels]}}. ``strong`` counts pixels with a
    channel difference above 32 (not antialiasing noise).
    """
    total = pages_of(reference)
    if pages_of(candidate) != total:
        raise ValueError("page counts differ")
    differing, identical = [], 0
    for first in range(1, total + 1, batch):
        last = min(total, first + batch - 1)
        for side, pdf in (("ref", reference), ("cand", candidate)):
            d = scratch / side
            shutil.rmtree(d, ignore_errors=True)
            d.mkdir(parents=True)
            subprocess.run(["pdftoppm", "-r", str(dpi), "-f", str(first), "-l", str(last), str(pdf),
                            str(d / "p")], check=True)
        ref_files = sorted((scratch / "ref").glob("p-*.ppm"))
        cand_files = sorted((scratch / "cand").glob("p-*.ppm"))
        if len(ref_files) != last - first + 1 or len(cand_files) != len(ref_files):
            raise ValueError("missing rasterized pages")
        for page, (rf, cf) in enumerate(zip(ref_files, cand_files), first):
            wa, ha, a = ppm(rf)
            wb, hb, b = ppm(cf)
            if (wa, ha) != (wb, hb):
                differing.append(dict(page=page, size=[[wa, ha], [wb, hb]]))
                continue
            if a == b:
                identical += 1
                continue
            pixels = strong = peak = 0
            x0, y0, x1, y1 = wa, ha, -1, -1
            row = wa * 3
            for y in range(ha):
                ra, rb = a[y * row:(y + 1) * row], b[y * row:(y + 1) * row]
                if ra == rb:
                    continue
                for x in range(wa):
                    i = x * 3
                    delta = max(abs(ra[i] - rb[i]), abs(ra[i + 1] - rb[i + 1]), abs(ra[i + 2] - rb[i + 2]))
                    if delta:
                        pixels += 1
                        strong += delta > 32
                        peak = max(peak, delta)
                        x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
            differing.append(dict(page=page, pixels=pixels, strong=strong, max_delta=peak,
                                  box=[x0, y0, x1, y1], of=wa * ha))
    shutil.rmtree(scratch, ignore_errors=True)
    return dict(pages=total, dpi=dpi, identical=identical, differing=differing)


# Fields that differ between any two renders: timestamps, the trailer file
# identifier and the browser's DOM node identifiers in the structure tree
# (prefixed per unit in assembled PDFs, see tagging.py).
VOLATILE = [(re.compile(rb"/(CreationDate|ModDate) \(D:[^)]*\)"), rb"/\1 (D:)"),
            (re.compile(rb"/ID \[<[0-9a-f]+><[0-9a-f]+>\]"), rb"/ID [<>]"),
            (re.compile(rb"\((?:u[0-9]+-)?node[0-9]+\)"), rb"(node)")]


def structure_diff(reference, candidate, scratch):
    """Compare the two files object by object (qpdf QDF form).

    Returns the number of differing lines before and after masking VOLATILE
    fields, with a sample of the masked differences. Equal masked files mean
    every content stream, font, image, link and outline entry is identical.
    """
    scratch.mkdir(parents=True, exist_ok=True)
    lines = []
    for name, pdf in (("ref.qdf", reference), ("cand.qdf", candidate)):
        subprocess.run(["qpdf", "--qdf", "--object-streams=disable", str(pdf), str(scratch / name)], check=True)
        lines.append((scratch / name).read_bytes().split(b"\n"))
    a, b = lines
    raw = sum(x != y for x, y in zip(a, b)) + abs(len(a) - len(b))

    def mask(line):
        for pattern, repl in VOLATILE:
            line = pattern.sub(repl, line)
        return line
    masked = [(i + 1, x, y) for i, (x, y) in enumerate(zip(a, b)) if x != y and mask(x) != mask(y)]
    shutil.rmtree(scratch, ignore_errors=True)
    return dict(lines=[len(a), len(b)], raw_differing_lines=raw, masked_differing_lines=len(masked)
                + abs(len(a) - len(b)), sample=[[n, x[:160].decode("latin-1"), y[:160].decode("latin-1")]
                                                for n, x, y in masked[:10]])


def equivalence(reference, candidate, out, dpi):
    """Every comparison of a derived PDF with its independently rendered control."""
    out.mkdir(parents=True, exist_ok=True)
    edition_report = out / "edition.json"
    status = subprocess.run([str(benchmark.TOOL), "pdf-compare", "--mode", "edition", "--reference",
                             str(reference), "--candidate", str(candidate), "--report", str(edition_report)]).returncode
    if status not in (0, 1):
        raise RuntimeError("edition comparison failed to run")
    edition = json.loads(edition_report.read_text())
    result = dict(edition_exit=status, edition_passed=edition.get("passed"),
                  edition_findings=edition.get("findings", []))
    result["logical"] = logical.compare(reference, candidate, edition, out / "logical")
    result["raster"] = raster_diff(reference, candidate, out / "raster", dpi)
    result["structure"] = structure_diff(reference, candidate, out / "qdf")
    result["reference"], result["candidate"] = facts(reference), facts(candidate)
    result["passed"] = (status == 0 and result["logical"]["passed"] and not result["raster"]["differing"])
    return result


def print_profile(directory, hook):
    """Compare every profile print with the reprint of the same appearance.

    Equal masked structure means the same content streams, fonts, images,
    links and destinations; raw prints carry no outline or metadata yet.
    """
    profile = hook.get("print_profile") or {}
    record = dict(hook={k: v for k, v in profile.items() if k != "pairs"}, comparisons={})
    for candidate, reference in profile.get("pairs", []):
        a, b = directory / f"{reference}.pdf", directory / f"{candidate}.pdf"
        if a.exists() and b.exists():
            same = pages_of(a) == pages_of(b)
            record["comparisons"][f"{candidate} vs {reference}"] = dict(
                structure=structure_diff(a, b, directory / "qdf"), pages=[pages_of(a), pages_of(b)],
                raster=raster_diff(a, b, directory / "raster", 40) if same else None)
    record["sizes"] = {f.stem: f.stat().st_size for f in sorted(directory.glob("*.pdf"))}
    for name in ("clone", "roundtrip"):
        a, b = directory / "fingerprint-primary.txt", directory / f"fingerprint-{name}.txt"
        if a.exists() and b.exists():
            x, y = a.read_text().splitlines(), b.read_text().splitlines()
            diff = [(i + 1, p, q) for i, (p, q) in enumerate(zip(x, y)) if p != q]
            record[f"{name}_fingerprint_diff"] = dict(lines=[len(x), len(y)], differing=len(diff), sample=diff[:20])
    return record


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--scale", type=int, choices=SCALES, default=16)
    parser.add_argument("--chapters", type=int, choices=sorted(SHAPES), default=8)
    parser.add_argument("--themes", default="light,dark",
                        help="comma-separated themes; the first is laid out, the others are derived "
                             f"(available: {', '.join(THEMES)})")
    parser.add_argument("--theme-style", choices=STYLES, default="fixture",
                        help="custom: every theme only declares root custom properties")
    parser.add_argument("--themed-images", choices=IMAGES, default="none",
                        help="give each theme its own pulse image of equal size")
    parser.add_argument("--no-probe", dest="probe", action="store_false",
                        help="production path: skip the deliberate geometry-change control")
    parser.add_argument("--lanes", type=int, choices=range(1, 5), default=1,
                        help="tabs that lay out the same publication and share the derived prints")
    parser.add_argument("--compare-lanes", type=int, choices=range(1, 5),
                        help="also time and verify the derived run with this many lanes, on the same runner")
    parser.add_argument("--untagged-draft", action="store_true",
                        help="DRAFT ONLY: print every appearance untagged (no structure tree)")
    parser.add_argument("--print-profile", action="store_true",
                        help="time and compare extra print variants after the derived prints")
    parser.add_argument("--inventory", action="store_true",
                        help="dump the laid-out DOM paint inventory (small scales only)")
    parser.add_argument("--dpi", type=int, default=40, help="full-page raster comparison resolution")
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--samples", type=int, choices=range(1, 4), default=1,
                        help="timing samples of every render (the first is verified)")
    args = parser.parse_args()
    themes = args.themes.split(",")
    if len(set(themes)) != len(themes) or len(themes) < 2 or not set(themes) <= set(THEMES):
        parser.error(f"choose two or more distinct themes from {', '.join(THEMES)}")
    benchmark.use_renderer(RENDERER)
    args.browser = args.browser.resolve(strict=True)
    primary, others = themes[0], themes[1:]
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=2, scale=args.scale, chapters=args.chapters, renderer=RENDERER,
                  themes=themes, primary=primary, derived=others, theme_style=args.theme_style,
                  themed_images=args.themed_images, probe=args.probe, lanes=args.lanes,
                  compare_lanes=args.compare_lanes, untagged_draft=args.untagged_draft, port=args.port,
                  chunk=CHUNK[0], chunk_sha256=CHUNK[1], dpi=args.dpi, stages=[], passed=False)
    try:
        report["identity"] = benchmark.identity(args.browser)
        assets = out / "assets"
        subprocess.run([str(benchmark.TOOL), "assets", "--dir", str(assets)], check=True)
        # Sources: the primary run, every control and the deliberately incompatible wide theme.
        report["prepare"] = {}
        for name, theme in [("derived", primary), *((f"control-{t}", t) for t in themes), ("source-wide", "wide")]:
            record = report["prepare"].setdefault(name, dict(stages=[]))
            prepare(out / name, assets, args.scale, theme, args.chapters, record, args.themed_images,
                    args.theme_style)
        if report["prepare"]["derived"]["sources"] != report["prepare"][f"control-{primary}"]["sources"]:
            raise RuntimeError("the derived run and the primary control have different sources")
        # Required refusal: a page size change must never be derived.
        try:
            contract(out / "derived", out / "source-wide")
            raise RuntimeError("the wide theme was accepted as sharing geometry")
        except Refused as e:
            report["wide_refused"] = str(e)
        transforms, report["contracts"] = {}, {}
        for theme in others:
            try:
                transform = contract(out / "derived", out / f"control-{theme}")
                for name in transform["images"].values():
                    # The derived theme's images are served next to the laid-out document.
                    source, target = out / f"control-{theme}" / name, out / "derived" / name
                    if target.exists() and target.read_bytes() != source.read_bytes():
                        raise Refused(f"image path {name} has different content in another theme")
                    target.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(source, target)
                transforms[theme] = transform
                report["contracts"][theme] = dict(accepted=True, transform=transform)
            except Refused as e:
                report["contracts"][theme] = dict(accepted=False, reason=str(e))
        # A small untimed warm-up render, so the first measured render is not
        # the only one that pays for a cold browser and module cache.
        warm = dict(stages=[])
        prepare(out / "warmup", assets, 16, primary, 8, warm, "none", args.theme_style)
        render(out / "warmup", warm, args)
        report["warmup_seconds"] = stage(warm)["seconds"]

        def derived_spec(path, profile=False, lanes=None):
            return dict(chunk=CHUNK[0], sha256=CHUNK[1], paint=PAINT_PATTERN, fingerprint=True,
                        report=str(path / "pl4-run.json"),
                        inventory=dict(path=str(path / "inventory.json"), html_pages=4) if args.inventory else None,
                        derived=[dict(theme=t, output=str(path / f"{t}.pdf"), transform=transforms[t])
                                 for t in others if t in transforms] + ([PROBE] if args.probe else []),
                        print_profile=dict(dir=str(path / "print-profile")) if profile else None,
                        lanes=lanes or args.lanes, production=not args.probe, untagged=args.untagged_draft)

        def copy_derived(path):
            path.mkdir(parents=True)
            names = list(report["prepare"]["derived"]["sources"])
            names += [n for t in transforms.values() for n in t["images"].values()]
            for file in names:
                (path / file).parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(out / "derived" / file, path / file)

        def check_hook(path, hook):
            geometry_pages = (hook["primary"]["geometry"] or {}).get("pages")
            if geometry_pages != pages_of(path / "book.pdf"):
                raise RuntimeError(f"fingerprint covers {geometry_pages} pages of {pages_of(path / 'book.pdf')}")
            if args.probe:
                probe = next(d for d in hook["derived"] if d["theme"] == PROBE["theme"])
                if probe["printed"] or probe.get("refused") != ["geometry changed"]:
                    raise RuntimeError("the geometry gate accepted a deliberate geometry change")
                return probe.get("refused")
            return None
        # Independent controls, then one layout with derived prints.
        controls = {}
        order = [primary, "derived", *others] + (["alt"] if args.compare_lanes else [])
        for item in order:
            if item == "alt":
                # The same derived run with another lane count, verified below.
                path = out / "derived-alt"
                copy_derived(path)
                record = report.setdefault("alt_run", dict(stages=[]))
                render(path, record, args, derived_spec(path, lanes=args.compare_lanes))
                record["hook"] = hook = json.loads((path / "pl4-run.json").read_text())
                check_hook(path, hook)
                benchmark.save(out / "report.json", report)
                continue
            if item == "derived":
                path = out / "derived"
                record = report.setdefault("derived_run", dict(stages=[]))
                render(path, record, args, derived_spec(path, args.print_profile))
                record["hook"] = hook = json.loads((path / "pl4-run.json").read_text())
                report["probe_refused"] = check_hook(path, hook)
                benchmark.save(out / "report.json", report)
                continue
            path = out / f"control-{item}"
            record = report.setdefault("controls", {}).setdefault(item, dict(stages=[]))
            spec = None
            if args.inventory:
                # Inventory only: no fingerprint, transform or extra print.
                spec = dict(chunk=CHUNK[0], sha256=CHUNK[1], paint=PAINT_PATTERN, fingerprint=False,
                            report=str(path / "pl4-run.json"), derived=[],
                            inventory=dict(path=str(path / "inventory.json"), html_pages=4))
            render(path, record, args, spec)
            controls[item] = path / "book.pdf"
            benchmark.save(out / "report.json", report)
        # Verification of every PDF, then equivalence of each derived PDF with its control.
        for item, pdf in controls.items():
            preflight(pdf.parent, pdf, report["controls"][item], args)
        derived_dir = out / "derived"
        preflight(derived_dir, derived_dir / "book.pdf", report["derived_run"], args)
        report["equivalence"] = {primary: equivalence(controls[primary], derived_dir / "book.pdf",
                                                      out / "compare" / primary, args.dpi)}
        for theme in others:
            produced = derived_dir / f"{theme}.pdf"
            if produced.exists():
                preflight(derived_dir, produced, report["derived_run"], args)
                report["equivalence"][theme] = equivalence(controls[theme], produced, out / "compare" / theme,
                                                           args.dpi)
            benchmark.save(out / "report.json", report)
        if args.compare_lanes:
            alt = out / "derived-alt"
            report["alt_equivalence"] = {}
            for theme in themes:
                produced = alt / ("book.pdf" if theme == primary else f"{theme}.pdf")
                if produced.exists():
                    preflight(alt, produced, report["alt_run"], args)
                    report["alt_equivalence"][theme] = equivalence(controls[theme], produced,
                                                                   out / "compare-alt" / theme, args.dpi)
            benchmark.save(out / "report.json", report)
        if args.print_profile:
            report["print_profile"] = print_profile(derived_dir / "print-profile", report["derived_run"]["hook"])
        # Further timing samples in rotated order; sources are copied, outputs
        # are not verified again but every derived print must still happen.
        report["samples"] = []
        for i in range(1, args.samples):
            sample = {}
            for item in order[i % len(order):] + order[:i % len(order)]:
                path = out / f"sample{i}" / item
                derived = item in ("derived", "alt")
                if derived:
                    copy_derived(path)
                else:
                    path.mkdir(parents=True)
                    for file in report["prepare"][f"control-{item}"]["sources"]:
                        shutil.copy2(out / f"control-{item}" / file, path / file)
                record = dict(stages=[])
                spec = derived_spec(path, lanes=args.compare_lanes if item == "alt" else None) if derived else None
                render(path, record, args, spec)
                if derived:
                    hook = json.loads((path / "pl4-run.json").read_text())
                    check_hook(path, hook)
                    missing = [t for t in transforms if not (path / f"{t}.pdf").exists()]
                    if missing:
                        raise RuntimeError(f"sample {i} did not print {missing}")
                    record["hook_events"] = hook["events"]
                sample[item] = dict(seconds=stage(record)["seconds"], phases=stage(record).get("phase_seconds"),
                                    hook_events=record.get("hook_events"))
            report["samples"].append(sample)
            benchmark.save(out / "report.json", report)
        report["timing"] = timing(report, themes, transforms)
        report["passed"] = (all(c["accepted"] for c in report["contracts"].values())
                            and set(report["equivalence"]) == set(themes)
                            and all(e["passed"] for e in report["equivalence"].values())
                            and (not args.compare_lanes or (set(report["alt_equivalence"]) == set(themes) and all(
                                e["passed"] for e in report["alt_equivalence"].values()))))
    finally:
        benchmark.save(out / "report.json", report)
    if not report["passed"]:
        raise SystemExit("PL4 derived appearances are not equivalent to separate renders")


def stage(record, name="render"):
    return next(s for s in record["stages"] if s["stage"] == name)


def hook_totals(events):
    """Seconds per hook activity (print, fingerprint, transform, ...), probe separate."""
    totals = {}
    for e in events:
        kind, _, what = e["name"].partition(":")
        key = "probe" if "probe" in what else kind
        totals[key] = totals.get(key, 0) + e["ms"] / 1000
    return totals


def timing(report, themes, transforms):
    """Separate renders of every theme against one layout with derived prints.

    Refused themes still need their separate render: ``pipeline`` adds them.
    """
    refused = [t for t in themes[1:] if t not in transforms]
    first = dict(separate={t: stage(report["controls"][t])["seconds"] for t in themes},
                 derived=stage(report["derived_run"])["seconds"],
                 hook=hook_totals(report["derived_run"]["hook"]["events"]))
    if "alt_run" in report:
        first["alt"] = stage(report["alt_run"])["seconds"]
        first["alt_hook"] = hook_totals(report["alt_run"]["hook"]["events"])
    runs = [first]
    for s in report.get("samples", []):
        run = dict(separate={t: s[t]["seconds"] for t in themes}, derived=s["derived"]["seconds"],
                   hook=hook_totals(s["derived"]["hook_events"]))
        if "alt" in s:
            run.update(alt=s["alt"]["seconds"], alt_hook=hook_totals(s["alt"]["hook_events"]))
        runs.append(run)
    for r in runs:
        r["separate_total"] = sum(r["separate"].values())
        r["pipeline"] = r["derived"] + sum(r["separate"][t] for t in refused)
    keys = ("separate_total", "derived", "pipeline") + (("alt",) if "alt" in first else ())
    median = {k: statistics.median(r[k] for r in runs) for k in keys}
    median["saving"] = median["separate_total"] - median["pipeline"]
    median["saving_fraction"] = median["saving"] / median["separate_total"]
    if "alt" in median:
        median["alt_saving_fraction"] = (median["separate_total"] - median["alt"]) / median["separate_total"]
    return dict(samples=len(runs), per_sample=runs, median=median, refused=refused,
                separate_phases={t: stage(report["controls"][t]).get("phase_seconds") for t in themes},
                derived_phases=stage(report["derived_run"]).get("phase_seconds"))


if __name__ == "__main__":
    main()
