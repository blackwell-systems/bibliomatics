"""Snap probe (research): target tops and Chrome's per-page offset in one document.

Chrome records a destination's top as a whole CSS px: for a target whose top
is t px below its page container's top on printed page K, the view's top is
B - 0.75 * floor(t + o_K), with B the top of the document destination (the
empty name) and o_K a small per-page offset. This probe, for one HTML entry
(a monolithic edition or a unit document), with the Vivliostyle CLI 11.6.1
(origin_hook.mjs) and with the driver:

1. measures every target's t right before printing, relative to its page
   container under the viewer's print rules for page containers, in layout
   px (origin_measure.js "print_rules", as driver.TargetTopsScript), and
   checks the law against every destination of the entry's own CLI print;
2. prints a second, side PDF with 1,024 linked probes injected on each chosen
   page at t = base + j/512 px (snap_instrument.js); where their floored tops
   jump bounds o_K on that page to an interval 1/512 px wide or less.

The PDFs the CLI and the driver write for the entry itself are kept
uninstrumented. Reports only.

Run on a hosted runner only (see .github/workflows/snap-probe.yml).
"""
import argparse
import json
import math
import os
import re
from pathlib import Path
import subprocess

import benchmark
import geometry
import origin_probe

HERE = Path(__file__).resolve().parent


def suffix(name):
    """A viv-id destination's fragment (after the encoded '#')."""
    return name.split(":0023", 1)[1] if ":0023" in name else name.lstrip("/")


def document_top(dests):
    for name, d in dests.items():
        if name in ("", "/", "u:"):
            return d[3]
    return None


def destination_offset(page, paper_height_pt, top=0):
    """driver.DestinationOffset: Chrome's offset in CSS px for a target at top, or None
    from the page whose end reaches 2^21 px (not a per-page constant there)."""
    pitch = math.ceil(paper_height_pt * 4 / 3 - 1e-9)
    origin = page * pitch
    if origin + pitch > 2 ** 21:
        return None
    if origin < 4096:
        return 0.0
    e = math.floor(math.log2(origin))
    if e == 20:  # nearest whole px; an exact half goes up when this sum is odd
        return (255 + (math.floor(top) + page * (pitch + 1)) % 2) / 512
    return 2.0 ** (e - 21)


def offsets(dests, sets, top):
    """Per page and probe set: the interval [lo, hi) of o_K consistent with
    every probe (the floored px is the nearest integer to (top - y) / 0.75,
    which removes the real formatting of the two tops)."""
    found = {}
    for name, d in dests.items():
        if "snapprobe-" not in name:
            continue
        k, s, j = map(int, name.split("snapprobe-", 1)[1].split("-"))
        t = sets[s]["base"] + j / 512
        f = round((top - d[3]) / 0.75)
        lo, hi = found.get((k, s), (float("-inf"), float("inf")))
        found[(k, s)] = (max(lo, f - t), min(hi, f + 1 - t))
    return [dict(page=k, set=s, base=sets[s]["base"], lo=lo, hi=hi, lo_512=lo * 512, hi_512=hi * 512,
                 model=(k + 11) / 4096) for (k, s), (lo, hi) in sorted(found.items())]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--probe", type=Path, required=True, help="the built driverprobe binary")
    parser.add_argument("--renderer", type=Path, required=True, help="node_modules of CLI 11.6.1")
    parser.add_argument("--entry", type=Path, required=True, help="the HTML entry to print")
    parser.add_argument("--single-doc", action="store_true", help="render only the entry (as units render a unit)")
    parser.add_argument("--port", type=int, default=14571)
    parser.add_argument("--probes", default="", help="probe sets, ';'-separated, each PAGES@BASE:COUNT with PAGES "
                        "'all' or comma-separated 0-based page indices (for example 'all@300:512;0,100@100:512')")
    parser.add_argument("--targets", default="", help="target fragments to report, comma-separated")
    parser.add_argument("--control-pdf", type=Path, help="optional: the entry's own earlier CLI render, to check this one reproduces it")
    parser.add_argument("--check", action="store_true",
                        help="fail (exit 1) unless the measured offsets and every destination agree with driver.DestinationOffset")
    args = parser.parse_args()
    benchmark.use_renderer(geometry.RENDERER)
    browser = args.browser.resolve(strict=True)
    renderer, probe = args.renderer.resolve(strict=True), args.probe.resolve(strict=True)
    entry = args.entry.resolve(strict=True)
    viewer_lib = renderer / "@vivliostyle/viewer/lib"
    out = args.out.resolve()
    out.mkdir(parents=True)
    sets = []
    for spec_text in filter(None, args.probes.split(";")):
        where, rest = spec_text.split("@")
        base, count = rest.split(":")
        sets.append(dict(pages="all" if where == "all" else [int(p) for p in where.split(",")],
                         base=float(base), count=int(count)))
    wanted = [t for t in args.targets.split(",") if t]
    instrument = sets
    single = ["--single-doc"] if args.single_doc else []
    report = dict(schema_version=1, entry=str(entry), single_doc=args.single_doc, port=args.port, probes=sets,
                  targets=wanted)
    try:
        report["identity"] = benchmark.identity(browser)
        spec = out / "spec.json"
        spec.write_text(json.dumps(dict(chunk=geometry.CHUNK[0], sha256=geometry.CHUNK[1],
                                        report=str(out / "cli-measure.json"),
                                        instrument=dict(sets=instrument, output=str(out / "cli-probes.pdf")))))
        subprocess.run(["node", "--import", str(HERE / "origin_hook.mjs"),
                        str(renderer / "@vivliostyle/cli/dist/cli.js"), "build", entry.name, *single, "--port",
                        str(args.port), "--executable-browser", str(browser), "--timeout", "2147483",
                        "-o", str(out / "cli.pdf")], cwd=entry.parent, check=True,
                       env={**os.environ, "ORIGIN_SPEC": str(spec)})
        measure = (HERE / "origin_measure.js").read_text()
        driver_args = [str(probe), "--browser", str(browser), "--viewer-lib", str(viewer_lib), "--entry", str(entry),
                       "--port", str(args.port), *single]
        (out / "measure.js").write_text(measure)
        subprocess.run([*driver_args, "--out", str(out / "driver.pdf"), "--report", str(out / "driver.json"),
                        "--inspect", str(out / "measure.js")], check=True)
        combined = (f"(async () => {{ const m = await {measure.strip().rstrip(';')}; "
                    f"m.probes = ({(HERE / 'snap_instrument.js').read_text().strip()})({json.dumps(instrument)}); "
                    f"return m; }})()")
        (out / "instrument.js").write_text(combined)
        subprocess.run([*driver_args, "--out", str(out / "driver-probes.pdf"), "--report", str(out / "driver-probes.json"),
                        "--inspect", str(out / "instrument.js")], check=True)

        # driver.TargetTopsScript (the Go-exported measurement) must give the
        # probe's own print-rule tops.
        subprocess.run([*driver_args, "--out", str(out / "driver-tops.pdf"), "--report", str(out / "driver-tops.json"),
                        "--target-tops"], check=True)
        cli_m = json.loads((out / "cli-measure.json").read_text())
        drv_m = json.loads((out / "driver.json").read_text())["result"]["inspect"]
        report["probes_injected"] = dict(cli=cli_m.get("probes"),
                                         driver=json.loads((out / "driver-probes.json").read_text())["result"]["inspect"].get("probes"))
        dests = {name: origin_probe.destinations(out / f"{name}.pdf") for name in ("cli", "driver", "cli-probes", "driver-probes")}
        tops = {name: document_top(d) for name, d in dests.items()}
        report["document_top"] = tops
        report["destinations_equal"] = origin_probe.compare_dests(dests["cli"], dests["driver"])
        if args.control_pdf:
            report["control_equal"] = origin_probe.compare_dests(origin_probe.destinations(args.control_pdf.resolve()),
                                                                 dests["cli"])
        report["offsets"] = dict(cli=offsets(dests["cli-probes"], sets, tops["cli-probes"]),
                                 driver=offsets(dests["driver-probes"], sets, tops["driver-probes"]))
        report["offsets_equal"] = [(o["lo"], o["hi"]) for o in report["offsets"]["cli"]] == \
            [(o["lo"], o["hi"]) for o in report["offsets"]["driver"]]

        def tops_of(m):
            return {suffix(t[0]): t for t in m["print_rules"]["targets"]}
        sc, sd = tops_of(cli_m), tops_of(drv_m)
        report["tops_equal"] = dict(targets=len(sc), equal=sum(1 for k in sc if sd.get(k) and sd[k][1:3] == sc[k][1:3]),
                                    on_grid=sum(1 for k in sc if (sc[k][2] * 512) == int(sc[k][2] * 512)))
        exported = json.loads((out / "driver-tops.json").read_text())["result"]["inspect"]
        report["exported_script_equal"] = [[t[0], t[1], t[2], t[4]] for t in drv_m["print_rules"]["targets"]] == exported
        # The law: every destination of the entry's own CLI print is
        # B - 0.75 * floor(t + DestinationOffset(K, paper height)).
        paper = None
        for rule in cli_m["env"]["page_rules"]:
            m = re.search(r"size:\s*([\d.]+)pt\s+([\d.]+)pt", rule)
            if m:
                paper = float(m.group(2))
        law = dict(paper_height_pt=paper, checked=0, matched=0, outside_range=0, sample=[])
        for name, d in dests["cli"].items():
            t = sc.get(suffix(name))
            if t is None or paper is None or not name.lstrip("/").startswith("viv-id-"):
                continue
            k, top = t[1], t[2]
            if destination_offset(k, paper) is None:
                law["outside_range"] += 1  # units refuse these destinations
                continue
            predicted = tops["cli"] - 0.75 * math.floor(top + destination_offset(k, paper, top))
            law["checked"] += 1
            if abs(predicted - d[3]) < 1e-3 and d[0] == k:
                law["matched"] += 1
            elif len(law["sample"]) < 8:
                law["sample"].append([suffix(name), k, d[0], top, d[3], predicted])
        report["law"] = law
        rows = []
        for frag in wanted or []:
            name = next((n for n in dests["cli"] if suffix(n) == frag), None)
            row = dict(target=frag, cli_top=sc.get(frag, [None] * 3)[1:3], driver_top=sd.get(frag, [None] * 3)[1:3],
                       cli_dest=dests["cli"].get(name), driver_dest=dests["driver"].get(name))
            if name and sc.get(frag):
                k, t = sc[frag][1], sc[frag][2]
                row["cli_floor"] = round((tops["cli"] - dests["cli"][name][3]) / 0.75)
                row["t"] = t
                row["fraction_below_whole"] = (-t) % 1
                row["cli_offset_intervals"] = [[o["base"], o["lo"], o["hi"]] for o in report["offsets"]["cli"] if o["page"] == k]
            rows.append(row)
        report["targets_detail"] = rows
        if args.check:
            report["check"] = verdict(report)
    finally:
        benchmark.save(out / "report.json", report)
    return report


def verdict(report):
    """Whether the browser still follows driver.DestinationOffset: every
    probed page's measured offset interval (CLI and driver alike, each at
    most 1/512 px wide) contains DestinationOffset(K, paper height), every
    destination of the CLI print follows the law, the driver's destinations
    and tops equal the CLI's, and every measured top lies on the 1/512 px
    grid."""
    failures = []
    paper = report["law"]["paper_height_pt"]
    if paper is None:
        failures.append("no @page size in the viewer's page rules")
    intervals = report["offsets"]["cli"] + report["offsets"]["driver"]
    if not intervals:
        failures.append("no probe offsets measured")
    for o in intervals:
        want = destination_offset(o["page"], paper or 0, o.get("base", 0))
        if want is None:
            continue  # outside the law's range: units refuse it; reported, not checked
        if not (o["lo"] <= want < o["hi"]) or o["hi"] - o["lo"] > 1 / 512:
            failures.append(f"page {o['page']} set {o['set']}: offset in [{o['lo_512']}, {o['hi_512']})/512, law {want * 512}/512")
    if not report["offsets_equal"]:
        failures.append("CLI and driver offsets differ")
    law = report["law"]
    if law["checked"] == 0 or law["matched"] != law["checked"]:
        failures.append(f"law matched {law['matched']} of {law['checked']} destinations")
    if report["destinations_equal"].get("differ"):
        failures.append(f"{report['destinations_equal']['differ']} destinations differ between CLI and driver")
    tops = report["tops_equal"]
    if tops["on_grid"] != tops["targets"] or tops["equal"] != tops["targets"]:
        failures.append(f"tops: {tops}")
    if not report["exported_script_equal"]:
        failures.append("driver.TargetTopsScript differs from the probe's measurement")
    checked = {o["page"] for o in intervals if destination_offset(o["page"], paper or 0) is not None}
    return dict(passed=not failures, probed_pages=len(checked), outside_range_pages=len({o["page"] for o in intervals}) - len(checked),
                failures=failures[:20])


if __name__ == "__main__":
    r = main()
    raise SystemExit(0 if r.get("check", {}).get("passed", True) else 1)
