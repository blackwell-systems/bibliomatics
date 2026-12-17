import json
import shutil
import tempfile
import unittest
from pathlib import Path

import benchmark
import designs
from fixture import generate
import partition
import unitplan

# Converter-shaped book: front matter, two parts, a footnote in each part and
# the print index inside the endnote container, as Asciidoctor and the
# print-index extension write them.
BOOK = """<!DOCTYPE html>
<html lang="en">
<head><title>T</title><link rel="stylesheet" href="layout.css"></head>
<body class="book">
<div id="header"><h1>T</h1><div id="toc"><a href="#_sector_1">S1</a> <a href="#unit-0">U0</a></div></div>
<div id="content">
<h1 id="_sector_1" class="sect0">Sector 1</h1>
<div class="sect1"><h2 id="unit-0">U0</h2><div class="paragraph"><p>See <a href="#unit-1">next</a>.
Check the origin.<sup class="footnote">[<a id="_footnoteref_1" class="footnote" href="#_footnotedef_1" title="View footnote.">1</a>]</sup></p>
</div></div>
<h1 id="_sector_2" class="sect0">Sector 2</h1>
<div class="sect1"><h2 id="unit-1">U1</h2><div class="paragraph"><p><span id="tbk-index-occurrence-1"></span>See <a href="#unit-0">previous</a>.
Check the origin.<sup class="footnote">[<a id="_footnoteref_2" class="footnote" href="#_footnotedef_2" title="View footnote.">2</a>]</sup></p>
</div></div>
</div>
<div id="footnotes">
<hr>
<div class="footnote" id="_footnotedef_1">
<a href="#_footnoteref_1">1</a>. Measure the first pulse &amp; twice.
</div>
<div class="footnote" id="_footnotedef_2">
<a href="#_footnoteref_2">2</a>. Measure the first pulse twice.
</div>
<div class="sect1 tbk-print-index"><h2 id="tbk-print-index">Index</h2><a class="tbk-index-page" href="#tbk-index-occurrence-1"></a></div>
</div>
<div id="footer"></div>
</body>
</html>
"""


class Labels(unittest.TestCase):
    def test_roman(self):
        self.assertEqual([designs.roman(n) for n in (1, 2, 4, 9, 14, 40, 90, 400, 1994, 3999)],
                         ["i", "ii", "iv", "ix", "xiv", "xl", "xc", "cd", "mcmxciv", "mmmcmxcix"])
        for bad in (0, 4000):
            with self.assertRaises(ValueError):
                designs.roman(bad)

    def test_labels(self):
        plain = designs.Labels()
        self.assertEqual((plain.label(7), plain.number(7), plain.numbered(2)), ("7", 7, True))
        front = designs.Labels(3)
        self.assertEqual([front.label(p) for p in (1, 2, 3, 4, 12)], ["i", "ii", "1", "2", "10"])
        self.assertEqual([front.number(p) for p in (1, 3, 12)], [1, 1, 10])
        self.assertEqual([front.numbered(p) for p in (2, 3, 4)], [False, False, True])
        with self.assertRaises(ValueError):
            designs.Labels(4)

    def test_folio_check(self):
        front = designs.Labels(3)
        designs.check_folios(["Title\n\n   i", "", "Sector 1\n   1", "head\nbody\n  2"], front)
        with self.assertRaises(ValueError):
            designs.check_folios(["Title\n   i", "", "Sector 1\n   3"], front)
        with self.assertRaises(ValueError):
            designs.check_folios(["Title\n   1"], front)

    def test_css_is_opt_in(self):
        self.assertEqual(designs.css(), "")
        both = designs.css("front-roman", "paged")
        self.assertIn("counter(page, lower-roman)", both)
        self.assertIn("@page front:blank { @bottom-center { content: none; } }", both)
        self.assertIn("#_sector_1 { page: body-start; }", both)
        self.assertIn("@page body-start { counter-reset: page 0; }", both)
        self.assertIn("@page body-start:blank { @bottom-center { content: none; } }", both)
        self.assertIn("float: footnote", both)
        self.assertIn("::footnote-call { content: none; }", both)
        with self.assertRaises(ValueError):
            designs.css("upper-roman")

    def test_no_element_page_reset(self):
        # Run 50070104613: an element reset on the content wrapper opened a nested
        # scope of the page counter, and every body page printed 1.
        failed = "#_sector_1, #content:has(> #_sector_1:first-child) { counter-reset: page 1; }"
        self.assertEqual(designs.element_page_resets(failed), ["#_sector_1, #content:has(> #_sector_1:first-child)"])
        self.assertEqual(designs.element_page_resets(designs.css("front-roman", "paged")), [])
        self.assertEqual(designs.element_page_resets(
            "/* .x { counter-reset: page 1 } */ .sect1 { counter-reset: station; }\n"
            "@page :first { counter-reset: page 4; @top-center { content: none; } }"), [])
        self.assertEqual(designs.element_page_resets(".a { counter-increment: page 2; }"), [".a"])
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "print_index.css").write_text("/* control */")
            generate(path, path, 16, "light", 8, "numbered", "front-roman", "paged")
            self.assertEqual(designs.element_page_resets((path / "layout.css").read_text()), [])

    def test_front_unit_sentinel(self):
        items, _, _ = partition.split(BOOK, "part", index=True)
        units = unitplan.prepare(items, unitplan.incoming(items), 1)
        self.assertTrue(units["part0.html"].endswith(unitplan.FRONT_SENTINEL + unitplan.CLOSE))
        self.assertTrue(units["part1.html"].endswith(unitplan.SENTINEL + unitplan.CLOSE))
        self.assertEqual(unitplan.prepare(items, unitplan.incoming(items)),
                         {**units, "part0.html": units["part0.html"].replace(unitplan.FRONT_SENTINEL, unitplan.SENTINEL)})

    def test_generated_sources(self):
        from fixture import ACCEPTANCE, HERE, manuscript
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "print_index.css").write_text("/* control */")
            generate(path, path, 16, "light")
            default = (path / "layout.css").read_text()
            # Independently: the default stylesheet is exactly the concatenated sources.
            files = [ACCEPTANCE / "layout.css", path / "print_index.css", ACCEPTANCE / "index-layout.css",
                     ACCEPTANCE / "light.css", HERE / "pagination.css"]
            self.assertEqual(default, "\n".join(f.read_text() for f in files))
            self.assertEqual((path / "book.adoc").read_text(), manuscript(16))
            generate(path, path, 16, "light", 8, "numbered", "front-roman")
            self.assertEqual((path / "layout.css").read_text(), default + designs.LABEL_CSS)
            self.assertEqual((path / "book.adoc").read_text(), manuscript(16))
            generate(path, path, 16, "light", 8, "none", "front-roman", "paged")
            self.assertTrue((path / "layout.css").read_text().endswith(designs.LABEL_CSS + designs.FOOTNOTE_CSS))
            noted = (path / "book.adoc").read_text()
            self.assertEqual(noted, manuscript(16, 8, True))
            # One note on each chapter's last station, the default otherwise unchanged.
            self.assertEqual(noted.count("footnote:[Close the log of channel"), 8)
            for chapter in range(8):
                noted = noted.replace(f"footnote:[Close the log of channel {chapter}.]", "")
            self.assertEqual(noted, manuscript(16))
        text = manuscript(500, 8, True)
        self.assertIn("Station 00-0060 records voltage samples in order.footnote:[Close the log of channel 0.]", text)
        self.assertNotIn("Station 00-0059 records voltage samples in order.footnote", text)

    def test_numbered_blanks(self):
        anchors = {"_sector_1": 3, "unit-0": 5}
        self.assertEqual(benchmark.numbered_blanks([2, 4, 8], anchors), [2, 4, 8])
        self.assertEqual(benchmark.numbered_blanks([2, 4, 8], anchors, "front-roman"), [4, 8])
        with self.assertRaises(ValueError):
            benchmark.numbered_blanks([2], {"unit-0": 5}, "front-roman")

    def test_standin_prints_labels(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "part0.html").write_text(BOOK)
            benchmark.standin(path, ["part0.html"], [8, 14], designs.Labels(3))
            text = (path / "standin.html").read_text()
            self.assertIn('style="counter-reset: page 6"', text)
            self.assertIn('style="counter-reset: page 12"', text)
            benchmark.standin(path, ["part0.html"], [8])
            self.assertIn('style="counter-reset: page 8"', (path / "standin.html").read_text())
            self.assertEqual(json.loads((path / "standin.config.json").read_text())["entry"], ["standin.html"])

    def test_index_offset(self):
        targets = {"entries": [{"term": f"{x} {i}", "destinations": [f"o{x}{i}"]}
                               for x in ["Channel", "Sensor"] for i in range(8)]}
        listing = "Index\n" + "\n".join(f"{x} {i}   3" for x in ["Channel", "Sensor"] for i in range(8))
        made = benchmark.expectations(["a", "", "b", listing], targets, 14571, None, 8, 3)
        self.assertEqual((made["print_index"]["first_numbered_page"], made["print_index"]["first_label"]), (3, 1))
        self.assertEqual(benchmark.expectations(["a", listing], targets, 14571)["print_index"]["first_numbered_page"], 1)

    def test_units_follow_labels(self):
        items, _, _ = partition.split(BOOK, "part", index=True)
        self.assertEqual(unitplan.body_unit(items, "decimal"), None)
        self.assertEqual(unitplan.body_unit(items, "front-roman"), 1)
        shifted = {"extra.html": items["part1.html"].replace('id="_sector_1"', 'id="_sector_0"'), **items}
        with self.assertRaises(ValueError):
            unitplan.body_unit(shifted, "front-roman")
        labels = unitplan.labels_for([2], 1)
        self.assertEqual((labels.body, labels.label(1), labels.label(9)), (3, "i", "7"))
        self.assertEqual(unitplan.labels_for([2, 6], None).body, None)
        # Starts: front at 1 (no reset), body unit at label 1 (its own reset), then label 7.
        self.assertIs(unitplan.start(items["part2.html"], labels.number(3)), items["part2.html"])
        self.assertIn("counter-reset: page 6;", unitplan.start(items["part2.html"], labels.number(9)))
        self.assertEqual(unitplan.printed({"unit-0": 5, "header": 1}, labels), {"unit-0": 3})
        self.assertEqual(unitplan.printed({"unit-0": 5}, designs.Labels()), {"unit-0": 5})


    def test_reset_never_ends_a_spine_item(self):
        parts, _, _ = partition.split(BOOK, "part")
        kept, _, _ = partition.split(BOOK, "part", keep="_sector_1")
        self.assertEqual(kept, parts)  # The next cut is a part: unchanged.
        chapters, _, _ = partition.split(BOOK, "chapter")
        joined, owner, _ = partition.split(BOOK, "chapter", keep="_sector_1")
        self.assertEqual(len(joined), len(chapters) - 1)
        self.assertEqual((owner["_sector_1"], owner["unit-0"]), ("part1.html", "part1.html"))
        self.assertEqual(owner["_sector_2"], "part2.html")
        with self.assertRaises(ValueError):
            partition.split(BOOK, "chapter", keep="_sector_9")

    def test_contents_labels(self):
        entries = designs.contents(BOOK)
        self.assertEqual(entries, [("S1", "_sector_1"), ("U0", "unit-0")])
        anchors = {"_sector_1": 3, "unit-0": 5}
        front = ["T\nTable of Contents\n   S1 1\n      U0 3\n\n   i", ""]
        self.assertEqual(designs.check_contents(front, entries, anchors, designs.Labels(3)),
                         {"_sector_1": "1", "unit-0": "3"})
        with self.assertRaisesRegex(ValueError, "prints"):
            designs.check_contents(front, entries, anchors, designs.Labels())
        with self.assertRaisesRegex(ValueError, "prints"):
            designs.check_contents([front[0] + "\n   S1 1", ""], entries, anchors, designs.Labels(3))
        with self.assertRaises(ValueError):
            designs.contents("<p>no contents</p>")

    @unittest.skipUnless(shutil.which("qpdf"), "qpdf is required")
    def test_catalog_keys(self):
        from test_assembly import pdf
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "a.pdf"
            pdf(path, 1, {"": 0}, {})
            keys = designs.catalog_keys(path)
            self.assertIn("/Dests", keys)
            self.assertNotIn("/PageLabels", keys)


class Footnotes(unittest.TestCase):
    def test_paged_transform(self):
        html, texts = designs.paged_footnotes(BOOK)
        self.assertEqual(texts, {1: "1. Measure the first pulse & twice.", 2: "2. Measure the first pulse twice."})
        self.assertIn('title="View footnote.">1</a>]</sup><span class="tbk-paged-footnote" id="_footnotedef_1">'
                      '<a href="#_footnoteref_1">1</a>. Measure the first pulse &amp; twice.</span></p>', html)
        self.assertNotIn('<div class="footnote"', html)
        self.assertIn('<div id="footnotes">\n<div class="sect1 tbk-print-index">', html)
        # Each note now lives in its reference's part, so the index stays isolated.
        items, owner, crossing = partition.split(html, "part", index=True)
        self.assertEqual((owner["_footnotedef_1"], owner["_footnotedef_2"]), ("part1.html", "part2.html"))
        self.assertTrue(items["part3.html"].split('<div id="content">\n', 1)[1].startswith('<div class="sect1 tbk-print-index">'))
        _, _, before = partition.split(BOOK, "part", index=True)
        self.assertLess(crossing, before)

    def test_transform_rejections(self):
        with self.assertRaises(ValueError):
            designs.paged_footnotes(BOOK.replace('<div class="footnote" id="_footnotedef_', '<div class="note" id="_n_'))
        with self.assertRaises(ValueError):
            designs.paged_footnotes(BOOK.replace('id="_footnoteref_2"', 'id="_footnoteref_9"'))
        with self.assertRaises(ValueError):
            designs.paged_footnotes(BOOK.replace("\n<a href=\"#_footnoteref_2\">2</a>", "<a href=\"#_footnoteref_2\">2</a>"))

    def test_placement(self):
        texts = {1: "1. Measure the first pulse twice."}
        pages = ["", "Sector\nCheck the origin.[1]\n\n1. Measure the first pulse twice.\n   2"]
        self.assertEqual(designs.footnote_placement({"_footnoteref_1": 2, "_footnotedef_1": 2}, pages, texts), {1: 2})
        with self.assertRaisesRegex(ValueError, "note on page 3"):
            designs.footnote_placement({"_footnoteref_1": 2, "_footnotedef_1": 3}, pages + [""], texts)
        with self.assertRaisesRegex(ValueError, "text is not on page"):
            designs.footnote_placement({"_footnoteref_1": 1, "_footnotedef_1": 1}, pages, texts)
        with self.assertRaises(ValueError):
            designs.footnote_placement({"_footnoteref_1": 2}, pages, texts)


if __name__ == "__main__":
    unittest.main()
