"""Hosted acceptance of `bibliomatics appearances` on the synthetic fixture.

Prepares five color-only appearances with theme-specific SVG images, runs
`appearances check` and `appearances render`, renders every appearance
separately with the same CLI invocation on the same port, and requires each
render output to be equivalent to its separate render: edition comparison,
logical anchor comparison, a full-page raster of every page and the masked
object-by-object comparison. Also requires a refusal for a page-size change
(rendered separately by fallback, a failure with --no-fallback) and a
refusal of an unsupported renderer installation.

Run on a hosted runner only (see .github/workflows/appearances-acceptance.yml).
"""
import argparse
import json
from pathlib import Path
import subprocess
import time

import benchmark
import geometry

THEMES = ("light", "dark", "sepia", "ember", "frost")


def run(argv, expect, log):
    """Run a bibliomatics command, require its exit status, return its JSON output."""
    begin = time.monotonic()
    p = subprocess.run([str(a) for a in argv], capture_output=True, text=True)
    log.write(f"$ {' '.join(map(str, argv))}\n{p.stderr}\n")
    if p.returncode != expect:
        raise RuntimeError(f"{argv[1:3]} exited {p.returncode}, expected {expect}: {p.stderr[-2000:]}")
    return json.loads(p.stdout), time.monotonic() - begin


def config(path, renderer, browser, port, appearances, out, preflight=None):
    data = dict(schema_version=1, renderer=dict(dir=str(renderer), browser=str(browser), node="node"),
                port=port, primary=appearances[0][0],
                appearances=[dict(name=n, entry=str(e / "book.html"), output=str(out / f"book-{n}.pdf"))
                             for n, e in appearances])
    if preflight:
        data["verify"] = dict(preflight_manifest=str(preflight))
    path.write_text(json.dumps(data, indent=2) + "\n")
    return path


def separate(entry_dir, renderer, args, output):
    """A plain CLI render made exactly as the command makes a separate render."""
    begin = time.monotonic()
    subprocess.run(["node", str(renderer / "@vivliostyle/cli/dist/cli.js"), "build", "book.html",
                    "--port", str(args.port), "--executable-browser", str(args.browser),
                    "--timeout", "2147483", "-o", str(output)], cwd=entry_dir, check=True)
    return time.monotonic() - begin


def method(manifest, name):
    return next(a for a in manifest["appearances"] if a["name"] == name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--tool", type=Path, required=True, help="the bibliomatics binary under test")
    parser.add_argument("--renderer", type=Path, required=True, help="node_modules of the supported CLI")
    parser.add_argument("--unsupported-renderer", type=Path, required=True,
                        help="node_modules of an unsupported CLI version")
    parser.add_argument("--scale", type=int, choices=geometry.SCALES, default=16)
    parser.add_argument("--chapters", type=int, default=8)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--dpi", type=int, default=40)
    args = parser.parse_args()
    args.browser = args.browser.resolve(strict=True)
    tool, renderer = args.tool.resolve(strict=True), args.renderer.resolve(strict=True)
    unsupported = args.unsupported_renderer.resolve(strict=True)
    benchmark.use_renderer(geometry.RENDERER)
    out = args.out.resolve()
    out.mkdir()
    log = (out / "commands.log").open("w")
    report = dict(schema_version=1, scale=args.scale, chapters=args.chapters, themes=THEMES, port=args.port,
                  passed=False, checks={})
    try:
        report["identity"] = benchmark.identity(args.browser)
        assets = out / "assets"
        subprocess.run([str(tool), "assets", "--dir", str(assets)], check=True)
        report["prepare"] = {}
        for theme in (*THEMES, "wide"):
            record = report["prepare"].setdefault(theme, dict(stages=[]))
            geometry.prepare(out / theme, assets, args.scale, theme, args.chapters, record, "svg")
        derived_out, separate_out = out / "derived", out / "separate"
        derived_out.mkdir()
        separate_out.mkdir()

        # 1. Five appearances: separate renders, then check, render and equivalence.
        report["separate_seconds"] = {}
        for theme in THEMES:
            report["separate_seconds"][theme] = separate(out / theme, renderer, args,
                                                         separate_out / f"book-{theme}.pdf")
        # The preflight manifest the command applies to every output, built
        # from the separate primary render as the benchmark builds it.
        text = subprocess.check_output(["pdftotext", "-layout", str(separate_out / "book-light.pdf"), "-"], text=True)
        pages = text.split("\f")[:-1]
        targets = json.loads((out / "light" / "targets.json").read_text())
        benchmark.save(out / "preflight.json", benchmark.expectations(pages, targets, args.port, None, args.chapters))
        five = config(out / "five.json", renderer, args.browser, args.port,
                      [(t, out / t) for t in THEMES], derived_out, out / "preflight.json")
        check, _ = run([tool, "appearances", "check", "--config", five], 0, log)
        report["checks"]["five_check"] = all(a["derivable"] for a in check["appearances"])
        manifest, seconds = run([tool, "appearances", "render", "--config", five, "--manifest",
                                 out / "five-manifest.json"], 0, log)
        report["render_seconds"] = seconds
        report["manifest"] = {k: manifest[k] for k in ("passed", "renderer", "assets", "failures", "layout")}
        report["appearances"] = [{k: a.get(k) for k in ("name", "method", "refused", "gates", "sha256", "bytes", "lane")}
                                 for a in manifest["appearances"]]
        report["checks"]["five_methods"] = (method(manifest, "light")["method"] == "primary" and all(
            method(manifest, t)["method"] == "derived" for t in THEMES[1:]))
        report["checks"]["five_gates"] = all(
            g["status"] == "passed" for a in manifest["appearances"] for g in a["gates"].values())
        report["equivalence"] = {}
        for theme in THEMES:
            e = geometry.equivalence(separate_out / f"book-{theme}.pdf", derived_out / f"book-{theme}.pdf",
                                     out / "compare" / theme, args.dpi)
            e["masked_zero"] = e["structure"]["masked_differing_lines"] == 0
            report["equivalence"][theme] = e
            benchmark.save(out / "report.json", report)
        report["checks"]["five_equivalent"] = all(e["passed"] and e["masked_zero"]
                                                  for e in report["equivalence"].values())
        report["separate_total_seconds"] = sum(report["separate_seconds"].values())

        # 2. A page-size change is refused and rendered separately, or fails without fallback.
        wide = config(out / "wide.json", renderer, args.browser, args.port,
                      [("light", out / "light"), ("wide", out / "wide")], out / "wide-out")
        (out / "wide-out").mkdir()
        check, _ = run([tool, "appearances", "check", "--config", wide], 1, log)
        reason = next(a for a in check["appearances"] if a["name"] == "wide").get("reason", "")
        report["wide_reason"] = reason
        manifest, _ = run([tool, "appearances", "render", "--config", wide, "--manifest",
                           out / "wide-manifest.json"], 0, log)
        report["checks"]["wide_refused"] = ("layout-affecting" in reason
                                            and method(manifest, "wide")["method"] == "separate")
        manifest, _ = run([tool, "appearances", "render", "--config", wide, "--manifest",
                           out / "wide-nofallback.json", "--no-fallback"], 1, log)
        report["checks"]["wide_no_fallback"] = not manifest["passed"] and method(manifest, "wide")["method"] == "none"

        # 3. An unsupported renderer installation derives nothing and renders separately.
        old = config(out / "unsupported.json", unsupported, args.browser, args.port,
                     [("light", out / "light"), ("dark", out / "dark")], out / "unsupported-out")
        (out / "unsupported-out").mkdir()
        check, _ = run([tool, "appearances", "check", "--config", old], 1, log)
        report["unsupported_reason"] = check.get("renderer_refused")
        manifest, _ = run([tool, "appearances", "render", "--config", old, "--manifest",
                           out / "unsupported-manifest.json"], 0, log)
        report["checks"]["unsupported_separate"] = (bool(manifest.get("renderer_refused")) and all(
            a["method"] == "separate" for a in manifest["appearances"]))
        manifest, _ = run([tool, "appearances", "render", "--config", old, "--manifest",
                           out / "unsupported-nofallback.json", "--no-fallback"], 1, log)
        report["checks"]["unsupported_no_fallback"] = not manifest["passed"]

        report["passed"] = all(report["checks"].values())
    finally:
        benchmark.save(out / "report.json", report)
        log.close()
    if not report["passed"]:
        raise SystemExit(f"appearances acceptance failed: {report['checks']}")


if __name__ == "__main__":
    main()
