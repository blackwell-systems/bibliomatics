import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from technical_book_toolkit.legacy_audit import audit, parser_command


class LegacyAuditTest(unittest.TestCase):
    def test_isolated_command(self):
        cmd = parser_command(Path("/copy"), Path("/toolkit"), "parser:pin",
                             "book/main.adoc", ["edition=dark", "imagesdir=."])
        for flag in ("--pull=never", "--network=none", "--read-only", "--cap-drop=ALL",
                     "--security-opt=no-new-privileges"):
            self.assertIn(flag, cmd)
        self.assertIn("type=bind,source=/copy,target=/book,readonly", cmd)
        self.assertIn("type=bind,source=/toolkit/assets/asciidoc_ast.rb,target=/extractor.rb,readonly", cmd)
        self.assertEqual(cmd[-4:], ["--attribute", "edition=dark", "--attribute", "imagesdir=."])

    def test_summary_does_not_export_listing_content(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            entry = root / "book.adoc"
            entry.write_text("original", encoding="utf-8")
            payload = {"schema_version": 1, "format": "asciidoc", "entry": "book.adoc",
                       "nodes": [{"kind": "listing", "attributes": {"source": "private example"}}],
                       "diagnostics": []}
            with patch("technical_book_toolkit.legacy_audit.subprocess.run", return_value=subprocess.CompletedProcess(
                    [], 0, stdout=json.dumps(payload))) as run:
                report = audit(root, root, "parser:pin", "book.adoc", ["edition=dark"])
            self.assertEqual(report["nodes_by_kind"], {"listing": 1})
            self.assertNotIn("private example", json.dumps(report))
            self.assertTrue(run.call_args.kwargs["check"])
            self.assertEqual(entry.read_text(encoding="utf-8"), "original")

    def test_entry_cannot_escape(self):
        with tempfile.TemporaryDirectory() as directory:
            outer = Path(directory)
            root = outer / "checkout"
            root.mkdir()
            (outer / "outside.adoc").touch()
            with patch("technical_book_toolkit.legacy_audit.subprocess.run") as run:
                with self.assertRaises(ValueError):
                    audit(root, root, "parser:pin", "../outside.adoc", [])
                run.assert_not_called()
