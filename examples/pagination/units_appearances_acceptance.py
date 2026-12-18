"""Acceptance of `bibliomatics units render` with appearances (PL3 x PL4).

Prepares the five color-only themes of the appearances acceptance (roles
style, theme-specific SVG images) from one fixture, renders each theme's CLI
monolithic control, then builds every theme from units in one persistent
workspace: each unit laid out once under the role sentinels and printed once
per theme. Every theme's assembled PDF must pass the PL3 gates against its own
control (preflight with the print index, edition comparison including
destination names, logical anchors and rasters, tagging with artifact folios).
With --edit the fixture is edited before conversion and the workspace cache
of the previous build is reused.

Public synthetic fixture only; run on Actions, not locally.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import time

import appearances_acceptance
import benchmark
import edits
import geometry
import stableids
import tagging
import units_acceptance

THEMES = appearances_acceptance.THEMES
FILES = ("book.html", "layout.css", "base.css", "targets.json")


MARKER_CSS = """
/* PL3 x PL4 units: ordered list markers painted by a role */
.olist li::marker { color: var(--hyperlink); }
"""


def markers(path):
    """An ordered list in the first chapter whose markers take a role's colour."""
    lines = (path / "book.adoc").read_text().split("\n")
    at = edits.after_first_station(lines, 0)
    steps = [". Calibrate the gauge.", ". Record the reading.", ". Compare it with the reference.", ""]
    (path / "book.adoc").write_text("\n".join(lines[:at] + steps + lines[at:]))
    (path / "layout.css").write_text((path / "layout.css").read_text() + MARKER_CSS)


def prepare(path, assets, scale, theme, chapters, edit):
    """One theme's converted edition, as geometry.prepare in the roles style, with an optional edit."""
    path.mkdir(parents=True)
    geometry.sources(path, assets, scale, theme, chapters, "roles")
    markers(path)
    edits.apply(path, edit, chapters)
    env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(path / "targets.json"))
    subprocess.run(["asciidoctor", "--failure-level", "WARN", "-r", str(assets / "print_index.rb"), "-a",
                    "stylesheet=layout.css", "-a", "linkcss", "-a", "webfonts!", "book.adoc"], cwd=path, env=env, check=True)
    (path / "base.css").write_text(geometry.ROLE_BASE)
    html = (path / "book.html").read_text()
    link = '<link rel="stylesheet"'
    (path / "book.html").write_text(html.replace(link, '<link rel="stylesheet" href="base.css">\n' + link, 1))
    geometry.themed(path, theme, "svg", "./")
    stableids.rewrite(path)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--viewer-lib", type=Path, required=True)
    parser.add_argument("--renderer", type=Path, required=True, help="node_modules of the supported CLI (controls)")
    parser.add_argument("--workspace", type=Path, required=True, help="units workspace; its cache persists across builds")
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--scale", type=int, default=16)
    parser.add_argument("--chapters", type=int, default=8)
    parser.add_argument("--edit", choices=edits.CASES)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--workers", type=int, default=2)
    args = parser.parse_args()
    out, ws = args.out.resolve(), args.workspace.resolve()
    # The controls run from each theme's directory.
    args.renderer, args.browser = args.renderer.resolve(), args.browser.resolve()
    out.mkdir(parents=True)
    ws.mkdir(parents=True, exist_ok=True)
    tool = str(benchmark.TOOL)
    assets = out / "assets"
    subprocess.run([tool, "assets", "--dir", str(assets)], check=True, capture_output=True)
    result = dict(schema_version=1, scale=args.scale, chapters=args.chapters, edit=args.edit, themes=THEMES,
                  gates={}, appearances={}, controls={}, passed=False)

    def gate(name, ok, **detail):
        result["gates"][name] = dict(passed=bool(ok), **detail)

    try:
        for theme in THEMES:
            src = out / "src" / theme
            prepare(src, assets, args.scale, theme, args.chapters, args.edit)
            control = out / "control" / f"{theme}.pdf"
            control.parent.mkdir(parents=True, exist_ok=True)
            result["controls"][theme] = appearances_acceptance.separate(src, args.renderer, args, control)
            dest = ws / theme
            dest.mkdir(exist_ok=True)
            for name in FILES + (f"pulse-{theme}.svg",):
                shutil.copyfile(src / name, dest / name)
        config = dict(schema_version=1, entry=f"{THEMES[0]}/book.html", split=dict(by="part", isolate_index=True),
                      running_strings=[dict(name="instrument", **{"from": "h2"})], local_counters=["station"],
                      render=dict(viewer_lib=str(args.viewer_lib.resolve()), browser=str(args.browser.resolve()),
                                  cache="cache", port=args.port, workers=args.workers),
                      appearances=dict(derive="roles", primary=THEMES[0], appearances=[
                          dict(name=t, entry=f"{t}/book.html", output=f"{t}.pdf") for t in THEMES]))
        config_path = ws / "units.json"
        config_path.write_text(json.dumps(config, indent=2) + "\n")
        check = subprocess.run([tool, "units", "check", "--config", str(config_path), "--report", str(out / "contract.json")],
                               capture_output=True, text=True)
        gate("contract", check.returncode == 0, exit=check.returncode)
        begin = time.monotonic()
        render = subprocess.run([tool, "units", "render", "--config", str(config_path), "--manifest", str(out / "manifest.json")],
                                capture_output=True, text=True)
        result["render_seconds"] = time.monotonic() - begin
        (out / "render.log").write_text(render.stdout + render.stderr)
        gate("render", render.returncode == 0, exit=render.returncode)
        if render.returncode != 0:
            return result
        manifest = json.loads((out / "manifest.json").read_text())
        result["manifest"] = {k: manifest.get(k) for k in ("pages", "iterations", "fallback", "gates", "seconds",
                                                           "browser", "reused", "folio_pages", "appearances")}
        result["rendered"] = sorted(u["name"] for u in manifest["units"] if u["status"] == "rendered")
        result["reasons"] = {u["name"]: u.get("reasons", []) for u in manifest["units"] if u["status"] == "rendered"}
        verify = subprocess.run([tool, "units", "verify", "--config", str(config_path), "--manifest", str(out / "manifest.json")],
                                capture_output=True, text=True)
        gate("verify", verify.returncode == 0, exit=verify.returncode)
        folios = 0 if manifest.get("fallback") else manifest.get("folio_pages")
        for theme in THEMES:
            pdf = ws / f"{theme}.pdf"
            g = units_acceptance.output_gates(tool, pdf, out / "control" / f"{theme}.pdf", ws / theme / "targets.json",
                                              args.chapters, args.edit, args.port, out / "gates" / theme, folios)
            # Every structure role, not only the semantic ones the PL3 gate
            # compares: each theme's output must have its own control's
            # structure, with one /Aside fewer per page whose folio is an
            # overlaid artifact. /NonStruct groupings are reported, not
            # required: units print materialized page numbers as plain text
            # where the control generates them (one grouping fewer per printed
            # page reference), and the first print of a layout carries extra
            # groupings (run 50277377831).
            got = tagging.check(pdf).get("roles", {})
            want = dict(tagging.check(out / "control" / f"{theme}.pdf").get("roles", {}))
            want["/Aside"] = want.get("/Aside", 0) - (folios if folios is not None else 0)
            differ = {r: [got.get(r, 0), want.get(r, 0)] for r in sorted(set(got) | set(want))
                      if r != "/NonStruct" and got.get(r, 0) != want.get(r, 0)}
            g["roles-all"] = dict(passed=not differ, differences=differ, roles=got,
                                  nonstruct=[got.get("/NonStruct", 0), want.get("/NonStruct", 0)])
            result["appearances"][theme] = g
            for name, v in g.items():
                gate(f"{theme}:{name}", v["passed"], **{k: x for k, x in v.items() if k != "passed"})
        result["passed"] = all(g["passed"] for g in result["gates"].values())
        return result
    finally:
        (out / "result.json").write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    raise SystemExit(0 if main()["passed"] else 1)
