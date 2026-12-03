import unittest
from technical_book_toolkit.document import Document
from technical_book_toolkit.indexbook import build_indexes, adoc
from technical_book_toolkit.quality import summarize, render_html


class IndexQualityTest(unittest.TestCase):
    def setUp(self):
        self.doc = Document.load({"schema_version": 1, "format": "asciidoc",
                                  "entry": "x", "nodes": [{"kind": "section", "id": "a"}]})

    def test_index(self):
        index = build_indexes(self.doc, {"x": {"term": "Byte", "definition": "Eight bits.", "defined_at": "a"}},
                              [{"term": "Strings", "anchors": ["a", "a"]}],
                              [{"id": "package:strings", "section": "a", "status": "drafted"},
                               {"id": "strings.Cut", "section": "a", "status": "drafted"},
                               {"id": "excluded", "status": "excluded"}])
        self.assertEqual(index["errors"], [])
        self.assertEqual(index["subjects"][0]["anchors"], ["a"])
        self.assertEqual(len(index["packages"]), 1)
        self.assertEqual(len(index["apis"]), 1)
        self.assertIn("<<a>>", adoc(index))

    def test_invalid_anchor(self):
        index = build_indexes(self.doc, {}, [{"term": "Bad", "anchors": ["missing"]}], [])
        self.assertTrue(index["errors"])

    def test_missing_reports_and_incomplete_coverage(self):
        report = summarize({"coverage": {"total": 10, "states": {"complete": 1}, "unplanned": 9}})
        self.assertFalse(report["release_approved"])
        self.assertIn("incomplete", [x["status"] for x in report["stages"]])
        self.assertEqual(sum(x["status"] == "not-run" for x in report["stages"]), 5)

    def test_report_failure(self):
        report = summarize({"diagnostics": {"blocking": 1, "diagnostics": [{"disposition": "blocking"}]}})
        self.assertEqual(report["stages"][0]["status"], "fail")
        self.assertIn("1 blocking", render_html(report))
