import json
import sys
import tempfile
import unittest
from pathlib import Path

from technical_book_toolkit.bookcheck import Check


class BookCheckTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.cfg = {
            "entries": ["book.adoc"],
            "concepts": "concepts.json",
            "examples": "examples.json",
            "attributes": {"codedir": "code"},
            "prose": {"no_em_dash": True, "forbidden": ["seamless"]},
        }
        self.write("book.adoc", "[#base]\n== Base\n// defines: base\n\nSee <<next>>.\ninclude::next.adoc[]\n")
        self.write("next.adoc", "[#next]\n== Next\n// requires: base\n\n[source,python]\n----\ninclude::{codedir}/demo.py[tag=main,indent=0]\n----\n")
        self.write("code/demo.py", "# tag::main[]\nprint('hello')\n# end::main[]\n")
        self.write("out.txt", "hello\n")
        self.write("concepts.json", json.dumps({"base": {"defined_at": "base", "requires": []}}))
        self.write("examples.json", json.dumps([{"id": "demo", "sources": ["code/demo.py"], "command": [sys.executable, "code/demo.py"], "stdout": "out.txt"}]))

    def write(self, name, text):
        p = self.root / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")

    def check(self, release=False):
        check = Check(self.root, self.cfg)
        check.manuscript()
        check.concepts(release)
        check.registries(release)
        check.examples(True, release)
        return check

    def test_valid_book(self):
        check = self.check(True)
        self.assertEqual(check.errors, [])
        self.assertIn("code/demo.py", check.dependencies["book.adoc"])

    def test_missing_ref_and_bad_golden(self):
        self.write("book.adoc", "See <<missing>>.\ninclude::next.adoc[]\n")
        self.write("out.txt", "wrong\n")
        errors = "\n".join(self.check().errors)
        self.assertIn("unresolved cross-reference", errors)
        self.assertIn("stdout differs", errors)

    def test_concept_cycle(self):
        self.write("concepts.json", json.dumps({"base": {"defined_at": "base", "requires": ["base"]}}))
        self.assertIn("cycle", "\n".join(self.check().errors))

    def test_missing_tag_and_prose(self):
        self.write("code/demo.py", "print('hello')\n")
        self.write("book.adoc", "[#base]\n// defines: base\nThis is seamless — no.\ninclude::next.adoc[]\n")
        errors = "\n".join(self.check().errors)
        self.assertIn("missing tag", errors)
        self.assertIn("em dash", errors)
        self.assertIn("forbidden prose term", errors)

    def test_duplicate_and_include_cycle(self):
        self.write("next.adoc", "[#base]\ninclude::book.adoc[]\n")
        errors = "\n".join(self.check().errors)
        self.assertIn("duplicate ID", errors)
        self.assertIn("cyclic manuscript include", errors)

    def test_release_claim_and_finding(self):
        self.cfg.update(claims="claims.json", findings="findings.json")
        self.write("claims.json", json.dumps([{"id": "c", "section": "base", "claim": "Example claim", "evidence": "source", "status": "pending"}]))
        self.write("findings.json", json.dumps([{"id": "f", "section": "base", "description": "Issue", "severity": "must-fix", "status": "open"}]))
        errors = "\n".join(self.check(True).errors)
        self.assertIn("awaits verification", errors)
        self.assertIn("unresolved review finding", errors)


if __name__ == "__main__":
    unittest.main()
