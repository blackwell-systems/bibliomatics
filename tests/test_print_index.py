import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path


@unittest.skipUnless(os.environ.get("TEST_ASCIIDOCTOR"), "requires Asciidoctor")
class PrintIndexTest(unittest.TestCase):
    def test_inline_terms_and_section_deduplication(self):
        root = Path(__file__).resolve().parents[1]
        with tempfile.TemporaryDirectory() as temp:
            src = Path(temp) / "sample.adoc"
            src.write_text(
                "= Example\n\n== First\n\nA ((String)) is text.\n"
                "Another ((string)) in this section.\n\n"
                "== Second\n\nA ((string)) elsewhere. (((Separator)))\n",
                encoding="utf-8",
            )
            result = subprocess.run(
                ["ruby", "-I", str(root / "technical_book_toolkit" / "assets"), "-r", "print_index", "-e",
                 "puts Asciidoctor.convert_file(ARGV[0], to_file: false, header_footer: true)", str(src)],
                text=True, capture_output=True, check=False,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            html = result.stdout
            self.assertIn('class="sect1 tbk-print-index"', html)
            entries = re.findall(r'<div class="tbk-index-entry">(.*?)</div>', html)
            self.assertEqual(len(entries), 2)
            self.assertIn("Separator", entries[0])
            self.assertIn("String", entries[1])
            self.assertEqual(entries[1].count('class="tbk-index-page"'), 2)
            self.assertEqual(entries[0].count('class="tbk-index-page"'), 1)
            self.assertEqual(len(re.findall(r'class="tbk-index-anchor"', html)), 4)
            self.assertIn("A <span", html)
            self.assertIn("</span>String is text.", html)
            for target in re.findall(r'href="#(tbk-index-occurrence-\d+)"', html):
                self.assertIn(f'id="{target}"', html)

    def test_document_state_is_independent(self):
        root = Path(__file__).resolve().parents[1]
        result = subprocess.run(
            ["ruby", "-I", str(root / "technical_book_toolkit" / "assets"), "-r", "print_index", "-e",
             'Asciidoctor.convert("((First))"); puts Asciidoctor.convert("((Second))")'],
            text=True, capture_output=True, check=False,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Second", result.stdout)
        self.assertNotIn("First", result.stdout)
