import json
import os
import subprocess
import unittest
from pathlib import Path

from document import Document
from doccheck import validate


class DocumentTest(unittest.TestCase):
    def test_common_model(self):
        doc = Document.load({"schema_version": 1, "format": "future-format",
                             "entry": "book.md", "nodes": [
            {"kind": "section", "id": "first"},
            {"kind": "listing", "parent": 0, "attributes": {"language": "python"}},
            {"kind": "image", "parent": 0, "attributes": {"alt": "Diagram"}},
        ]})
        self.assertEqual(doc.anchors, {"first"})
        self.assertEqual(validate(doc, [{"id": "claim", "section": "first"}]), [])
        self.assertIn("unknown AST anchor", validate(doc, [{"id": "claim", "section": "missing"}])[0])

    def test_bad_nodes(self):
        for nodes in ([{"kind": "section", "parent": 0}],
                      [{"kind": "section", "line": -1}],
                      [{"kind": "section", "attributes": "bad"}]):
            with self.assertRaises(ValueError):
                Document.load({"schema_version": 1, "format": "x", "entry": "x", "nodes": nodes})

    def test_duplicate_warning_and_alt(self):
        doc = Document.load({"schema_version": 1, "format": "x", "entry": "x",
                             "nodes": [{"kind": "section", "id": "a"},
                                       {"kind": "image", "id": "a"}],
                             "diagnostics": [{"severity": "WARN", "message": "bad include"}]})
        self.assertEqual(len(doc.findings()), 3)

    @unittest.skipUnless(os.environ.get("TEST_ASCIIDOCTOR"), "Ruby/Asciidoctor integration is opt-in")
    def test_asciidoctor(self):
        root = Path(__file__).resolve().parents[1]
        result = subprocess.run(["ruby", str(root / "asciidoc_ast.rb"), str(root),
                                 "tests/fixtures/asciidoc/book.adoc"],
                                check=True, capture_output=True, text=True)
        doc = Document.load(json.loads(result.stdout))
        self.assertIn("sample-section", doc.anchors)
        self.assertIn("example-listing", doc.anchors)
        self.assertTrue(any(n.kind == "listing" and n.attributes.get("language") == "python" for n in doc.nodes))
        self.assertTrue(any(n.path and n.path.endswith("chapter.adoc") for n in doc.nodes))
        self.assertEqual(doc.findings(), [])
