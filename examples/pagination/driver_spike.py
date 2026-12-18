"""D0 spike of the renderer driver (docs/architecture/renderer-driver-design.md).

Renders the synthetic fixture once with the Vivliostyle CLI 11.6.1 and once
with the research driver (examples/pagination/driverprobe), same input and
port, and compares them:

* native edition comparison, logical anchors, a full-page raster of every
  page and the masked QDF comparison used for appearances;
* a semantic object comparison (qpdf JSON graphs walked from the trailer,
  streams decoded) run with every mask, then once without each mask, so the
  report lists exactly which masks were needed and anything left unexplained;
* the browser command line the CLI actually used, against the driver's.

It also records how color functions reach the laid-out DOM (the colour
function inventory): a copy of the fixture with color-mix(), var() inside
-webkit-text-stroke and a scoped custom property is laid out by the driver
and the inline and computed values are dumped.

Run on a hosted runner only (see .github/workflows/driver-spike.yml).
"""
import argparse
import base64
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import threading
import time

import benchmark
import geometry

COLOR_RULES = """
/* D0 colour-function inventory (driver spike only). */
:root { --mix-a: #204060; --mix-b: #e0c0a0; --stroke: #a01010; }
.sect1 { --scoped: #3a5f2b; }
td { background: color-mix(in srgb, var(--mix-a) 85%, var(--mix-b)); color: color-mix(in srgb-linear, var(--mix-a), var(--mix-b)); }
h2 { -webkit-text-stroke: 0.3px var(--stroke); }
pre { border-color: var(--scoped); }
ol li::marker { color: #6a2f9e; }
ul li::marker { color: var(--mix-a); }
"""

INSPECT = r"""
(async () => {
  const wanted = /color-mix|rgb\(32, 64, 96\)|rgb\(224, 192, 160\)|rgb\(160, 16, 16\)|rgb\(58, 95, 43\)|var\(/;
  const pages = [...document.querySelectorAll("[data-vivliostyle-page-container]")];
  const inline = {}, custom = {}, samples = [];
  for (const page of pages) {
    for (const el of page.querySelectorAll("*")) {
      for (const p of [...el.style]) {
        const v = el.style.getPropertyValue(p);
        if (p.startsWith("--")) { custom[`${p}: ${v}`] = (custom[`${p}: ${v}`] || 0) + 1; continue; }
        if (wanted.test(v)) {
          const key = `${el.localName} ${p}: ${v}`;
          if (!(key in inline) && samples.length < 12) {
            const cs = getComputedStyle(el);
            samples.push({ element: el.localName, property: p, inline: v, computed: cs.getPropertyValue(p) });
          }
          inline[key] = (inline[key] || 0) + 1;
        }
      }
    }
  }
  const probe = document.createElement("div");
  document.body.append(probe);
  const evaluated = {};
  for (const expr of ["color-mix(in srgb, #204060 85%, #e0c0a0)", "color-mix(in srgb-linear, #204060, #e0c0a0)"]) {
    probe.style.backgroundColor = "";
    probe.style.backgroundColor = expr;
    evaluated[expr] = { inline: probe.style.backgroundColor, computed: getComputedStyle(probe).backgroundColor };
  }
  probe.remove();
  // Where list markers get their paint: computed ::marker color, the list
  // item's own inline style, and every place a marker color appears.
  const markerColors = ["rgb(106, 47, 158)", "rgb(32, 64, 96)"];
  const markers = [];
  for (const li of [...document.querySelectorAll("[data-vivliostyle-page-container] li")].slice(0, 4)) {
    markers.push({ marker: getComputedStyle(li, "::marker").color, li_style: li.getAttribute("style"),
      li_attrs: [...li.attributes].map((a) => a.name), parent: li.parentElement && li.parentElement.localName,
      shadow: li.getRootNode() !== document });
  }
  const found = [];
  const look = (where, text) => { for (const c of markerColors) if (text && text.includes(c)) found.push(where + " has " + c); };
  let unreadable = 0;
  const walk = (list, where) => {
    for (const rule of list || []) {
      look(where + " rule " + (rule.selectorText || rule.constructor.name), rule.cssText);
      let nested = null;
      try { nested = rule.cssRules; } catch (e) { nested = null; }
      if (nested) walk(nested, where);
    }
  };
  const sheets = (root, where) => {
    for (const sheet of [...root.styleSheets, ...(root.adoptedStyleSheets || [])]) {
      let list = null;
      try { list = sheet.cssRules; } catch (e) { unreadable++; continue; }
      walk(list, where + " sheet " + (sheet.href || (sheet.ownerNode && sheet.ownerNode.localName) || "constructed"));
    }
  };
  sheets(document, "document");
  let shadowRoots = 0;
  for (const el of document.querySelectorAll("*")) {
    if (el.shadowRoot) { shadowRoots++; sheets(el.shadowRoot, "shadow of " + el.localName); }
    for (const a of el.attributes) look("attribute " + el.localName + " " + a.name, a.value);
  }
  for (const st of document.querySelectorAll("style")) look("style element text", st.textContent);
  return { inline, custom, samples, evaluated, markers, marker_sources: found.slice(0, 30),
    unreadable_sheets: unreadable, shadow_roots: shadowRoots, style_elements: document.querySelectorAll("style").length };
})()
"""


def chrome_cmdline(stop, found, browser=None):
    """Record the command line of the browser the CLI launches.

    Linux reads /proc/*/cmdline (exact argv). Elsewhere (macOS) ps prints the
    command line joined by spaces; the known executable path (which may hold
    spaces) is split off and the rest is split at spaces, which is exact for
    the CLI's arguments (none contains a space).
    """
    proc = Path("/proc")
    while not stop.is_set():
        if proc.is_dir():
            for entry in proc.iterdir():
                if not entry.name.isdigit():
                    continue
                try:
                    args = (entry / "cmdline").read_bytes().split(b"\0")
                except OSError:
                    continue
                if any(a.startswith(b"--remote-debugging-port") for a in args) and b"--headless=new" in args:
                    found.append([a.decode() for a in args if a])
                    return
        else:
            table = subprocess.run(["ps", "-axww", "-o", "command="], capture_output=True, text=True).stdout
            for line in table.splitlines():
                line = line.strip()
                if browser and line.startswith(str(browser) + " ") and "--remote-debugging-port" in line \
                        and " --headless=new " in line:
                    found.append([str(browser), *line[len(str(browser)) + 1:].split()])
                    return
        time.sleep(0.02)


def qpdf_graph(pdf):
    out = subprocess.check_output(["qpdf", "--json=2", "--json-key=qpdf", "--json-stream-data=inline",
                                   "--decode-level=generalized", str(pdf)])
    header, objects = json.loads(out)["qpdf"]
    return objects


DATE = re.compile(r"^u:D:\d{14}")
NODE = re.compile(r"^u:(?:u\d+-)?node\d+$")
REF = re.compile(r"^\d+ \d+ R$")
STREAM_KEYS = {"/Length", "/Filter", "/DecodeParms"}
MASKS = ("dates", "trailer_id", "node_ids", "stream_encoding", "real_precision")


def semantic_diff(a_pdf, b_pdf, masks, limit=40):
    """Differences between two PDFs as object graphs reachable from the trailer."""
    A, B = qpdf_graph(a_pdf), qpdf_graph(b_pdf)
    out, paired, id_trees = [], {}, []

    def value(objs, ref):
        entry = objs.get("obj:" + ref)
        if entry is None:
            return ("missing", None)
        if "stream" in entry:
            return ("stream", entry["stream"])
        return ("value", entry.get("value"))

    def same_number(x, y):
        if x == y:
            return True
        if "real_precision" in masks and isinstance(x, (int, float)) and isinstance(y, (int, float)):
            return abs(x - y) <= 1e-4 * max(1.0, abs(x), abs(y))
        return False

    def walk(x, y, path, key=None):
        if len(out) >= limit:
            return
        if isinstance(x, str) and isinstance(y, str) and REF.match(x) and REF.match(y):
            if paired.get(x) == y:
                return
            if x in paired:
                out.append((path, f"ref {x} paired with {paired[x]} and {y}"))
                return
            paired[x] = y
            kx, vx = value(A, x)
            ky, vy = value(B, y)
            if kx != ky:
                out.append((path, f"{kx} against {ky}"))
                return
            if kx == "stream":
                dx, dy = dict(vx.get("dict", {})), dict(vy.get("dict", {}))
                if "stream_encoding" in masks:
                    for k in STREAM_KEYS:
                        dx.pop(k, None)
                        dy.pop(k, None)
                walk(dx, dy, path + "{dict}")
                if vx.get("data") != vy.get("data"):
                    out.append((path + "{data}", f"{len(base64.b64decode(vx.get('data') or ''))} bytes against "
                                f"{len(base64.b64decode(vy.get('data') or ''))} bytes"))
                return
            walk(vx, vy, path)
            return
        if isinstance(x, dict) and isinstance(y, dict):
            keys = set(x) | set(y)
            for k in sorted(keys):
                if k not in x or k not in y:
                    out.append((f"{path}{k}", "only in " + ("CLI" if k in x else "driver")))
                    continue
                if "dates" in masks and k in ("/CreationDate", "/ModDate"):
                    continue
                if "node_ids" in masks and k == "/IDTree":
                    # The IDTree's names are sorted by node ID, so with node
                    # IDs masked its order carries no information. Compare it
                    # after the structure tree has paired the elements.
                    id_trees.append((x[k], y[k], f"{path}{k}"))
                    continue
                walk(x[k], y[k], f"{path}{k}", k)
            return
        if isinstance(x, list) and isinstance(y, list):
            if len(x) != len(y):
                out.append((path, f"array of {len(x)} against {len(y)}"))
                return
            for i, (p, q) in enumerate(zip(x, y)):
                walk(p, q, f"{path}[{i}]")
            return
        if isinstance(x, str) and isinstance(y, str) and "node_ids" in masks and NODE.match(x) and NODE.match(y):
            return
        if isinstance(x, str) and isinstance(y, str) and "dates" in masks and DATE.match(x) and DATE.match(y):
            return
        if not same_number(x, y):
            out.append((path, f"{str(x)[:80]} against {str(y)[:80]}"))

    tx, ty = A["trailer"]["value"], B["trailer"]["value"]
    for k in sorted((set(tx) | set(ty)) - {"/Size", "/Prev", "/XRefStm"}):
        if k == "/ID" and "trailer_id" in masks:
            continue
        if k not in tx or k not in ty:
            out.append((f"trailer{k}", "only in " + ("CLI" if k in tx else "driver")))
            continue
        walk(tx[k], ty[k], f"trailer{k}")
    for x, y, path in id_trees:
        ta, tb = name_tree_targets(A, x), name_tree_targets(B, y)
        if len(ta) != len(tb):
            out.append((path, f"{len(ta)} names against {len(tb)}"))
            continue
        unmatched = [t for t in ta if paired.get(t) not in tb]
        if unmatched:
            out.append((path, f"{len(unmatched)} entries name elements the other tree does not, first {unmatched[0]}"))
    return out


def name_tree_targets(objs, node):
    """The set of values (references) of a PDF name tree."""
    out = set()

    def deref(v):
        if isinstance(v, str) and REF.match(v):
            entry = objs.get("obj:" + v, {})
            return entry.get("value", {})
        return v

    def walk(n):
        n = deref(n)
        if not isinstance(n, dict):
            return
        for kid in n.get("/Kids", []):
            walk(kid)
        names = n.get("/Names", [])
        out.update(names[1::2])
    walk(node)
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
    parser.add_argument("--dpi", type=int, default=72)
    args = parser.parse_args()
    benchmark.use_renderer(geometry.RENDERER)
    args.browser = args.browser.resolve(strict=True)
    renderer, probe = args.renderer.resolve(strict=True), args.probe.resolve(strict=True)
    viewer_lib = renderer / "@vivliostyle/viewer/lib"
    out = args.out.resolve()
    out.mkdir()
    report = dict(schema_version=1, scale=args.scale, chapters=args.chapters, port=args.port, passed=False)
    try:
        report["identity"] = benchmark.identity(args.browser)
        assets = out / "assets"
        subprocess.run([str(benchmark.TOOL), "assets", "--dir", str(assets)], check=True)
        record = dict(stages=[])
        geometry.prepare(out / "light", assets, args.scale, "light", args.chapters, record, "none")

        # The CLI reference, with its browser command line captured.
        stop, found = threading.Event(), []
        watcher = threading.Thread(target=chrome_cmdline, args=(stop, found, args.browser), daemon=True)
        watcher.start()
        begin = time.monotonic()
        subprocess.run(["node", str(renderer / "@vivliostyle/cli/dist/cli.js"), "build", "book.html", "--port",
                        str(args.port), "--executable-browser", str(args.browser), "--timeout", "2147483",
                        "-o", str(out / "cli.pdf")], cwd=out / "light", check=True)
        report["cli_seconds"] = time.monotonic() - begin
        stop.set()
        watcher.join(5)
        cli_args = found[0][1:] if found else None

        # The driver.
        begin = time.monotonic()
        subprocess.run([str(probe), "--browser", str(args.browser), "--viewer-lib", str(viewer_lib),
                        "--entry", str(out / "light" / "book.html"), "--port", str(args.port),
                        "--out", str(out / "driver.pdf"), "--raw", str(out / "driver-raw.pdf"),
                        "--report", str(out / "driver.json")], check=True)
        report["driver_wall_seconds"] = time.monotonic() - begin
        driver = json.loads((out / "driver.json").read_text())
        report["driver"] = {k: driver[k] for k in ("seconds", "launch_seconds", "total_seconds", "viewer_url")}
        report["driver"]["viewer_core_version"] = driver["result"]["viewer_core_version"]
        report["driver"]["browser_version"] = driver["result"]["browser_version"]
        ours = driver["browser_args"]
        if cli_args is not None:
            norm = lambda a: [x for x in a if not x.startswith(("--user-data-dir", "--remote-debugging"))]
            report["browser_args"] = dict(
                cli=cli_args, driver=ours, same_order=norm(cli_args) == norm(ours),
                only_cli=sorted(set(norm(cli_args)) - set(norm(ours))),
                only_driver=sorted(set(norm(ours)) - set(norm(cli_args))))

        # Comparisons.
        cli_pdf, driver_pdf = out / "cli.pdf", out / "driver.pdf"
        report["equivalence"] = geometry.equivalence(cli_pdf, driver_pdf, out / "compare", args.dpi)
        every = semantic_diff(cli_pdf, driver_pdf, set(MASKS))
        none = semantic_diff(cli_pdf, driver_pdf, set())
        needed = {}
        for mask in MASKS:
            without = semantic_diff(cli_pdf, driver_pdf, set(MASKS) - {mask})
            if len(without) > len(every):
                needed[mask] = [list(d) for d in without[:8]]
        report["semantic"] = dict(unexplained=[list(d) for d in every], without_masks=len(none),
                                  sample_without_masks=[list(d) for d in none[:12]], masks_needed=needed)
        report["sizes"] = {p.name: p.stat().st_size for p in (cli_pdf, driver_pdf, out / "driver-raw.pdf")}

        # Colour-function inventory on a copy with color functions.
        colors = out / "colors"
        shutil.copytree(out / "light", colors, ignore=shutil.ignore_patterns("*.pdf", "*.log"))
        with (colors / "layout.css").open("a") as f:
            f.write(COLOR_RULES)
        # Lists for the marker inventory (the fixture has none).
        html = (colors / "book.html").read_text()
        lists = ('<div class="olist"><ol><li><p>One</p></li><li><p>Two</p></li></ol></div>'
                 '<div class="ulist"><ul><li><p>Three</p></li></ul></div>')
        (colors / "book.html").write_text(html.replace("</body>", lists + "</body>", 1))
        (out / "inspect.js").write_text(INSPECT)
        subprocess.run([str(probe), "--browser", str(args.browser), "--viewer-lib", str(viewer_lib),
                        "--entry", str(colors / "book.html"), "--port", str(args.port),
                        "--out", str(out / "colors.pdf"), "--report", str(out / "colors.json"),
                        "--inspect", str(out / "inspect.js")], check=True)
        report["color_inventory"] = json.loads((out / "colors.json").read_text())["result"].get("inspect")

        e = report["equivalence"]
        report["passed"] = (e["edition_exit"] == 0 and e["logical"]["passed"] and not e["raster"]["differing"]
                            and not report["semantic"]["unexplained"])
    finally:
        benchmark.save(out / "report.json", report)
    if not report["passed"]:
        raise SystemExit("driver output is not equivalent to the CLI's under the planned masks")


if __name__ == "__main__":
    main()
