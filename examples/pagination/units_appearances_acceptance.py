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
import unitdesigns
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


def prepare(path, assets, scale, theme, chapters, edit, designs=()):
    """One theme's converted edition, as geometry.prepare in the roles style, with optional PL3 unit designs and an edit."""
    path.mkdir(parents=True)
    geometry.sources(path, assets, scale, theme, chapters, "roles")
    markers(path)
    unitdesigns.apply(path, designs)
    edits.apply(path, edit, chapters)
    env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(path / "targets.json"))
    subprocess.run(["asciidoctor", "--failure-level", "WARN", "-r", str(assets / "print_index.rb"), "-a",
                    "stylesheet=layout.css", "-a", "linkcss", "-a", "webfonts!", "book.adoc"], cwd=path, env=env, check=True)
    (path / "base.css").write_text(geometry.ROLE_BASE)
    html = (path / "book.html").read_text()
    link = '<link rel="stylesheet"'
    (path / "book.html").write_text(html.replace(link, '<link rel="stylesheet" href="base.css">\n' + link, 1))
    unitdesigns.converted(path, designs)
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
    parser.add_argument("--units-design", default="", help="PL3 unit designs (comma-separated) applied to every theme")
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--workers", type=int, default=2)
    parser.add_argument("--unit-timeout", type=int, default=300, help="seconds before one unit render fails")
    parser.add_argument("--previous-manifest", type=Path,
                        help="manifest of an earlier passing build in this workspace (its outputs copied beside it): "
                             "check targeted verification (#54 item 6) of every appearance against it")
    parser.add_argument("--check-scope", choices=["full", "changed", "both"], default="full",
                        help="render.check_scope (see units_acceptance.py)")
    parser.add_argument("--expect-targeted", type=int,
                        help="with --previous-manifest: require exactly this many targeted pages in every appearance")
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
            prepare(src, assets, args.scale, theme, args.chapters, args.edit, unitdesigns.parse(args.units_design))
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
                                  cache="cache", port=args.port, workers=args.workers, timeout_seconds=args.unit_timeout,
                                  check_scope=args.check_scope),
                      appearances=dict(derive="roles", primary=THEMES[0], appearances=[
                          dict(name=t, entry=f"{t}/book.html", output=f"{t}.pdf") for t in THEMES]))
        config.update(unitdesigns.config(unitdesigns.parse(args.units_design)))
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
        if args.check_scope == "changed":
            gate("verify", verify.returncode != 0 and "scoped" in verify.stdout + verify.stderr, exit=verify.returncode)
        else:
            gate("verify", verify.returncode == 0, exit=verify.returncode)
        if args.check_scope != "full":
            scopes = manifest.get("check_scopes") or []
            ok = manifest.get("check_scope") == args.check_scope and len(scopes) == len(THEMES) and \
                all(r.get("scope") == "changed" for r in scopes)
            if args.check_scope == "both":
                ok = ok and all(r.get("agreed") is True for r in scopes)
            gate("check-scope", ok, scopes=[{k: r.get(k) for k in ("appearance", "scope", "reason", "pages", "agreed", "full_checks")} for r in scopes])
        folios = 0 if manifest.get("fallback") else manifest.get("folio_pages")
        for theme in THEMES:
            pdf = ws / f"{theme}.pdf"
            printed = {} if manifest.get("fallback") else units_acceptance.overlaid_folios(manifest)
            g = units_acceptance.output_gates(tool, pdf, out / "control" / f"{theme}.pdf", ws / theme / "targets.json",
                                              args.chapters, args.edit, args.port, out / "gates" / theme, folios,
                                              printed=printed,
                                              extra_terms=unitdesigns.terms(unitdesigns.parse(args.units_design)),
                                              manifest=manifest)
            # Keep this build's output for a later build's targeted check.
            (out / "outputs").mkdir(exist_ok=True)
            shutil.copyfile(pdf, out / "outputs" / f"{theme}.pdf")
            if args.previous_manifest:
                previous = args.previous_manifest.resolve()
                t = units_acceptance.targeted_gate(tool, out / "manifest.json", previous, pdf,
                                                   out / "control" / f"{theme}.pdf", out / "gates" / theme / "targeted",
                                                   appearance=theme,
                                                   previous_pdf=previous.parent / "outputs" / f"{theme}.pdf")
                if args.expect_targeted is not None:
                    t["expected_targeted"] = args.expect_targeted
                    t["passed"] = t["passed"] and t.get("targeted") == args.expect_targeted
                g["targeted"] = t
            result["appearances"][theme] = g
            for name, v in g.items():
                gate(f"{theme}:{name}", v["passed"], **{k: x for k, x in v.items() if k != "passed"})
        result["passed"] = all(g["passed"] for g in result["gates"].values())
        return result
    finally:
        (out / "result.json").write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    raise SystemExit(0 if main()["passed"] else 1)
