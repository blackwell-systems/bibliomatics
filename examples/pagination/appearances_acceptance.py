"""Hosted acceptance of `bibliomatics appearances` on the synthetic fixture.

Prepares five color-only appearances with theme-specific SVG images, runs
`appearances check` and `appearances render`, renders every appearance
separately with the same CLI invocation on the same port, and requires each
render output to be equivalent to its separate render: edition comparison,
logical anchor comparison, a full-page raster of every page and the masked
object-by-object comparison. Also requires `appearances verify` to accept the
manifest and reject a changed output, two lanes to produce the same
equivalent outputs, the draft mode to be refused under --release and
without the -draft name and to produce labeled untagged outputs whose pages
match the separate renders, a refusal for a page-size change (rendered
separately by fallback, a failure with --no-fallback) and a refusal of an
unsupported renderer installation. The unsupported-renderer cases render a
small fixed fixture (16 nominal pages, 8 chapters) at every scale. Gates
run concurrently (the default) must record the same results as gates run
one at a time, also when they fail.

Run on a hosted runner only (see .github/workflows/appearances-acceptance.yml).
"""
import argparse
import json
from pathlib import Path
import subprocess
import time

import benchmark
import driver_spike
import geometry

THEMES = ("light", "dark", "sepia", "ember", "frost")


def run(argv, expect, log):
    """Run a bibliomatics command, require its exit status, return its JSON output (None if none)."""
    begin = time.monotonic()
    p = subprocess.run([str(a) for a in argv], capture_output=True, text=True)
    log.write(f"$ {' '.join(map(str, argv))}\n{p.stderr}\n")
    if p.returncode != expect:
        raise RuntimeError(f"{argv[1:3]} exited {p.returncode}, expected {expect}: {p.stderr[-2000:]}")
    return (json.loads(p.stdout) if p.stdout.strip() else None), time.monotonic() - begin


def config(path, renderer, browser, port, appearances, out, preflight=None, lanes=1, mode="release", suffix=".pdf",
           engine="cli", derive=None, residue=None):
    out.mkdir(exist_ok=True)
    data = dict(schema_version=1, renderer=dict(dir=str(renderer), browser=str(browser), node="node", driver=engine),
                port=port, primary=appearances[0][0], lanes=lanes, mode=mode,
                appearances=[dict(name=n, entry=str(e / "book.html"), output=str(out / f"book-{n}{suffix}"))
                             for n, e in appearances])
    if preflight:
        data["verify"] = dict(preflight_manifest=str(preflight))
    if derive:
        data["derive"] = derive
    if residue:
        data["residue"] = residue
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

        # The manifest re-checks; a changed output must fail it.
        run([tool, "appearances", "verify", "--config", five, "--manifest", out / "five-manifest.json",
             "--release"], 0, log)
        manifest_text = (out / "five-manifest.json").read_text()
        copy = derived_out / "book-dark.pdf"
        original = copy.read_bytes()
        copy.write_bytes(original + b"\n%tampered\n")
        verify, _ = run([tool, "appearances", "verify", "--config", five, "--manifest", out / "five-manifest.json"],
                        1, log)
        copy.write_bytes(original)
        report["checks"]["verify"] = (any("changed since the render" in f for f in verify["findings"])
                                      and json.loads(manifest_text)["passed"])

        # Two lanes: the second tab must lay out the same geometry and share the prints.
        lanes = config(out / "lanes.json", renderer, args.browser, args.port, [(t, out / t) for t in THEMES],
                       out / "lanes-out", out / "preflight.json", lanes=2)
        manifest, seconds = run([tool, "appearances", "render", "--config", lanes, "--manifest",
                                 out / "lanes-manifest.json"], 0, log)
        report["lanes_render_seconds"] = seconds
        report["lanes"] = dict(lanes=manifest["layout"].get("lanes"),
                               printed_in=[method(manifest, t).get("lane") for t in THEMES[1:]])
        report["lanes_equivalence"] = {}
        for theme in THEMES:
            e = geometry.equivalence(separate_out / f"book-{theme}.pdf", out / "lanes-out" / f"book-{theme}.pdf",
                                     out / "compare-lanes" / theme, args.dpi)
            e["masked_zero"] = e["structure"]["masked_differing_lines"] == 0
            report["lanes_equivalence"][theme] = {k: e[k] for k in ("passed", "masked_zero", "edition_exit")}
        report["checks"]["lanes"] = (manifest["passed"] and all(
            l.get("equal") for l in manifest["layout"].get("lanes") or [{}])
            and "lane-1" in report["lanes"]["printed_in"]
            and all(e["passed"] and e["masked_zero"] for e in report["lanes_equivalence"].values()))

        # Draft: refused under --release, refused without the -draft name, accepted and labeled otherwise.
        unlabeled = config(out / "draft-unlabeled.json", renderer, args.browser, args.port,
                           [(t, out / t) for t in THEMES[:2]], out / "draft-out", mode="draft-untagged")
        run([tool, "appearances", "check", "--config", unlabeled], 2, log)
        draft = config(out / "draft.json", renderer, args.browser, args.port, [(t, out / t) for t in THEMES[:2]],
                       out / "draft-out", mode="draft-untagged", suffix="-draft.pdf")
        run([tool, "appearances", "render", "--config", draft, "--manifest", out / "draft-release.json",
             "--release"], 2, log)
        manifest, _ = run([tool, "appearances", "render", "--config", draft, "--manifest",
                           out / "draft-manifest.json"], 0, log)
        run([tool, "appearances", "verify", "--config", draft, "--manifest", out / "draft-manifest.json"], 0, log)
        run([tool, "appearances", "verify", "--config", draft, "--manifest", out / "draft-manifest.json",
             "--release"], 1, log)
        report["draft_equivalence"] = {}
        for theme in THEMES[:2]:
            e = geometry.equivalence(separate_out / f"book-{theme}.pdf", out / "draft-out" / f"book-{theme}-draft.pdf",
                                     out / "compare-draft" / theme, args.dpi)
            report["draft_equivalence"][theme] = dict(
                raster_differing=len(e["raster"]["differing"]), logical=e["logical"]["passed"],
                edition_exit=e["edition_exit"], tagged=e["candidate"]["tagged"],
                bytes=[e["reference"]["bytes"], e["candidate"]["bytes"]])
        report["checks"]["draft"] = (manifest["passed"] and manifest["mode"] == "draft-untagged"
                                     and all(a["draft"] for a in manifest["appearances"])
                                     and method(manifest, "dark")["method"] == "derived"
                                     and all(not d["tagged"] and d["raster_differing"] == 0 and d["logical"]
                                             for d in report["draft_equivalence"].values()))

        # The renderer driver (opt-in): every appearance rendered separately in one
        # browser, each equivalent to the CLI's separate render under the
        # planned masks; an unsupported viewer falls back to the CLI.
        drv = config(out / "driver.json", renderer, args.browser, args.port, [(t, out / t) for t in THEMES],
                     out / "driver-out", out / "preflight.json", engine="driver")
        manifest, seconds = run([tool, "appearances", "render", "--config", drv, "--manifest",
                                 out / "driver-manifest.json"], 0, log)
        report["driver_render_seconds"] = seconds
        run([tool, "appearances", "verify", "--config", drv, "--manifest", out / "driver-manifest.json",
             "--release"], 0, log)
        report["driver_equivalence"] = {}
        for theme in THEMES:
            e = geometry.equivalence(separate_out / f"book-{theme}.pdf", out / "driver-out" / f"book-{theme}.pdf",
                                     out / "compare-driver" / theme, args.dpi)
            unexplained = driver_spike.semantic_diff(separate_out / f"book-{theme}.pdf",
                                                     out / "driver-out" / f"book-{theme}.pdf", set(driver_spike.MASKS) - {"real_precision"})
            report["driver_equivalence"][theme] = dict(
                edition_exit=e["edition_exit"], logical=e["logical"]["passed"],
                raster_differing=len(e["raster"]["differing"]), raster_pages=e["raster"]["pages"],
                unexplained=[list(d) for d in unexplained[:10]])
        report["checks"]["driver"] = (manifest["passed"] and manifest["engine"] == "driver" and all(
            a["method"] == "separate" for a in manifest["appearances"]) and all(
            d["edition_exit"] == 0 and d["logical"] and d["raster_differing"] == 0 and not d["unexplained"]
            for d in report["driver_equivalence"].values()))
        # The unsupported-renderer cases only prove that the version is refused
        # and falls back (or fails with --no-fallback); they render a small
        # fixed fixture (16/8) at every scale, because the unsupported CLI
        # predates the upstream fix for large page counts.
        small = {}
        for theme in ("light", "dark"):
            small[theme] = out / f"small-{theme}"
            geometry.prepare(small[theme], assets, 16, theme, 8, report["prepare"].setdefault(f"small-{theme}", dict(stages=[])),
                             "svg")
        report["unsupported_scale"] = dict(scale=16, chapters=8)
        old_driver = config(out / "driver-unsupported.json", unsupported, args.browser, args.port,
                            [("light", small["light"]), ("dark", small["dark"])], out / "driver-unsupported-out",
                            engine="driver")
        manifest, _ = run([tool, "appearances", "render", "--config", old_driver, "--manifest",
                           out / "driver-unsupported-manifest.json"], 0, log)
        report["driver_unsupported_reason"] = manifest.get("driver_refused")
        report["checks"]["driver_unsupported"] = (manifest["engine"] == "cli" and bool(manifest.get("driver_refused"))
                                                  and all(a["method"] == "separate" for a in manifest["appearances"]))

        # Role-based derivation on the driver: five themes in the roles style
        # (scoped properties, text-stroke, color-mix, color-scheme with a numeric
        # diagram property, colliding colors, color-mix() custom properties of
        # roles declared once in a shared base stylesheet, @page and margin-box
        # paint, "./" theme images and a listing whose text looks like
        # attributes), laid out once with sentinels; each must match the CLI's
        # separate render of that theme.
        roles_out, roles_sep = out / "roles-out", out / "roles-separate"
        roles_sep.mkdir()
        report["roles_separate_seconds"] = {}
        for theme in THEMES:
            record = report["prepare"].setdefault(f"roles-{theme}", dict(stages=[]))
            geometry.prepare(out / f"roles-{theme}", assets, args.scale, theme, args.chapters, record, "svg", "roles")
            report["roles_separate_seconds"][theme] = separate(out / f"roles-{theme}", renderer, args,
                                                               roles_sep / f"book-{theme}.pdf")
        roles = config(out / "roles.json", renderer, args.browser, args.port,
                       [(t, out / f"roles-{t}") for t in THEMES], roles_out, engine="driver", derive="roles",
                       # Full residue mode keeps the computed-style walk exercised; its
                       # gate detail records what the narrow checks alone found.
                       residue="full")
        check, _ = run([tool, "appearances", "check", "--config", roles], 0, log)
        report["roles"] = [{k: r[k] for k in ("property", "kind", "values")} for r in check["roles"]["roles"]]
        report["roles_mixes"] = check["roles"].get("mixes", [])
        report["roles_ignored"] = check["roles"].get("ignored", [])
        report["roles_materialized"] = check["roles"].get("materialized", [])
        manifest, seconds = run([tool, "appearances", "render", "--config", roles, "--manifest",
                                 out / "roles-manifest.json"], 0, log)
        report["roles_render_seconds"] = seconds
        report["roles_timings"] = manifest.get("timings")
        report["roles_geometry"] = manifest.get("geometry")
        run([tool, "appearances", "verify", "--config", roles, "--manifest", out / "roles-manifest.json",
             "--release"], 0, log)
        report["roles_equivalence"] = {}
        for theme in THEMES:
            e = geometry.equivalence(roles_sep / f"book-{theme}.pdf", roles_out / f"book-{theme}.pdf",
                                     out / "compare-roles" / theme, args.dpi)
            unexplained = driver_spike.semantic_diff(roles_sep / f"book-{theme}.pdf", roles_out / f"book-{theme}.pdf",
                                                     set(driver_spike.MASKS) - {"real_precision"})
            report["roles_equivalence"][theme] = dict(
                sentinel_scan=method(manifest, theme).get("gates", {}).get("sentinel_scan"),
                method=method(manifest, theme)["method"], edition_exit=e["edition_exit"],
                logical=e["logical"]["passed"], raster_differing=len(e["raster"]["differing"]),
                raster_sample=e["raster"]["differing"][:3], raster_pages=e["raster"]["pages"],
                unexplained=[list(d) for d in unexplained[:10]])
            benchmark.save(out / "report.json", report)
        # The shared base stylesheet's two mixes are evaluated statically for
        # every theme.
        base_mixes = [m for m in report["roles_mixes"] if m["sheet"] == "base.css"]
        # Unconsumed custom properties are ignored and the dark themes' page
        # background rule is added with its initial value to the others.
        ignored = {i["property"] for i in report["roles_ignored"]}
        added = [m["added_to"] for m in report["roles_materialized"]]
        report["checks"]["roles"] = ({"--scheme-hint", "--dark-note"} <= ignored
                                     and added == [["light", "sepia", "frost"]]
                                     and len(base_mixes) == 2 and all(len(m["values"]) == len(THEMES) for m in base_mixes)
                                     and manifest["passed"] and manifest.get("derive") == "roles" and all(
            d["method"] in ("primary", "derived") and (d.get("sentinel_scan") or {}).get("status") == "passed"
            and d["edition_exit"] == 0 and d["logical"]
            and d["raster_differing"] == 0 and not d["unexplained"] for d in report["roles_equivalence"].values()))

        # The visual check's ranges method must give the legacy method's
        # report byte for byte (the report has no timing fields), on identical
        # pages (the derived primary against its separate render) and on pages
        # that differ everywhere (light against dark).
        report["visual_methods"] = {}
        reports_text = {}
        pairs = {"identical": (roles_sep / "book-light.pdf", roles_out / "book-light.pdf"),
                 "different": (separate_out / "book-light.pdf", separate_out / "book-dark.pdf")}
        for name, (a, b) in pairs.items():
            reports = {}
            for method_name, extra in (("legacy", ["--method", "legacy"]), ("ranges", ["--workers", "1"]),
                                       ("parallel", ["--workers", "2"])):
                path = out / f"visual-{name}-{method_name}.json"
                begin = time.monotonic()
                p = subprocess.run([str(tool), "visual", "--reference", str(a), "--candidate", str(b), "--dpi", "96",
                                    *extra, "--report", str(path)], capture_output=True, text=True)
                reports[method_name] = dict(exit=p.returncode, seconds=time.monotonic() - begin,
                                            text=path.read_text() if path.exists() else None)
            reports_text[name] = reports["ranges"]["text"] or "{}"
            data = json.loads(reports["legacy"]["text"] or "{}")
            changed = [pg.get("changed_pixels") for pg in data.get("pages", [])]
            report["visual_methods"][name] = dict(
                identical=reports["legacy"]["text"] is not None
                and reports["legacy"]["text"] == reports["ranges"]["text"] == reports["parallel"]["text"],
                exits=[reports[m]["exit"] for m in ("legacy", "ranges", "parallel")],
                seconds=[round(reports[m]["seconds"], 2) for m in ("legacy", "ranges", "parallel")],
                pages=len(changed), pages_changed=sum(1 for c in changed if c), pixels_changed=sum(c or 0 for c in changed))
        # Targeted comparison (#54 item 6): visual --pages compares only the
        # selected pages, and each checked page's entry equals the full
        # report's (the ranges report above); its scope says targeted.
        report["visual_targeted"] = {}
        for name, (a, b) in pairs.items():
            full = json.loads(reports_text[name])
            n = len(full["pages"])
            selection = sorted({1, 2, 33, n // 2, n - 1, n} & set(range(1, n + 1)))
            path = out / f"visual-{name}-targeted.json"
            begin = time.monotonic()
            p = subprocess.run([str(tool), "visual", "--reference", str(a), "--candidate", str(b), "--dpi", "96",
                                "--pages", ",".join(map(str, selection)), "--report", str(path)], capture_output=True, text=True)
            got = json.loads(path.read_text()) if path.exists() else {}
            by_page = {pg["page"]: pg for pg in full["pages"]}
            report["visual_targeted"][name] = dict(
                selection=selection, exit=p.returncode, seconds=round(time.monotonic() - begin, 2),
                scope=got.get("scope"), checked=got.get("checked_pages"), unchecked=got.get("unchecked_pages"),
                equal=[pg == by_page.get(pg["page"]) for pg in got.get("pages", [])] == [True] * len(selection)
                and [pg["page"] for pg in got.get("pages", [])] == selection,
                full_scope=full.get("scope"))
        vt = report["visual_targeted"]
        report["checks"]["visual_targeted"] = all(
            v["equal"] and v["scope"] == "targeted" and v["full_scope"] == "full" and v["checked"] == v["selection"]
            and v["unchecked"] == len(json.loads(reports_text[k])["pages"]) - len(v["selection"])
            for k, v in vt.items()) and vt["identical"]["exit"] == 0 and vt["different"]["exit"] == 1
        # Receipts: a stored and a reused result must equal the uncached
        # report byte for byte, for the visual check and the edition
        # comparison, on both pairs; a fresh run stores again.
        receipts_dir = out / "receipts"
        report["receipts"] = {}
        for name, (a, b) in pairs.items():
            for check, check_args in (("visual", ["--dpi", "96"]), ("pdf-compare", ["--mode", "edition"])):
                outputs = []
                for extra in ([], ["--receipts", str(receipts_dir)], ["--receipts", str(receipts_dir)],
                              ["--receipts", str(receipts_dir), "--fresh"]):
                    p = subprocess.run([str(tool), check, "--reference", str(a), "--candidate", str(b), *check_args, *extra],
                                       capture_output=True, text=True)
                    outputs.append(dict(exit=p.returncode, out=p.stdout,
                                        receipt=("reused" if "reused receipt" in p.stderr else
                                                 "stored" if "stored receipt" in p.stderr else "none")))
                report["receipts"][f"{check}-{name}"] = dict(
                    identical=all(o["out"] == outputs[0]["out"] and o["exit"] == outputs[0]["exit"] for o in outputs),
                    receipts=[o["receipt"] for o in outputs], exit=outputs[0]["exit"])
        # Reference caches: page digests (visual) and the edition snapshot
        # (pdf-compare); the first run fills the cache, the second uses it, and
        # both must equal the uncached output.
        cache_dir = out / "reference-cache"
        report["reference_cache"] = {}
        for name, (a, b) in pairs.items():
            for check, check_args in (("visual", ["--dpi", "96"]), ("pdf-compare", ["--mode", "edition"])):
                outputs = []
                for extra in ([], ["--reference-cache", str(cache_dir)], ["--reference-cache", str(cache_dir)]):
                    begin = time.monotonic()
                    p = subprocess.run([str(tool), check, "--reference", str(a), "--candidate", str(b), *check_args, *extra],
                                       capture_output=True, text=True)
                    outputs.append(dict(exit=p.returncode, out=p.stdout, seconds=round(time.monotonic() - begin, 2)))
                report["reference_cache"][f"{check}-{name}"] = dict(
                    identical=all(o["out"] == outputs[0]["out"] and o["exit"] == outputs[0]["exit"] for o in outputs),
                    seconds=[o["seconds"] for o in outputs], exit=outputs[0]["exit"])
        report["checks"]["reference_cache"] = all(r["identical"] for r in report["reference_cache"].values())
        report["checks"]["receipts"] = all(r["identical"] and r["receipts"] == ["none", "stored", "reused", "stored"]
                                           for r in report["receipts"].values())
        vm = report["visual_methods"]
        report["checks"]["visual_methods"] = (vm["identical"]["identical"] and vm["different"]["identical"]
                                              and vm["identical"]["exits"] == [0, 0, 0] and vm["different"]["exits"] == [1, 1, 1]
                                              and vm["different"]["pages_changed"] > 0)

        # 2. A page-size change is refused and rendered separately, or fails without fallback.
        wide = config(out / "wide.json", renderer, args.browser, args.port,
                      [("light", out / "light"), ("wide", out / "wide")], out / "wide-out")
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
                     [("light", small["light"]), ("dark", small["dark"])], out / "unsupported-out")
        check, _ = run([tool, "appearances", "check", "--config", old], 1, log)
        report["unsupported_reason"] = check.get("renderer_refused")
        manifest, _ = run([tool, "appearances", "render", "--config", old, "--manifest",
                           out / "unsupported-manifest.json"], 0, log)
        report["checks"]["unsupported_separate"] = (bool(manifest.get("renderer_refused")) and all(
            a["method"] == "separate" for a in manifest["appearances"]))
        manifest, _ = run([tool, "appearances", "render", "--config", old, "--manifest",
                           out / "unsupported-nofallback.json", "--no-fallback"], 1, log)
        report["checks"]["unsupported_no_fallback"] = not manifest["passed"]

        # Concurrent gates (the default, 2 at once) must record the same gate
        # results and failures as gates run one at a time: the five
        # appearances (preflight of each, edition comparison of each derived
        # output), and a small pair whose preflight fails on both outputs (a
        # manifest expecting one page more), where every gate is still
        # recorded and the outputs are kept.
        def gate_view(manifest, out_dir=None):
            view = dict(passed=manifest["passed"], failures=manifest["failures"],
                        appearances=[{k: a.get(k) for k in ("name", "method", "refused", "gates")}
                                     for a in manifest["appearances"]])
            # Each run writes to its own directory; a detail naming a file
            # must not count as a difference.
            text = json.dumps(view)
            return json.loads(text.replace(str(out_dir), "OUT")) if out_dir else view
        report["gates"] = {}
        small_pages = int(subprocess.check_output(["pdfinfo", str(out / "unsupported-out" / "book-light.pdf")],
                                                  text=True).split("Pages:")[1].split()[0])
        # Only a page count (the main fixture's manifest describes other
        # pages at larger scales and would be refused as a manifest).
        benchmark.save(out / "preflight-failing.json", dict(schema_version=1, pages=small_pages + 1))
        cases = {"five": ([(t, out / t) for t in THEMES], 0, out / "preflight.json"),
                 "failing": ([("light", small["light"]), ("dark", small["dark"])], 1, out / "preflight-failing.json")}
        for name, (pairs_, expect, preflight) in cases.items():
            views = {}
            for workers in (1, 2):
                cfg = config(out / f"gates-{name}-{workers}.json", renderer, args.browser, args.port, pairs_,
                             out / f"gates-{name}-{workers}-out", preflight)
                manifest, seconds = run([tool, "appearances", "render", "--config", cfg, "--manifest",
                                         out / f"gates-{name}-{workers}-manifest.json", "--gate-workers", str(workers)],
                                        expect, log)
                views[workers] = dict(view=gate_view(manifest, out / f"gates-{name}-{workers}-out"), gate_run=manifest.get("gate_run"),
                                      gates_seconds=round((manifest.get("timings") or {}).get("gates", -1), 2),
                                      published=all(Path(a["output"]).exists() for a in manifest["appearances"]))
            report["gates"][name] = dict(identical=views[1]["view"] == views[2]["view"],
                                         gate_run=[views[w]["gate_run"] for w in (1, 2)],
                                         gates_seconds=[views[w]["gates_seconds"] for w in (1, 2)],
                                         published=[views[w]["published"] for w in (1, 2)],
                                         failures=views[2]["view"]["failures"])
        five_g, failing_g = report["gates"]["five"], report["gates"]["failing"]
        failing_view = gate_view(json.loads((out / "gates-failing-2-manifest.json").read_text()))
        report["checks"]["gates"] = (
            five_g["identical"] and failing_g["identical"]
            and [g["workers"] for g in five_g["gate_run"]] == [1, 2] and five_g["gate_run"][0]["peak"] == 1
            and all(five_g["published"]) and all(failing_g["published"])
            and all(a["gates"]["preflight"]["status"] == "failed" for a in failing_view["appearances"])
            and method(failing_view, "dark")["gates"]["edition"]["status"] == "passed"
            and failing_g["failures"] == [f"{t}: preflight gate failed: " + method(failing_view, t)["gates"]["preflight"]["detail"]
                                          for t in ("light", "dark")])

        report["passed"] = all(report["checks"].values())
    finally:
        benchmark.save(out / "report.json", report)
        log.close()
    if not report["passed"]:
        raise SystemExit(f"appearances acceptance failed: {report['checks']}")


if __name__ == "__main__":
    main()
