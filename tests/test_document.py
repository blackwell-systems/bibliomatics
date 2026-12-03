import json
import os
import subprocess
import unittest
from pathlib import Path

from technical_book_toolkit.document import Document
from technical_book_toolkit.doccheck import validate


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
        result = subprocess.run(["ruby", str(root / "technical_book_toolkit" / "assets" / "asciidoc_ast.rb"), str(root),
                                 "tests/fixtures/asciidoc/book.adoc"],
                                check=True, capture_output=True, text=True)
        doc = Document.load(json.loads(result.stdout))
        self.assertIn("sample-section", doc.anchors)
        self.assertIn("example-listing", doc.anchors)
        self.assertTrue(any(n.kind == "listing" and n.attributes.get("language") == "python" for n in doc.nodes))
        self.assertTrue(any(n.path and n.path.endswith("chapter.adoc") for n in doc.nodes))
        self.assertEqual(doc.findings(), [])

    @unittest.skipUnless(os.environ.get("TEST_ASCIIDOCTOR"), "Ruby/Asciidoctor integration is opt-in")
    def test_edition_attributes_and_preprocessed_listings(self):
        root = Path(__file__).resolve().parents[1]
        cmd = ["ruby", str(root / "technical_book_toolkit" / "assets" / "asciidoc_ast.rb"), str(root),
               "tests/fixtures/asciidoc/editions/book.adoc"]
        for edition in ("print", "screen"):
            with self.subTest(edition=edition):
                result = subprocess.run(cmd + ["--attribute", edition + "-edition"],
                                        check=True, capture_output=True, text=True)
                doc = Document.load(json.loads(result.stdout))
                self.assertIn(edition + "-section", doc.anchors)
                self.assertNotIn(("screen" if edition == "print" else "print") + "-section", doc.anchors)
                by_id = {node.id: node for node in doc.nodes if node.id}
                self.assertEqual(by_id["tag-listing"].attributes["source"].splitlines(),
                                 ["first()", "third()"])
                self.assertEqual(by_id["range-listing"].attributes["source"].splitlines(),
                                 ["second", "third"])
                image = next(node for node in doc.nodes if node.kind == "image")
                self.assertEqual(image.attributes["imagesdir"], "artwork")
                self.assertEqual(image.attributes["target"], edition + ".svg")
                self.assertEqual(doc.findings(), [])
        rejected = subprocess.run(cmd + ["--attribute", "allow-uri-read"],
                                  capture_output=True, text=True)
        self.assertNotEqual(rejected.returncode, 0)
