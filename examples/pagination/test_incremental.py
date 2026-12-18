"""PL3 incremental unit reuse: edits, identity, invalidation and cache recovery.

Fast and render-free. The cache tests drive the real ``bibliomatics
render-cache`` with a stand-in renderer that copies a small valid PDF; they
are skipped when the tool or qpdf is not available.
"""
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile
import threading
import time
import unittest

import edits
from fixture import HERE, SHAPES, index_terms, manuscript
import incremental
import processes
import profile_run
import stableids
import xrefs
import tagging
import assemble
import unitplan
from test_assembly import pdf as small_pdf

TOOL = HERE.parents[1] / "build/bibliomatics"
TOOLCHAIN = dict(renderer=dict(cli="test"), viewer_sha256="v", browser="b")


class Edits(unittest.TestCase):
    def test_every_case_is_deterministic_and_local(self):
        for scale, chapters in ((16, 8), (100, 8), (500, 48)):
            plain = manuscript(scale, chapters)
            designed = xrefs.manuscript(plain, chapters, SHAPES[chapters])
            for case in edits.CASES:
                base = designed if case in ("xref-move", "digits") else plain
                k = {"xref-move": edits.chapter(chapters) - 1, "digits": edits.DIGITS_CHAPTER}.get(
                    case, edits.chapter(chapters))
                text = edits.manuscript(base, case, chapters)
                self.assertEqual(text, edits.manuscript(base, case, chapters))
                if case == "style":
                    self.assertEqual(text, base)
                    continue
                self.assertNotEqual(text, base, case)
                # Everything before the edited chapter is unchanged.
                cut = base.index(f"[#unit-{k}]")
                self.assertEqual(text[:cut], base[:cut], case)

    def test_case_contents(self):
        base, chapters = manuscript(100, 8), 8
        k = edits.chapter(chapters)
        length = edits.manuscript(base, "length", chapters)
        self.assertEqual(len(length), len(base))
        self.assertIn(f"Station {k:02}-0000 records current", length)
        for case, pages in (("grow", 2), ("parity", 1)):
            text = edits.manuscript(base, case, chapters)
            self.assertEqual(text.count("[.station]") - base.count("[.station]"), pages)
            # Inserted directly after the first station of the edited chapter.
            first = text.index(f"Station {k:02}-0000 ")
            self.assertLess(first, text.index(f"Station {k:02}-E0 "))
            self.assertLess(text.index(f"Station {k:02}-E0 "), text.index(f"Station {k:02}-0001 "))
        moved = edits.manuscript(base, "anchor", chapters)
        sentence = f"Record ((Sensor {k})) using ((Channel {k}))."
        self.assertEqual(moved.count(sentence), 1)
        self.assertLess(moved.index(f"Station {k:02}-0003 "), moved.index(sentence))
        self.assertLess(moved.index(sentence), moved.index(f"[#unit-{k + 1}]"))
        self.assertEqual(moved.count("--"), base.count("--"))
        index = edits.manuscript(base, "index", chapters)
        self.assertIn(f"((Gauge {k}))", index)
        self.assertEqual(edits.terms(chapters), index_terms(chapters))
        terms = edits.terms(chapters, "index")
        self.assertEqual(len(terms), 2 * chapters + 1)
        self.assertEqual(terms, sorted(terms, key=str.lower))
        self.assertIn("PL3 shared style edit", edits.stylesheet("a {}", "style"))
        self.assertEqual(edits.stylesheet("a {}", "grow"), "a {}")
        with self.assertRaises(ValueError):
            edits.manuscript(base, "unknown", chapters)
        with self.assertRaises(ValueError):
            edits.replace_once("a a", "a", "b")

    def test_single_station_chapters(self):
        # At scale 16 every chapter has one station and no open blocks.
        base = manuscript(16, 8)
        moved = edits.manuscript(base, "anchor", 8)
        self.assertLess(moved.index("Station 04-0000 "), moved.index("Record ((Sensor 4))"))
        self.assertLess(moved.index("Record ((Sensor 4))"), moved.index("[#unit-5]"))
        last = edits.manuscript(manuscript(100, 8), "anchor", 8)
        self.assertIn("Record ((Sensor 4))", last)

    def test_apply(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "book.adoc").write_text(manuscript(100, 8))
            (path / "layout.css").write_text("a {}\n")
            edits.apply(path, None, 8)
            self.assertEqual((path / "book.adoc").read_text(), manuscript(100, 8))
            edits.apply(path, "style", 8)
            self.assertIn("font-style: italic", (path / "layout.css").read_text())
            with self.assertRaises(ValueError):
                edits.apply(path, "unknown", 8)


def parts(**change):
    state = dict(start=11, parity="recto", label="11", counter=11, printed={"a": 3, "b": 5})
    state.update(change.pop("incoming", {}))
    base = dict(document="part2.html", kind="final", source="s", style="c", assets="i", toolchain="t", port=9)
    base.update(change)
    return incremental.components(incoming=state, files={"part2.html": base["source"]}, **base)


class Identity(unittest.TestCase):
    def test_reasons(self):
        a = parts()
        self.assertEqual(incremental.changes(a, parts()), [])
        self.assertEqual(incremental.changes(None, a), ["no prior identity"])
        self.assertEqual(incremental.changes(a, parts(source="t")), ["source"])
        self.assertEqual(incremental.changes(a, parts(style="d")), ["style"])
        self.assertEqual(incremental.changes(a, parts(toolchain="u")), ["toolchain"])
        self.assertEqual(incremental.changes(a, parts(incoming=dict(start=13, label="13", counter=13))),
                         ["start 11->13", "label 11->13", "counter 11->13"])
        self.assertEqual(incremental.changes(a, parts(incoming=dict(printed={"a": 3, "b": 7, "c": 9}))),
                         ["printed pages (2 targets)"])
        other = dict(a, files={"part2.html": "x"})
        self.assertEqual(incremental.changes(a, other), ["input files"])

    def test_content_ignores_incoming_state(self):
        a = incremental.content_id("part2.html", "s", ["c", "l"], "i", "t")
        self.assertEqual(a, incremental.content_id("part2.html", "s", ["c", "l"], "i", "t"))
        for changed in (("part3.html", "s", ["c", "l"], "i", "t"), ("part2.html", "x", ["c", "l"], "i", "t"),
                        ("part2.html", "s", ["c", "m"], "i", "t"), ("part2.html", "s", ["c", "l"], "j", "t"),
                        ("part2.html", "s", ["c", "l"], "i", "u")):
            self.assertNotEqual(a, incremental.content_id(*changed))

    def test_seeded_schedule_skips_measures(self):
        lengths = [2, 8, 6, 6, 4, 7]
        log, lock = [], threading.Lock()

        def measure(i):
            with lock:
                log.append(("measure", i))
            return dict(length=lengths[i], anchors={f"a{i}": 1})

        def final(i, known):
            with lock:
                log.append(("final", i))
            return dict(length=lengths[i], anchors={f"a{i}": 1})
        seed = {i: dict(length=lengths[i], anchors={f"a{i}": 1}) for i in (0, 1, 2, 4)}
        for policy in unitplan.POLICIES:
            for workers in (1, 2):
                log.clear()
                finals, known, _ = unitplan.schedule(6, workers, measure, final, policy, seed)
                self.assertEqual(sorted(finals), list(range(6)))
                measured = {i for kind, i in log if kind == "measure"}
                self.assertFalse(measured & set(seed), (policy, workers, log))
        # A seed that disagrees with the final render is refused.
        bad = {**seed, 1: dict(length=4, anchors={"a1": 1})}
        with self.assertRaisesRegex(RuntimeError, "differently"):
            unitplan.schedule(6, 1, measure, final, "pipelined", bad)
        with self.assertRaises(ValueError):
            unitplan.schedule(6, 1, measure, final, "pipelined", {5: seed[0]})


class Entries(unittest.TestCase):
    """Entry inspection and fault injection on synthetic cache files."""

    def setUp(self):
        self.root = Path(tempfile.mkdtemp()).resolve()
        self.addCleanup(shutil.rmtree, self.root)
        self.cache = incremental.UnitCache(self.root, TOOL, "cli", "browser", TOOLCHAIN)
        for doc in ("part1.html", "part2.html", "part3.html"):
            self.entry(doc, f"%PDF {doc}".encode(), parts(document=doc))

    def entry(self, doc, data, components, key="k"):
        pdf = self.root / incremental.UnitCache.slot(doc, "final")
        pdf.parent.mkdir(parents=True, exist_ok=True)
        pdf.write_bytes(data)
        sha = incremental.digest(data)
        pdf.with_name("final.pdf.cache.json").write_text(json.dumps(dict(key=key + doc, output_sha256=sha)))
        self.cache.publish(incremental.UnitCache.slot(doc, "final"), components, "content-" + doc)

    def test_inspect(self):
        slot = incremental.UnitCache.slot("part1.html", "final")
        entry, prior = self.cache.inspect(slot)
        self.assertEqual(entry, "intact")
        self.assertEqual(prior["components"]["document"], "part1.html")
        self.assertEqual(self.cache.seed("part1.html", "content-part1.html"), self.root / slot)
        self.assertIsNone(self.cache.seed("part1.html", "other"))
        meta = self.root / "units/part1/final.pdf.cache.json"
        record = json.loads(meta.read_text())
        meta.write_text(json.dumps(dict(record, key="changed")))
        self.assertEqual(self.cache.inspect(slot), ("foreign", None))
        meta.write_text("{")
        self.assertEqual(self.cache.inspect(slot), ("no-metadata", None))
        meta.write_text(json.dumps(record))
        (self.root / slot).write_bytes(b"%PDF changed")
        self.assertEqual(self.cache.inspect(slot), ("corrupted", None))
        self.assertIsNone(self.cache.seed("part1.html", "content-part1.html"))
        (self.root / slot).unlink()
        self.assertEqual(self.cache.inspect(slot), ("missing", None))

    def test_classify(self):
        slot = incremental.UnitCache.slot("part1.html", "final")
        entry, prior = self.cache.inspect(slot)
        new = prior["components"]
        self.assertEqual(self.cache.classify(slot, entry, prior, new, "reused"), ([], False))
        self.assertEqual(self.cache.classify(slot, entry, prior, new, "rendered"), ([], True))
        moved = dict(new, incoming=dict(new["incoming"], start=13))
        self.assertEqual(self.cache.classify(slot, entry, prior, moved, "rendered"), (["start 11->13"], False))
        with self.assertRaisesRegex(RuntimeError, "identity changed"):
            self.cache.classify(slot, entry, prior, moved, "reused")
        with self.assertRaisesRegex(RuntimeError, "corrupted"):
            self.cache.classify(slot, "corrupted", None, moved, "reused")
        self.assertEqual(self.cache.classify(slot, "missing", None, moved, "rendered"), (["entry missing"], False))

    def test_damage(self):
        faults = dict(missing="part1.html", corrupted="part2.html")
        self.assertEqual(incremental.damage(self.root, faults), ["part1.html", "part2.html"])
        self.assertEqual(self.cache.inspect("units/part1/final.pdf")[0], "missing")
        self.assertEqual(self.cache.inspect("units/part2/final.pdf")[0], "corrupted")

    def test_damage_stale_and_interrupted(self):
        self.entry("part4.html", b"%PDF part4.html", parts(document="part4.html"))
        faults = dict(stale="part1.html", interrupted="part2.html")
        incremental.damage(self.root, faults)
        entry, prior = self.cache.inspect("units/part1/final.pdf")
        # A complete entry for other inputs: intact, but its identity differs.
        self.assertEqual(entry, "intact")
        self.assertIn("document", incremental.changes(prior["components"], parts(document="part1.html")))
        self.assertEqual(self.cache.inspect("units/part2/final.pdf")[0], "missing")
        self.assertTrue((self.root / "units/part2/.booktool-render-interrupted/final.pdf").is_file())
        with self.assertRaises(ValueError):
            incremental.damage(self.root, dict(unknown="part3.html"))


FAKE_CLI = """#!/bin/sh
# Stand-in renderer: copies a valid PDF; optionally waits to be interrupted.
out=""
while [ $# -gt 0 ]; do
  if [ "$1" = "-o" ]; then out=$2; fi
  shift
done
if [ -f "$FAKE_SLOW" ]; then touch "$FAKE_SLOW.started"; sleep 30; fi
cp "$FAKE_PDF" "$out"
"""


@unittest.skipUnless(TOOL.is_file() and shutil.which("qpdf"), "build/bibliomatics and qpdf are required")
class RenderCache(unittest.TestCase):
    """The #49 render cache decides reuse; the harness explains it."""

    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        small_pdf(self.tmp / "unit.pdf", 2, {"": 0}, {})
        cli = self.tmp / "fake-cli"
        cli.write_text(FAKE_CLI)
        cli.chmod(0o755)
        self.env = dict(os.environ, FAKE_PDF=str(self.tmp / "unit.pdf"), FAKE_SLOW=str(self.tmp / "slow"))
        self.cache = incremental.UnitCache(self.tmp / "cache", TOOL, cli, "/bin/true", TOOLCHAIN)

    def files(self, text="<html>unit</html>", css="a {}"):
        return {"part2.html": text, "layout.css": css, "pulse.svg": b"<svg/>", "vivliostyle.config.json": "{}"}

    def run_unit(self, files=None, start=11):
        state = dict(start=start, parity="recto", label=str(start), counter=start, printed={})
        job = self.cache.begin("part2.html", "final", files or self.files(), 15000, "source", state)
        out = subprocess.run(job["argv"], env=self.env, capture_output=True, text=True, check=True)
        log = self.tmp / "log"
        log.write_text(out.stdout)
        status = incremental.outcome(log)
        reasons, unexplained, pdf = self.cache.finish(job, status, "content")
        self.assertFalse(unexplained)
        return status, job["entry"], reasons, pdf

    def test_reuse_and_invalidation(self):
        status, entry, reasons, pdf = self.run_unit()
        self.assertEqual((status, entry, reasons), ("rendered", "missing", ["entry missing"]))
        self.assertEqual(self.run_unit()[:3], ("reused", "intact", []))
        self.assertEqual(self.run_unit(start=13)[:3], ("rendered", "intact", ["start 11->13", "label 11->13",
                                                                              "counter 11->13"]))
        self.assertEqual(self.run_unit(start=13)[0], "reused")
        self.assertEqual(self.run_unit(self.files(css="b {}"), 13)[:3], ("rendered", "intact", ["style"]))
        self.assertEqual(self.run_unit(self.files(text="<html>edited</html>", css="b {}"), 13)[:3],
                         ("rendered", "intact", ["input files"]))
        # Faults on the current entry: each is detected and rendered again.
        current = self.files(text="<html>edited</html>", css="b {}")
        data = bytearray(pdf.read_bytes())
        data[len(data) // 2] ^= 0xFF
        pdf.write_bytes(bytes(data))
        self.assertEqual(self.run_unit(current, 13)[:2], ("rendered", "corrupted"))
        pdf.unlink()
        self.assertEqual(self.run_unit(current, 13)[:2], ("rendered", "missing"))
        meta = pdf.with_name("final.pdf.cache.json")
        meta.write_text(json.dumps(dict(json.loads(meta.read_text()), key="0" * 64)))
        self.assertEqual(self.run_unit(current, 13)[:2], ("rendered", "foreign"))
        self.assertEqual(self.run_unit(current, 13)[0], "reused")

    def test_interrupted_render_publishes_nothing(self):
        _, _, _, pdf = self.run_unit()
        before = pdf.read_bytes()
        meta = pdf.with_name("final.pdf.cache.json").read_text()
        (self.tmp / "slow").touch()
        state = dict(start=13, parity="recto", label="13", counter=13, printed={})
        job = self.cache.begin("part2.html", "final", self.files(), 15000, "source", state)
        proc = subprocess.Popen(job["argv"], env=self.env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        deadline = time.monotonic() + 20
        while not (self.tmp / "slow.started").exists():
            self.assertLess(time.monotonic(), deadline, "stand-in renderer did not start")
            time.sleep(0.05)
        proc.send_signal(signal.SIGTERM)
        proc.communicate(timeout=30)
        self.assertNotEqual(proc.returncode, 0)
        # The previous complete entry is untouched and no staging output remains.
        self.assertEqual(pdf.read_bytes(), before)
        self.assertEqual(pdf.with_name("final.pdf.cache.json").read_text(), meta)
        self.assertEqual([p.name for p in pdf.parent.iterdir() if p.name.startswith(".booktool-render-")], [])
        (self.tmp / "slow").unlink()
        status, entry, reasons, _ = self.run_unit(start=13)
        self.assertEqual((status, entry), ("rendered", "intact"))
        self.assertEqual(reasons[0], "start 11->13")

    def test_rejected_pdf_is_not_published(self):
        (self.tmp / "unit.pdf").write_bytes(b"not a pdf")
        state = dict(start=11, parity="recto", label="11", counter=11, printed={})
        job = self.cache.begin("part2.html", "final", self.files(), 15000, "source", state)
        out = subprocess.run(job["argv"], env=self.env, capture_output=True, text=True)
        self.assertNotEqual(out.returncode, 0)
        self.assertFalse((self.cache.root / job["slot"]).exists())


if __name__ == "__main__":
    unittest.main()


class StableIDs(unittest.TestCase):
    HTML = ('<h1 id="_sector_1" class="sect0">S</h1><h2 id="unit-0">U0</h2>'
            '<p><span id="tbk-index-occurrence-1"></span>a<span id="tbk-index-occurrence-2"></span></p>'
            '<h2 id="unit-1">U1</h2><p><span id="tbk-index-occurrence-3"></span></p>'
            '<div><a class="tbk-index-page" href="#tbk-index-occurrence-1"></a>'
            '<a class="tbk-index-page" href="#tbk-index-occurrence-3"></a></div>')
    TARGETS = dict(schema_version=1, entries=[dict(term="A", destinations=["tbk-index-occurrence-1"]),
                                              dict(term="B", destinations=["tbk-index-occurrence-3"])])

    def test_section_local_names(self):
        html, targets = stableids.apply(self.HTML, self.TARGETS)
        self.assertIn('id="tbk-ix-unit-0-1"', html)
        self.assertIn('id="tbk-ix-unit-0-2"', html)
        self.assertIn('href="#tbk-ix-unit-1-1"', html)
        self.assertEqual(targets["entries"][1]["destinations"], ["tbk-ix-unit-1-1"])
        self.assertNotIn("tbk-index-occurrence", html)

    def test_added_occurrence_renames_only_its_section(self):
        before, _ = stableids.apply(self.HTML, self.TARGETS)
        edited = self.HTML.replace("a<span", '<span id="tbk-index-occurrence-9"></span>a<span')
        edited = edited.replace("occurrence-3", "occurrence-4")
        after, _ = stableids.apply(edited, dict(self.TARGETS, entries=[
            self.TARGETS["entries"][0], dict(term="B", destinations=["tbk-index-occurrence-4"])]))
        cut = '<h2 id="unit-1">'
        self.assertEqual(before[before.index(cut):], after[after.index(cut):])
        self.assertNotEqual(before[:before.index(cut)], after[:after.index(cut)])

    def test_refuses_unknown_destination(self):
        with self.assertRaises(ValueError):
            stableids.apply(self.HTML, dict(entries=[dict(term="C", destinations=["tbk-index-occurrence-7"])]))

    def test_keeps_converter_section_anchors(self):
        html = '<h2 id="unit-0">U</h2><p><span id="tbk-ix-unit-0-1" class="tbk-index-anchor"></span>A</p>'
        targets = dict(entries=[dict(term="A", destinations=["tbk-ix-unit-0-1"])])
        self.assertEqual(stableids.apply(html, targets), (html, targets))


class FolioOverlay(unittest.TestCase):
    def test_sheet(self):
        self.assertEqual([unitplan.sheet_size(n) for n in (1, 64, 65, 515, 2021)], [64, 64, 128, 1024, 2048])
        html, css = unitplan.sheet('<html><head><link rel="stylesheet" href="layout.css"></head><body class="b">',
                                   "@page { size: A5; }", 3)
        self.assertEqual(html.count('class="tbk-folio-page"'), 3)
        self.assertTrue(html.startswith('<html><head><link rel="stylesheet" href="layout.css"></head><body>'))
        self.assertTrue(css.startswith("@page { size: A5; }"))
        self.assertIn("background: transparent", css)

    def test_refusals(self):
        class Args:
            page_labels, blank_folios = "decimal", "numbered"
        self.assertIsNone(unitplan.refuse_overlay(Args))
        Args.page_labels = "front-roman"
        self.assertIn("decimal", unitplan.refuse_overlay(Args))
        Args.page_labels, Args.blank_folios = "decimal", "none"
        self.assertIn("blanks", unitplan.refuse_overlay(Args))

    @unittest.skipUnless(shutil.which("qpdf"), "qpdf is required")
    def test_overlay_keeps_destinations(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            small_pdf(tmp / "book.pdf", 3, {"a": 1}, {0: [("dest", "a")]})
            small_pdf(tmp / "sheet.pdf", 4, {}, {})
            unitplan.overlay(tmp / "book.pdf", tmp / "sheet.pdf", 3, tmp / "out.pdf")
            info = subprocess.check_output(["pdfinfo", "-dests", str(tmp / "out.pdf")], text=True)
            self.assertIn('"a"', info)
            pages = subprocess.check_output(["qpdf", "--show-npages", str(tmp / "out.pdf")], text=True)
            self.assertEqual(pages.strip(), "3")


class SharedBrowserLaunch(unittest.TestCase):
    CLI = HERE / "renderers/11.6.1/node_modules/@vivliostyle/cli/dist"

    @unittest.skipUnless(CLI.is_dir(), "renderer 11.6.1 is not installed")
    def test_arguments_match_the_cli(self):
        source = "".join(p.read_text() for p in self.CLI.glob("server-*.js"))
        launcher = (HERE / "browser_server.mjs").read_text()
        block = launcher[launcher.index("CLI_ARGS = [") + len("CLI_ARGS = ["):launcher.index("];")]
        for arg in json.loads("[" + block.strip().rstrip(",") + "]"):
            self.assertIn(json.dumps(arg), source)
        for arg in ("--no-sandbox", "--hide-scrollbars", "--mute-audio", "--disable-web-security",
                    "--force-device-scale-factor=1", "--lang=en", "--no-startup-window",
                    "--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4"):
            self.assertIn(json.dumps(arg), source)
            self.assertIn(json.dumps(arg), launcher)


@unittest.skipUnless(Path("/proc").is_dir(), "Linux process ancestry is required")
class ProcessOwnership(unittest.TestCase):
    def test_detached_orphans_are_found_and_stopped(self):
        self.assertTrue(processes.subreaper())
        # The shell exits at once; its detached child is reparented to this process.
        out = subprocess.run(["sh", "-c", "setsid sleep 300 > /dev/null 2>&1 & echo $!"], capture_output=True,
                             text=True, check=True)
        orphan = int(out.stdout.strip())
        deadline = time.monotonic() + 5
        while orphan not in processes.descendants() and time.monotonic() < deadline:
            time.sleep(0.05)
        self.assertIn(orphan, processes.descendants())
        self.assertEqual(processes.stop(grace=2), {})
        self.assertNotIn(orphan, processes.descendants())

    def test_timeout_stops_the_process_group(self):
        with tempfile.TemporaryDirectory() as tmp:
            record = dict(stages=[])
            with self.assertRaisesRegex(RuntimeError, "timed out"):
                profile_run.measure(Path(tmp), record, "slow", ["sh", "-c", "sleep 300 & sleep 300"], timeout=0.5)
            self.assertTrue(record["stages"][0]["timed_out"])
            self.assertEqual(processes.stop(grace=2), {})


def tagged_pdf(path, port, document, pages, link=None, direct=False):
    """A tagged unit PDF: one paragraph element per page, the last page a sentinel.

    Page ``n`` has marked content MCID 0 owned by a /P element with ID
    ``node1`` on the first page (as every renderer document numbers its nodes
    from the start); the first page has destination ``<first letter of
    document>0``; ``link`` adds a URI link on the first page with a /Link
    element and an object reference; ``direct`` adds marked content (MCID 1
    on the first page) owned by the Document element itself, as a contents
    document has.
    """
    objects = []

    def add(body):
        objects.append(body)
        return len(objects)
    catalog, tree, sroot, doc = add(None), add(None), add(None), add(None)
    kids, elems, nums, annots = [], [], [], []
    for n in range(pages):
        ops = f"/P <</MCID 0 >>BDC BT /F1 9 Tf (p{n}) Tj ET EMC"
        if direct and n == 0:
            ops += " /NonStruct <</MCID 1 >>BDC BT /F1 9 Tf (d) Tj ET EMC"
        content = add(f"<< /Length {len(ops)} >>\nstream\n{ops}\nendstream")
        page = add(None)
        elem = add(None)
        extra = ' /ID (node1)' if n == 0 else ''
        objects[elem - 1] = f"<< /Type /StructElem /S /P /P {doc} 0 R /Pg {page} 0 R /K 0{extra} >>"
        elems.append(elem)
        annot = ""
        if link and n == 0:
            a = add(f"<< /Type /Annot /Subtype /Link /Rect [0 0 9 9] /StructParent {pages} "
                    f"/A << /S /URI /URI ({link}) >> >>")
            le = add(f"<< /Type /StructElem /S /Link /P {doc} 0 R /K [<< /Type /OBJR /Obj {a} 0 R /Pg {page} 0 R >>] >>")
            elems.append(le)
            annots.append((pages, le))
            annot = f" /Annots [{a} 0 R]"
        objects[page - 1] = (f"<< /Type /Page /Parent {tree} 0 R /MediaBox [0 0 100 100] /Resources << >> "
                             f"/Contents {content} 0 R /StructParents {n}{annot} >>")
        kids.append(page)
        nums.append((n, f"[{elem} 0 R{f' {doc} 0 R' if direct and n == 0 else ''}]"))
    nums += [(k, f"{e} 0 R") for k, e in annots]
    parent = add(f"<< /Nums [{' '.join(f'{k} {v}' for k, v in nums)}] >>")
    ids = add(f"<< /Names [(node1) {elems[0]} 0 R] >>")
    extra = f" 1] /Pg {kids[0]} 0 R" if direct else "]"
    objects[doc - 1] = (f"<< /Type /StructElem /S /Document /P {sroot} 0 R "
                        f"/K [{' '.join(f'{e} 0 R' for e in elems)}{extra} >>")
    objects[sroot - 1] = (f"<< /Type /StructTreeRoot /K {doc} 0 R /ParentTree {parent} 0 R "
                          f"/ParentTreeNextKey {len(nums)} /IDTree {ids} 0 R >>")
    dests = add("<< " + " ".join(f"/{assemble.encode(f'http://localhost:{port}/vivliostyle/{document}#{document[0]}{n}')} "
                                 f"[{kids[n]} 0 R /XYZ 0 100 0]" for n in range(1)) + " >>")
    objects[catalog - 1] = (f"<< /Type /Catalog /Pages {tree} 0 R /Dests {dests} 0 R /Lang (en) "
                            f"/MarkInfo << /Marked true >> /StructTreeRoot {sroot} 0 R >>")
    objects[tree - 1] = f"<< /Type /Pages /Kids [{' '.join(f'{k} 0 R' for k in kids)}] /Count {pages} >>"
    out, offsets = bytearray(b"%PDF-1.7\n"), []
    for i, body in enumerate(objects, 1):
        offsets.append(len(out))
        out += f"{i} 0 obj\n{body}\nendobj\n".encode()
    start = len(out)
    out += f"xref\n0 {len(objects) + 1}\n0000000000 65535 f \n".encode()
    out += "".join(f"{o:010d} 00000 n \n" for o in offsets).encode()
    out += f"trailer\n<< /Size {len(objects) + 1} /Root {catalog} 0 R >>\nstartxref\n{start}\n%%EOF\n".encode()
    path.write_bytes(bytes(out))


@unittest.skipUnless(shutil.which("qpdf"), "qpdf is required")
class Tagging(unittest.TestCase):
    def test_structure_survives_assembly(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            # Unit a keeps 2 of 3 pages (its sentinel is dropped); unit b keeps all 2.
            tagged_pdf(tmp / "a.pdf", 2, "a.html", 3, link="http://localhost:2/vivliostyle/b.html#b0", direct=True)
            tagged_pdf(tmp / "b.pdf", 3, "b.html", 2)
            units = [dict(pdf=tmp / "a.pdf", document="a.html", pages=2),
                     dict(pdf=tmp / "b.pdf", document="b.html", pages=2)]
            self.assertTrue(tagging.check(tmp / "a.pdf")["passed"])
            report = assemble.assemble(units, tmp / "out.pdf", "http://localhost:9/vivliostyle/book.html", tmp)
            self.assertTrue(report["tagged"])
            self.assertFalse(report["structure_removed"])
            # The sentinel page's paragraph is removed with its marked content.
            self.assertEqual(report["structure"]["removed_elements"], 1)
            self.assertEqual(report["structure"]["dropped_marked_content"], 1)
            result = tagging.check(tmp / "out.pdf")
            self.assertTrue(result["passed"], result)
            self.assertEqual(result["roles"], {"/Document": 1, "/P": 4, "/Link": 1, "/NonStruct": 1})
            self.assertEqual(result["marked_content"], 5)
            self.assertEqual(report["structure"]["elements"], 6)  # Without the new Document.
            graph = assemble.Graph(tmp / "out.pdf")
            keys = [graph.get(ref)["/StructParents"] for ref in graph.pages]
            self.assertEqual(len(set(keys)), 4)
            tree = graph.get(graph.root["/StructTreeRoot"])
            ids = graph.get(graph.get(tree["/IDTree"])["/Names"])
            self.assertEqual(ids[0::2], ["u:u0-node1", "u:u1-node1"])

    def test_folio_sheet_artifacts(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            tagged_pdf(tmp / "sheet.pdf", 2, "s.html", 3)
            self.assertEqual(tagging.artifacts(tmp / "sheet.pdf", tmp / "art.pdf", tmp), 3)
            data = subprocess.check_output(["qpdf", "--qdf", "--object-streams=disable", str(tmp / "art.pdf"), "-"])
            self.assertIn(b"/Artifact BMC", data)
            self.assertNotIn(b"/MCID", data)
            self.assertNotIn(b"/StructTreeRoot", data)
            subprocess.run(["qpdf", "--check", str(tmp / "art.pdf")], check=True, stdout=subprocess.DEVNULL)
            self.assertEqual(tagging.compare(dict(roles={"/H1": 1}), dict(roles={"/H1": 2}))["role_differences"],
                             {"/H1": [1, 2]})

    def test_mixed_tagging_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            tagged_pdf(tmp / "a.pdf", 2, "a.html", 2)
            small_pdf(tmp / "b.pdf", 2, {"": 0}, {})
            units = [dict(pdf=tmp / "a.pdf", document="a.html", pages=2),
                     dict(pdf=tmp / "b.pdf", document="b.html", pages=2)]
            with self.assertRaisesRegex(ValueError, "some units are tagged"):
                assemble.assemble(units, tmp / "out.pdf", "http://localhost:9/vivliostyle/book.html", tmp)

    def test_untagged_check(self):
        with tempfile.TemporaryDirectory() as tmp:
            small_pdf(Path(tmp) / "a.pdf", 1, {}, {})
            result = tagging.check(Path(tmp) / "a.pdf")
            self.assertFalse(result["passed"])
            self.assertFalse(result["tagged"])


class CrossReferences(unittest.TestCase):
    def test_design(self):
        text = xrefs.manuscript(manuscript(500, 48), 48, 4)
        self.assertEqual(xrefs.shape(48, 4), (7, 8))
        self.assertEqual(text.count("[[calib-"), 48)
        self.assertEqual(text.count('href="#unit-8"></a></span></div>'), 2)
        # The probes close chapter 7, before the next chapter's anchor.
        self.assertLess(text.index("tbk-digit-probe"), text.index("[#unit-8]"))
        self.assertGreater(text.index("tbk-digit-probe"), text.index("[#unit-7]"))
        self.assertIn("[.pageref]#<<calib-9,calibration 9>>#", text)
        with self.assertRaises(ValueError):
            xrefs.shape(8, 4)
        self.assertIn("target-counter(attr(href url), page)", xrefs.CSS)
        self.assertNotIn("target-counter", unitplan.literal_css(xrefs.CSS))
        self.assertEqual(xrefs.digit_widths({"a": 99, "b": 98, "c": 7}, {"a": 101, "b": 99, "c": 10}), ["a", "c"])

    def test_edits_move_anchors_and_add_pages(self):
        text = xrefs.manuscript(manuscript(500, 48), 48, 4)
        moved = edits.manuscript(text, "xref-move", 48)
        for c in (23, 24):
            self.assertEqual(moved.count(f"[[calib-{c}]]"), 1)
            self.assertLess(moved.index(f"Station {c:02}-0000 "), moved.index(f"[[calib-{c}]]Calibration checked."))
        grown = edits.manuscript(text, "digits", 48)
        self.assertEqual(grown.count("[.station]") - text.count("[.station]"), edits.DIGITS_PAGES)
        self.assertLess(grown.index("Station 01-D0 "), grown.index("[#unit-2]"))

    def test_printing_links_only(self):
        html = ('<div id="toc"><ul><li><a href="#u1">U1</a></li></ul></div>'
                '<a class="tbk-unit-target" href="#x"></a><span class="pageref"><a href="b.html#u2">next</a></span>'
                '<a href="#_footnotedef_1">1</a><a class="tbk-index-page" href="b.html#ix"></a>')
        text, shown = unitplan.number_printed(html, {"u1": 3, "u2": 9, "ix": 11, "x": 1, "_footnotedef_1": 5})
        self.assertEqual(shown, {"u1": 3, "u2": 9, "ix": 11})
        self.assertIn('<a class="tbk-unit-target" href="#x">', text)
        self.assertIn('<span class="pageref"><a href="b.html#u2">next<span class="tbk-ref-after"> (p. '
                      '<span class="tbk-ref-page">9</span>)</span></a></span>', text)
        self.assertIn('<a href="#_footnotedef_1">', text)
        probe, _ = unitplan.number_printed(html, unitplan.Placeholder())
        self.assertEqual(probe.count('data-tbk-page="8888"') + probe.count(">8888<"), 3)
        self.assertEqual(unitplan.page_users({"a": '<div id="toc">', "b": '<span class="pageref">', "c": "x",
                                              "d": 'class="tbk-index-page"'}), [0, 1, 3])
        with self.assertRaisesRegex(ValueError, "overlay"):
            unitplan.consumers({"a": '<div id="toc">', "b": '<span class="pageref">', "c": "x"})


class Reconciliation(unittest.TestCase):
    NAMES = ["front", "body", "index"]

    def run_with(self, lengths, bound=4):
        """Each round's results come from ``lengths``; the unit's own state is its length."""
        known = {0: dict(length=2, anchors={}), 1: dict(length=4, anchors={})}
        rounds = iter(lengths)

        def render_all(batch):
            front, body = next(rounds)
            return [dict(length=front, anchors={}, status="rendered"), dict(length=body, anchors={}, status="reused"),
                    dict(length=1, anchors={}, status="rendered")]
        return unitplan.reconcile([0, 1, 2], known, render_all, bound, self.NAMES)

    def test_converges(self):
        results, iterations = self.run_with([(2, 6), (2, 6)])
        self.assertEqual(len(iterations), 2)
        self.assertEqual(iterations[0]["changed"], ["body"])
        self.assertEqual(iterations[1]["changed"], [])
        self.assertEqual(iterations[0]["rendered"], ["front", "index"])

    def test_bound_and_cycle_refuse(self):
        with self.assertRaisesRegex(unitplan.Unconverged, "did not converge in 1"):
            self.run_with([(2, 6)], bound=1)
        # Lengths 4 -> 6 -> 4 -> 6: the state repeats, which is a cycle.
        with self.assertRaisesRegex(unitplan.Unconverged, "cycle"):
            self.run_with([(2, 6), (2, 4), (2, 6), (2, 4)], bound=10)
