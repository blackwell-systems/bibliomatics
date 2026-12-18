"""Origin probe (research): do the driver's and the CLI's page origins and destinations agree?

Renders the synthetic fixture, optionally with knife-edge targets, with the
Vivliostyle CLI 11.6.1 (hooked to measure the laid-out viewer just before it
prints, origin_hook.mjs) and with the driver. Records, at full precision, the
media state, the computed zoom, transform and margins of everything that
holds the page containers, the viewer's @page rule, every page container's
top and every destination target's top (origin_measure.js), and compares the
driver with the CLI: measurements, the inline styles the viewer wrote in
every page, and every PDF destination's /XYZ view. Reports only; never fails
on a difference. Used to check CLI-against-driver destination parity after a
Chrome or viewer upgrade (docs/guides/renderer-maintenance.md).

Run on a hosted runner only (see .github/workflows/driver-spike.yml).
"""
import argparse
import json
import os
from pathlib import Path
import subprocess

import benchmark
import driver_spike
import geometry

HERE = Path(__file__).resolve().parent


def destinations(pdf):
    """Every named destination: name -> [page index, view type, numbers...]."""
    objs = driver_spike.qpdf_graph(pdf)

    def deref(v):
        if isinstance(v, str) and driver_spike.REF.match(v):
            return objs.get("obj:" + v, {}).get("value")
        return v

    root = deref(objs["trailer"]["value"]["/Root"])
    pages = []

    def walk_pages(ref):
        node = deref(ref)
        if node.get("/Type") == "/Pages":
            for kid in node.get("/Kids", []):
                walk_pages(kid)
        else:
            pages.append(ref)
    walk_pages(root["/Pages"])
    index = {ref: i for i, ref in enumerate(pages)}
    out = {}

    def add(name, value):
        value = deref(value)
        if isinstance(value, dict):
            value = deref(value.get("/D"))
        if isinstance(value, list) and value:
            out[name] = [index.get(value[0], value[0]), *value[1:]]

    def walk_names(node):
        node = deref(node)
        if not isinstance(node, dict):
            return
        for kid in node.get("/Kids", []):
            walk_names(kid)
        names = node.get("/Names", [])
        for i in range(0, len(names) - 1, 2):
            add(names[i], names[i + 1])
    names = deref(root.get("/Names"))
    if isinstance(names, dict) and "/Dests" in names:
        walk_names(names["/Dests"])
    dests = deref(root.get("/Dests"))
    if isinstance(dests, dict):
        for k, v in dests.items():
            add(k, v)
    return out


def knife(html, n):
    """Append n empty linked targets whose heights are 20 px plus a varying
    number of 1/512 px (the layout unit at the viewer's 8x zoom), so their
    tops fall on every 1/512 px phase within a page, including 1/512 below a
    whole pixel, where a destination's floored top is most sensitive to the
    page origin."""
    blocks = "".join(f'<div id="knife-{i}" style="height:{20 + (i * 331 % 512) / 512!r}px;margin:0;padding:0;border:0"></div>'
                     for i in range(n))
    links = " ".join(f'<a href="#knife-{i}">{i}</a>' for i in range(n))
    text = html.read_text()
    html.write_text(text.replace("</body>", f'<div class="knife-edge">{blocks}</div><p>{links}</p></body>', 1))


def compare_dests(a, b):
    same = sum(1 for k in a if k in b and a[k] == b[k])
    differ = [(k, a[k], b[k]) for k in sorted(a) if k in b and a[k] != b[k]]
    knife = [k for k in a if "knife-" in k]
    return dict(cli=len(a), other=len(b), only_cli=len(set(a) - set(b)), only_other=len(set(b) - set(a)),
                same=same, differ=len(differ), knife=len(knife),
                knife_differ=sum(1 for k in knife if k in b and a[k] != b[k]), sample=differ[:12])


def stats(diffs):
    diffs = [d for d in diffs if d is not None]
    if not diffs:
        return dict(n=0)
    nonzero = [d for d in diffs if d != 0]
    return dict(n=len(diffs), nonzero=len(nonzero), min=min(diffs), max=max(diffs),
                distinct=sorted(set(round(d, 9) for d in nonzero))[:12])


def compare_measure(cli, other):
    out = {}
    env_a, env_b = cli["env"], other["env"]
    out["env"] = {k: [env_a.get(k), env_b.get(k)] for k in env_a if env_a.get(k) != env_b.get(k)}
    for mode in ("as_is", "print_rules"):
        a, b = cli[mode], other[mode]
        pa, pb = a["pages"], b["pages"]
        tops = [y[0] - x[0] for x, y in zip(pa, pb)]
        pitch_a = [pa[i + 1][0] - pa[i][0] for i in range(len(pa) - 1)]
        pitch_b = [pb[i + 1][0] - pb[i][0] for i in range(len(pb) - 1)]
        ta = {t[0]: t for t in a["targets"]}
        tb = {t[0]: t for t in b["targets"]}
        common = [k for k in ta if k in tb]
        out[mode] = dict(
            boxes={k: [a["boxes"][k], b["boxes"][k]] for k in a["boxes"] if a["boxes"][k] != b["boxes"][k]},
            pages=[len(pa), len(pb)], first_tops=[pa[:3], pb[:3]], last_tops=[pa[-2:], pb[-2:]],
            page_top_minus_cli=stats(tops), page_top_minus_cli_first=tops[:6],
            pitch_cli=stats(pitch_a), pitch_other=stats(pitch_b),
            pitch_minus_cli=stats([y - x for x, y in zip(pitch_a, pitch_b)]),
            targets=[len(ta), len(tb), len(common)],
            target_in_page_minus_cli=stats([tb[k][2] - ta[k][2] for k in common]),
            target_page_same=sum(1 for k in common if ta[k][1] == tb[k][1]),
            target_sample=[[k, ta[k][1], ta[k][2], tb[k][2], ta[k][3], tb[k][3]] for k in common
                           if ta[k][2] != tb[k][2]][:8])
    wa, wb = cli["written"], other["written"]
    diff_pages = [i for i, (x, y) in enumerate(zip(wa, wb)) if x != y]
    first = None
    for i, (la, lb) in enumerate(zip(cli["written_sample"], other["written_sample"])):
        for j, (x, y) in enumerate(zip(la, lb)):
            if x != y:
                first = dict(page=i, element=j, cli=x, other=y)
                break
        if first or len(la) != len(lb):
            first = first or dict(page=i, lengths=[len(la), len(lb)])
            break
    out["written"] = dict(pages=[len(wa), len(wb)], differing_pages=len(diff_pages), first_differing=diff_pages[:10],
                          first_difference=first)
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--probe", type=Path, required=True, help="the built driverprobe binary")
    parser.add_argument("--renderer", type=Path, required=True, help="node_modules of CLI 11.6.1")
    parser.add_argument("--scale", type=int, choices=geometry.SCALES, default=16)
    parser.add_argument("--chapters", type=int, default=8)
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--knife", type=int, default=0,
                        help="append this many linked knife-edge targets (tops stepping by 1/512 px below whole pixels)")
    args = parser.parse_args()
    benchmark.use_renderer(geometry.RENDERER)
    browser = args.browser.resolve(strict=True)
    renderer, probe = args.renderer.resolve(strict=True), args.probe.resolve(strict=True)
    viewer_lib = renderer / "@vivliostyle/viewer/lib"
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, scale=args.scale, chapters=args.chapters, port=args.port)
    try:
        report["identity"] = benchmark.identity(browser)
        assets = out / "assets"
        subprocess.run([str(benchmark.TOOL), "assets", "--dir", str(assets)], check=True)
        geometry.prepare(out / "light", assets, args.scale, "light", args.chapters, dict(stages=[]), "none")
        if args.knife:
            knife(out / "light" / "book.html", args.knife)
        report["knife"] = args.knife

        spec = out / "origin-spec.json"
        spec.write_text(json.dumps(dict(chunk=geometry.CHUNK[0], sha256=geometry.CHUNK[1],
                                        report=str(out / "cli-measure.json"))))
        subprocess.run(["node", "--import", str(HERE / "origin_hook.mjs"),
                        str(renderer / "@vivliostyle/cli/dist/cli.js"), "build", "book.html", "--port", str(args.port),
                        "--executable-browser", str(browser), "--timeout", "2147483", "-o", str(out / "cli.pdf")],
                       cwd=out / "light", check=True, env={**os.environ, "ORIGIN_SPEC": str(spec)})
        cli = json.loads((out / "cli-measure.json").read_text())
        phases = [round((t[2] % 1) * 512) % 512 for t in cli["print_rules"]["targets"]
                  if "knife-" in t[0]]
        report["knife_phases"] = dict(distinct=len(set(phases)), below_whole=phases.count(511),
                                      two_below_whole=phases.count(510))
        report["cli_env"] = cli["env"]
        report["cli_pdf_options"] = cli.get("pdf_options")
        cli_dests = destinations(out / "cli.pdf")
        report["cli_destinations"] = len(cli_dests)

        variants = {"driver": []}
        report["variants"] = {}
        for name, extra in variants.items():
            subprocess.run([str(probe), "--browser", str(browser), "--viewer-lib", str(viewer_lib),
                            "--entry", str(out / "light" / "book.html"), "--port", str(args.port),
                            "--out", str(out / f"{name}.pdf"), "--report", str(out / f"{name}.json"),
                            "--inspect", str(HERE / "origin_measure.js"), *extra], check=True)
            measured = json.loads((out / f"{name}.json").read_text())["result"]["inspect"]
            report["variants"][name] = dict(env=measured["env"], measure=compare_measure(cli, measured),
                                            destinations=compare_dests(cli_dests, destinations(out / f"{name}.pdf")))
            benchmark.save(out / "report.json", report)
    finally:
        benchmark.save(out / "report.json", report)


if __name__ == "__main__":
    main()
