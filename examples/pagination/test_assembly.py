import json
import shutil
import subprocess
import tempfile
import threading
import unittest
from pathlib import Path

import assemble
import partition
import unitplan
from test_pagination import HTML


def pdf(path, pages, dests, annots, outline=None):
    """Write a small valid PDF with the given destinations, links and outline.

    ``dests`` maps names to page indexes, ``annots`` maps page indexes to a
    list of ("dest", name) or ("uri", url) links and ``outline`` lists
    (title, destination name) pairs.
    """
    objects = []

    def add(body):
        objects.append(body)
        return len(objects)
    catalog = add(None)
    tree = add(None)
    kids = []
    for page in range(pages):
        refs = []
        for kind, value in annots.get(page, []):
            target = f"/Dest /{value}" if kind == "dest" else f"/A << /S /URI /URI ({value}) >>"
            refs.append(add(f"<< /Type /Annot /Subtype /Link /Rect [0 0 10 10] {target} >>"))
        content = add("<< /Length 0 >>\nstream\n\nendstream")
        annot = f" /Annots [{' '.join(f'{r} 0 R' for r in refs)}]" if refs else ""
        kids.append(add(f"<< /Type /Page /Parent {tree} 0 R /MediaBox [0 0 100 100] "
                        f"/Resources << >> /Contents {content} 0 R /StructParents {page}{annot} >>"))
    names = " ".join(f"/{n} [{kids[p]} 0 R /XYZ 0 100 0]" for n, p in dests.items())
    dests_ref = add(f"<< {names} >>")
    extra = ""
    if outline:
        root = add(None)
        items = [add(None) for _ in outline]
        for k, ((title, name), ref) in enumerate(zip(outline, items)):
            links = (f" /Prev {items[k-1]} 0 R" if k else "") + (f" /Next {items[k+1]} 0 R" if k + 1 < len(items) else "")
            objects[ref - 1] = f"<< /Title ({title}) /Parent {root} 0 R /Dest /{name}{links} >>"
        objects[root - 1] = f"<< /Type /Outlines /First {items[0]} 0 R /Last {items[-1]} 0 R /Count {len(items)} >>"
        extra = f" /Outlines {root} 0 R"
    objects[catalog - 1] = (f"<< /Type /Catalog /Pages {tree} 0 R /Dests {dests_ref} 0 R /Lang (en)"
                            f" /MarkInfo << /Marked true >>{extra} >>")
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


def name(port, doc, anchor):
    return assemble.encode(f"http://localhost:{port}/vivliostyle/{doc}#{anchor}")


class Naming(unittest.TestCase):
    def test_encode_matches_renderer(self):
        # Observed in a pinned render: the control names anchor unit-0 like this.
        self.assertEqual(name(14571, "book.html", "unit-0"),
                         "viv-id-http:003a:002f:002flocalhost:003a14571:002fvivliostyle:002fbook:002ehtml:0023unit-0")
        url = "http://localhost:1/vivliostyle/a b.html#xé\U0001f600"
        self.assertEqual(assemble.decode(assemble.encode(url)), ("http://localhost:1/vivliostyle/a b.html", "xé\U0001f600"))
        self.assertIn(":d83d:de00", assemble.encode(url))
        with self.assertRaises(ValueError):
            assemble.decode("unit-0")

    def test_starts_and_parity(self):
        self.assertEqual(assemble.padded([1, 8, 5, 5, 7]), [2, 8, 6, 6, 7])
        self.assertEqual(assemble.starts([2, 8, 6, 6, 7]), [1, 3, 11, 17, 23])
        with self.assertRaises(ValueError):
            assemble.starts([1, 8])
        self.assertEqual(unitplan.starts([2, 8, 6]), [1, 3, 11])
        with self.assertRaises(ValueError):
            unitplan.starts([3, 2])


@unittest.skipUnless(shutil.which("qpdf"), "qpdf is required")
class Merge(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        # Front matter: contents link and outline entry to b1 in the second unit.
        pdf(self.tmp / "a.pdf", 3, {"": 0, name(2, "a.html", "a1"): 0},
            {0: [("uri", "http://localhost:2/vivliostyle/b.html#b1"), ("dest", name(2, "a.html", "a1"))]},
            outline=[("B one", "b1")])
        # Body: a local link, a link back, an external link and a sentinel page.
        pdf(self.tmp / "b.pdf", 3, {"": 0, name(3, "b.html", "b1"): 1},
            {1: [("dest", name(3, "b.html", "b1")), ("uri", "http://localhost:3/vivliostyle/a.html#a1"),
                 ("uri", "https://example.org/spec")]})
        self.units = [dict(pdf=self.tmp / "a.pdf", document="a.html", pages=2),
                      dict(pdf=self.tmp / "b.pdf", document="b.html", pages=2)]

    def test_destinations_links_and_outline(self):
        out = self.tmp / "out.pdf"
        report = assemble.assemble(self.units, out, "http://localhost:9/vivliostyle/book.html", self.tmp)
        self.assertEqual(report["pages"], 4)
        self.assertEqual(report["starts"], [1, 3])
        self.assertEqual(report["links"], dict(renamed=2, cross_unit=2, external=1))
        self.assertEqual(report["outline_items"], 1)
        self.assertTrue(report["structure_removed"])
        graph = assemble.Graph(out)
        dests = assemble.unit_destinations(graph)
        self.assertEqual(dests[""][0], 0)
        self.assertEqual(dests[name(9, "book.html", "b1")][0], 3)
        self.assertEqual(dests[name(9, "book.html", "a1")][0], 0)
        self.assertEqual(len(dests), 3)
        links = []
        for ref in graph.pages:
            page = graph.get(ref)
            self.assertNotIn("/StructParents", page)
            for a in graph.get(page.get("/Annots", [])):
                annot = graph.get(a)
                links.append(annot.get("/Dest") or graph.get(annot["/A"])["/URI"])
        self.assertEqual(links, ["/" + name(9, "book.html", "b1"), "/" + name(9, "book.html", "a1"),
                                 "/" + name(9, "book.html", "b1"), "/" + name(9, "book.html", "a1"),
                                 "u:https://example.org/spec"])
        root = graph.root
        self.assertNotIn("/StructTreeRoot", root)
        self.assertNotIn("/MarkInfo", root)
        first = graph.get(graph.get(root["/Outlines"])["/First"])
        self.assertEqual(first["/Dest"], "/" + name(9, "book.html", "b1"))

    def test_fails_closed(self):
        out, url = self.tmp / "out.pdf", "http://localhost:9/vivliostyle/book.html"
        bad = [dict(u) for u in self.units]
        bad[0]["pages"] = 1
        with self.assertRaisesRegex(ValueError, "verso"):
            assemble.assemble(bad, out, url, self.tmp)
        bad = [dict(u) for u in self.units]
        bad[1]["pages"] = 1
        with self.assertRaisesRegex(ValueError, "dropped page"):
            assemble.assemble(bad, out, url, self.tmp)
        pdf(self.tmp / "c.pdf", 2, {"": 0}, {0: [("uri", "http://localhost:2/vivliostyle/b.html#b2")]})
        with self.assertRaisesRegex(ValueError, "no destination in its unit"):
            assemble.assemble([dict(pdf=self.tmp / "c.pdf", document="a.html", pages=2), self.units[1]],
                              out, url, self.tmp)
        with self.assertRaisesRegex(ValueError, "only the first unit"):
            assemble.assemble([self.units[1], self.units[0]], out, url, self.tmp)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            assemble.assemble([self.units[0], self.units[0]], out, url, self.tmp)
        self.assertFalse(out.exists())


class Preparation(unittest.TestCase):
    def setUp(self):
        # As in converter output, the print index follows the notes inside their container.
        index = HTML[HTML.index('<div class="sect1 tbk-print-index">'):HTML.index("</div>\n<div id=\"footnotes\">")]
        html = HTML.replace(index, "").replace("Note.</div>", "Note.</div>\n" + index)
        html = html.replace('<a href="#tbk-index-occurrence-1">', '<a class="tbk-index-page" href="#tbk-index-occurrence-1">')
        self.items, self.owner, _ = partition.split(html, "part", index=True)

    def test_index_isolated(self):
        self.assertEqual(len(self.items), 4)
        self.assertEqual(self.owner["tbk-print-index"], "part3.html")
        self.assertEqual(unitplan.consumers(self.items), [0, 3])
        unchanged, _, _ = partition.split(HTML, "part")
        self.assertEqual(len(unchanged), 3)

    def test_exposed_targets_and_sentinel(self):
        targets = unitplan.incoming(self.items)
        self.assertEqual(targets["part1.html"], {"unit-0", "_footnoteref_1"})
        self.assertEqual(targets["part2.html"], {"unit-1", "tbk-index-occurrence-1", "_footnotedef_1"})
        units = unitplan.prepare(self.items, targets)
        hidden = '<a class="tbk-unit-target" href="#{}" aria-hidden="true" tabindex="-1"></a>'
        text = units["part1.html"]
        self.assertIn('<h2 id="unit-0">' + hidden.format("unit-0") + "U0</h2>", text)
        # A link is never nested: the hidden link follows the anchored link.
        self.assertIn('#_footnotedef_1">1</a>' + hidden.format("_footnoteref_1"), text)
        self.assertTrue(text.endswith(unitplan.SENTINEL + unitplan.CLOSE))
        self.assertFalse(units["part3.html"].endswith(unitplan.SENTINEL + unitplan.CLOSE))
        self.assertTrue(all(unitplan.STYLE in t for t in units.values()))
        self.assertEqual(unitplan.expose('<div id="x">\n<a href="#y">1</a></div>', {"x"}),
                         '<div id="x">\n' + hidden.format("x") + '<a href="#y">1</a></div>')
        with self.assertRaises(ValueError):
            unitplan.expose('<img id="x" src="a.svg">', {"x"})
        with self.assertRaises(ValueError):
            unitplan.expose("<p>none</p>", {"x"})

    def test_start_and_numbers(self):
        text = self.items["part1.html"]
        self.assertIs(unitplan.start(text, 1), text)
        self.assertIn("@page :first { counter-reset: page 10; }", unitplan.start(text, 11))
        with self.assertRaises(ValueError):
            unitplan.start(text, 4)
        index = unitplan.number(self.items["part3.html"], {"tbk-index-occurrence-1": 7})
        self.assertIn('<a class="tbk-index-page" data-tbk-page="7" href="part2.html#tbk-index-occurrence-1"', index)
        contents = unitplan.number(self.items["part0.html"], {"unit-0": 3, "unit-1": 5})
        self.assertIn('<a data-tbk-page="5" href="part2.html#unit-1">', contents)
        with self.assertRaises(ValueError):
            unitplan.number(self.items["part0.html"], {"unit-0": 3})
        css = ".tbk-index-page::after {\n  content: attr(data-ref);\n  content: target-counter(attr(href url), page);\n}"
        self.assertIn("content: attr(data-tbk-page);", unitplan.literal_css(css))
        with self.assertRaises(ValueError):
            unitplan.literal_css("a::after { content: target-text(attr(href url)); }")

    def test_global_pages(self):
        results = {0: dict(anchors={"t": 1}), 1: dict(anchors={"a": 1, "b": 4})}
        self.assertEqual(unitplan.global_pages(results, [2, 8]), {"t": 1, "a": 3, "b": 6})
        with self.assertRaises(ValueError):
            unitplan.global_pages({0: dict(anchors={"a": 1}), 1: dict(anchors={"a": 1})}, [2, 2])


class Schedule(unittest.TestCase):
    LENGTHS = [2, 8, 6, 6, 4, 7]

    def run_schedule(self, policy, workers, contents=None):
        log, lock = [], threading.Lock()
        last = len(self.LENGTHS) - 1

        def result(i, length=None):
            return dict(length=length or self.LENGTHS[i], anchors={f"a{i}": 1})

        def measure(i):
            with lock:
                log.append(("measure", i))
            return result(i)

        def final(i, known):
            need = [j for j in range(last) if j != i] if i in (0, last) else range(i)
            self.assertTrue(all(j in known for j in need), (i, sorted(known)))
            with lock:
                log.append(("final", i))
            return result(i, contents if i == 0 and contents else None)
        finals, known, timeline = unitplan.schedule(len(self.LENGTHS), workers, measure, final, policy)
        return finals, known, timeline, log, final

    def test_policies(self):
        for policy in unitplan.POLICIES:
            for workers in (1, 2, 3):
                finals, known, timeline, log, _ = self.run_schedule(policy, workers)
                self.assertEqual(sorted(finals), list(range(6)))
                self.assertEqual(log[0], ("measure", 0))
                self.assertEqual(len(timeline), len(log))
                if policy == "two-pass":
                    self.assertEqual(sum(k == "measure" for k, _ in log), 5)
                self.assertNotIn(("measure", 5), log)
        _, _, _, log, _ = self.run_schedule("pipelined", 1)
        self.assertEqual(log, [("measure", 0), *[("final", i) for i in range(1, 5)], ("final", 0), ("final", 5)])
        with self.assertRaises(ValueError):
            unitplan.schedule(1, 1, None, None)

    def test_convergence(self):
        finals, known, _, _, final = self.run_schedule("pipelined", 2)
        self.assertEqual(unitplan.converge(6, 2, final, finals, known)[1], 0)
        finals, known, _, _, final = self.run_schedule("pipelined", 2, contents=4)
        # The contents grew by two pages; every final is rendered again once.
        out, extra = unitplan.converge(6, 2, final, finals, known)
        self.assertEqual((extra, out[0]["length"]), (1, 4))


if __name__ == "__main__":
    unittest.main()
