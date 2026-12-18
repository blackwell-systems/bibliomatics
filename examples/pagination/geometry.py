"""PL4: lay a multi-theme edition out once and print it once per appearance.

Two themes share geometry when their stylesheets are equal after removing
paint declarations (colors and color-only backgrounds) and their converted
HTML is equal after mapping theme-variant image names. Their page geometry is
then expected to be identical, so one layout in the viewer can be printed
once per appearance: the primary theme as laid out, each derived theme after
a paint-only transform of the laid-out DOM (geometry_hook.mjs). The contract
is checked statically before rendering and the geometry is fingerprinted in
the browser before every print; a theme that fails either is refused and
rendered separately. Each derived PDF is compared with an independent render
of its own theme on the same renderer and port.

Run on a hosted runner only (see .github/workflows/pagination-geometry.yml).
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import statistics
import subprocess

import benchmark
import designs
from fixture import HERE, SCALES, SHAPES, generate
import logical
from profile_run import measure

RENDERER = "11.6.1"
# The CLI 11.6.1 build chunk rewritten in memory by geometry_loader.mjs.
CHUNK = ("build-DWlNHY1h.js", "a4f86995784c3e0ff0262ab7cbe493d7f3a80a20eea27a094e09b47f935034bb")
# Paint longhands that cannot change geometry. ``background`` is accepted only
# with a single color value and is treated as background-color.
PAINT_PROPERTIES = frozenset((
    "color", "background-color", "border-color", "border-top-color", "border-right-color",
    "border-bottom-color", "border-left-color", "outline-color", "text-decoration-color",
    "column-rule-color", "fill", "stroke", "caret-color", "text-emphasis-color"))
# The same set as matched against inline longhands in the laid-out DOM.
PAINT_PATTERN = ("^(color|background-color|border-(top|right|bottom|left)-color|outline-color|"
                 "text-decoration-color|column-rule-color|fill|stroke|caret-color|text-emphasis-color)$")
NAMED = {"white": (255, 255, 255), "black": (0, 0, 0)}
# Where Core 2.47.2 writes @page paint in the laid-out DOM (inventory of run
# 50208476839): the background on the bleed box, the color on the page box and
# on every margin box.
PAGE_TARGETS = {"background-color": "[data-vivliostyle-bleed-box]",
                "color": "[data-vivliostyle-page-box], [data-vivliostyle-page-margin-box]"}
SVG_SIZE = re.compile(r'<svg\b[^>]*>')
# Negative control for the in-browser gate: a transform that moves text must be
# refused as a geometry change and never printed.
PROBE = dict(theme="probe-geometry-change", output="/nonexistent/probe.pdf",
             transform=dict(palette=[], pageSet=[dict(target="p", property="padding-top", value="3px")],
                            images={}, residue=[], require_mapped=False))


class Refused(Exception):
    """The themes do not share geometry, or the transform cannot be derived."""


def color(value):
    """Normalize a CSS color literal to 'rgb(r, g, b)', or None if it is not one."""
    v = value.strip().lower()
    if v in NAMED:
        return "rgb({}, {}, {})".format(*NAMED[v])
    m = re.fullmatch(r"#([0-9a-f]{3}|[0-9a-f]{6})", v)
    if m:
        h = m.group(1)
        if len(h) == 3:
            h = "".join(c * 2 for c in h)
        return "rgb({}, {}, {})".format(*(int(h[i:i + 2], 16) for i in (0, 2, 4)))
    m = re.fullmatch(r"rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)", v)
    if m:
        return "rgb({}, {}, {})".format(*map(int, m.groups()))
    return None


def _strip(css):
    return re.sub(r"/\*.*?\*/", "", css, flags=re.S)


def parse(css):
    """Flatten a stylesheet into [(context, [(property, value)])].

    ``context`` is the tuple of enclosing preludes (at-rules and selectors),
    whitespace-normalized. Quoted strings are kept intact.
    """
    text = _strip(css)
    n = len(text)
    rules = []

    def norm(s):
        return " ".join(s.split())

    def block(i, context):
        decls, buf = [], ""
        while i < n:
            c = text[i]
            if c in "\"'":
                j = text.index(c, i + 1) + 1
                buf += text[i:j]
                i = j
                continue
            if c == "{":
                head, _, prelude = buf.rpartition(";")
                decls.extend(declarations(head))
                i = block(i + 1, context + (norm(prelude),))
                buf = ""
                continue
            if c == "}":
                decls.extend(declarations(buf))
                rules.append((context, decls))
                return i + 1
            buf += c
            i += 1
        if context:
            raise ValueError("unterminated block")
        decls.extend(declarations(buf))
        if decls:
            raise ValueError("declarations outside any rule")
        return i

    def declarations(s):
        out = []
        for part in re.findall(r'(?:"[^"]*"|\'[^\']*\'|[^;"\'])+', s):
            if part.strip():
                prop, sep, value = part.partition(":")
                if not sep:
                    raise ValueError(f"malformed declaration: {part.strip()!r}")
                out.append((prop.strip().lower(), norm(value)))
        return out

    block(0, ())
    # A rule is recorded when it closes, so a nested rule precedes its parent.
    # Contexts differ, so this order is the same for every theme.
    return [(ctx, decls) for ctx, decls in rules if decls]


def paint(prop, value):
    """The paint longhand a declaration sets, or None if it is not paint-only."""
    if prop in PAINT_PROPERTIES:
        return prop
    if prop == "background" and color(value) is not None:
        return "background-color"
    return None


def projection(rules):
    """Rules with every paint declaration removed (empty rules dropped)."""
    out = []
    for ctx, decls in rules:
        kept = [(p, v) for p, v in decls if paint(p, v) is None]
        if kept:
            out.append((ctx, kept))
    return out


def slots(rules):
    """{(context, paint longhand): value} in cascade order (later wins)."""
    out = {}
    for ctx, decls in rules:
        for p, v in decls:
            longhand = paint(p, v)
            if longhand is not None:
                out[(ctx, longhand)] = v
    return out


def root_color(theme_slots):
    """The color a theme sets on the root element (last html or :root rule)."""
    found = [v for (ctx, prop), v in theme_slots.items() if prop == "color" and len(ctx) == 1
             and {"html", ":root"} & {sel.strip() for sel in ctx[0].split(",")}]
    return found[-1] if found else None


def page_context(ctx):
    return bool(ctx) and ctx[0].startswith("@page")


def svg_size(text):
    """width, height and viewBox attributes of an SVG's root element."""
    m = SVG_SIZE.search(text)
    if not m:
        raise Refused("theme image is not an SVG document")
    attrs = dict(re.findall(r'\b(width|height|viewBox)="([^"]*)"', m.group(0)))
    if set(attrs) != {"width", "height", "viewBox"}:
        raise Refused("theme image lacks explicit width, height and viewBox")
    return attrs


def contract(primary, derived, images=None):
    """Check that two prepared theme directories share geometry; derive the transform.

    ``images`` maps a primary image name to the derived theme's image name.
    Returns the transform for geometry_hook.mjs and a description. Raises
    Refused with the reason otherwise.
    """
    images = images or {}
    a = parse((primary / "layout.css").read_text())
    b = parse((derived / "layout.css").read_text())
    pa, pb = projection(a), projection(b)
    if pa != pb:
        diff = next((x, y) for x, y in zip(pa + [None], pb + [None]) if x != y)
        raise Refused(f"layout-affecting styles differ: {diff[0]!r} != {diff[1]!r}")
    html = (primary / "book.html").read_text()
    mapped = html
    for old, new in images.items():
        mapped = mapped.replace(f'src="{old}"', f'src="{new}"')
    if mapped != (derived / "book.html").read_text():
        raise Refused("converted HTML differs beyond theme image names")
    for old, new in images.items():
        if svg_size((primary / old).read_text()) != svg_size((derived / new).read_text()):
            raise Refused(f"theme images {old} and {new} differ in declared size")
    if (primary / "targets.json").read_bytes() != (derived / "targets.json").read_bytes():
        raise Refused("print index targets differ")
    sa, sb = slots(a), slots(b)
    palette, page_set, residue = {}, [], set()
    for key in sorted(set(sa) | set(sb)):
        ctx, prop = key
        va, vb = sa.get(key), sb.get(key)
        if page_context(ctx) and prop == "color":
            # The page context inherits color from the root element: without an
            # @page color, Core writes the root color on the page and margin
            # boxes (run 50208476839 inventory, light theme).
            va, vb = va or root_color(sa), vb or root_color(sb)
        if va == vb:
            continue
        if page_context(ctx):
            if ctx != ("@page",) or prop not in PAGE_TARGETS:
                raise Refused(f"unsupported page-context paint {ctx} {prop}")
            target = None if vb is None else color(vb)
            if vb is not None and target is None:
                raise Refused(f"page paint {prop}: {vb!r} is not a color literal")
            page_set.append(dict(target=PAGE_TARGETS[prop], property=prop, value=target))
            if va is not None:
                residue.add(color(va))
            continue
        if va is None or vb is None:
            raise Refused(f"paint {prop} on {' '.join(ctx)} is set by one theme only")
        ca, cb = color(va), color(vb)
        if ca is None or cb is None:
            raise Refused(f"paint {prop} on {' '.join(ctx)} is not a color literal")
        if palette.get(ca, cb) != cb:
            raise Refused(f"primary color {ca} maps to both {palette[ca]} and {cb}")
        palette[ca] = cb
    # A palette color also used by paint that does not change would be recolored.
    for key, va in sa.items():
        if sb.get(key) == va and color(va) in palette:
            raise Refused(f"color {color(va)} is shared by an unchanged slot {key}")
    # Primary colors that the derived theme never uses must not survive.
    residue |= set(palette)
    residue -= set(palette.values()) | {color(v) for v in sb.values()}
    transform = dict(palette=sorted(palette.items()), pageSet=page_set, images=images,
                     residue=sorted(c for c in residue if c), require_mapped=bool(palette))
    return transform


def prepare(path, assets, scale, theme, chapters, record, themed_images):
    """Generate and convert one theme's sources exactly as the benchmark does."""
    path.mkdir()
    generate(path, assets, scale, theme, chapters)
    env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(path / "targets.json"))
    measure(path, record, "convert", ["asciidoctor", "--failure-level", "WARN", "-r",
            assets / "print_index.rb", "-a", "stylesheet=layout.css", "-a", "linkcss",
            "-a", "webfonts!", "book.adoc"], env)
    if themed_images:
        themed(path, theme)
    record["sources"] = {name: benchmark.sha(path / name) for name in sorted(os.listdir(path))
                         if (path / name).is_file() and not name.endswith(".log")}


THEME_STROKE = {"light": "#1f5fbf", "dark": "#f0c050", "wide": "#1f5fbf"}


def themed(path, theme):
    """Replace the shared pulse image with a theme-specific one of equal size."""
    svg = (path / "pulse.svg").read_text().replace('stroke="#658ad0"', f'stroke="{THEME_STROKE[theme]}"')
    if svg == (path / "pulse.svg").read_text():
        raise ValueError("pulse image has no stroke to vary")
    (path / f"pulse-{theme}.svg").write_text(svg)
    (path / "pulse.svg").unlink()
    html = (path / "book.html").read_text()
    if html.count('src="pulse.svg"') < 1:
        raise ValueError("no pulse image references")
    (path / "book.html").write_text(html.replace('src="pulse.svg"', f'src="pulse-{theme}.svg"'))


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
# identifier and the browser's DOM node identifiers in the structure tree.
VOLATILE = [(re.compile(rb"/(CreationDate|ModDate) \(D:[^)]*\)"), rb"/\1 (D:)"),
            (re.compile(rb"/ID \[<[0-9a-f]+><[0-9a-f]+>\]"), rb"/ID [<>]"),
            (re.compile(rb"\(node[0-9]+\)"), rb"(node)")]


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


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--scale", type=int, choices=SCALES, default=16)
    parser.add_argument("--chapters", type=int, choices=sorted(SHAPES), default=8)
    parser.add_argument("--primary", choices=("light", "dark"), default="light",
                        help="theme laid out; the other one is derived")
    parser.add_argument("--themed-images", action="store_true",
                        help="give each theme its own pulse image of equal size")
    parser.add_argument("--inventory", action="store_true",
                        help="dump the laid-out DOM paint inventory (small scales only)")
    parser.add_argument("--dpi", type=int, default=40, help="full-page raster comparison resolution")
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--samples", type=int, choices=range(1, 4), default=1,
                        help="timing samples of the three renders (the first is verified)")
    args = parser.parse_args()
    benchmark.use_renderer(RENDERER)
    args.browser = args.browser.resolve(strict=True)
    other = "dark" if args.primary == "light" else "light"
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, scale=args.scale, chapters=args.chapters, renderer=RENDERER,
                  primary=args.primary, derived=[other], themed_images=args.themed_images, port=args.port,
                  chunk=CHUNK[0], chunk_sha256=CHUNK[1], dpi=args.dpi, stages=[], passed=False)
    try:
        report["identity"] = benchmark.identity(args.browser)
        assets = out / "assets"
        subprocess.run([str(benchmark.TOOL), "assets", "--dir", str(assets)], check=True)
        # Sources: the primary run, every control and the deliberately incompatible wide theme.
        sources = {}
        for name, theme in (("derived", args.primary), (f"control-{args.primary}", args.primary),
                            (f"control-{other}", other), ("source-wide", "wide")):
            record = report.setdefault("prepare", {}).setdefault(name, dict(stages=[]))
            prepare(out / name, assets, args.scale, theme, args.chapters, record, args.themed_images)
            sources[name] = out / name
        images = {f"pulse-{args.primary}.svg": f"pulse-{other}.svg"} if args.themed_images else {}
        if report["prepare"]["derived"]["sources"] != report["prepare"][f"control-{args.primary}"]["sources"]:
            raise RuntimeError("the derived run and the primary control have different sources")
        for name in images.values():
            # The derived theme's images must be served next to the laid-out document.
            shutil.copy2(out / f"control-{other}" / name, out / "derived" / name)
        # Required refusal: a page size change must never be derived.
        try:
            contract(out / "derived", out / "source-wide", {f"pulse-{args.primary}.svg": "pulse-wide.svg"}
                     if args.themed_images else {})
            raise RuntimeError("the wide theme was accepted as sharing geometry")
        except Refused as e:
            report["wide_refused"] = str(e)
        try:
            transform = contract(out / "derived", out / f"control-{other}", images)
            report["contract"] = dict(accepted=True, transform=transform)
        except Refused as e:
            report["contract"] = dict(accepted=False, reason=str(e))
            transform = None
        # A small untimed warm-up render, so the first measured render is not
        # the only one that pays for a cold browser and module cache.
        warm = dict(stages=[])
        prepare(out / "warmup", assets, 16, args.primary, 8, warm, False)
        render(out / "warmup", warm, args)
        report["warmup_seconds"] = stage(warm)["seconds"]

        def derived_spec(path):
            return dict(chunk=CHUNK[0], sha256=CHUNK[1], paint=PAINT_PATTERN, fingerprint=True,
                        report=str(path / "pl4-run.json"),
                        inventory=dict(path=str(path / "inventory.json"), html_pages=4) if args.inventory else None,
                        derived=([] if transform is None else
                                 [dict(theme=other, output=str(path / f"{other}.pdf"), transform=transform)])
                        + [PROBE])
        # Independent controls, then one layout with derived prints.
        controls = {}
        order = [args.primary, "derived", other]
        for item in order:
            if item == "derived":
                path = out / "derived"
                record = report.setdefault("derived_run", dict(stages=[]))
                spec = derived_spec(path)
                render(path, record, args, spec)
                record["hook"] = hook = json.loads((path / "pl4-run.json").read_text())
                geometry_pages = (hook["primary"]["geometry"] or {}).get("pages")
                if geometry_pages != pages_of(path / "book.pdf"):
                    raise RuntimeError(f"fingerprint covers {geometry_pages} pages of {pages_of(path / 'book.pdf')}")
                probe = next(d for d in hook["derived"] if d["theme"] == PROBE["theme"])
                report["probe_refused"] = probe.get("refused")
                if probe["printed"] or probe.get("refused") != ["geometry changed"]:
                    raise RuntimeError("the geometry gate accepted a deliberate geometry change")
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
        report["equivalence"] = {}
        report["equivalence"][args.primary] = equivalence(controls[args.primary], derived_dir / "book.pdf",
                                                          out / "compare" / args.primary, args.dpi)
        produced = derived_dir / f"{other}.pdf"
        if produced.exists():
            preflight(derived_dir, produced, report["derived_run"], args)
            report["equivalence"][other] = equivalence(controls[other], produced, out / "compare" / other, args.dpi)
        # Further timing samples in rotated order; sources are copied, outputs
        # are not verified again but every derived print must still happen.
        report["samples"] = []
        for i in range(1, args.samples):
            sample = {}
            for item in order[i % 3:] + order[:i % 3]:
                source = out / ("derived" if item == "derived" else f"control-{item}")
                path = out / f"sample{i}" / item
                path.mkdir(parents=True)
                names = list(report["prepare"]["derived" if item == "derived" else f"control-{item}"]["sources"])
                names += list(images.values()) if item == "derived" else []
                for name in names:
                    shutil.copy2(source / name, path / name)
                record = dict(stages=[])
                render(path, record, args, derived_spec(path) if item == "derived" else None)
                if item == "derived":
                    hook = json.loads((path / "pl4-run.json").read_text())
                    if transform is not None and not (path / f"{other}.pdf").exists():
                        raise RuntimeError(f"sample {i} did not print the derived appearance")
                    record["hook_events"] = hook["events"]
                sample[item] = dict(seconds=stage(record)["seconds"], phases=stage(record).get("phase_seconds"))
            report["samples"].append(sample)
            benchmark.save(out / "report.json", report)
        report["timing"] = timing(report, args.primary, other)
        report["passed"] = (report["contract"]["accepted"] and produced.exists()
                            and all(e["passed"] for e in report["equivalence"].values()))
    finally:
        benchmark.save(out / "report.json", report)
    if not report["passed"]:
        raise SystemExit("PL4 derived appearances are not equivalent to separate renders")


def stage(record, name="render"):
    return next(s for s in record["stages"] if s["stage"] == name)


def timing(report, primary, other):
    """Separate renders against one layout with derived prints."""
    separate = {t: stage(report["controls"][t]) for t in (primary, other)}
    derived = stage(report["derived_run"])
    events = {e["name"]: e["ms"] / 1000 for e in report["derived_run"]["hook"]["events"]}
    runs = [dict(separate={t: separate[t]["seconds"] for t in separate}, derived=derived["seconds"])]
    runs += [dict(separate={t: s[t]["seconds"] for t in (primary, other)}, derived=s["derived"]["seconds"])
             for s in report.get("samples", [])]
    medians = dict(separate_total_seconds=statistics.median(sum(r["separate"].values()) for r in runs),
                   derived_seconds=statistics.median(r["derived"] for r in runs))
    medians["saving_seconds"] = medians["separate_total_seconds"] - medians["derived_seconds"]
    return dict(samples=len(runs), per_sample=runs, median=medians,
        separate_seconds={t: s["seconds"] for t, s in separate.items()},
        separate_total_seconds=sum(s["seconds"] for s in separate.values()),
        separate_phases={t: s.get("phase_seconds") for t, s in separate.items()},
        derived_seconds=derived["seconds"], derived_phases=derived.get("phase_seconds"),
        hook_seconds=events,
        saving_seconds=sum(s["seconds"] for s in separate.values()) - derived["seconds"])


if __name__ == "__main__":
    main()
