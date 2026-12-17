import hashlib
import json
import tempfile
import unittest
from pathlib import Path

from benchmark import expectations
from fixture import HERE, manuscript, generate, SCALES
import logical
import partition
from profile_run import rss, stat_fields

# Minimal shape of the converter's book output: header with contents, two
# parts, a footnote and an index that link across part boundaries.
HTML = """<!DOCTYPE html>
<html lang="en">
<head><title>T</title><link rel="stylesheet" href="layout.css"></head>
<body class="book toc2">
<div id="header"><h1>T</h1><div id="toc"><a href="#unit-0">U0</a> <a href="#unit-1">U1</a></div></div>
<div id="content">
<h1 id="_sector_1" class="sect0">Sector 1</h1>
<div class="sect1"><h2 id="unit-0">U0</h2><p>See <a href="#unit-1">next</a>.<a id="_footnoteref_1" href="#_footnotedef_1">1</a></p></div>
<h1 id="_sector_2" class="sect0">Sector 2</h1>
<div class="sect1"><h2 id="unit-1">U1</h2><p><span id="tbk-index-occurrence-1"></span>See <a href="#unit-0">previous</a>.</p></div>
<div class="sect1 tbk-print-index"><h2 id="tbk-print-index">Index</h2><a href="#tbk-index-occurrence-1"></a></div>
</div>
<div id="footnotes"><div class="footnote" id="_footnotedef_1"><a href="#_footnoteref_1">1</a>. Note.</div></div>
<div id="footer"></div>
</body>
</html>
"""


class Pagination(unittest.TestCase):
    def test_bounded_repeatable(self):
        for scale in SCALES:
            text = manuscript(scale)
            self.assertEqual(text, manuscript(scale))
            self.assertEqual(text.count("Station "), scale - 8)
            self.assertEqual(text.count("[#unit-"), 8)
            self.assertEqual(text.count("((Sensor "), 8)
            self.assertIn("record(samples[23])", text)
        with self.assertRaises(ValueError):
            manuscript(2001)

    def test_hosted_sources_unchanged(self):
        # The default fixture must stay byte-identical to the hosted baseline.
        for scale in (16, 100, 500, 1000, 2000):
            report = json.loads((HERE / f"results/hosted/{scale}-light.json").read_text())
            digest = hashlib.sha256(manuscript(scale).encode()).hexdigest()
            self.assertEqual(digest, report["runs"][0]["source_sha256"])

    def test_spine_split(self):
        items, owner, crossing = partition.split(HTML)
        self.assertEqual(list(items), ["part0.html", "part1.html", "part2.html"])
        self.assertIn('href="part1.html#unit-0"', items["part0.html"])
        self.assertIn('href="part2.html#unit-1"', items["part1.html"])
        self.assertIn('href="part2.html#_footnotedef_1"', items["part1.html"])
        self.assertIn('href="part1.html#_footnoteref_1"', items["part2.html"])
        self.assertIn('href="#tbk-index-occurrence-1"', items["part2.html"])
        self.assertEqual(owner["_footnotedef_1"], "part2.html")
        self.assertEqual(crossing, 6)
        for text in items.values():
            self.assertTrue(text.startswith("<!DOCTYPE html>"))
            self.assertEqual(text.count("<body"), 1)
            self.assertEqual(text.count('<div id="content">'), 1)
            self.assertTrue(text.rstrip().endswith("</html>"))
        with self.assertRaises(ValueError):
            partition.split(HTML.replace('class="sect0"', 'class="other"'))
        with self.assertRaises(ValueError):
            partition.split(HTML.replace('href="#unit-1">next', 'href="#missing">next'))
        with self.assertRaises(ValueError):
            partition.split(HTML.replace('id="unit-1"', 'id="unit-0"'))

    def test_carried_strings(self):
        items, _, _ = partition.split(HTML.replace(">U0</h2>", ">1. It&#8217;s <em>U0</em></h2>"))
        carried, incoming = partition.carry(items, "instrument", "h2")
        self.assertEqual(incoming, {"part2.html": "1. It\u2019s U0"})
        self.assertEqual(carried["part0.html"], items["part0.html"])
        self.assertEqual(carried["part1.html"], items["part1.html"])
        self.assertIn('class="sect0" style="string-set: instrument &#x27;1. It\u2019s U0&#x27;">',
                      carried["part2.html"])
        quoted, _ = partition.carry({"a": '<h1 id="x" class="sect0">A</h1><h2>O\'B</h2>',
                                     "b": '<h1 id="y" class="sect0">B</h1>'}, "instrument", "h2")
        self.assertIn("string-set: instrument &#x27;O\\&#x27;B&#x27;", quoted["b"])
        unchanged, none = partition.carry({"a": "<h2>A</h2>", "b": '<div class="sect1"><h2>B</h2></div>'},
                                          "instrument", "h2")
        self.assertEqual((unchanged["b"], none), ('<div class="sect1"><h2>B</h2></div>', {}))

    def test_chapter_granularity_and_padding(self):
        items, owner, _ = partition.split(HTML, "chapter")
        self.assertEqual(len(items), 6)  # front, part, chapter, part, chapter, index
        self.assertTrue(items["part2.html"].split('<div id="content">\n', 1)[1].startswith('<div class="sect1">'))
        self.assertEqual(owner["tbk-print-index"], "part5.html")
        carried, incoming = partition.carry(items, "instrument", "h2")
        self.assertEqual(incoming, {"part3.html": "U0"})
        padded = partition.pad(carried, {"part0.html"})
        self.assertIn(partition.BLANK + partition.CLOSE, padded["part0.html"])
        self.assertNotIn(partition.BLANK, padded["part1.html"])
        self.assertTrue(all(partition.BLANK_STYLE in t for t in padded.values()))
        with self.assertRaises(ValueError):
            partition.pad(carried, {"part5.html"})
        with self.assertRaises(ValueError):
            partition.split(HTML, "page")
        self.assertEqual(partition.first_anchor(items["part1.html"]), "_sector_1")

    def test_blank_owners(self):
        from benchmark import blank_owners
        items = ["p0", "p1", "p2", "p3"]
        owner = {"a": "p1", "b": "p2"}
        # Publication start on 1, blank 2, item 1 on 3, blank 6, item 2 on 7, blank 10, unanchored item 3.
        anchors = {logical.START: 1, "a": 3, "b": 7}
        self.assertEqual(blank_owners([2, 6, 10], anchors, owner, items), {"p0", "p1", "p2"})
        with self.assertRaises(ValueError):
            blank_owners([8], {logical.START: 1, "a": 3, "b": 9}, {"a": "p1", "b": "p3"}, items)
        with self.assertRaises(ValueError):
            blank_owners([12], anchors, {"a": "p1", "b": "p3"}, items)

    def test_profile_summary(self):
        import profile_summary
        frame = lambda name: {"functionName": name, "url": "", "lineNumber": 0, "columnNumber": 0}
        profile = {"nodes": [{"id": 1, "callFrame": frame("(root)"), "children": [2]},
                             {"id": 2, "callFrame": frame("layout"), "children": [3]},
                             {"id": 3, "callFrame": frame("measure"), "children": [4]},
                             {"id": 4, "callFrame": frame("layout"), "children": []}],
                   "samples": [3, 3, 2, 4], "timeDeltas": [1000, 1000, 2000, 1000],
                   "startTime": 0, "endTime": 5000}
        result = profile_summary.summarize(profile, {}, 10)
        self_ms = {r["function"]: r["ms"] for r in result["self"]}
        incl_ms = {r["function"]: r["ms"] for r in result["inclusive"]}
        self.assertEqual(self_ms, {"measure": 2.0, "layout": 3.0})
        # Recursion counts once per sample for inclusive time.
        self.assertEqual((incl_ms["layout"], incl_ms["measure"], incl_ms["(root)"]), (5.0, 3.0, 5.0))
        self.assertEqual(profile_summary.vlq("AAgBC"), [0, 0, 16, 1])

    def test_logical_destinations(self):
        text = ('Page  Destination                 Name\n'
                '     3 [ XYZ   56  785 null      ] "viv-id-http:003a:002fpart1:002ehtml:0023unit-0"\n'
                '     5 [ XYZ   56  785 null      ] "viv-id-http:003a:002fpart2:002ehtml:0023unit-1"\n')
        names = logical.parse(text)
        anchors, documents = logical.logical(names)
        self.assertEqual(anchors, {"unit-0": 3, "unit-1": 5})
        self.assertEqual(documents["unit-1"], "viv-id-http:003a:002fpart2:002ehtml")
        with self.assertRaises(ValueError):
            logical.parse("unexpected")
        with self.assertRaises(ValueError):
            logical.parse(text + text.splitlines()[1] + "\n")
        with self.assertRaises(ValueError):
            logical.logical({"a:0023x": 1, "b:0023x": 2})
        with self.assertRaises(ValueError):
            logical.logical({"no-fragment": 1})
        self.assertEqual(logical.logical({"": 1})[0], {logical.START: 1})

    def test_expectations_from_names(self):
        targets = {"entries": [{"term": f"{x} {i}", "destinations": [f"o{x}{i}"]}
                               for x in ["Channel", "Sensor"] for i in range(8)]}
        names = {f"doc:0023o{x}{i}": 2 for x in ["Channel", "Sensor"] for i in range(8)}
        listing = "Index\n" + "\n".join(f"{x} {i}   3" for x in ["Channel", "Sensor"] for i in range(8))
        made = expectations(["a", listing], targets, 14571, names)
        self.assertEqual(made["print_index"]["entries"][0]["destinations"], ["doc:0023oChannel0"])
        with self.assertRaises(ValueError):
            expectations(["a", listing], targets, 14571, {})
        names["other:0023oChannel0"] = 2
        with self.assertRaises(ValueError):
            expectations(["a", listing], targets, 14571, names)

    def test_proc_stat(self):
        line = "1234 (Chrome (renderer) x) S 1200 1234 1234 0 -1 4194304 0 0 0 0 150 25 7 3 20 0 1 0"
        self.assertEqual(stat_fields(line), (1200, 1234, 175))

    def test_many_chapters(self):
        from fixture import index_terms
        self.assertEqual(index_terms(), [f"{x} {i}" for x in ["Channel", "Sensor"] for i in range(8)])
        terms = index_terms(48)
        self.assertEqual(terms[:3], ["Channel 0", "Channel 1", "Channel 10"])
        self.assertEqual(len(terms), 96)
        with self.assertRaises(ValueError):
            manuscript(16, 48)
        for scale in SCALES[1:]:
            text = manuscript(scale, 48)
            self.assertEqual(text.count("[#unit-"), 48)
            self.assertEqual(text.count("Station "), scale - 48)
            self.assertEqual(text.count("\n= Sector "), 12)
            self.assertIn("<<unit-0,next>>", text)
        with self.assertRaises(ValueError):
            manuscript(16, 9)

    def test_theme_scope(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path / "print_index.css").write_text("/* control */")
            styles, sources = [], set()
            for theme in ["light", "dark", "wide"]:
                generate(path, path, 16, theme)
                sources.add((path / "book.adoc").read_bytes())
                styles.append((path / "layout.css").read_text())
            self.assertEqual(len(sources), 1)
            self.assertEqual(len(set(styles)), 3)
            self.assertIn("size: A4", styles[-1])
            generate(path, path, 16, "light", 8, "none")
            self.assertTrue((path / "layout.css").read_text().endswith(
                "@page :blank { @bottom-center { content: none; } }\n"))
            self.assertEqual((path / "book.adoc").read_bytes(), sources.pop())
            with self.assertRaises(ValueError):
                generate(path, path, 16, "light", 8, "hidden")
            with self.assertRaises(ValueError):
                generate(path, path, 16, "unknown")

    def test_process_tree(self):
        self.assertEqual(rss(7, "4 1 20\n7 1 10\n8 7 100\n9 8 300"), 410)
        self.assertEqual(rss(5, "4 1 100"), 0)

    def test_index_rejections(self):
        with self.assertRaises(ValueError):
            expectations(["Contents"], {"entries": []}, 14571)
        with self.assertRaises(ValueError):
            expectations(["Index"], {"entries": []}, 14571)
        targets = {"entries": [{"term": t, "destinations": ["x"]} for t in
                               sorted((f"{x} {i}" for x in ["Channel", "Sensor"] for i in range(8)), key=str.lower)]}
        # A long index continues under a repeated running head; Channel 1 must not match Channel 10.
        first = "Index\n" + "\n".join(f"Channel {i}, 4" for i in range(8))
        second = "Index\n" + "\n".join(f"   Sensor {i}   5" for i in range(8))
        made = expectations(["Record Channel 1.", first, second], targets, 14571)
        pages = {e["term"]: e["page"] for e in made["print_index"]["entries"]}
        self.assertEqual((pages["Channel 1"], pages["Sensor 7"]), (2, 3))
        with self.assertRaises(ValueError):
            expectations(["x", first, first + "\n" + second], targets, 14571)


if __name__ == "__main__":
    unittest.main()
