import contextlib
import io
import json
import os
from pathlib import Path
import re
import stat
import sys
import tempfile
import unittest
import unittest.mock

import corpus
import parser_profile
import probe
import summary

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


class Fixtures(unittest.TestCase):
    def test_variants_flatten_to_the_pagination_manuscript(self):
        for scale in corpus.scales():
            text = corpus.manuscript(scale)
            for variant in corpus.VARIANTS:
                files = corpus.sources(scale, variant)
                self.assertEqual(corpus.without_definitions(corpus.flatten(files)), text, (scale, variant))

    def test_split_moves_every_chapter_into_its_own_include(self):
        files = corpus.sources(16, "split")
        self.assertEqual(sorted(files), [corpus.ENTRY] + [f"chapters/unit-{i}.adoc" for i in range(8)])
        master = corpus.logical_lines(files[corpus.ENTRY])
        self.assertEqual([l for l in master if l.startswith("include::")],
                         [f"include::chapters/unit-{i}.adoc[]" for i in range(8)])
        self.assertEqual([l for l in master if l.startswith("= Sector")], [f"= Sector {i}" for i in range(1, 5)])
        for name, text in files.items():
            if name != corpus.ENTRY:
                self.assertTrue(text.startswith("[#" + Path(name).stem + "]\n"))

    def test_tagged_includes_every_listing_body_by_tag(self):
        for scale in (16, 100):
            text = corpus.manuscript(scale)
            files = corpus.sources(scale, "tagged")
            listings = text.count("[source]\n----\n")
            includes = [l for t in files.values() for l in corpus.logical_lines(t)
                        if l.startswith("include::{codedir}/")]
            self.assertEqual(len(includes), listings)
            self.assertEqual(sum(t.count("# tag::") for t in files.values()), listings)
            self.assertNotIn("\nStation ", "".join(files.values()))
            header = corpus.logical_lines(files[corpus.ENTRY])
            self.assertIn(":codedir: code", header[:header.index("")])

    def test_counts_and_written_root(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / "fx"
            fx = corpus.write(root, 16, "tagged")
            text = corpus.manuscript(16)
            self.assertEqual(fx["effective"]["bytes"], len(text.encode()))
            self.assertEqual(fx["effective"]["words"], len(text.split()))
            self.assertEqual(fx["source"]["files"], 17)
            self.assertEqual(fx["source"]["include_directives"],
                             8 + text.count("[source]\n----\n"))
            on_disk = sorted(str(p.relative_to(root)) for p in root.rglob("*") if p.is_file())
            self.assertEqual(on_disk, sorted([*fx["file_sha256"], "pulse.svg", "bookcheck.json"]))
            self.assertEqual(json.loads((root / "bookcheck.json").read_text())["entries"], [corpus.ENTRY])
            with self.assertRaises(FileExistsError):
                corpus.write(root, 16, "tagged")

    def test_unknown_variant_and_include_forms_are_rejected(self):
        with self.assertRaises(ValueError):
            corpus.sources(16, "other")
        with self.assertRaises(ValueError):
            corpus.flatten({corpus.ENTRY: "include::x.adoc[lines=1]\n", "x.adoc": "a\n"})


class Parsers(unittest.TestCase):
    # Exact Asciidoctor 2.0.23 Timings#print_report format ('%05.5f').
    REPORT = ("Input file: book.adoc\n  Time to read and parse source: 0.04512\n"
              "  Time to convert document: 0.10230\n  Total time (read, parse and convert): 0.14742\n")

    def test_timings(self):
        self.assertEqual(probe.parse_timings("asciidoctor: WARNING: x\n" + self.REPORT),
                         {"read_parse": 0.04512, "convert": 0.1023, "total": 0.14742})
        self.assertIsNone(probe.parse_timings("no report"))
        self.assertIsNone(probe.parse_timings(self.REPORT + self.REPORT))

    def test_profile_and_phases(self):
        marks = {"hook": 0.0, "loaded": 0.2, "load_file_start": 0.25, "load_file_end": 1.25,
                 "find_by_start": 1.3, "find_by_end": 1.4, "convert_start": 1.5, "convert_end": 2.5,
                 "generate_start": 2.6, "generate_end": 2.9, "exit": 3.0}
        text = "noise\n" + probe.PROFILE_MARKER + json.dumps({"marks": marks}) + "\n"
        p = probe.phases(probe.parse_profile(text))
        expected = {"library": 0.2, "setup": 0.05, "load": 1.0, "walk": 0.25, "convert": 1.0,
                    "resolve": 0.1, "serialize": 0.3, "write": 0.1, "find_by": 0.1, "window": 3.0}
        for key, value in expected.items():
            self.assertAlmostEqual(p[key], value, msg=key)
        self.assertIsNone(probe.parse_profile("nothing"))
        partial = probe.phases({"marks": {"hook": 0.0, "load_file_start": 0.5}})
        self.assertAlmostEqual(partial["setup"], 0.5)
        self.assertIsNone(partial["load"])

    def test_container_flags_match_the_production_parser(self):
        source = (ROOT / "internal/asciidoc/audit.go").read_text()
        line = next(l for l in source.splitlines() if 'args := []string{"docker", "run", "--rm"' in l)
        flags = re.findall(r'"([^"]*)"', line.split('"--user"')[0])[3:]
        self.assertEqual(tuple(flags), probe.CONTAINER_FLAGS)
        argv = probe.container_run("docker", "img", 1, 2, mounts=[("/a", "/book", True)], args=["-e", ""])
        self.assertEqual(argv[:3], ["docker", "run", "--rm"])
        self.assertIn("type=bind,source=/a,target=/book,readonly", argv)
        self.assertEqual(argv[-5:], ["--entrypoint", "ruby", "img", "-e", ""])
        with self.assertRaises(ValueError):
            probe.container_run("docker", "img", 1, 2, mounts=[("/a,b", "/book", True)])

    def test_run_accounts_a_child(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "out"
            r = probe.run([sys.executable, "-c", "print('x'); raise SystemExit(3)"], stdout=out)
            self.assertEqual(r["returncode"], 3)
            self.assertFalse(r["timed_out"])
            self.assertGreater(r["max_rss_kib"], 0)
            self.assertEqual(out.read_text(), "x\n")
            r = probe.run([sys.executable, "-c", "import time; time.sleep(30)"], timeout=0.5)
            self.assertTrue(r["timed_out"])
            self.assertLess(r["seconds"], 20)

    def test_snapshot_normalization_keeps_content(self):
        a = {"nodes": [{"kind": "paragraph", "path": "book.adoc", "line": 3,
                        "attributes": {"prose_source": "Station 1"}}],
             "inline": [{"kind": "xref", "source_path": "book.adoc", "source_line": 3}],
             "includes": [], "include_events": [], "anchors": ["x"]}
        b = {"nodes": [{"kind": "paragraph", "path": "chapters/u.adoc", "line": 1,
                        "attributes": {"prose_source": "{station-label} 1"}}],
             "inline": [{"kind": "xref", "source_path": "chapters/u.adoc", "source_line": 1}],
             "includes": ["chapters/u.adoc"], "include_events": [{"path": "chapters/u.adoc"}], "anchors": ["x"]}
        self.assertEqual(summary.normalize_snapshot(a), summary.normalize_snapshot(b))
        b["anchors"] = ["y"]
        self.assertEqual(summary._first_difference(summary.normalize_snapshot(a), summary.normalize_snapshot(b)),
                         "$.anchors[0]")


class Orchestration(unittest.TestCase):
    """Drive the whole harness against offline fakes; no real tool runs."""

    def profile(self, tmp, fail=""):
        bins = tmp / "bin"
        bins.mkdir()
        paths = {}
        for name in ("ruby", "asciidoctor", "docker", "tool"):
            path = bins / name
            path.write_text(f'#!/bin/sh\nexec "{sys.executable}" "{HERE / "fake_tools.py"}" {name} "$@"\n')
            path.chmod(path.stat().st_mode | stat.S_IXUSR)
            paths[name] = str(path)
        out = tmp / "out"
        with unittest.mock.patch.dict(os.environ, NP0_FAKE_STATE=str(tmp), NP0_FAKE_FAIL=fail), \
                contextlib.redirect_stdout(io.StringIO()):
            code = parser_profile.main(["--tool", paths["tool"], "--image", "img", "--out", str(out),
                                        "--scales", "16", "--repetitions", "2", "--reuse-iterations", "2",
                                        "--ruby", paths["ruby"], "--asciidoctor", paths["asciidoctor"],
                                        "--docker", paths["docker"]])
        return code, out

    def test_failures_are_reported_not_timed(self):
        with tempfile.TemporaryDirectory() as tmp:
            code, out = self.profile(Path(tmp), fail="plain,check")
            self.assertEqual(code, 1)
            report = json.loads((out / "report.json").read_text())
            self.assertFalse(report["passed"])
            failed = {s["stage"] for s in report["stages"] if not s["ok"]}
            self.assertEqual(failed, {"extract-host-plain", "check", "check-fill", "check-reuse"})
            self.assertTrue(all(s.get("manuscript_unavailable") for s in report["stages"] if s["stage"] == "check"))
            self.assertFalse(report["checks"]["hook_transparency"]["passed"])
            self.assertEqual(report["summary"]["stages"]["split-16"]["check"]["failed"], 2)
            self.assertIsNone(report["summary"]["stages"]["split-16"]["check"]["first_seconds"])
            self.assertIn("Failed stages:", (out / "summary.md").read_text())

    def test_snapshot_reuse_check_requires_actual_reuse(self):
        with tempfile.TemporaryDirectory() as tmp:
            code, out = self.profile(Path(tmp), fail="noreuse")
            self.assertEqual(code, 1)
            report = json.loads((out / "report.json").read_text())
            self.assertEqual(report["failed_stages"], [])
            self.assertFalse(report["checks"]["snapshot_reuse"]["passed"])

    def test_end_to_end_with_fakes(self):
        with tempfile.TemporaryDirectory() as tmp:
            code, out = self.profile(Path(tmp))
            report = json.loads((out / "report.json").read_text())
            self.assertEqual(report["failed_stages"], [])
            self.assertEqual({k: v["passed"] for k, v in report["checks"].items() if not v["passed"]}, {})
            self.assertEqual(code, 0)
            names = {s["stage"] for s in report["stages"]}
            self.assertTrue(set(parser_profile.STAGES) | set(parser_profile.FLOORS) <= names)
            stats = report["summary"]["stages"]["tagged-16"]
            self.assertAlmostEqual(stats["extract-container"]["phases"]["load"]["median"], 0.09)
            self.assertIn("read_parse", stats["convert-html"]["timings"])
            self.assertEqual(report["summary"]["reuse"]["split-16"]["reuse-fork-container"]["later_seconds"]["n"], 1)
            self.assertTrue(report["checks"]["variant_equivalence"]["fixtures"]["tagged-16"]["snapshot"])
            self.assertEqual(set(report["checks"]["snapshot_reuse"]["runs"]),
                             {f"{v}-16/run{o}" for v in corpus.VARIANTS for o in (0, 1)})
            self.assertNotIn(str(out.resolve()), json.dumps([s["argv"] for s in report["stages"]]))
            md = (out / "summary.md").read_text()
            self.assertIn("| tagged-16 | parse |", md)
            self.assertRegex(md, r"\| tagged-16 \| parse \|[^\n]*\| client only \| client only \|")
            self.assertIsNotNone(stats["extract-container"]["in_process_cpu_seconds"])
            self.assertNotIn(chr(0x2014), md)


if __name__ == "__main__":
    unittest.main()
