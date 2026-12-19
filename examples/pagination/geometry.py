"""Fixture, theme and comparison helpers shared by the rendering research scripts.

Builds the synthetic multi-theme fixture (prepare, sources, themed) and
compares two PDFs (equivalence: edition, logical anchors, full raster and
masked structure). The appearances acceptance, the driver spike, the origin
and snap probes and the units acceptances use it; `bibliomatics appearances`
itself lays an edition out once and prints every appearance.
"""
import json
import os
import re
import shutil
import subprocess

from appearance import (EXTRA_THEMES, ROLE_ADOC, ROLE_BASE, THEME_STROKE, custom_theme, pulse_png, role_theme)
import benchmark
import designs
from fixture import ACCEPTANCE, SCALES, generate  # SCALES and generate are re-exported
import logical
from profile_run import measure

RENDERER = "11.6.1"
# The CLI 11.6.1 build chunk the hook path's loader (internal/appearance/assets/loader.mjs) rewrites in memory.
CHUNK = ("build-DWlNHY1h.js", "a4f86995784c3e0ff0262ab7cbe493d7f3a80a20eea27a094e09b47f935034bb")
THEMES = ("light", "dark", *EXTRA_THEMES)
STYLES = ("fixture", "custom", "roles")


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


def pages_of(pdf):
    info = benchmark.output("pdfinfo", str(pdf))
    return int(next(line.split()[-1] for line in info.splitlines() if line.startswith("Pages:")))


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
